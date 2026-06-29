package workspace

import (
	"context"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"cms/pkg/middleware"
	"cms/pkg/response"
	"cms/pkg/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Handler struct {
	db                  *gorm.DB
	svc                 *Service
	triggerBuild        func(ctx context.Context, tenantID uint64, revisionID uint64) (uint64, error)
	triggerPublishBuild func(ctx context.Context, tenantID uint64, revisionID uint64) (uint64, error)
	jwtSecret           string
}

func NewHandler(
	db *gorm.DB,
	svc *Service,
	triggerBuild func(ctx context.Context, tenantID uint64, revisionID uint64) (uint64, error),
) *Handler {
	return &Handler{db: db, svc: svc, triggerBuild: triggerBuild}
}

func (h *Handler) SetPreviewJWTSecret(secret string) {
	h.jwtSecret = strings.TrimSpace(secret)
}

func (h *Handler) SetPublishBuildTrigger(fn func(ctx context.Context, tenantID uint64, revisionID uint64) (uint64, error)) {
	h.triggerPublishBuild = fn
}

func (h *Handler) RegisterRoutes(creatorGroup *gin.RouterGroup, adminGroup ...*gin.RouterGroup) {
	if creatorGroup != nil {
		creatorGroup.GET("/workspace/revisions/current", h.GetCurrentRevision)
		creatorGroup.GET("/workspace/visual-editor", h.GetVisualEditorProfile)
		creatorGroup.GET("/workspace/revisions/:id", h.GetRevision)
		creatorGroup.GET("/workspace/revisions/:id/preview/*path", h.ServePreview)
		creatorGroup.POST("/workspace/revisions/:id/publish", h.PublishRevision)
		creatorGroup.POST("/workspace/revisions/:id/rollback", h.RollbackRevision)
	}
	if len(adminGroup) > 0 && adminGroup[0] != nil {
		// Shared adminGroup enforces auth only; require editor+ to manage/publish revisions.
		ag := adminGroup[0].Group("")
		ag.Use(middleware.RequireRole("editor"))
		ag.GET("/workspace/revisions/current", h.GetCurrentRevision)
		ag.GET("/workspace/visual-editor", h.GetVisualEditorProfile)
		ag.GET("/workspace/revisions/:id", h.GetRevision)
		ag.GET("/workspace/revisions/:id/preview/*path", h.ServePreview)
		ag.POST("/workspace/revisions/:id/publish", h.PublishRevision)
		ag.POST("/workspace/revisions/:id/rollback", h.RollbackRevision)
	}
}

func (h *Handler) RegisterPreviewSiteRoutes(r gin.IRoutes) {
	if r == nil {
		return
	}
	r.GET("/_preview/revisions/:id", h.ServePreviewSite)
	r.GET("/_preview/revisions/:id/*path", h.ServePreviewSite)
}

type revisionBuildSnapshot struct {
	ID                  uint64     `json:"id"`
	Status              string     `json:"status"`
	Reason              string     `json:"reason"`
	BuildInputMode      *string    `json:"build_input_mode,omitempty"`
	WorkspaceRevisionID *uint64    `json:"workspace_revision_id,omitempty"`
	RenderSummaryJSON   *string    `json:"render_summary_json,omitempty"`
	WorkspaceHash       *string    `json:"workspace_hash,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	StartedAt           *time.Time `json:"started_at,omitempty"`
	FinishedAt          *time.Time `json:"finished_at,omitempty"`
}

type visualEditorProfile struct {
	WorkspaceRevisionID uint64             `json:"workspace_revision_id,omitempty"`
	PreviewURL          string             `json:"preview_url,omitempty"`
	CapabilityTier      string             `json:"capability_tier"`
	TargetMode          string             `json:"target_mode"`
	WorkspaceStatus     string             `json:"workspace_status"`
	EditableSurfaces    []string           `json:"editable_surfaces"`
	VisualComponents    []string           `json:"visual_components"`
	WorkspaceProfile    *CapabilityProfile `json:"workspace_profile,omitempty"`
}

func (h *Handler) GetCurrentRevision(c *gin.Context) {
	revision, latestBuild, err := h.resolveCurrentRevision(c)
	if err != nil {
		h.handleRevisionLoadError(c, err)
		return
	}
	if revision == nil {
		response.Success(c, gin.H{
			"workspace_revision": nil,
			"latest_build":       nil,
		})
		return
	}
	response.Success(c, gin.H{
		"workspace_revision": revision,
		"latest_build":       latestBuild,
		"preview_url":        h.previewURL(c, revision.ID),
	})
}

func (h *Handler) GetVisualEditorProfile(c *gin.Context) {
	revision, _, err := h.resolveCurrentRevision(c)
	if err != nil {
		h.handleRevisionLoadError(c, err)
		return
	}
	if revision == nil {
		response.Success(c, visualEditorProfile{
			CapabilityTier:   "site-locked",
			TargetMode:       "site_locked_workspace",
			WorkspaceStatus:  WorkspaceStatusLocked,
			EditableSurfaces: []string{},
			VisualComponents: []string{},
		})
		return
	}
	profile, err := h.svc.LoadWorkspaceCapabilityProfile(c.Request.Context(), revision.TenantID)
	if err != nil {
		response.InternalError(c, "读取 Visual Editor 能力失败")
		return
	}
	ve := buildVisualEditorProfile(profile, revision.ID, h.previewURL(c, revision.ID))
	response.Success(c, ve)
}

func (h *Handler) GetRevision(c *gin.Context) {
	revisionID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || revisionID == 0 {
		response.BadRequest(c, "无效的 revision id")
		return
	}
	revision, latestBuild, err := h.loadRevisionWithBuild(c, revisionID)
	if err != nil {
		h.handleRevisionLoadError(c, err)
		return
	}
	if revision == nil {
		response.NotFound(c, "workspace revision 不存在")
		return
	}
	response.Success(c, gin.H{
		"workspace_revision": revision,
		"latest_build":       latestBuild,
		"preview_url":        h.previewURL(c, revision.ID),
	})
}

func (h *Handler) RollbackRevision(c *gin.Context) {
	if h.svc == nil {
		response.InternalError(c, "workspace service unavailable")
		return
	}
	revisionID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || revisionID == 0 {
		response.BadRequest(c, "无效的 revision id")
		return
	}

	var revision WorkspaceRevision
	if err := h.db.Where("id = ?", revisionID).First(&revision).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "workspace revision 不存在")
			return
		}
		response.InternalError(c, "读取 workspace revision 失败")
		return
	}

	if userID, ok := middleware.GetUserID(c); ok {
		var creatorTenantID uint64
		h.db.Table("tenants").Where("creator_id = ?", userID).Pluck("id", &creatorTenantID)
		if creatorTenantID > 0 && revision.TenantID != creatorTenantID {
			response.Forbidden(c, "无权操作该 revision")
			return
		}
	}

	if err := h.svc.RollbackToRevision(c.Request.Context(), &revisionID); err != nil {
		response.InternalError(c, "回退 workspace revision 失败: "+err.Error())
		return
	}

	var jobID uint64
	if h.triggerBuild != nil {
		jobID, err = h.triggerBuild(c.Request.Context(), revision.TenantID, revision.ID)
		if err != nil {
			response.InternalError(c, "触发回退构建失败: "+err.Error())
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"workspace_revision_id": revision.ID,
			"tenant_id":             revision.TenantID,
			"build_job_id":          jobID,
		},
	})
}

func (h *Handler) PublishRevision(c *gin.Context) {
	if h.svc == nil {
		response.InternalError(c, "workspace service unavailable")
		return
	}
	revisionID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || revisionID == 0 {
		response.BadRequest(c, "无效的 revision id")
		return
	}

	revision, _, err := h.loadRevisionWithBuild(c, revisionID)
	if err != nil {
		h.handleRevisionLoadError(c, err)
		return
	}
	if revision == nil {
		response.NotFound(c, "workspace revision 不存在")
		return
	}

	var jobID uint64
	if h.triggerPublishBuild != nil {
		jobID, err = h.triggerPublishBuild(c.Request.Context(), revision.TenantID, revision.ID)
		if err != nil {
			response.InternalError(c, "触发发布构建失败: "+err.Error())
			return
		}
	} else if err := h.svc.PublishRevision(c.Request.Context(), &revisionID, nil); err != nil {
		response.InternalError(c, "发布 workspace revision 失败: "+err.Error())
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"workspace_revision_id": revision.ID,
			"tenant_id":             revision.TenantID,
			"build_job_id":          jobID,
		},
	})
}

func (h *Handler) ServePreview(c *gin.Context) {
	if err := h.hydratePreviewAuth(c); err != nil {
		response.Unauthorized(c, "预览令牌无效")
		return
	}
	revisionID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || revisionID == 0 {
		response.BadRequest(c, "无效的 revision id")
		return
	}
	revision, _, err := h.loadRevisionWithBuild(c, revisionID)
	if err != nil {
		h.handleRevisionLoadError(c, err)
		return
	}
	if revision == nil {
		response.NotFound(c, "workspace revision 不存在")
		return
	}
	if h.svc == nil || h.svc.fs == nil {
		response.InternalError(c, "preview storage unavailable")
		return
	}

	slug, err := h.lookupTenantSlug(revision.TenantID)
	if err != nil {
		h.handleRevisionLoadError(c, err)
		return
	}
	previewRoot := h.svc.fs.WorkspacePreviewDir(slug, revision.ID)
	requestPath := c.Param("path")
	if requestPath == "" {
		requestPath = "/"
	}
	candidate, ok := resolvePreviewFile(previewRoot, requestPath)
	if !ok {
		c.Status(http.StatusNotFound)
		return
	}
	http.ServeFile(c.Writer, c.Request, candidate)
}

func buildVisualEditorProfile(profile *CapabilityProfile, revisionID uint64, previewURL string) visualEditorProfile {
	ve := visualEditorProfile{
		WorkspaceRevisionID: revisionID,
		PreviewURL:          previewURL,
		CapabilityTier:      "site-locked",
		TargetMode:          "site_locked_workspace",
		WorkspaceStatus:     WorkspaceStatusLocked,
		EditableSurfaces:    []string{},
		VisualComponents:    []string{},
		WorkspaceProfile:    profile,
	}
	if profile == nil {
		ve.CapabilityTier = "platform-native"
		ve.TargetMode = "managed_editable"
		ve.WorkspaceStatus = WorkspaceStatusActive
		ve.EditableSurfaces = []string{"content", "templates", "site_config", "navigation", "localization", "access_rules"}
		ve.VisualComponents = []string{"article_blocks", "hero", "toc", "cta", "navigation"}
		return ve
	}
	ve.TargetMode = strings.TrimSpace(profile.TargetMode)
	ve.WorkspaceStatus = strings.TrimSpace(profile.WorkspaceStatus)
	switch ve.TargetMode {
	case "managed_editable":
		ve.CapabilityTier = "platform-native"
		ve.EditableSurfaces = []string{"content", "templates", "site_config", "navigation", "localization", "access_rules"}
		ve.VisualComponents = []string{"article_blocks", "hero", "toc", "cta", "navigation"}
	case "compatible_workspace":
		ve.CapabilityTier = "runtime-compatible"
		ve.EditableSurfaces = []string{"content", "templates", "site_config", "navigation", "localization"}
		ve.VisualComponents = []string{"article_blocks", "hero", "toc", "cta", "navigation"}
	default:
		ve.CapabilityTier = "site-locked"
		ve.EditableSurfaces = []string{"content_files", "data_files", "template_source"}
		ve.VisualComponents = []string{}
	}
	return ve
}

func (h *Handler) ServePreviewSite(c *gin.Context) {
	if err := h.hydratePreviewAuth(c); err != nil {
		response.Unauthorized(c, "预览令牌无效")
		return
	}
	h.ServePreview(c)
}

func (h *Handler) resolveCurrentRevision(c *gin.Context) (*WorkspaceRevision, *revisionBuildSnapshot, error) {
	var tenantID uint64
	if userID, ok := middleware.GetUserID(c); ok {
		h.db.Table("tenants").Where("creator_id = ?", userID).Pluck("id", &tenantID)
	}
	if tenantID == 0 {
		tenantIDAny, exists := c.Get("tenant_id")
		if exists {
			tenantID, _ = tenantIDAny.(uint64)
		}
	}
	if tenantID == 0 {
		return nil, nil, nil
	}

	var workspace SiteWorkspace
	if err := h.db.Where("tenant_id = ?", tenantID).First(&workspace).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil, nil
		}
		return nil, nil, err
	}

	statuses := []string{
		RevisionStatusDraft,
		RevisionStatusBuilding,
		RevisionStatusMaterialized,
		RevisionStatusBuilt,
		RevisionStatusVerified,
		RevisionStatusPreviewed,
	}
	query := h.db.Where("workspace_id = ? AND source = ? AND status IN ?", workspace.ID, RevisionSourceEditor, statuses)
	if workspace.ActiveRevisionID != nil && *workspace.ActiveRevisionID > 0 {
		query = query.Where("parent_revision_id = ?", *workspace.ActiveRevisionID)
	}
	var revision WorkspaceRevision
	if err := query.Order("revision_no DESC").First(&revision).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	buildRow, err := h.loadLatestBuildByRevisionID(revision.ID)
	if err != nil {
		return nil, nil, err
	}
	return &revision, buildRow, nil
}

func (h *Handler) loadRevisionWithBuild(c *gin.Context, revisionID uint64) (*WorkspaceRevision, *revisionBuildSnapshot, error) {
	var revision WorkspaceRevision
	if err := h.db.Where("id = ?", revisionID).First(&revision).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	if !h.canAccessRevision(c, &revision) {
		return nil, nil, gorm.ErrRecordNotFound
	}
	buildRow, err := h.loadLatestBuildByRevisionID(revision.ID)
	if err != nil {
		return nil, nil, err
	}
	return &revision, buildRow, nil
}

func (h *Handler) loadLatestBuildByRevisionID(revisionID uint64) (*revisionBuildSnapshot, error) {
	if revisionID == 0 {
		return nil, nil
	}
	var row revisionBuildSnapshot
	err := h.db.Table("build_jobs").
		Select("id", "status", "reason", "build_input_mode", "workspace_revision_id", "render_summary_json", "workspace_hash", "created_at", "started_at", "finished_at").
		Where("workspace_revision_id = ?", revisionID).
		Order("id DESC").
		First(&row).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		if isMissingBuildJobsTableErr(err) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

func (h *Handler) lookupTenantSlug(tenantID uint64) (string, error) {
	if tenantID == 0 {
		return "", gorm.ErrRecordNotFound
	}
	var row struct {
		Slug string `gorm:"column:slug"`
	}
	if err := h.db.Table("tenants").Select("slug").Where("id = ?", tenantID).Scan(&row).Error; err != nil {
		return "", err
	}
	if strings.TrimSpace(row.Slug) == "" {
		return "", gorm.ErrRecordNotFound
	}
	return row.Slug, nil
}

func (h *Handler) handleRevisionLoadError(c *gin.Context, err error) {
	switch {
	case err == nil:
		return
	case err == gorm.ErrRecordNotFound:
		response.NotFound(c, "workspace revision 不存在")
	default:
		response.InternalError(c, "读取 workspace revision 失败: "+err.Error())
	}
}

func (h *Handler) previewURL(c *gin.Context, revisionID uint64) string {
	return "/_preview/revisions/" + strconv.FormatUint(revisionID, 10) + "/"
}

func (h *Handler) canAccessRevision(c *gin.Context, revision *WorkspaceRevision) bool {
	if revision == nil {
		return false
	}
	role := middleware.GetRole(c)
	if middleware.HasMinRole(role, "editor") {
		return true
	}
	userID, ok := middleware.GetUserID(c)
	if !ok || userID == 0 {
		return false
	}
	var creatorTenantID uint64
	h.db.Table("tenants").Where("creator_id = ?", userID).Pluck("id", &creatorTenantID)
	return creatorTenantID > 0 && revision.TenantID == creatorTenantID
}

func (h *Handler) hydratePreviewAuth(c *gin.Context) error {
	if _, ok := middleware.GetUserID(c); ok {
		return nil
	}
	if h.jwtSecret == "" {
		return nil
	}
	token := strings.TrimSpace(c.Query("access_token"))
	if token == "" {
		token = strings.TrimSpace(c.Query("token"))
	}
	if token == "" {
		return nil
	}
	claims, err := utils.ParseAccessToken(h.jwtSecret, token)
	if err != nil {
		return err
	}
	c.Set(middleware.CtxKeyUserID, claims.UserID)
	c.Set(middleware.CtxKeyRole, claims.Role)
	c.Set(middleware.CtxKeyJTI, claims.ID)
	return nil
}

func isMissingBuildJobsTableErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "build_jobs") &&
		(strings.Contains(msg, "no such table") || strings.Contains(msg, "doesn't exist"))
}

func resolvePreviewFile(previewRoot string, requestPath string) (string, bool) {
	cleaned := path.Clean("/" + strings.TrimSpace(requestPath))
	if cleaned == "." {
		cleaned = "/"
	}
	rel := strings.TrimPrefix(cleaned, "/")

	candidates := make([]string, 0, 6)
	if rel != "" {
		candidates = append(candidates,
			filepath.Join(previewRoot, "protected", "full", rel),
			filepath.Join(previewRoot, "public", rel),
			filepath.Join(previewRoot, rel),
		)
	} else {
		candidates = append(candidates,
			filepath.Join(previewRoot, "protected", "full"),
			filepath.Join(previewRoot, "public"),
			previewRoot,
		)
	}

	for _, base := range candidates {
		if ok, resolved := previewCandidate(base); ok {
			return resolved, true
		}
	}
	return "", false
}

func previewCandidate(base string) (bool, string) {
	if info, err := os.Stat(base); err == nil && !info.IsDir() {
		return true, base
	}
	candidate := filepath.Join(base, "index.html")
	if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
		return true, candidate
	}
	return false, ""
}
