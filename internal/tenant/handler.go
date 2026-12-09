package tenant

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"cms/internal/block"
	"cms/internal/build"
	"cms/internal/caddy"
	"cms/internal/payment"
	"cms/internal/plangate"
	tmpl "cms/internal/template"
	"cms/internal/workspace"
	"cms/pkg/contentpolicy"
	"cms/pkg/mdrender"
	"cms/pkg/middleware"
	"cms/pkg/response"
	"cms/pkg/tenantfs"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Handler holds HTTP handlers for tenant/site/theme endpoints.
type Handler struct {
	service        *Service
	db             *gorm.DB
	themesDir      string // base themes directory, e.g. "themes/"
	platformDomain string
	markdownSvc    *block.MarkdownService
	buildPublisher *build.BuildPublisher
	gate           *plangate.Gate
	caddy          *caddy.Manager
	tenantFS       *tenantfs.Manager
	walletSvc      interface{} // *wallet.Service; stored as interface{} to avoid import cycle in this file
	paymentReg     *payment.Registry
	workspaceSvc   *workspace.Service
	memberNotifier MemberNotifier
	memberEvents   MemberEventEmitter
}

// MemberEventEmitter delivers member lifecycle webhooks (memberhook.Service).
type MemberEventEmitter interface {
	Emit(tenantID uint64, event string, data map[string]interface{})
}

// MemberNotifier sends member lifecycle emails (best-effort). Implemented by
// internal/notify.Notifier.
type MemberNotifier interface {
	SubscriptionActivated(ctx context.Context, userID, tenantID uint64, planName string, expiresAt *time.Time)
	TrialStarted(ctx context.Context, userID, tenantID uint64, planName string, trialEnd *time.Time)
	SubscriptionCanceled(ctx context.Context, userID, tenantID uint64, planName string, accessUntil *time.Time)
	SubscriptionResumed(ctx context.Context, userID, tenantID uint64, planName string, expiresAt *time.Time)
}

// SetMemberNotifier installs the member lifecycle email sender.
func (h *Handler) SetMemberNotifier(n MemberNotifier) { h.memberNotifier = n }

// SetMemberEventEmitter installs the member webhook emitter.
func (h *Handler) SetMemberEventEmitter(e MemberEventEmitter) { h.memberEvents = e }

// NewHandler creates a new tenant handler.
func NewHandler(service *Service, db *gorm.DB, themesDir, platformDomain string, markdownSvc *block.MarkdownService, buildPublisher *build.BuildPublisher, gate *plangate.Gate, caddyMgr *caddy.Manager, tfs *tenantfs.Manager, workspaceSvc *workspace.Service) *Handler {
	return &Handler{
		service:        service,
		db:             db,
		themesDir:      themesDir,
		platformDomain: strings.TrimSpace(strings.ToLower(platformDomain)),
		markdownSvc:    markdownSvc,
		buildPublisher: buildPublisher,
		gate:           gate,
		caddy:          caddyMgr,
		tenantFS:       tfs,
		workspaceSvc:   workspaceSvc,
	}
}

func (h *Handler) SetPaymentRegistry(registry *payment.Registry) {
	h.paymentReg = registry
}

// gateError sends a 403 response with plan gate details.
// validThemeName rejects theme names that could escape the themes directory.
func validThemeName(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.ContainsAny(name, `/\`) || filepath.IsAbs(name) {
		return false
	}
	return true
}

func gateError(c *gin.Context, result *plangate.GateResult) {
	c.JSON(http.StatusForbidden, response.Response{
		Code:    40310,
		Message: result.Message,
		Data: gin.H{
			"feature":     result.Feature,
			"current":     result.Current,
			"limit":       result.Limit,
			"plan_name":   result.PlanName,
			"upgrade_url": result.UpgradeURL,
		},
	})
}

// RegisterRoutes registers all tenant-related routes on the given groups.
func (h *Handler) RegisterRoutes(
	creatorGroup *gin.RouterGroup,
	publicGroup *gin.RouterGroup,
	adminGroup *gin.RouterGroup,
	authedGroup ...*gin.RouterGroup,
) {
	// --- Authed: Visitor subscription endpoints (requires login, not creator) ---
	if len(authedGroup) > 0 && authedGroup[0] != nil {
		ag := authedGroup[0]
		ag.POST("/site/:slug/subscribe", h.VisitorSubscribe)
		ag.GET("/my-subscriptions", h.VisitorMySubscriptions)
		ag.POST("/my-subscriptions/:id/cancel", h.VisitorCancelSubscription)
		ag.POST("/my-subscriptions/:id/resume", h.VisitorResumeSubscription)
		ag.POST("/my-subscriptions/:id/auto-renew", h.VisitorSetAutoRenew)
		ag.POST("/site/:slug/billing-portal", h.VisitorBillingPortal)
	}

	// --- Creator: Site Management ---
	creatorGroup.GET("/site", h.GetSite)
	creatorGroup.PUT("/site", h.UpdateSite)
	creatorGroup.PUT("/site/design", h.RequireCapability("action.design.update"), h.UpdateDesign)
	creatorGroup.PUT("/site/navigation", h.UpdateNavigation)
	// New multi-language menus endpoint — accepts {menuName:{lang:[items]}}.
	// See docs/theme-fallback-architecture.md §4.3.
	creatorGroup.PUT("/site/menus", h.UpdateMenus)
	creatorGroup.PUT("/site/seo", h.UpdateSEO)
	creatorGroup.GET("/site/localization", h.GetLocalization)
	creatorGroup.PUT("/site/localization", h.RequireCapability("action.site.localization.update"), h.UpdateLocalization)

	// Git-sync binding (report 11 §Git binding) — owner-only via action.git.config.
	creatorGroup.GET("/site/git", h.RequireCapability("action.git.config"), h.GetGitConfig)
	creatorGroup.PUT("/site/git", h.RequireCapability("action.git.config"), h.UpdateGitConfig)
	creatorGroup.POST("/site/git/secret", h.RequireCapability("action.git.config"), h.RotateGitSecret)

	// --- Creator: Domain Management ---
	creatorGroup.GET("/domains", h.ListDomains)
	creatorGroup.POST("/domains", h.RequireCapability("action.domain.create"), h.AddDomain)
	creatorGroup.DELETE("/domains/:id", h.RequireCapability("action.domain.delete"), h.DeleteDomain)
	creatorGroup.POST("/domains/:id/verify", h.RequireCapability("action.domain.verify"), h.VerifyDomain)

	// --- Creator: Theme Management ---
	creatorGroup.GET("/themes/platform", h.ListPlatformThemes)
	creatorGroup.GET("/themes/installed", h.ListInstalledThemes)
	creatorGroup.POST("/themes/install/:id", h.InstallTheme)
	creatorGroup.DELETE("/themes/uninstall/:id", h.UninstallTheme)
	creatorGroup.PUT("/themes/activate", h.ActivateTheme)
	creatorGroup.GET("/themes/active/layouts", h.ListActiveThemeLayouts)

	// --- Creator: Template Editing ---
	creatorGroup.GET("/template-context", h.RequireCapability("action.template.read"), h.GetCreatorTemplateContext)
	creatorGroup.GET("/template-tree", h.RequireCapability("action.template.read"), h.ListTemplateFiles)
	creatorGroup.GET("/templates/*path", h.RequireCapability("action.template.read"), h.ReadCreatorTemplate)
	creatorGroup.PUT("/templates/*path", h.RequireCapability("action.template.write"), h.WriteCreatorTemplate)
	creatorGroup.GET("/data-context", h.RequireCapability("action.template.read"), h.GetCreatorDataContext)
	creatorGroup.GET("/data-tree", h.RequireCapability("action.template.read"), h.ListCreatorDataFiles)
	creatorGroup.GET("/data-files/*path", h.RequireCapability("action.template.read"), h.ReadCreatorDataFile)
	creatorGroup.PUT("/data-files/*path", h.RequireCapability("action.template.write"), h.WriteCreatorDataFile)

	// --- Public: Creator Sub-site ---
	publicGroup.GET("/site/:slug", h.PublicGetSite)
	publicGroup.GET("/site/:slug/contents", h.PublicListSiteContents)
	publicGroup.GET("/site/:slug/contents/:content_slug", h.PublicGetSiteContent)
	publicGroup.GET("/site/:slug/contents/:content_slug/markdown", h.PublicGetSiteContentMarkdown)

	// --- Public: Theme Marketplace ---
	publicGroup.GET("/themes/marketplace", h.ListMarketplaceThemes)
	publicGroup.GET("/themes/marketplace/:slug", h.GetMarketplaceTheme)
	publicGroup.GET("/themes/marketplace/:slug/reviews", h.GetThemeReviews)
	publicGroup.POST("/themes/marketplace/:slug/reviews", h.CreateThemeReview)

	// All routes below are platform-administration endpoints. The shared adminGroup
	// only enforces authentication, so gate this whole block at admin+; capability
	// and role-mapping mutations are elevated to super_admin per-route.
	admin := adminGroup.Group("")
	admin.Use(middleware.RequireRole("admin"))

	// --- Admin: Theme Marketplace Review ---
	admin.GET("/themes/marketplace", h.AdminListThemes)
	admin.PUT("/themes/marketplace/:id/review", h.AdminReviewTheme)

	// --- Admin: Site Moderation & Control ---
	admin.GET("/tenants", h.AdminListTenants)
	admin.PUT("/tenants/:id/moderation", h.AdminUpdateModeration)
	admin.PUT("/tenants/:id/theme", h.AdminUpdateTenantTheme)
	admin.POST("/tenants/:id/suspend", h.AdminSuspendTenant)
	admin.POST("/tenants/:id/unsuspend", h.AdminUnsuspendTenant)
	admin.PUT("/contents/:id/admin-note", h.AdminSetContentNote)

	// --- Admin: Tenant Visitor Plans (for editor paid-content tags) ---
	admin.GET("/tenants/:id/visitor-plans", h.AdminListTenantVisitorPlans)

	// --- Admin: Creator Plans ---
	admin.GET("/creator-plans", h.AdminListCreatorPlans)
	admin.POST("/creator-plans", h.AdminCreateCreatorPlan)
	admin.PUT("/creator-plans/:id", h.AdminUpdateCreatorPlan)
	admin.PUT("/creator-plans/:id/status", h.AdminUpdateCreatorPlanStatus)
	admin.GET("/creator-plans/:id/subscribers", h.AdminListPlanSubscribers)
	admin.POST("/tenants/:id/assign-plan", h.AdminAssignPlan)
	admin.GET("/creator-plans/:id/capabilities", h.AdminGetCreatorPlanCapabilities)
	admin.PUT("/creator-plans/:id/capabilities", middleware.RequireRole("super_admin"), h.AdminUpdateCreatorPlanCapabilities)

	// --- Admin: Capability Catalog (mutations require super_admin) ---
	admin.GET("/capabilities", h.AdminListCapabilities)
	admin.POST("/capabilities", middleware.RequireRole("super_admin"), h.AdminCreateCapability)
	admin.PUT("/capabilities/:code", middleware.RequireRole("super_admin"), h.AdminUpdateCapability)
	admin.GET("/roles/:role/capabilities", h.AdminGetRoleCapabilities)
	admin.PUT("/roles/:role/capabilities", middleware.RequireRole("super_admin"), h.AdminUpdateRoleCapabilities)

	// --- Creator: Plan Info & Visitor Plans ---
	creatorGroup.GET("/plan", h.CreatorGetPlan)
	creatorGroup.POST("/plan/upgrade", h.CreatorUpgradePlan)
	creatorGroup.GET("/permissions", h.CreatorGetPermissions)
	creatorGroup.GET("/visitor-plans", h.CreatorListVisitorPlans)
	creatorGroup.POST("/visitor-plans", h.CreatorCreateVisitorPlan)
	creatorGroup.PUT("/visitor-plans/:id", h.CreatorUpdateVisitorPlan)
	creatorGroup.PUT("/visitor-plans/:id/status", h.CreatorUpdateVisitorPlanStatus)
	creatorGroup.DELETE("/visitor-plans/:id", h.CreatorDeleteVisitorPlan)

	// --- Creator: Payment Gateway Settings ---
	creatorGroup.GET("/payment-settings", h.CreatorGetPaymentSettings)
	creatorGroup.PUT("/payment-settings", h.RequireCapability("action.payment.custom_config"), h.CreatorUpdatePaymentSettings)

	// --- Public: Creator Plans & Visitor Plans ---
	publicGroup.GET("/creator-plans", h.PublicListCreatorPlans)
	publicGroup.GET("/site/:slug/plans", h.PublicListVisitorPlans)
}

// ─────────────────────────── Helper ───────────────────────────

// getTenant resolves the current creator's tenant from JWT userID.
func (h *Handler) getTenant(c *gin.Context) (*Tenant, bool) {
	if val, exists := c.Get("tenant_obj"); exists {
		if t, ok := val.(*Tenant); ok && t != nil {
			h.decorateTenantQuickAccess(t)
			return t, true
		}
	}

	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return nil, false
	}

	tenant, err := h.service.GetByCreatorID(c.Request.Context(), userID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "尚未开通子站，请先完成创作者认证")
			return nil, false
		}
		response.InternalError(c, "获取站点信息失败")
		return nil, false
	}
	h.decorateTenantQuickAccess(tenant)
	h.ensurePlatformSubdomainBinding(c, tenant)
	c.Set("tenant_obj", tenant)
	return tenant, true
}

func parsePagination(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	perPage, _ := strconv.Atoi(c.DefaultQuery("per_page", "20"))
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}
	return page, perPage
}

func (h *Handler) siteScheme() string {
	if strings.HasPrefix(h.platformDomain, "localhost") || strings.HasPrefix(h.platformDomain, "127.") {
		return "http"
	}
	return "https"
}

func (h *Handler) platformHostForTenant(t *Tenant) string {
	if t == nil || strings.TrimSpace(h.platformDomain) == "" {
		return ""
	}
	subdomain := strings.TrimSpace(strings.ToLower(t.PlatformSubdomain))
	if subdomain == "" {
		subdomain = strings.TrimSpace(strings.ToLower(t.Slug))
	}
	if subdomain == "" {
		return ""
	}
	return subdomain + "." + h.platformDomain
}

func (h *Handler) defaultSiteURLForTenant(t *Tenant) string {
	if host := h.platformHostForTenant(t); host != "" {
		return h.siteScheme() + "://" + host
	}
	return ""
}

func (h *Handler) decorateTenantQuickAccess(t *Tenant) {
	if t == nil {
		return
	}
	if strings.TrimSpace(t.PlatformSubdomain) == "" {
		t.PlatformSubdomain = strings.TrimSpace(strings.ToLower(t.Slug))
	}
	if siteURL := h.defaultSiteURLForTenant(t); siteURL != "" {
		host := strings.TrimPrefix(strings.TrimPrefix(siteURL, "https://"), "http://")
		t.DefaultDomain = host
		t.DefaultSiteURL = siteURL
	}
	if strings.TrimSpace(h.platformDomain) != "" {
		t.CreatorProfileURL = h.siteScheme() + "://" + h.platformDomain + "/u/" + t.Slug
	} else {
		t.CreatorProfileURL = "/u/" + t.Slug
	}
}

func (h *Handler) ensurePlatformSubdomainBinding(c *gin.Context, t *Tenant) {
	if h.caddy == nil || t == nil || t.Status != "active" {
		return
	}
	host := h.platformHostForTenant(t)
	if host == "" {
		return
	}
	if err := h.caddy.AddDomainBinding(host, t.Slug); err != nil {
		c.Set("caddy_warning", err.Error())
	}
}

func (h *Handler) removeTenantBindings(t *Tenant) {
	if h.caddy == nil || t == nil {
		return
	}
	if host := h.platformHostForTenant(t); host != "" {
		_ = h.caddy.RemoveDomain(host)
	}
	var domains []string
	_ = h.db.WithContext(context.Background()).
		Table("tenant_domains").
		Where("tenant_id = ?", t.ID).
		Pluck("domain", &domains).Error
	for _, domain := range domains {
		_ = h.caddy.RemoveDomain(domain)
	}
}

func (h *Handler) addActiveTenantBindings(t *Tenant) {
	if h.caddy == nil || t == nil || t.Status != "active" {
		return
	}
	if host := h.platformHostForTenant(t); host != "" {
		_ = h.caddy.AddDomainBinding(host, t.Slug)
	}
	var domains []string
	_ = h.db.WithContext(context.Background()).
		Table("tenant_domains").
		Where("tenant_id = ? AND ssl_status IN ('active','verifying','provisioning')", t.ID).
		Pluck("domain", &domains).Error
	for _, domain := range domains {
		_ = h.caddy.AddDomainBinding(domain, t.Slug)
	}
}

// ─────────────────────────── Site Management ───────────────────────────

// GetSite handles GET /creator/site
func (h *Handler) GetSite(c *gin.Context) {
	tenant, ok := h.getTenant(c)
	if !ok {
		return
	}
	response.Success(c, tenant)
}

func (h *Handler) ensureWorkspaceEditable(c *gin.Context, tenantID uint64) bool {
	if h.workspaceSvc == nil || tenantID == 0 {
		return true
	}
	profile, err := h.workspaceSvc.LoadWorkspaceCapabilityProfile(c.Request.Context(), tenantID)
	if err != nil {
		response.InternalError(c, "读取 workspace 能力失败")
		return false
	}
	if profile != nil && !profile.AllowsPlatformContentEditing() {
		response.Forbidden(c, "当前导入站点为 site-locked workspace，仅允许预览、构建和发布")
		return false
	}
	return true
}

func (h *Handler) bindSiteWorkspaceRevision(c *gin.Context, tenantID uint64) (*workspace.WorkspaceRevision, error) {
	if h.workspaceSvc == nil || tenantID == 0 {
		return nil, nil
	}
	editorID, ok := middleware.GetUserID(c)
	if !ok {
		return nil, nil
	}
	_, rev, err := h.workspaceSvc.CreateDraftRevisionForTenant(
		c.Request.Context(),
		tenantID,
		workspace.RevisionSourceEditor,
		&editorID,
	)
	if err != nil || rev == nil {
		return rev, err
	}
	if err := h.workspaceSvc.SyncOverlaySiteConfig(c.Request.Context(), rev.ID, tenantID); err != nil {
		return nil, err
	}
	return rev, nil
}

func (h *Handler) publishSiteWorkspaceBuild(ctx context.Context, tenantID uint64, reason string, rev *workspace.WorkspaceRevision) error {
	if h.buildPublisher == nil {
		return nil
	}
	if rev != nil {
		_, err := h.buildPublisher.PublishBuild(
			ctx,
			tenantID,
			reason,
			build.WithWorkspaceRevision(rev.ID),
			build.WithBuildInputMode(build.BuildInputModeOverlay),
			build.WithFullRebuild(),
		)
		return err
	}
	_, err := h.buildPublisher.PublishBuild(ctx, tenantID, reason, build.WithFullRebuild())
	return err
}

// UpdateSite handles PUT /creator/site
func (h *Handler) UpdateSite(c *gin.Context) {
	tenant, ok := h.getTenant(c)
	if !ok {
		return
	}
	original := *tenant

	var req UpdateSiteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}
	if !h.ensureWorkspaceEditable(c, tenant.ID) {
		return
	}

	updated, err := h.service.UpdateSite(c.Request.Context(), tenant.ID, &req)
	if err != nil {
		response.BadRequest(c, "更新站点信息失败: "+err.Error())
		return
	}

	if h.caddy != nil {
		oldHost := h.platformHostForTenant(&original)
		newHost := h.platformHostForTenant(updated)
		if oldHost != "" && oldHost != newHost {
			_ = h.caddy.RemoveDomain(oldHost)
		}
		if newHost != "" {
			_ = h.caddy.AddDomainBinding(newHost, updated.Slug)
		}
	}
	h.decorateTenantQuickAccess(updated)

	rev, err := h.bindSiteWorkspaceRevision(c, tenant.ID)
	if err != nil {
		response.InternalError(c, "回写 workspace 站点配置失败: "+err.Error())
		return
	}

	// Site meta changes affect global templates; trigger a full tenant rebuild.
	if err := h.publishSiteWorkspaceBuild(c.Request.Context(), tenant.ID, "site_update", rev); err != nil {
		response.InternalError(c, "触发站点构建失败: "+err.Error())
		return
	}

	response.Success(c, updated)
}

// UpdateDesign handles PUT /creator/site/design
func (h *Handler) UpdateDesign(c *gin.Context) {
	tenant, ok := h.getTenant(c)
	if !ok {
		return
	}

	var req UpdateDesignRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}
	if !h.ensureWorkspaceEditable(c, tenant.ID) {
		return
	}

	// Validate a theme switch made through the generic design endpoint, and detect
	// the engine so theme_engine never drifts from the actual theme (which would
	// route a Hugo theme through the Go engine or vice versa).
	if req.ThemeName != nil && *req.ThemeName != "" {
		if !validThemeName(*req.ThemeName) {
			response.BadRequest(c, "主题名称无效: "+*req.ThemeName)
			return
		}
		mode := ""
		if req.ThemeMode != nil {
			mode = *req.ThemeMode
		}
		if mode == "" || mode == "platform" || mode == "custom" {
			themeDir := filepath.Join(h.themesDir, *req.ThemeName)
			if h.themesDir == "" || !tmpl.IsThemeDirectory(themeDir) {
				response.BadRequest(c, "主题不存在或路径无效: "+*req.ThemeName)
				return
			}
			if req.ThemeEngine == nil {
				eng := tmpl.DetectThemeEngine(themeDir)
				req.ThemeEngine = &eng
			}
		}
	}

	// Plan gate: check custom_branding when custom_css is provided (fail closed).
	if req.CustomCSS != nil && *req.CustomCSS != "" {
		result, gerr := h.gate.CanUseFeature(c.Request.Context(), tenant.ID, "custom_branding")
		if gerr != nil || result == nil {
			response.InternalError(c, "读取套餐能力失败")
			return
		}
		if !result.Allowed {
			gateError(c, result)
			return
		}
	}

	updated, err := h.service.UpdateDesign(c.Request.Context(), tenant.ID, &req)
	if err != nil {
		response.InternalError(c, "更新设计配置失败")
		return
	}

	rev, err := h.bindSiteWorkspaceRevision(c, tenant.ID)
	if err != nil {
		response.InternalError(c, "回写 workspace 站点配置失败: "+err.Error())
		return
	}

	// Design changes (theme params/CSS) should be reflected on all pages.
	if err := h.publishSiteWorkspaceBuild(c.Request.Context(), tenant.ID, "design_update", rev); err != nil {
		response.InternalError(c, "触发站点构建失败: "+err.Error())
		return
	}

	h.decorateTenantQuickAccess(updated)
	response.Success(c, updated)
}

// UpdateNavigation handles PUT /creator/site/navigation
func (h *Handler) UpdateNavigation(c *gin.Context) {
	tenant, ok := h.getTenant(c)
	if !ok {
		return
	}

	var req UpdateNavigationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}
	if !h.ensureWorkspaceEditable(c, tenant.ID) {
		return
	}

	updated, err := h.service.UpdateNavigation(c.Request.Context(), tenant.ID, req.Navigation)
	if err != nil {
		response.InternalError(c, "更新导航菜单失败")
		return
	}

	rev, err := h.bindSiteWorkspaceRevision(c, tenant.ID)
	if err != nil {
		response.InternalError(c, "回写 workspace 站点配置失败: "+err.Error())
		return
	}

	// Navigation is rendered in shared header partials; rebuild all pages.
	if err := h.publishSiteWorkspaceBuild(c.Request.Context(), tenant.ID, "navigation_update", rev); err != nil {
		response.InternalError(c, "触发站点构建失败: "+err.Error())
		return
	}

	h.decorateTenantQuickAccess(updated)
	response.Success(c, updated)
}

// UpdateMenus handles PUT /creator/site/menus — the multi-language
// version of UpdateNavigation. Writes settings.navigation as the new
// {menuName:{lang:[items]}} shape directly.
func (h *Handler) UpdateMenus(c *gin.Context) {
	tenant, ok := h.getTenant(c)
	if !ok {
		return
	}
	var req UpdateMenusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}
	if !h.ensureWorkspaceEditable(c, tenant.ID) {
		return
	}
	updated, err := h.service.UpdateMenus(c.Request.Context(), tenant.ID, req.Menus)
	if err != nil {
		response.InternalError(c, "更新导航菜单失败")
		return
	}
	rev, err := h.bindSiteWorkspaceRevision(c, tenant.ID)
	if err != nil {
		response.InternalError(c, "回写 workspace 站点配置失败: "+err.Error())
		return
	}
	if err := h.publishSiteWorkspaceBuild(c.Request.Context(), tenant.ID, "menus_update", rev); err != nil {
		response.InternalError(c, "触发站点构建失败: "+err.Error())
		return
	}
	h.decorateTenantQuickAccess(updated)
	response.Success(c, updated)
}

// UpdateSEO handles PUT /creator/site/seo
func (h *Handler) UpdateSEO(c *gin.Context) {
	tenant, ok := h.getTenant(c)
	if !ok {
		return
	}

	var req UpdateSEORequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}
	if !h.ensureWorkspaceEditable(c, tenant.ID) {
		return
	}

	updated, err := h.service.UpdateSEO(c.Request.Context(), tenant.ID, &req)
	if err != nil {
		response.InternalError(c, "更新 SEO 配置失败")
		return
	}

	rev, err := h.bindSiteWorkspaceRevision(c, tenant.ID)
	if err != nil {
		response.InternalError(c, "回写 workspace 站点配置失败: "+err.Error())
		return
	}

	// SEO fields are injected into page templates and metadata.
	if err := h.publishSiteWorkspaceBuild(c.Request.Context(), tenant.ID, "seo_update", rev); err != nil {
		response.InternalError(c, "触发站点构建失败: "+err.Error())
		return
	}

	h.decorateTenantQuickAccess(updated)
	response.Success(c, updated)
}

// GetLocalization handles GET /creator/site/localization
func (h *Handler) GetLocalization(c *gin.Context) {
	tenant, ok := h.getTenant(c)
	if !ok {
		return
	}

	loc, err := h.service.GetLocalization(c.Request.Context(), tenant.ID)
	if err != nil {
		response.InternalError(c, "获取多语言配置失败")
		return
	}
	response.Success(c, loc)
}

// UpdateLocalization handles PUT /creator/site/localization
func (h *Handler) UpdateLocalization(c *gin.Context) {
	tenant, ok := h.getTenant(c)
	if !ok {
		return
	}

	var req UpdateLocalizationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	multiLanguageAllowed := false
	result, err := h.gate.CanUseFeature(c.Request.Context(), tenant.ID, "multi_language")
	if err != nil {
		response.InternalError(c, "校验套餐能力失败")
		return
	}
	multiLanguageAllowed = result.Allowed
	if len(req.SupportedLanguages) > 1 && !result.Allowed {
		gateError(c, result)
		return
	}
	if !h.ensureWorkspaceEditable(c, tenant.ID) {
		return
	}

	updated, err := h.service.UpdateLocalization(c.Request.Context(), tenant.ID, &req, multiLanguageAllowed)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	rev, err := h.bindSiteWorkspaceRevision(c, tenant.ID)
	if err != nil {
		response.InternalError(c, "回写 workspace 站点配置失败: "+err.Error())
		return
	}
	if err := h.publishSiteWorkspaceBuild(c.Request.Context(), tenant.ID, "localization_update", rev); err != nil {
		response.InternalError(c, "触发站点构建失败: "+err.Error())
		return
	}

	loc, err := h.service.GetLocalization(c.Request.Context(), updated.ID)
	if err != nil {
		response.Success(c, updated)
		return
	}
	response.Success(c, loc)
}

// ─────────────────────────── Domain Management ───────────────────────────

// ListDomains handles GET /creator/domains
func (h *Handler) ListDomains(c *gin.Context) {
	tenant, ok := h.getTenant(c)
	if !ok {
		return
	}

	domains, err := h.service.ListDomains(c.Request.Context(), tenant.ID)
	if err != nil {
		response.InternalError(c, "获取域名列表失败")
		return
	}
	response.Success(c, domains)
}

// AddDomain handles POST /creator/domains
func (h *Handler) AddDomain(c *gin.Context) {
	tenant, ok := h.getTenant(c)
	if !ok {
		return
	}

	// Plan gate: check custom_domains quota (fail closed).
	result, gerr := h.gate.CheckQuota(c.Request.Context(), tenant.ID, "custom_domains")
	if gerr != nil || result == nil {
		response.InternalError(c, "读取套餐配额失败")
		return
	}
	if !result.Allowed {
		gateError(c, result)
		return
	}

	var req AddDomainRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	domain, err := h.service.AddDomain(c.Request.Context(), tenant.ID, req.Domain)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, domain)
}

// DeleteDomain handles DELETE /creator/domains/:id
func (h *Handler) DeleteDomain(c *gin.Context) {
	tenant, ok := h.getTenant(c)
	if !ok {
		return
	}

	domainID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的域名 ID")
		return
	}

	// Get domain name before deleting (for Caddy removal)
	var domainName string
	h.db.Raw("SELECT domain FROM tenant_domains WHERE id = ? AND tenant_id = ?", domainID, tenant.ID).Scan(&domainName)

	if err := h.service.DeleteDomain(c.Request.Context(), tenant.ID, domainID); err != nil {
		response.InternalError(c, "删除域名失败")
		return
	}

	// Remove from Caddy
	if domainName != "" && h.caddy != nil {
		h.caddy.RemoveDomain(domainName)
	}

	response.Success(c, nil)
}

// VerifyDomain handles POST /creator/domains/:id/verify
func (h *Handler) VerifyDomain(c *gin.Context) {
	tenant, ok := h.getTenant(c)
	if !ok {
		return
	}

	domainID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的域名 ID")
		return
	}

	domain, err := h.service.VerifyDomain(c.Request.Context(), tenant.ID, domainID)
	if err != nil {
		if errors.Is(err, ErrDomainTXTRecordNotFound) {
			response.BadRequest(c, err.Error())
			return
		}
		response.InternalError(c, "验证域名失败")
		return
	}

	// If domain is now verified/active, add to Caddy for auto-SSL
	if domain.SSLStatus == "active" && h.caddy != nil {
		if caddyErr := h.caddy.AddDomainBinding(domain.Domain, tenant.Slug); caddyErr != nil {
			// Non-fatal: log but don't fail the request
			c.Set("caddy_warning", caddyErr.Error())
		}
	}

	response.Success(c, domain)
}

// ─────────────────────────── Theme Management (Creator) ───────────────────────────

// platformThemeInfo is a lightweight description of a filesystem platform theme.
type platformThemeInfo struct {
	DirName     string `json:"dir_name"`    // filesystem directory slug – use this as theme_name
	Name        string `json:"name"`        // display name from theme.yaml
	Description string `json:"description"` // human-readable description
	Author      string `json:"author"`
	Version     string `json:"version"`
	EngineType  string `json:"engine_type"` // "go" or "hugo" — drives build routing
}

// ListPlatformThemes handles GET /creator/themes/platform
// Returns all platform themes with their dir_name (the value that must be stored as theme_name).
// Supports theme.toml (Hugo community themes), theme.yaml, and theme.yml descriptors.
func (h *Handler) ListPlatformThemes(c *gin.Context) {
	if h.themesDir == "" {
		response.Success(c, []platformThemeInfo{})
		return
	}

	entries, err := os.ReadDir(h.themesDir)
	if err != nil {
		response.InternalError(c, "读取主题目录失败")
		return
	}

	var themes []platformThemeInfo
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dirPath := filepath.Join(h.themesDir, entry.Name())
		// Supports descriptors and descriptorless Hugo themes with layouts/.
		tc, err := tmpl.LoadThemeDescriptorOrFallback(dirPath)
		if err != nil {
			continue // not a valid theme directory
		}
		if tc.Name == "" {
			tc.Name = entry.Name()
		}
		themes = append(themes, platformThemeInfo{
			DirName:     entry.Name(),
			Name:        tc.Name,
			Description: tc.Description,
			Author:      tc.Author,
			Version:     tc.Version,
			EngineType:  tmpl.DetectThemeEngine(dirPath),
		})
	}
	response.Success(c, themes)
}

// ListInstalledThemes handles GET /creator/themes/installed
func (h *Handler) ListInstalledThemes(c *gin.Context) {
	tenant, ok := h.getTenant(c)
	if !ok {
		return
	}

	installs, err := h.service.ListInstalledThemes(c.Request.Context(), tenant.ID)
	if err != nil {
		response.InternalError(c, "获取已安装主题失败")
		return
	}
	response.Success(c, installs)
}

// InstallTheme handles POST /creator/themes/install/:id
// In addition to the DB record, copies theme files into tenant's isolated directory.
func (h *Handler) InstallTheme(c *gin.Context) {
	tenant, ok := h.getTenant(c)
	if !ok {
		return
	}

	themeID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的主题 ID")
		return
	}

	// Only paid/freemium themes require paid_themes capability.
	var theme ThemeMarketplace
	if err := h.db.Select("id", "pricing", "slug", "package_path").First(&theme, themeID).Error; err != nil {
		response.NotFound(c, "主题不存在")
		return
	}
	if theme.Pricing != "free" {
		if !h.authorizeCapability(c, tenant.ID, "action.theme.install_paid") {
			return
		}
	}

	// Copy theme files into the tenant's isolated directory (CoW) before creating
	// the installation record, so a copy failure does not leave a dangling install.
	if h.tenantFS != nil && theme.Slug != "" {
		// Resolve source dir: prefer marketplace PackagePath (extracted dir) if it is a
		// valid directory; otherwise fall back to the platform themes directory.
		srcDir := h.tenantFS.PlatformThemeDir(theme.Slug)
		if theme.PackagePath != "" {
			if info, statErr := os.Stat(theme.PackagePath); statErr == nil && info.IsDir() {
				srcDir = theme.PackagePath
			}
		}
		if fsErr := h.tenantFS.InstallTheme(tenant.Slug, theme.Slug, srcDir, false); fsErr != nil {
			response.InternalError(c, "复制主题文件失败: "+fsErr.Error())
			return
		}
	}

	install, err := h.service.InstallTheme(c.Request.Context(), tenant.ID, themeID)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	response.Success(c, install)
}

// UninstallTheme handles DELETE /creator/themes/uninstall/:id
func (h *Handler) UninstallTheme(c *gin.Context) {
	tenant, ok := h.getTenant(c)
	if !ok {
		return
	}

	themeID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的主题 ID")
		return
	}

	if err := h.service.UninstallTheme(c.Request.Context(), tenant.ID, themeID); err != nil {
		response.InternalError(c, "卸载主题失败")
		return
	}
	response.Success(c, nil)
}

// ActivateTheme handles PUT /creator/themes/activate
func (h *Handler) ActivateTheme(c *gin.Context) {
	tenant, ok := h.getTenant(c)
	if !ok {
		return
	}

	var req struct {
		ThemeMode string  `json:"theme_mode" binding:"required,oneof=platform marketplace custom"`
		ThemeName string  `json:"theme_name" binding:"required"`
		ThemeID   *uint64 `json:"theme_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	if req.ThemeName != "" && !validThemeName(req.ThemeName) {
		response.BadRequest(c, "主题名称无效: "+req.ThemeName)
		return
	}

	// For platform/custom themes, validate the theme directory exists and
	// detect engine type so ActivateTheme can persist it.
	// Supports theme.toml (Hugo community themes), theme.yaml, and theme.yml.
	var detectedEngine string
	if req.ThemeMode == "platform" || req.ThemeMode == "custom" {
		themeDir := filepath.Join(h.themesDir, req.ThemeName)
		if !tmpl.IsThemeDirectory(themeDir) {
			response.BadRequest(c, "主题不存在或路径无效，请使用主题目录名称（如 my-theme）而非显示名称: "+req.ThemeName)
			return
		}
		detectedEngine = tmpl.DetectThemeEngine(themeDir)
	}

	// For marketplace themes, validate the installation belongs to this tenant.
	if req.ThemeMode == "marketplace" {
		if req.ThemeID == nil {
			response.BadRequest(c, "marketplace 主题必须提供 theme_id")
			return
		}
		var count int64
		h.db.Table("theme_installations").
			Where("tenant_id = ? AND theme_id = ? AND uninstalled_at IS NULL", tenant.ID, *req.ThemeID).
			Count(&count)
		if count == 0 {
			response.BadRequest(c, "该主题未安装，请先安装后再激活")
			return
		}
	}

	// Copy theme files into the tenant's isolated directory BEFORE committing the DB
	// selection, so a copy failure cannot leave the tenant pointing at a theme whose
	// files are missing. Source: marketplace PackagePath > platform themes dir.
	if h.tenantFS != nil && req.ThemeName != "" {
		srcDir := h.tenantFS.PlatformThemeDir(req.ThemeName)
		if req.ThemeMode == "marketplace" && req.ThemeID != nil {
			var mpTheme ThemeMarketplace
			if dbErr := h.db.Select("slug", "package_path").First(&mpTheme, *req.ThemeID).Error; dbErr == nil {
				if mpTheme.PackagePath != "" {
					if info, statErr := os.Stat(mpTheme.PackagePath); statErr == nil && info.IsDir() {
						srcDir = mpTheme.PackagePath
					}
				}
			}
		}
		if fsErr := h.tenantFS.InstallTheme(tenant.Slug, req.ThemeName, srcDir, false); fsErr != nil {
			response.InternalError(c, "安装主题文件失败: "+fsErr.Error())
			return
		}
	}

	updated, err := h.service.ActivateTheme(c.Request.Context(), tenant.ID, req.ThemeMode, req.ThemeName, req.ThemeID, detectedEngine)
	if err != nil {
		response.InternalError(c, "切换主题失败")
		return
	}

	rev, err := h.bindSiteWorkspaceRevision(c, tenant.ID)
	if err != nil {
		response.InternalError(c, "关联 workspace revision 失败: "+err.Error())
		return
	}
	if err := h.publishSiteWorkspaceBuild(c.Request.Context(), tenant.ID, "theme_change", rev); err != nil {
		response.InternalError(c, "触发主题构建失败: "+err.Error())
		return
	}

	response.Success(c, updated)
}

// ─────────────────────────── Theme Marketplace (Public) ───────────────────────────

// ListMarketplaceThemes handles GET /themes/marketplace
func (h *Handler) ListMarketplaceThemes(c *gin.Context) {
	page, perPage := parsePagination(c)
	category := c.Query("category")
	engine := c.Query("engine")
	pricing := c.Query("pricing")
	search := c.Query("search")

	themes, total, err := h.service.ListMarketplaceThemes(c.Request.Context(), page, perPage, category, engine, pricing, search)
	if err != nil {
		response.InternalError(c, "获取主题市场列表失败")
		return
	}
	response.SuccessWithMeta(c, themes, &response.Meta{Page: page, PerPage: perPage, Total: total})
}

// GetMarketplaceTheme handles GET /themes/marketplace/:slug
func (h *Handler) GetMarketplaceTheme(c *gin.Context) {
	slug := c.Param("slug")
	theme, err := h.service.GetMarketplaceTheme(c.Request.Context(), slug)
	if err != nil {
		response.NotFound(c, "主题不存在")
		return
	}
	response.Success(c, theme)
}

// GetThemeReviews handles GET /themes/marketplace/:slug/reviews
func (h *Handler) GetThemeReviews(c *gin.Context) {
	slug := c.Param("slug")
	theme, err := h.service.GetMarketplaceTheme(c.Request.Context(), slug)
	if err != nil {
		response.NotFound(c, "主题不存在")
		return
	}

	page, perPage := parsePagination(c)
	reviews, total, err := h.service.GetThemeReviews(c.Request.Context(), theme.ID, page, perPage)
	if err != nil {
		response.InternalError(c, "获取评价列表失败")
		return
	}
	response.SuccessWithMeta(c, reviews, &response.Meta{Page: page, PerPage: perPage, Total: total})
}

// CreateThemeReview handles POST /themes/marketplace/:slug/reviews
func (h *Handler) CreateThemeReview(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "需要登录才能评价")
		return
	}

	slug := c.Param("slug")
	theme, err := h.service.GetMarketplaceTheme(c.Request.Context(), slug)
	if err != nil {
		response.NotFound(c, "主题不存在")
		return
	}

	var req struct {
		Rating uint8   `json:"rating" binding:"required,min=1,max=5"`
		Title  *string `json:"title"`
		Body   *string `json:"body"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	review, err := h.service.CreateThemeReview(c.Request.Context(), theme.ID, userID, req.Rating, req.Title, req.Body)
	if err != nil {
		response.InternalError(c, "提交评价失败")
		return
	}
	response.Success(c, review)
}

// ─────────────────────────── Admin: Theme Marketplace ───────────────────────────

// AdminListThemes handles GET /admin/themes/marketplace
func (h *Handler) AdminListThemes(c *gin.Context) {
	page, perPage := parsePagination(c)
	status := c.Query("status")

	themes, total, err := h.service.AdminListThemes(c.Request.Context(), page, perPage, status)
	if err != nil {
		response.InternalError(c, "获取主题列表失败")
		return
	}
	response.SuccessWithMeta(c, themes, &response.Meta{Page: page, PerPage: perPage, Total: total})
}

// AdminReviewTheme handles PUT /admin/themes/marketplace/:id/review
func (h *Handler) AdminReviewTheme(c *gin.Context) {
	themeID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的主题 ID")
		return
	}

	var req struct {
		Status string `json:"status" binding:"required,oneof=published rejected suspended"`
		Note   string `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	theme, err := h.service.AdminReviewTheme(c.Request.Context(), themeID, req.Status, req.Note)
	if err != nil {
		response.InternalError(c, "审核主题失败")
		return
	}
	response.Success(c, theme)
}

// ─────────────────────────── Creator: Theme Layouts ───────────────────────────

// ListActiveThemeLayouts handles GET /creator/themes/active/layouts.
// Scans the active theme's layouts/ directory and returns available layout
// slugs that creators can assign to individual content pages via the
// Content.Layout field. Only returns layout files from _default/ and the
// root of layouts/ — partials and shortcodes are excluded.
func (h *Handler) ListActiveThemeLayouts(c *gin.Context) {
	tenant, ok := h.getTenant(c)
	if !ok {
		return
	}

	themeName := tenant.ThemeName
	if themeName == "" {
		themeName = "default"
	}

	var layoutsDir string
	if h.tenantFS != nil {
		layoutsDir = h.tenantFS.LayoutsPath(tenant.Slug, themeName)
	} else {
		layoutsDir = filepath.Join(h.themesDir, themeName, "layouts")
	}

	if _, err := os.Stat(layoutsDir); os.IsNotExist(err) {
		response.Success(c, []string{})
		return
	}

	// Collect layout names. We look at:
	// 1. layouts/_default/*.html  — e.g. single.html, list.html, landing.html
	// 2. layouts/*.html           — top-level overrides
	// 3. layouts/<section>/       — section-specific layouts
	// Exclude: partials/, shortcodes/, _default/baseof.html, any dot-prefixed files.
	seen := make(map[string]bool)
	var layouts []string

	err := filepath.Walk(layoutsDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // skip inaccessible paths
		}
		if info.IsDir() {
			base := filepath.Base(path)
			// Skip partials, shortcodes directories
			if base == "partials" || base == "shortcodes" || base == "_internal" {
				return filepath.SkipDir
			}
			return nil
		}
		// Only .html files
		if filepath.Ext(path) != ".html" {
			return nil
		}

		rel, _ := filepath.Rel(layoutsDir, path)
		name := strings.TrimSuffix(filepath.Base(path), ".html")

		// Skip baseof (it's a base template, not a layout choice)
		if name == "baseof" {
			return nil
		}
		// Skip dot-prefixed
		if strings.HasPrefix(name, ".") {
			return nil
		}

		// For _default/ layouts, use the filename as-is (e.g. "single", "landing")
		// For section layouts (e.g. blog/single.html), use "blog/single"
		dir := filepath.Dir(rel)
		var layoutSlug string
		switch dir {
		case ".", "_default":
			layoutSlug = name
		default:
			layoutSlug = filepath.ToSlash(filepath.Join(dir, name))
		}

		if !seen[layoutSlug] {
			seen[layoutSlug] = true
			layouts = append(layouts, layoutSlug)
		}
		return nil
	})
	if err != nil {
		response.InternalError(c, "扫描主题布局失败")
		return
	}

	// Sort for stable output
	sort.Strings(layouts)
	response.Success(c, layouts)
}

// ─────────────────────────── Creator: Template Editing ───────────────────────────

// getCreatorThemeDir resolves the theme directory for the current creator's tenant.
// Uses tenantFS to resolve per-tenant theme directory with fallback to platform base.
func (h *Handler) getCreatorThemeDir(c *gin.Context) (layoutsDir string, ok bool) {
	tenant, valid := h.getTenant(c)
	if !valid {
		return "", false
	}

	themeName := tenant.ThemeName
	if themeName == "" {
		themeName = "default"
	}

	// Use tenantFS: resolves to tenant's own copy if installed, else platform base
	if h.tenantFS != nil {
		layoutsDir = h.tenantFS.LayoutsPath(tenant.Slug, themeName)
	} else {
		layoutsDir = filepath.Join(h.themesDir, themeName, "layouts")
	}
	if _, err := os.Stat(layoutsDir); os.IsNotExist(err) {
		response.NotFound(c, "主题目录不存在: "+themeName)
		return "", false
	}
	return layoutsDir, true
}

type creatorWorkspaceTemplateContext struct {
	tenantID            uint64
	slug                string
	themeMode           string
	themeName           string
	revisionID          uint64
	parentRevisionID    *uint64
	overlayLayoutsDir   string
	fallbackLayoutsDirs []string
}

func (h *Handler) getCreatorWorkspaceTemplateContext(c *gin.Context) (*creatorWorkspaceTemplateContext, bool) {
	tenant, ok := h.getTenant(c)
	if !ok {
		return nil, false
	}
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return nil, false
	}
	if h.workspaceSvc == nil || h.tenantFS == nil {
		response.InternalError(c, "workspace 模板编辑不可用")
		return nil, false
	}
	profile, err := h.workspaceSvc.LoadWorkspaceCapabilityProfile(c.Request.Context(), tenant.ID)
	if err != nil {
		response.InternalError(c, "读取 workspace 能力失败")
		return nil, false
	}
	if profile != nil && !profile.AllowsPlatformContentEditing() {
		response.Forbidden(c, "当前导入站点为 site-locked workspace，仅允许预览、构建和发布")
		return nil, false
	}
	_, rev, err := h.workspaceSvc.CreateDraftRevisionForTenant(c.Request.Context(), tenant.ID, workspace.RevisionSourceEditor, &userID)
	if err != nil || rev == nil {
		response.InternalError(c, "创建 workspace draft revision 失败")
		return nil, false
	}
	if _, err := h.tenantFS.EnsureWorkspaceRevisionDirs(tenant.Slug, rev.ID); err != nil {
		response.InternalError(c, "初始化 workspace revision 目录失败")
		return nil, false
	}
	themeName := tenant.ThemeName
	if themeName == "" {
		themeName = "default"
	}
	ctx := &creatorWorkspaceTemplateContext{
		tenantID:          tenant.ID,
		slug:              tenant.Slug,
		themeMode:         tenant.ThemeMode,
		themeName:         themeName,
		revisionID:        rev.ID,
		parentRevisionID:  rev.ParentRevisionID,
		overlayLayoutsDir: filepath.Join(h.tenantFS.WorkspaceSourceDir(tenant.Slug, rev.ID), "overlay", "layouts"),
	}
	fallbacks := []string{}
	if rev.ParentRevisionID != nil && *rev.ParentRevisionID > 0 {
		parentRoot := h.tenantFS.WorkspaceSourceDir(tenant.Slug, *rev.ParentRevisionID)
		fallbacks = append(fallbacks,
			filepath.Join(parentRoot, "overlay", "layouts"),
			filepath.Join(parentRoot, "base", "layouts"),
		)
	}
	fallbacks = append(fallbacks, h.tenantFS.LayoutsPath(tenant.Slug, themeName))
	ctx.fallbackLayoutsDirs = uniqueTemplateDirs(fallbacks)
	return ctx, true
}

func collectWorkspaceTemplateFiles(overlayDir string, fallbacks ...string) ([]string, error) {
	seen := map[string]struct{}{}
	files := []string{}
	for _, root := range append([]string{overlayDir}, fallbacks...) {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		info, err := os.Stat(root)
		if err != nil || !info.IsDir() {
			continue
		}
		if err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if _, ok := seen[rel]; ok {
				return nil
			}
			seen[rel] = struct{}{}
			files = append(files, rel)
			return nil
		}); err != nil {
			return nil, err
		}
	}
	sort.Strings(files)
	return files, nil
}

func readWorkspaceTemplateFile(relPath, overlayDir string, fallbacks ...string) ([]byte, error) {
	relPath = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(relPath), "/"))
	if relPath == "" {
		return nil, os.ErrNotExist
	}
	for _, root := range append([]string{overlayDir}, fallbacks...) {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		absPath := filepath.Join(root, filepath.FromSlash(relPath))
		if !strings.HasPrefix(filepath.Clean(absPath), filepath.Clean(root)) {
			return nil, os.ErrPermission
		}
		data, err := os.ReadFile(absPath)
		if err == nil {
			return data, nil
		}
		if !os.IsNotExist(err) {
			return nil, err
		}
	}
	return nil, os.ErrNotExist
}

func writeWorkspaceTemplateFile(overlayLayoutsDir, relPath, content string) error {
	overlayLayoutsDir = strings.TrimSpace(overlayLayoutsDir)
	relPath = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(relPath), "/"))
	if overlayLayoutsDir == "" || relPath == "" {
		return os.ErrInvalid
	}
	absPath := filepath.Join(overlayLayoutsDir, filepath.FromSlash(relPath))
	if !strings.HasPrefix(filepath.Clean(absPath), filepath.Clean(overlayLayoutsDir)) {
		return os.ErrPermission
	}
	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(absPath, []byte(content), 0o644)
}

func uniqueTemplateDirs(paths []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(paths))
	for _, root := range paths {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		if _, ok := seen[root]; ok {
			continue
		}
		seen[root] = struct{}{}
		out = append(out, root)
	}
	return out
}

func buildWorkspaceDataFallbacks(fs *tenantfs.Manager, slug, themeName string, parentRevisionID *uint64) []string {
	fallbacks := make([]string, 0, 3)
	if parentRevisionID != nil && *parentRevisionID > 0 {
		parentRoot := fs.WorkspaceSourceDir(slug, *parentRevisionID)
		fallbacks = append(fallbacks,
			filepath.Join(parentRoot, "overlay", "data"),
			filepath.Join(parentRoot, "base", "data"),
		)
	}
	if themeName != "" {
		fallbacks = append(fallbacks, filepath.Join(fs.ThemeDir(slug, themeName), "data"))
	}
	return uniqueTemplateDirs(fallbacks)
}

func collectWorkspaceFiles(overlayDir string, fallbacks ...string) ([]string, error) {
	return collectWorkspaceTemplateFiles(overlayDir, fallbacks...)
}

func readWorkspaceFile(relPath, overlayDir string, fallbacks ...string) ([]byte, error) {
	return readWorkspaceTemplateFile(relPath, overlayDir, fallbacks...)
}

func writeWorkspaceFile(overlayDir, relPath, content string) error {
	return writeWorkspaceTemplateFile(overlayDir, relPath, content)
}

// GetCreatorTemplateContext returns the active theme/workspace context for template editing.
func (h *Handler) GetCreatorTemplateContext(c *gin.Context) {
	ctx, ok := h.getCreatorWorkspaceTemplateContext(c)
	if !ok {
		return
	}
	response.Success(c, gin.H{
		"scope":              "tenant",
		"tenant_id":          ctx.tenantID,
		"tenant_slug":        ctx.slug,
		"theme_mode":         ctx.themeMode,
		"theme_name":         ctx.themeName,
		"revision_id":        ctx.revisionID,
		"parent_revision_id": ctx.parentRevisionID,
		"editor_target":      "workspace overlay",
	})
}

// GetCreatorDataContext returns the active theme/workspace context for data editing.
func (h *Handler) GetCreatorDataContext(c *gin.Context) {
	ctx, ok := h.getCreatorWorkspaceTemplateContext(c)
	if !ok {
		return
	}
	response.Success(c, gin.H{
		"scope":              "tenant",
		"tenant_id":          ctx.tenantID,
		"tenant_slug":        ctx.slug,
		"theme_mode":         ctx.themeMode,
		"theme_name":         ctx.themeName,
		"revision_id":        ctx.revisionID,
		"parent_revision_id": ctx.parentRevisionID,
		"editor_target":      "workspace data overlay",
	})
}

// ListTemplateFiles handles GET /creator/templates/tree
func (h *Handler) ListTemplateFiles(c *gin.Context) {
	ctx, ok := h.getCreatorWorkspaceTemplateContext(c)
	if !ok {
		return
	}

	files, err := collectWorkspaceTemplateFiles(ctx.overlayLayoutsDir, ctx.fallbackLayoutsDirs...)
	if err != nil {
		response.InternalError(c, "遍历模板目录失败")
		return
	}
	response.Success(c, files)
}

// ListCreatorDataFiles handles GET /creator/data-tree
func (h *Handler) ListCreatorDataFiles(c *gin.Context) {
	ctx, ok := h.getCreatorWorkspaceTemplateContext(c)
	if !ok {
		return
	}
	overlayDir := filepath.Join(h.tenantFS.WorkspaceSourceDir(ctx.slug, ctx.revisionID), "overlay", "data")
	files, err := collectWorkspaceFiles(overlayDir, buildWorkspaceDataFallbacks(h.tenantFS, ctx.slug, ctx.themeName, ctx.parentRevisionID)...)
	if err != nil {
		response.InternalError(c, "遍历数据目录失败")
		return
	}
	response.Success(c, files)
}

// ReadCreatorTemplate handles GET /creator/templates/*path
func (h *Handler) ReadCreatorTemplate(c *gin.Context) {
	ctx, ok := h.getCreatorWorkspaceTemplateContext(c)
	if !ok {
		return
	}

	relPath := strings.TrimPrefix(c.Param("path"), "/")
	if relPath == "" {
		response.BadRequest(c, "模板路径不能为空")
		return
	}

	data, err := readWorkspaceTemplateFile(relPath, ctx.overlayLayoutsDir, ctx.fallbackLayoutsDirs...)
	if err != nil {
		response.NotFound(c, "模板文件不存在: "+relPath)
		return
	}

	response.Success(c, gin.H{
		"path":    relPath,
		"content": string(data),
	})
}

// ReadCreatorDataFile handles GET /creator/data-files/*path
func (h *Handler) ReadCreatorDataFile(c *gin.Context) {
	ctx, ok := h.getCreatorWorkspaceTemplateContext(c)
	if !ok {
		return
	}
	relPath := strings.TrimPrefix(c.Param("path"), "/")
	if relPath == "" {
		response.BadRequest(c, "数据文件路径不能为空")
		return
	}
	overlayDir := filepath.Join(h.tenantFS.WorkspaceSourceDir(ctx.slug, ctx.revisionID), "overlay", "data")
	data, err := readWorkspaceFile(relPath, overlayDir, buildWorkspaceDataFallbacks(h.tenantFS, ctx.slug, ctx.themeName, ctx.parentRevisionID)...)
	if err != nil {
		response.NotFound(c, "数据文件不存在: "+relPath)
		return
	}
	response.Success(c, gin.H{
		"path":    relPath,
		"content": string(data),
	})
}

// WriteCreatorTemplate handles PUT /creator/templates/*path
// Writes always go to the tenant's own theme directory (copy-on-write via tenantFS).
func (h *Handler) WriteCreatorTemplate(c *gin.Context) {
	tenant, valid := h.getTenant(c)
	if !valid {
		return
	}

	relPath := strings.TrimPrefix(c.Param("path"), "/")
	if relPath == "" {
		response.BadRequest(c, "模板路径不能为空")
		return
	}

	var body struct {
		Content string `json:"content" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "请求参数无效")
		return
	}

	ctx, ok := h.getCreatorWorkspaceTemplateContext(c)
	if !ok {
		return
	}
	if err := writeWorkspaceTemplateFile(ctx.overlayLayoutsDir, relPath, body.Content); err != nil {
		response.InternalError(c, "保存模板失败")
		return
	}

	// Template edits change shared layouts — always do a full rebuild so every
	// page picks up the change, not just recently-modified content.
	if h.buildPublisher != nil {
		h.buildPublisher.PublishBuild(c.Request.Context(), tenant.ID, "template_edit",
			build.WithWorkspaceRevision(ctx.revisionID),
			build.WithBuildInputMode(build.BuildInputModeOverlay),
			build.WithFullRebuild())
	}

	response.Success(c, gin.H{"path": relPath})
}

// WriteCreatorDataFile handles PUT /creator/data-files/*path
func (h *Handler) WriteCreatorDataFile(c *gin.Context) {
	tenant, valid := h.getTenant(c)
	if !valid {
		return
	}
	relPath := strings.TrimPrefix(c.Param("path"), "/")
	if relPath == "" {
		response.BadRequest(c, "数据文件路径不能为空")
		return
	}
	var body struct {
		Content string `json:"content" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "请求参数无效")
		return
	}
	ctx, ok := h.getCreatorWorkspaceTemplateContext(c)
	if !ok {
		return
	}
	overlayDir := filepath.Join(h.tenantFS.WorkspaceSourceDir(ctx.slug, ctx.revisionID), "overlay", "data")
	if err := writeWorkspaceFile(overlayDir, relPath, body.Content); err != nil {
		response.InternalError(c, "保存数据文件失败")
		return
	}
	if h.buildPublisher != nil {
		h.buildPublisher.PublishBuild(c.Request.Context(), tenant.ID, "data_edit",
			build.WithWorkspaceRevision(ctx.revisionID),
			build.WithBuildInputMode(build.BuildInputModeOverlay),
			build.WithFullRebuild())
	}
	response.Success(c, gin.H{"path": relPath})
}

// ──────────────────────────────────────────────────────
// Public Sub-site API
// ──────────────────────────────────────────────────────

// resolveTenant tries tenant slug first, then falls back to creator username.
func (h *Handler) resolveTenant(c *gin.Context) *Tenant {
	slug := c.Param("slug")
	t, err := h.service.GetBySlug(c.Request.Context(), slug)
	if err == nil {
		return t
	}
	// Fallback: look up by creator username
	var tenant Tenant
	err = h.db.Table("tenants").
		Joins("JOIN users ON users.id = tenants.creator_id").
		Where("users.username = ? AND tenants.deleted_at IS NULL", slug).
		First(&tenant).Error
	if err == nil {
		return &tenant
	}
	return nil
}

// PublicGetSite returns public site info for a creator sub-site.
// GET /site/:slug
func (h *Handler) PublicGetSite(c *gin.Context) {
	t := h.resolveTenant(c)
	if t == nil {
		response.NotFound(c, "站点不存在")
		return
	}

	// Check if site is suspended or closed
	if t.Status == "suspended" || t.Status == "closed" {
		msg := "该站点已暂停服务"
		if t.SuspendMessage != nil && *t.SuspendMessage != "" {
			msg = *t.SuspendMessage
		}
		c.JSON(http.StatusForbidden, response.Response{
			Code:    40301,
			Message: msg,
			Data: gin.H{
				"slug":   t.Slug,
				"name":   t.Name,
				"status": t.Status,
			},
		})
		return
	}

	// Return safe public fields only
	response.Success(c, gin.H{
		"id":               t.ID,
		"slug":             t.Slug,
		"name":             t.Name,
		"tagline":          t.Tagline,
		"description":      t.Description,
		"logo_url":         t.LogoURL,
		"favicon_url":      t.FaviconURL,
		"cover_url":        t.CoverURL,
		"accent_color":     t.AccentColor,
		"language":         t.Language,
		"theme_name":       t.ThemeName,
		"creator_id":       t.CreatorID,
		"settings":         publicTenantSettings(t.Settings),
		"default_site_url": h.defaultSiteURLForTenant(t),
	})
}

// publicTenantSettings returns tenant settings with sensitive provider
// credentials removed (payment_gateway holds live Stripe/PayPal keys).
func publicTenantSettings(raw *string) map[string]interface{} {
	out := map[string]interface{}{}
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return out
	}
	if err := json.Unmarshal([]byte(*raw), &out); err != nil {
		return map[string]interface{}{}
	}
	delete(out, "payment_gateway")
	return out
}

// PublicListSiteContents returns published contents for a creator sub-site.
// GET /site/:slug/contents?page=1&per_page=20&type=article
func (h *Handler) PublicListSiteContents(c *gin.Context) {
	t := h.resolveTenant(c)
	if t == nil {
		response.NotFound(c, "站点不存在")
		return
	}

	// Block access if site is suspended or closed
	if t.Status == "suspended" || t.Status == "closed" {
		msg := "该站点已暂停服务"
		if t.SuspendMessage != nil && *t.SuspendMessage != "" {
			msg = *t.SuspendMessage
		}
		c.JSON(http.StatusForbidden, response.Response{
			Code:    40301,
			Message: msg,
		})
		return
	}

	page := 1
	perPage := 20
	if p := c.Query("page"); p != "" {
		if v, err := strconv.Atoi(p); err == nil && v > 0 {
			page = v
		}
	}
	if pp := c.Query("per_page"); pp != "" {
		if v, err := strconv.Atoi(pp); err == nil && v > 0 && v <= 100 {
			perPage = v
		}
	}
	contentType := c.Query("type")

	var contents []struct {
		ID            uint64  `json:"id"`
		UUID          string  `json:"uuid"`
		Title         string  `json:"title"`
		Slug          string  `json:"slug"`
		Excerpt       string  `json:"excerpt"`
		CoverImageURL *string `json:"cover_image_url"`
		Type          string  `json:"type"`
		Visibility    string  `json:"visibility"`
		AuthorID      uint64  `json:"author_id"`
		CreatedAt     string  `json:"created_at"`
		PublishedAt   *string `json:"published_at"`
	}
	var total int64

	now := time.Now()
	query := h.db.Table("contents").
		Where("tenant_id = ?", t.ID).
		Where(contentpolicy.SQLPredicate(""), now, now)
	if contentType != "" {
		query = query.Where("type = ?", contentType)
	}
	query.Count(&total)
	query.Order("created_at DESC").
		Offset((page - 1) * perPage).
		Limit(perPage).
		Find(&contents)

	response.SuccessWithMeta(c, contents, &response.Meta{
		Page:    page,
		PerPage: perPage,
		Total:   total,
	})
}

// PublicGetSiteContent returns a single published content under the given site slug.
// GET /site/:slug/contents/:content_slug
func (h *Handler) PublicGetSiteContent(c *gin.Context) {
	t := h.resolveTenant(c)
	if t == nil {
		response.NotFound(c, "站点不存在")
		return
	}

	// Block access if site is suspended or closed
	if t.Status == "suspended" || t.Status == "closed" {
		msg := "该站点已暂停服务"
		if t.SuspendMessage != nil && *t.SuspendMessage != "" {
			msg = *t.SuspendMessage
		}
		c.JSON(http.StatusForbidden, response.Response{
			Code:    40301,
			Message: msg,
		})
		return
	}

	contentSlug := c.Param("content_slug")
	if contentSlug == "" {
		response.BadRequest(c, "无效的文章 slug")
		return
	}

	var row struct {
		ID            uint64  `gorm:"column:id"`
		UUID          string  `gorm:"column:uuid"`
		Title         string  `gorm:"column:title"`
		Slug          string  `gorm:"column:slug"`
		Excerpt       *string `gorm:"column:excerpt"`
		CoverImageURL *string `gorm:"column:cover_image_url"`
		Type          string  `gorm:"column:type"`
		Status        string  `gorm:"column:status"`
		RenderMode    string  `gorm:"column:render_mode"`
		Visibility    string  `gorm:"column:visibility"`
		Language      string  `gorm:"column:language"`
		PublishedAt   *string `gorm:"column:published_at"`
		CreatedAt     string  `gorm:"column:created_at"`
		UpdatedAt     string  `gorm:"column:updated_at"`
		AuthorID      uint64  `gorm:"column:author_id"`
		AuthorUUID    *string `gorm:"column:author_uuid"`
		AuthorName    *string `gorm:"column:author_name"`
		AuthorDisplay *string `gorm:"column:author_display"`
		AuthorAvatar  *string `gorm:"column:author_avatar"`
	}

	err := h.db.Table("contents c").
		Select(`
			c.id, c.uuid, c.title, c.slug, c.excerpt, c.cover_image_url, c.type, c.status,
			c.render_mode, c.visibility, c.language, c.published_at, c.created_at, c.updated_at, c.author_id,
			u.uuid AS author_uuid, u.username AS author_name, u.display_name AS author_display, u.avatar_url AS author_avatar
		`).
		Joins("LEFT JOIN users u ON u.id = c.author_id").
		Where("c.tenant_id = ? AND c.slug = ?", t.ID, contentSlug).
		Where(contentpolicy.SQLPredicate("c"), time.Now(), time.Now()).
		Limit(1).
		Scan(&row).Error
	if err != nil {
		response.InternalError(c, "获取文章失败")
		return
	}
	if row.ID == 0 {
		response.NotFound(c, "文章不存在")
		return
	}

	var tags []gin.H
	h.db.Table("tags t").
		Select("t.id, t.name, t.slug").
		Joins("JOIN content_tags ct ON ct.tag_id = t.id").
		Where("ct.content_id = ?", row.ID).
		Order("t.name ASC").
		Scan(&tags)

	var likeCount, dislikeCount int64
	h.db.Table("reactions").
		Where("content_id = ? AND type = ?", row.ID, "like").
		Count(&likeCount)
	h.db.Table("reactions").
		Where("content_id = ? AND type = ?", row.ID, "dislike").
		Count(&dislikeCount)

	var commentCount int64
	h.db.Table("comments").
		Where("content_id = ? AND status = 'approved' AND deleted_at IS NULL", row.ID).
		Count(&commentCount)

	var author gin.H
	if row.AuthorUUID != nil {
		author = gin.H{
			"id":           *row.AuthorUUID,
			"username":     valueOrEmpty(row.AuthorName),
			"display_name": valueOrEmpty(row.AuthorDisplay),
			"avatar_url":   valueOrEmpty(row.AuthorAvatar),
		}
	}

	response.Success(c, gin.H{
		"id":              row.UUID,
		"title":           row.Title,
		"slug":            row.Slug,
		"excerpt":         row.Excerpt,
		"cover_image_url": row.CoverImageURL,
		"type":            row.Type,
		"status":          row.Status,
		"render_mode":     row.RenderMode,
		"visibility":      row.Visibility,
		"language":        row.Language,
		"published_at":    row.PublishedAt,
		"created_at":      row.CreatedAt,
		"updated_at":      row.UpdatedAt,
		"author":          author,
		"tags":            tags,
		"reaction_counts": gin.H{
			"like":    likeCount,
			"dislike": dislikeCount,
		},
		"comment_count": commentCount,
	})
}

// PublicGetSiteContentMarkdown returns markdown for a published content under a site slug.
// GET /site/:slug/contents/:content_slug/markdown
func (h *Handler) PublicGetSiteContentMarkdown(c *gin.Context) {
	t := h.resolveTenant(c)
	if t == nil {
		response.NotFound(c, "站点不存在")
		return
	}

	// Block access if site is suspended or closed
	if t.Status == "suspended" || t.Status == "closed" {
		msg := "该站点已暂停服务"
		if t.SuspendMessage != nil && *t.SuspendMessage != "" {
			msg = *t.SuspendMessage
		}
		c.JSON(http.StatusForbidden, response.Response{
			Code:    40301,
			Message: msg,
		})
		return
	}

	contentSlug := c.Param("content_slug")
	if contentSlug == "" {
		response.BadRequest(c, "无效的文章 slug")
		return
	}
	if h.markdownSvc == nil {
		response.InternalError(c, "Markdown 服务未初始化")
		return
	}

	var row struct {
		ID           uint64     `gorm:"column:id"`
		Visibility   string     `gorm:"column:visibility"`
		AccessPolicy string     `gorm:"column:access_policy"`
		PricingRule  string     `gorm:"column:pricing_rule"`
		ScheduledAt  *time.Time `gorm:"column:scheduled_at"`
		ExpiredAt    *time.Time `gorm:"column:expired_at"`
	}
	err := h.db.Table("contents").
		Select("id, visibility, COALESCE(access_policy,'') AS access_policy, COALESCE(pricing_rule,'') AS pricing_rule, scheduled_at, expired_at").
		Where("tenant_id = ? AND slug = ? AND status = 'published' AND deleted_at IS NULL", t.ID, contentSlug).
		Limit(1).
		Scan(&row).Error
	if err != nil {
		response.InternalError(c, "获取文章失败")
		return
	}
	if row.ID == 0 {
		response.NotFound(c, "文章不存在")
		return
	}
	callerID, _ := middleware.GetUserID(c)
	allowed, reason := block.CheckPublicAccess(h.db, block.PublicAccessInput{
		ContentID:    row.ID,
		TenantID:     t.ID,
		Visibility:   row.Visibility,
		AccessPolicy: row.AccessPolicy,
		PricingRule:  row.PricingRule,
		ScheduledAt:  row.ScheduledAt,
		ExpiredAt:    row.ExpiredAt,
	}, callerID)
	if !allowed {
		switch reason {
		case "hidden", "scheduled", "expired":
			response.NotFound(c, "文章不存在")
		default:
			response.Forbidden(c, "无权访问该内容")
		}
		return
	}

	userAccess := &block.UserAccessInfo{}
	if _, ok := middleware.GetUserID(c); ok {
		userAccess.IsLoggedIn = true
		if v, exists := c.Get("has_recurring"); exists {
			userAccess.HasRecurring, _ = v.(bool)
		}
		if v, exists := c.Get("has_one_time"); exists {
			userAccess.HasOneTime, _ = v.(bool)
		}
		if v, exists := c.Get("subscription_tier"); exists {
			userAccess.Tier, _ = v.(string)
		}
		if v, exists := c.Get("remaining_days"); exists {
			userAccess.RemainingDays, _ = v.(int)
		}
	}

	md, err := h.markdownSvc.GetFilteredContent(c.Request.Context(), row.ID, userAccess)
	if err != nil {
		response.InternalError(c, "获取正文失败")
		return
	}

	response.Success(c, gin.H{"content": mdrender.ExpandPlatformShortcodes(md)})
}

func valueOrEmpty(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

// ─────────────────────────── Admin: Site Moderation & Control ───────────────────────────

// AdminListTenants handles GET /admin/tenants?page=1&per_page=20&status=active
func (h *Handler) AdminListTenants(c *gin.Context) {
	page, perPage := parsePagination(c)
	status := c.Query("status")

	var tenants []Tenant
	var total int64

	q := h.db.Model(&Tenant{})
	if status != "" {
		q = q.Where("status = ?", status)
	}
	q.Count(&total)
	// Preload ThemeConfig so AfterFind can populate the virtual theme fields
	// (ThemeName, ThemeEngine, etc.) and the admin UI can show the correct
	// active theme for each tenant in the template editor's tenant selector.
	q.Preload("ThemeConfig").Order("id DESC").Offset((page - 1) * perPage).Limit(perPage).Find(&tenants)
	for i := range tenants {
		h.decorateTenantQuickAccess(&tenants[i])
	}

	response.SuccessWithMeta(c, tenants, &response.Meta{Page: page, PerPage: perPage, Total: total})
}

// AdminUpdateModeration handles PUT /admin/tenants/:id/moderation
func (h *Handler) AdminUpdateModeration(c *gin.Context) {
	tenantID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的站点 ID")
		return
	}

	var req UpdateModerationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	var t Tenant
	if err := h.db.First(&t, tenantID).Error; err != nil {
		response.NotFound(c, "站点不存在")
		return
	}

	if req.ContentModeration != nil {
		t.ContentModeration = *req.ContentModeration
	}
	if req.CommentModeration != nil {
		t.CommentModeration = *req.CommentModeration
	}

	if err := h.db.Save(&t).Error; err != nil {
		response.InternalError(c, "更新审核配置失败")
		return
	}
	response.Success(c, t)
}

// AdminUpdateTenantTheme handles PUT /admin/tenants/:id/theme
func (h *Handler) AdminUpdateTenantTheme(c *gin.Context) {
	tenantID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的站点 ID")
		return
	}

	var req UpdateTenantThemeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	var t Tenant
	if err := h.db.Select("id", "slug").First(&t, tenantID).Error; err != nil {
		response.NotFound(c, "站点不存在")
		return
	}

	if req.ThemeName != "" && !validThemeName(req.ThemeName) {
		response.BadRequest(c, "主题名称无效: "+req.ThemeName)
		return
	}

	// For platform/custom modes, validate that the theme exists in local themes dir.
	if req.ThemeMode == "platform" || req.ThemeMode == "custom" {
		themeDir := filepath.Join(h.themesDir, req.ThemeName)
		if !tmpl.IsThemeDirectory(themeDir) {
			response.BadRequest(c, "主题不存在: "+req.ThemeName)
			return
		}
	}

	// Copy the theme files into the tenant's isolated directory BEFORE updating the
	// DB. This makes the filesystem the source of truth: a copy failure aborts the
	// change instead of leaving the tenant pointing at a theme that was never
	// installed. force=true refreshes the copy so platform-theme updates propagate.
	if h.tenantFS != nil && req.ThemeName != "" && t.Slug != "" {
		srcDir := h.tenantFS.PlatformThemeDir(req.ThemeName)
		if req.ThemeMode == "marketplace" && req.ThemeID != nil {
			var mpTheme ThemeMarketplace
			if dbErr := h.db.Select("slug", "package_path").First(&mpTheme, *req.ThemeID).Error; dbErr == nil {
				if mpTheme.PackagePath != "" {
					if info, statErr := os.Stat(mpTheme.PackagePath); statErr == nil && info.IsDir() {
						srcDir = mpTheme.PackagePath
					}
				}
			}
		}
		if fsErr := h.tenantFS.InstallTheme(t.Slug, req.ThemeName, srcDir, true); fsErr != nil {
			response.InternalError(c, "复制主题文件失败: "+fsErr.Error())
			return
		}
	}

	updated, err := h.service.AdminUpdateTenantTheme(c.Request.Context(), tenantID, &req)
	if err != nil {
		response.InternalError(c, "更新站点主题失败")
		return
	}

	rev, err := h.bindSiteWorkspaceRevision(c, tenantID)
	if err != nil {
		response.InternalError(c, "关联 workspace revision 失败: "+err.Error())
		return
	}
	if err := h.publishSiteWorkspaceBuild(c.Request.Context(), tenantID, "theme_change", rev); err != nil {
		response.InternalError(c, "触发主题构建失败: "+err.Error())
		return
	}

	response.Success(c, updated)
}

// AdminSuspendTenant handles POST /admin/tenants/:id/suspend
func (h *Handler) AdminSuspendTenant(c *gin.Context) {
	tenantID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的站点 ID")
		return
	}

	var req SuspendTenantRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	var t Tenant
	if err := h.db.First(&t, tenantID).Error; err != nil {
		response.NotFound(c, "站点不存在")
		return
	}

	t.Status = "suspended"
	t.SuspendReason = &req.Reason
	t.SuspendMessage = &req.Message

	if err := h.db.Save(&t).Error; err != nil {
		response.InternalError(c, "暂停站点失败")
		return
	}

	// Trigger a full rebuild so the static output is regenerated under the
	// new "suspended" state. The router already serves a suspension page
	// immediately (TTL-based), but rebuilding ensures any cached CDN copies
	// and directly-stored HTML files are replaced with clean output.
	if h.buildPublisher != nil {
		h.buildPublisher.PublishBuild(c.Request.Context(), tenantID, "admin_suspend",
			build.WithFullRebuild())
	}

	h.removeTenantBindings(&t)
	h.decorateTenantQuickAccess(&t)
	response.Success(c, t)
}

// AdminUnsuspendTenant handles POST /admin/tenants/:id/unsuspend
func (h *Handler) AdminUnsuspendTenant(c *gin.Context) {
	tenantID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的站点 ID")
		return
	}

	var t Tenant
	if err := h.db.First(&t, tenantID).Error; err != nil {
		response.NotFound(c, "站点不存在")
		return
	}

	if t.Status != "suspended" {
		response.BadRequest(c, "站点当前状态非暂停，无法恢复")
		return
	}

	t.Status = "active"
	t.SuspendReason = nil
	t.SuspendMessage = nil

	if err := h.db.Save(&t).Error; err != nil {
		response.InternalError(c, "恢复站点失败")
		return
	}

	// Rebuild so the live static output reflects current published content.
	// The admin may have modified / hidden content during the suspension window,
	// so a full rebuild is required to produce a consistent site.
	if h.buildPublisher != nil {
		h.buildPublisher.PublishBuild(c.Request.Context(), tenantID, "admin_unsuspend",
			build.WithFullRebuild())
	}

	h.addActiveTenantBindings(&t)
	h.decorateTenantQuickAccess(&t)
	response.Success(c, t)
}

// AdminSetContentNote handles PUT /admin/contents/:id/admin-note
func (h *Handler) AdminSetContentNote(c *gin.Context) {
	contentID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的内容 ID")
		return
	}

	var req AdminNoteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	updates := map[string]interface{}{
		"admin_note": req.AdminNote,
	}
	if req.Hidden != nil && *req.Hidden {
		updates["status"] = "hidden"
	}

	result := h.db.Table("contents").Where("id = ? AND deleted_at IS NULL", contentID).Updates(updates)
	if result.Error != nil {
		response.InternalError(c, "更新管理员备注失败")
		return
	}
	if result.RowsAffected == 0 {
		response.NotFound(c, "内容不存在")
		return
	}
	// Hiding content must rebuild; otherwise the previously built static page and
	// list/sitemap entries remain live.
	if req.Hidden != nil && *req.Hidden && h.buildPublisher != nil {
		var row struct {
			TenantID uint64 `gorm:"column:tenant_id"`
		}
		h.db.Table("contents").Select("tenant_id").Where("id = ?", contentID).Scan(&row)
		if row.TenantID > 0 {
			if _, pubErr := h.buildPublisher.PublishBuild(c.Request.Context(), row.TenantID, "content_hide", build.WithFullRebuild()); pubErr != nil {
				log.Printf("[content] hide rebuild enqueue failed: tenant=%d content=%d err=%v", row.TenantID, contentID, pubErr)
			}
		}
	}
	response.Success(c, nil)
}
