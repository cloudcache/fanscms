package tenant

import (
	"strconv"

	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Handler holds HTTP handlers for tenant/site/theme endpoints.
type Handler struct {
	service *Service
	db      *gorm.DB
}

// NewHandler creates a new tenant handler.
func NewHandler(service *Service, db *gorm.DB) *Handler {
	return &Handler{service: service, db: db}
}

// RegisterRoutes registers all tenant-related routes on the given groups.
func (h *Handler) RegisterRoutes(
	creatorGroup *gin.RouterGroup,
	publicGroup *gin.RouterGroup,
	adminGroup *gin.RouterGroup,
) {
	// --- Creator: Site Management ---
	creatorGroup.GET("/site", h.GetSite)
	creatorGroup.PUT("/site", h.UpdateSite)
	creatorGroup.PUT("/site/design", h.UpdateDesign)
	creatorGroup.PUT("/site/navigation", h.UpdateNavigation)
	creatorGroup.PUT("/site/seo", h.UpdateSEO)

	// --- Creator: Domain Management ---
	creatorGroup.GET("/domains", h.ListDomains)
	creatorGroup.POST("/domains", h.AddDomain)
	creatorGroup.DELETE("/domains/:id", h.DeleteDomain)
	creatorGroup.POST("/domains/:id/verify", h.VerifyDomain)

	// --- Creator: Theme Management ---
	creatorGroup.GET("/themes/installed", h.ListInstalledThemes)
	creatorGroup.POST("/themes/install/:id", h.InstallTheme)
	creatorGroup.DELETE("/themes/uninstall/:id", h.UninstallTheme)
	creatorGroup.PUT("/themes/activate", h.ActivateTheme)

	// --- Public: Theme Marketplace ---
	publicGroup.GET("/themes/marketplace", h.ListMarketplaceThemes)
	publicGroup.GET("/themes/marketplace/:slug", h.GetMarketplaceTheme)
	publicGroup.GET("/themes/marketplace/:slug/reviews", h.GetThemeReviews)
	publicGroup.POST("/themes/marketplace/:slug/reviews", h.CreateThemeReview)

	// --- Admin: Theme Marketplace Review ---
	adminGroup.GET("/themes/marketplace", h.AdminListThemes)
	adminGroup.PUT("/themes/marketplace/:id/review", h.AdminReviewTheme)
}

// ─────────────────────────── Helper ───────────────────────────

// getTenant resolves the current creator's tenant from JWT userID.
func (h *Handler) getTenant(c *gin.Context) (*Tenant, bool) {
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

// ─────────────────────────── Site Management ───────────────────────────

// GetSite handles GET /creator/site
func (h *Handler) GetSite(c *gin.Context) {
	tenant, ok := h.getTenant(c)
	if !ok {
		return
	}
	response.Success(c, tenant)
}

// UpdateSite handles PUT /creator/site
func (h *Handler) UpdateSite(c *gin.Context) {
	tenant, ok := h.getTenant(c)
	if !ok {
		return
	}

	var req UpdateSiteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	updated, err := h.service.UpdateSite(c.Request.Context(), tenant.ID, &req)
	if err != nil {
		response.InternalError(c, "更新站点信息失败")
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

	updated, err := h.service.UpdateDesign(c.Request.Context(), tenant.ID, &req)
	if err != nil {
		response.InternalError(c, "更新设计配置失败")
		return
	}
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

	updated, err := h.service.UpdateNavigation(c.Request.Context(), tenant.ID, req.Navigation)
	if err != nil {
		response.InternalError(c, "更新导航菜单失败")
		return
	}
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

	updated, err := h.service.UpdateSEO(c.Request.Context(), tenant.ID, &req)
	if err != nil {
		response.InternalError(c, "更新 SEO 配置失败")
		return
	}
	response.Success(c, updated)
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

	if err := h.service.DeleteDomain(c.Request.Context(), tenant.ID, domainID); err != nil {
		response.InternalError(c, "删除域名失败")
		return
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
		response.InternalError(c, "验证域名失败")
		return
	}
	response.Success(c, domain)
}

// ─────────────────────────── Theme Management (Creator) ───────────────────────────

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

	updated, err := h.service.ActivateTheme(c.Request.Context(), tenant.ID, req.ThemeMode, req.ThemeName, req.ThemeID)
	if err != nil {
		response.InternalError(c, "切换主题失败")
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
