package content

import (
	"encoding/json"
	"net/http"

	"cms/internal/build"
	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Request / Response types.

// CreateContentRequest is the payload for creating a new content.
type CreateContentRequest struct {
	Title         string          `json:"title" binding:"required,max=512"`
	Slug          string          `json:"slug"`
	Type          string          `json:"type" binding:"required,oneof=post page article creator_content custom"`
	RenderMode    string          `json:"render_mode" binding:"omitempty,oneof=static dynamic hybrid markdown"`
	Language      string          `json:"language"`
	SEOMeta       json.RawMessage `json:"seo_meta"`
	CategoryIDs   []uint          `json:"category_ids"`
	TagIDs        []uint          `json:"tag_ids"`
	Visibility    string          `json:"visibility" binding:"omitempty,oneof=public login_required subscribed subscribers_only subscription_required tier_required purchased hidden"`
	AccessPolicy  json.RawMessage `json:"access_policy"`
	Excerpt       string          `json:"excerpt"`
	CoverImageURL string          `json:"cover_image_url"`
}

// UpdateContentRequest is the payload for updating an existing content.
type UpdateContentRequest struct {
	Title         string          `json:"title"`
	Slug          string          `json:"slug"`
	Excerpt       *string         `json:"excerpt"`
	CoverImageURL *string         `json:"cover_image_url"`
	RenderMode    string          `json:"render_mode" binding:"omitempty,oneof=static dynamic hybrid markdown"`
	Language      string          `json:"language"`
	Visibility    string          `json:"visibility" binding:"omitempty,oneof=public login_required subscribed subscribers_only subscription_required tier_required purchased hidden"`
	// Layout — Hugo front matter layout slug (theme-specific layout).
	// nil = no change; "" = clear (use Hugo's default lookup chain).
	// See docs/theme-fallback-architecture.md §4.5.
	Layout       *string         `json:"layout"`
	// MetaJSON — theme-specific front matter passthrough (JSON object).
	// nil = no change; empty = clear.
	MetaJSON     *string         `json:"meta_json"`
	SEOMeta       json.RawMessage `json:"seo_meta"`
	AccessPolicy  json.RawMessage `json:"access_policy"`
	CategoryIDs   *[]uint         `json:"category_ids"`
	TagIDs        *[]uint         `json:"tag_ids"`
	ChangeNote    *string         `json:"change_note"`
}

// UpdateStatusRequest is the payload for changing content status.
type UpdateStatusRequest struct {
	Status      string  `json:"status" binding:"required"`
	ScheduledAt *string `json:"scheduled_at"`
	ExpiredAt   *string `json:"expired_at"`
}

// BatchUpdateStatusRequest is the payload for bulk status updates.
type BatchUpdateStatusRequest struct {
	IDs         []string `json:"ids" binding:"required,min=1,dive,required"`
	Status      string   `json:"status" binding:"required"`
	ScheduledAt *string  `json:"scheduled_at"`
	ExpiredAt   *string  `json:"expired_at"`
}

// BatchDeleteRequest is the payload for bulk deletes.
type BatchDeleteRequest struct {
	IDs []string `json:"ids" binding:"required,min=1,dive,required"`
}

// RollbackRequest is the payload for rolling back to a previous version.
type RollbackRequest struct {
	Version uint `json:"version" binding:"required,min=1"`
}

// ContentListParams holds query parameters for listing contents.
type ContentListParams struct {
	Page       int    `form:"page,default=1"`
	PerPage    int    `form:"per_page,default=20"`
	Type       string `form:"type"`
	Status     string `form:"status"`
	AuthorID   uint64 `form:"author_id"`
	CategoryID uint   `form:"category_id"`
	Keyword    string `form:"keyword"`
	TenantID   uint64 `form:"-"` // set programmatically, not from query
}

// ContentHandler contains HTTP handlers for content endpoints.
type ContentHandler struct {
	svc            *ContentService
	db             *gorm.DB
	buildPublisher *build.BuildPublisher
}

// NewContentHandler creates a new ContentHandler.
func NewContentHandler(db *gorm.DB, buildPublisher *build.BuildPublisher) *ContentHandler {
	return &ContentHandler{
		svc:            NewContentService(db),
		db:             db,
		buildPublisher: buildPublisher,
	}
}

// --- Admin endpoints ---

// ListContents handles GET /admin/contents.
// Required role: editor+.
func (h *ContentHandler) ListContents(c *gin.Context) {
	var params ContentListParams
	if err := c.ShouldBindQuery(&params); err != nil {
		response.BadRequest(c, "无效的查询参数")
		return
	}

	contents, total, err := h.svc.List(params)
	if err != nil {
		response.InternalError(c, "获取内容列表失败")
		return
	}

	response.SuccessWithMeta(c, contents, &response.Meta{
		Page:    params.Page,
		PerPage: params.PerPage,
		Total:   total,
	})
}

// CreateContent handles POST /admin/contents.
// Required role: author+.
func (h *ContentHandler) CreateContent(c *gin.Context) {
	var req CreateContentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	// Get tenant_id: admin creates content under main tenant (1) by default
	tenantID, _ := c.Get("tenant_id")
	tid, _ := tenantID.(uint64)
	if tid == 0 {
		tid = 1 // default to main site
	}

	content, err := h.svc.Create(req, userID, tid)
	if err != nil {
		response.InternalError(c, "创建内容失败: "+err.Error())
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"code":    0,
		"message": "success",
		"data":    content,
	})
}

// GetContent handles GET /admin/contents/:id.
// Required role: author (own content) or editor+.
func (h *ContentHandler) GetContent(c *gin.Context) {
	uuid := c.Param("id")
	content, err := h.svc.GetByUUID(uuid)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "内容不存在")
			return
		}
		response.InternalError(c, "获取内容失败")
		return
	}

	// Check ownership for authors.
	userID, _ := middleware.GetUserID(c)
	role := middleware.GetRole(c)
	if !middleware.HasMinRole(role, "editor") && content.AuthorID != userID {
		response.Forbidden(c, "权限不足")
		return
	}

	response.Success(c, content)
}

// UpdateContent handles PUT /admin/contents/:id.
// Required role: author (own content) or editor+.
func (h *ContentHandler) UpdateContent(c *gin.Context) {
	uuid := c.Param("id")
	content, err := h.svc.GetByUUID(uuid)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "内容不存在")
			return
		}
		response.InternalError(c, "获取内容失败")
		return
	}

	userID, _ := middleware.GetUserID(c)
	role := middleware.GetRole(c)
	if !middleware.HasMinRole(role, "editor") && content.AuthorID != userID {
		response.Forbidden(c, "权限不足")
		return
	}

	var req UpdateContentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	if err := h.svc.Update(content, req, userID); err != nil {
		response.InternalError(c, "更新内容失败: "+err.Error())
		return
	}

	response.Success(c, content)
}

// UpdateContentStatus handles PUT /admin/contents/:id/status.
// Required role: editor+.
func (h *ContentHandler) UpdateContentStatus(c *gin.Context) {
	uuid := c.Param("id")
	content, err := h.svc.GetByUUID(uuid)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "内容不存在")
			return
		}
		response.InternalError(c, "获取内容失败")
		return
	}

	var req UpdateStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	// Capture old status BEFORE the update so we can detect "unpublish" transitions.
	oldStatus := content.Status

	if err := h.svc.UpdateStatus(content, req, true); err != nil {
		response.UnprocessableEntity(c, 42201, err.Error())
		return
	}

	// Trigger an SSG rebuild whenever the content's published state changes.
	wasPublished := oldStatus == "published"
	isPublished := content.Status == "published"
	if (wasPublished || isPublished) && h.buildPublisher != nil {
		if wasPublished && !isPublished {
			// Unpublish: the old static page file must be removed from the output.
			// A full rebuild replaces the entire output directory (atomic swap),
			// which is the only safe way to delete the stale single-page HTML.
			h.buildPublisher.PublishBuild(c.Request.Context(), content.TenantID, "unpublish",
				build.WithFullRebuild())
		} else {
			// Publish / re-publish: incremental is enough — list pages are always
			// rebuilt from the full published set, so no stale entries remain.
			h.buildPublisher.PublishBuild(c.Request.Context(), content.TenantID, "publish",
				build.WithContentIDs([]uint64{content.ID}))
		}
	}

	response.Success(c, content)
}

// BatchUpdateContentStatus handles PUT /admin/contents/batch/status.
// Required role: editor+.
func (h *ContentHandler) BatchUpdateContentStatus(c *gin.Context) {
	var req BatchUpdateStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}
	if len(req.IDs) > 200 {
		response.BadRequest(c, "单次最多处理 200 条内容")
		return
	}

	type failedItem struct {
		ID    string `json:"id"`
		Error string `json:"error"`
	}
	var failed []failedItem
	success := 0
	// affectedByTenant collects content IDs that need an SSG rebuild — either
	// because they just became published OR because they were previously published
	// and are now being moved to a non-published status (unpublish case).
	affectedByTenant := map[uint64][]uint64{}

	for _, id := range req.IDs {
		content, err := h.svc.GetByUUID(id)
		if err != nil {
			if err == gorm.ErrRecordNotFound {
				failed = append(failed, failedItem{ID: id, Error: "内容不存在"})
			} else {
				failed = append(failed, failedItem{ID: id, Error: "获取内容失败"})
			}
			continue
		}

		oldStatus := content.Status

		if err := h.svc.UpdateStatus(content, UpdateStatusRequest{
			Status:      req.Status,
			ScheduledAt: req.ScheduledAt,
			ExpiredAt:   req.ExpiredAt,
		}, true); err != nil {
			failed = append(failed, failedItem{ID: id, Error: err.Error()})
			continue
		}

		success++
		wasPublished := oldStatus == "published"
		isPublished := content.Status == "published"
		if wasPublished || isPublished {
			affectedByTenant[content.TenantID] = append(affectedByTenant[content.TenantID], content.ID)
		}
	}

	if h.buildPublisher != nil {
		// If ANY item in the batch was unpublished, a full rebuild is needed to
		// remove stale static files.  Otherwise an incremental build suffices.
		anyUnpublished := req.Status != "published"
		for tenantID, contentIDs := range affectedByTenant {
			if len(contentIDs) == 0 {
				continue
			}
			if anyUnpublished {
				h.buildPublisher.PublishBuild(c.Request.Context(), tenantID, "batch_unpublish",
					build.WithFullRebuild())
			} else {
				h.buildPublisher.PublishBuild(c.Request.Context(), tenantID, "batch_publish",
					build.WithContentIDs(contentIDs))
			}
		}
	}

	response.Success(c, gin.H{
		"total":   len(req.IDs),
		"success": success,
		"failed":  failed,
	})
}

// DeleteContent handles DELETE /admin/contents/:id.
// Required role: admin+.
func (h *ContentHandler) DeleteContent(c *gin.Context) {
	uuid := c.Param("id")
	content, err := h.svc.GetByUUID(uuid)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "内容不存在")
			return
		}
		response.InternalError(c, "获取内容失败")
		return
	}

	wasPublished := content.Status == "published"
	tenantID := content.TenantID

	if err := h.svc.Delete(content.ID); err != nil {
		response.InternalError(c, "删除内容失败")
		return
	}

	// Deleting a published page requires a rebuild so list/taxonomy pages no longer
	// reference the removed content (and to clean up the single-page static file).
	if wasPublished && h.buildPublisher != nil {
		h.buildPublisher.PublishBuild(c.Request.Context(), tenantID, "content_delete",
			build.WithFullRebuild())
	}

	response.Success(c, nil)
}

// BatchDeleteContent handles POST /admin/contents/batch/delete.
// Required role: admin+.
func (h *ContentHandler) BatchDeleteContent(c *gin.Context) {
	var req BatchDeleteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}
	if len(req.IDs) > 200 {
		response.BadRequest(c, "单次最多处理 200 条内容")
		return
	}

	type failedItem struct {
		ID    string `json:"id"`
		Error string `json:"error"`
	}
	var failed []failedItem
	success := 0

	for _, id := range req.IDs {
		content, err := h.svc.GetByUUID(id)
		if err != nil {
			if err == gorm.ErrRecordNotFound {
				failed = append(failed, failedItem{ID: id, Error: "内容不存在"})
			} else {
				failed = append(failed, failedItem{ID: id, Error: "获取内容失败"})
			}
			continue
		}
		if err := h.svc.Delete(content.ID); err != nil {
			failed = append(failed, failedItem{ID: id, Error: "删除失败"})
			continue
		}
		success++
	}

	response.Success(c, gin.H{
		"total":   len(req.IDs),
		"success": success,
		"failed":  failed,
	})
}

// ListVersions handles GET /admin/contents/:id/versions.
// Required role: editor+.
func (h *ContentHandler) ListVersions(c *gin.Context) {
	uuid := c.Param("id")
	content, err := h.svc.GetByUUID(uuid)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "内容不存在")
			return
		}
		response.InternalError(c, "获取内容失败")
		return
	}

	versions, err := h.svc.ListVersions(content.ID)
	if err != nil {
		response.InternalError(c, "获取版本列表失败")
		return
	}

	response.Success(c, versions)
}

// RollbackVersion handles POST /admin/contents/:id/rollback.
// Required role: editor+.
func (h *ContentHandler) RollbackVersion(c *gin.Context) {
	uuid := c.Param("id")
	content, err := h.svc.GetByUUID(uuid)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "内容不存在")
			return
		}
		response.InternalError(c, "获取内容失败")
		return
	}

	var req RollbackRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	userID, _ := middleware.GetUserID(c)
	if err := h.svc.RollbackVersion(content, req.Version, userID); err != nil {
		response.UnprocessableEntity(c, 42202, err.Error())
		return
	}

	response.Success(c, content)
}

// PreviewContent handles GET /admin/contents/:id/preview.
// Required role: editor+.
func (h *ContentHandler) PreviewContent(c *gin.Context) {
	uuid := c.Param("id")
	content, err := h.svc.GetByUUID(uuid)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "内容不存在")
			return
		}
		response.InternalError(c, "获取内容失败")
		return
	}

	// as_role parameter allows editors to preview content as a different role.
	_ = c.Query("as_role")

	response.Success(c, content)
}

// --- Public endpoints ---

// PublicListContents handles GET /contents.
// Returns only published and visible contents.
func (h *ContentHandler) PublicListContents(c *gin.Context) {
	page := 1
	perPage := 20
	if v, ok := c.GetQuery("page"); ok {
		if p := parseInt(v); p > 0 {
			page = p
		}
	}
	if v, ok := c.GetQuery("per_page"); ok {
		if p := parseInt(v); p > 0 && p <= 100 {
			perPage = p
		}
	}
	contentType := c.Query("type")

	// Get tenant_id from middleware (0 = show all/main site)
	tenantID, _ := c.Get("tenant_id")
	tid, _ := tenantID.(uint64)

	contents, total, err := h.svc.ListPublished(page, perPage, contentType, tid)
	if err != nil {
		response.InternalError(c, "获取内容列表失败")
		return
	}

	response.SuccessWithMeta(c, contents, &response.Meta{
		Page:    page,
		PerPage: perPage,
		Total:   total,
	})
}

// PublicGetContent handles GET /contents/:slug.
// Returns a single published content with access control.
func (h *ContentHandler) PublicGetContent(c *gin.Context) {
	slug := c.Param("slug")
	tenantID, _ := c.Get("tenant_id")
	tid, _ := tenantID.(uint64)

	var content *Content
	var err error
	if tid == 0 {
		// Platform domain (no tenant context): search published content globally.
		content, err = h.svc.GetPublishedBySlug(slug)
	} else {
		content, err = h.svc.GetBySlugForTenant(slug, tid)
	}
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "内容不存在")
			return
		}
		response.InternalError(c, "获取内容失败")
		return
	}

	// Only published content is accessible publicly.
	if content.Status != "published" {
		response.NotFound(c, "内容不存在")
		return
	}

	// Check access based on visibility.
	userID, _ := middleware.GetUserID(c)
	role := middleware.GetRole(c)
	if !h.svc.CheckAccess(content, userID, role) {
		// For subscription-gated content, return a paywall response instead of 403
		if isSubscriptionVisibility(content.Visibility) && content.TenantID > 0 {
			c.JSON(http.StatusOK, response.Response{
				Code:    0,
				Message: "success",
				Data: gin.H{
					"id":              content.UUID,
					"title":           content.Title,
					"slug":            content.Slug,
					"excerpt":         content.Excerpt,
					"cover_image_url": content.CoverImageURL,
					"author_id":       content.AuthorID,
					"type":            content.Type,
					"visibility":      content.Visibility,
					"published_at":    content.PublishedAt,
					"created_at":      content.CreatedAt,
					"paywall":         true,
					"tenant_id":       content.TenantID,
				},
			})
			return
		}
		response.Forbidden(c, "无权访问该内容")
		return
	}

	response.Success(c, content)
}

func isSubscriptionVisibility(v string) bool {
	return v == "subscribed" || v == "subscribers_only" || v == "subscription_required" || v == "tier_required"
}

// GetDynamicBlock handles GET /contents/:slug/blocks/:block_id.
// Requires authentication.
func (h *ContentHandler) GetDynamicBlock(c *gin.Context) {
	slug := c.Param("slug")
	blockID := c.Param("block_id")

	tenantID, _ := c.Get("tenant_id")
	tid, _ := tenantID.(uint64)
	content, err := h.svc.GetBySlugForTenant(slug, tid)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "内容不存在")
			return
		}
		response.InternalError(c, "获取内容失败")
		return
	}

	userID, _ := middleware.GetUserID(c)
	role := middleware.GetRole(c)
	if !h.svc.CheckAccess(content, userID, role) {
		response.Forbidden(c, "无权访问该内容")
		return
	}

	// Return block reference; actual block serving is handled by the block/render layer.
	response.Success(c, gin.H{
		"content_id": content.UUID,
		"block_id":   blockID,
		"slug":       slug,
	})
}

// RegisterRoutes registers all content routes on the given router groups.
func (h *ContentHandler) RegisterRoutes(admin *gin.RouterGroup, public *gin.RouterGroup) {
	// Admin routes (already behind Auth middleware).
	adminContents := admin.Group("/contents")
	{
		adminContents.GET("", middleware.RequireRole("editor"), h.ListContents)
		adminContents.POST("", middleware.RequireRole("author"), h.CreateContent)
		adminContents.PUT("/batch/status", middleware.RequireRole("editor"), h.BatchUpdateContentStatus)
		adminContents.POST("/batch/delete", middleware.RequireRole("admin"), h.BatchDeleteContent)
		adminContents.GET("/:id", middleware.RequireRole("author"), h.GetContent)
		adminContents.PUT("/:id", middleware.RequireRole("author"), h.UpdateContent)
		adminContents.PUT("/:id/status", middleware.RequireRole("editor"), h.UpdateContentStatus)
		adminContents.DELETE("/:id", middleware.RequireRole("admin"), h.DeleteContent)
		adminContents.GET("/:id/versions", middleware.RequireRole("editor"), h.ListVersions)
		adminContents.POST("/:id/rollback", middleware.RequireRole("editor"), h.RollbackVersion)
		adminContents.GET("/:id/preview", middleware.RequireRole("editor"), h.PreviewContent)
	}

	// Public routes (may use OptionalAuth).
	publicContents := public.Group("/contents")
	{
		publicContents.GET("", h.PublicListContents)
		publicContents.GET("/:slug", h.PublicGetContent)
		publicContents.GET("/:slug/blocks/:block_id", h.GetDynamicBlock)
	}
}

// parseInt is a helper that parses an int from a string, returning 0 on failure.
func parseInt(s string) int {
	var n int
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return 0
		}
		n = n*10 + int(ch-'0')
	}
	return n
}
