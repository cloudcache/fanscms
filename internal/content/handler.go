package content

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"cms/internal/block"
	"cms/internal/build"
	"cms/internal/workspace"
	"cms/pkg/contentpolicy"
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
	ContentKind   string          `json:"content_kind" binding:"omitempty,oneof=article text_post photo video"`
	RenderMode    string          `json:"render_mode" binding:"omitempty,oneof=static dynamic hybrid markdown"`
	Language      string          `json:"language"`
	SEOMeta       json.RawMessage `json:"seo_meta"`
	CategoryIDs   []uint          `json:"category_ids"`
	TagIDs        []uint          `json:"tag_ids"`
	Visibility    string          `json:"visibility" binding:"omitempty,oneof=public login_required subscribed subscribers_only subscription_required tier_required purchased hidden"`
	AccessPolicy  json.RawMessage `json:"access_policy"`
	PricingRule   json.RawMessage `json:"pricing_rule"`
	MetaJSON      json.RawMessage `json:"meta_json"`
	Excerpt       string          `json:"excerpt"`
	CoverImageURL string          `json:"cover_image_url"`
	MediaIDs      []string        `json:"media_ids"`
	// MediaRole is set internally by Compose (gallery/video); not client-controlled.
	MediaRole string `json:"-"`
}

// UpdateContentRequest is the payload for updating an existing content.
type UpdateContentRequest struct {
	Title         string  `json:"title"`
	Slug          string  `json:"slug"`
	ContentKind   *string `json:"content_kind" binding:"omitempty,oneof=article text_post photo video"`
	Excerpt       *string `json:"excerpt"`
	CoverImageURL *string `json:"cover_image_url"`
	RenderMode    string  `json:"render_mode" binding:"omitempty,oneof=static dynamic hybrid markdown"`
	Language      string  `json:"language"`
	Visibility    string  `json:"visibility" binding:"omitempty,oneof=public login_required subscribed subscribers_only subscription_required tier_required purchased hidden"`
	// Layout — Hugo front matter layout slug (theme-specific layout).
	// nil = no change; "" = clear (use Hugo's default lookup chain).
	// See docs/theme-fallback-architecture.md §4.5.
	Layout *string `json:"layout"`
	// MetaJSON — theme-specific front matter passthrough (JSON object).
	// nil = no change; empty = clear.
	MetaJSON     *string         `json:"meta_json"`
	SEOMeta      json.RawMessage `json:"seo_meta"`
	AccessPolicy json.RawMessage `json:"access_policy"`
	PricingRule  json.RawMessage `json:"pricing_rule"`
	CategoryIDs  *[]uint         `json:"category_ids"`
	TagIDs       *[]uint         `json:"tag_ids"`
	MediaIDs     *[]string       `json:"media_ids"`
	ChangeNote   *string         `json:"change_note"`
}

type VisualEditorComponentPatchRequest struct {
	Fields   map[string]interface{} `json:"fields" binding:"required"`
	AutoSave bool                   `json:"auto_save"`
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
	Page        int    `form:"page,default=1"`
	PerPage     int    `form:"per_page,default=20"`
	Type        string `form:"type"`
	ContentKind string `form:"kind"`
	Status      string `form:"status"`
	AuthorID    uint64 `form:"author_id"`
	CategoryID  uint   `form:"category_id"`
	Keyword     string `form:"keyword"`
	TenantID    uint64 `form:"-"` // set programmatically, not from query
}

type PublishedContentListParams struct {
	Page         int
	PerPage      int
	Type         string
	ContentKind  string
	TenantID     uint64
	CategorySlug string
	TagSlug      string
}

// ContentHandler contains HTTP handlers for content endpoints.
type ContentHandler struct {
	svc            *ContentService
	mdSvc          *block.MarkdownService
	db             *gorm.DB
	buildPublisher *build.BuildPublisher
	workspaceSvc   *workspace.Service
}

// NewContentHandler creates a new ContentHandler.
func NewContentHandler(db *gorm.DB, buildPublisher *build.BuildPublisher, mdSvc *block.MarkdownService, workspaceSvc *workspace.Service) *ContentHandler {
	return &ContentHandler{
		svc:            NewContentService(db),
		mdSvc:          mdSvc,
		db:             db,
		buildPublisher: buildPublisher,
		workspaceSvc:   workspaceSvc,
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
	if !h.ensureWorkspaceEditable(c, tid) {
		return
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
	h.svc.AttachTaxonomy(content)

	response.Success(c, content)
}

// GetVisualEditorProfile handles GET /admin/contents/:id/visual-editor.
func (h *ContentHandler) GetVisualEditorProfile(c *gin.Context) {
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
	markdown := ""
	if h.mdSvc != nil {
		if md, mdErr := h.mdSvc.GetMarkdown(c.Request.Context(), content.ID); mdErr == nil {
			markdown = md
		}
	}
	response.Success(c, BuildVisualEditorContentProfile(content, markdown))
}

// UpdateVisualEditorComponent handles PUT /admin/contents/:id/visual-editor/components/:component.
func (h *ContentHandler) UpdateVisualEditorComponent(c *gin.Context) {
	uuid := c.Param("id")
	componentID := c.Param("component")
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
	if !h.ensureWorkspaceEditable(c, content.TenantID) {
		return
	}

	var req VisualEditorComponentPatchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	if componentID == "article_blocks" {
		h.updateVisualEditorMarkdownComponent(c, content, userID, req)
		return
	}
	h.updateVisualEditorFrontMatterComponent(c, content, userID, componentID, req)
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
	if !h.ensureWorkspaceEditable(c, content.TenantID) {
		return
	}

	if err := h.svc.Update(content, req, userID); err != nil {
		if errors.Is(err, ErrVersionConflict) {
			response.Conflict(c, "内容已被其他会话修改，请刷新后重试")
			return
		}
		response.InternalError(c, "更新内容失败: "+err.Error())
		return
	}
	rev, err := h.bindContentWorkspaceRevision(c, content, userID)
	if err != nil {
		response.InternalError(c, "关联 workspace revision 失败: "+err.Error())
		return
	}
	if rev != nil && h.workspaceSvc != nil && h.mdSvc != nil {
		if markdown, mdErr := h.mdSvc.GetMarkdown(c.Request.Context(), content.ID); mdErr == nil {
			if syncErr := h.workspaceSvc.SyncOverlayContent(c.Request.Context(), rev.ID, content.ID, markdown); syncErr != nil {
				response.InternalError(c, "回写 workspace overlay 失败: "+syncErr.Error())
				return
			}
		}
	}

	if content.Status == "published" && h.buildPublisher != nil {
		var revisionID *uint64
		if rev != nil {
			revisionID = &rev.ID
		}
		h.publishWorkspaceBuild(c, content.TenantID, "content_update", revisionID, build.WithFullRebuild())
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
	if !h.ensureWorkspaceEditable(c, content.TenantID) {
		return
	}

	if err := h.svc.UpdateStatus(content, req, true); err != nil {
		if errors.Is(err, ErrVersionConflict) {
			response.Conflict(c, "内容已被其他会话修改，请刷新后重试")
			return
		}
		response.UnprocessableEntity(c, 42201, err.Error())
		return
	}

	// Trigger an SSG rebuild whenever the content's published state changes.
	wasPublished := oldStatus == "published"
	isPublished := content.Status == "published"
	if (wasPublished || isPublished) && h.buildPublisher != nil {
		userID, _ := middleware.GetUserID(c)
		rev, err := h.bindContentWorkspaceRevision(c, content, userID)
		if err != nil {
			response.InternalError(c, "关联 workspace revision 失败: "+err.Error())
			return
		}
		if rev != nil && h.workspaceSvc != nil && h.mdSvc != nil {
			if markdown, mdErr := h.mdSvc.GetMarkdown(c.Request.Context(), content.ID); mdErr == nil {
				if syncErr := h.workspaceSvc.SyncOverlayContent(c.Request.Context(), rev.ID, content.ID, markdown); syncErr != nil {
					response.InternalError(c, "回写 workspace overlay 失败: "+syncErr.Error())
					return
				}
			}
		}
		var revisionID *uint64
		if rev != nil {
			revisionID = &rev.ID
		}
		if wasPublished && !isPublished {
			h.publishWorkspaceBuild(c, content.TenantID, "unpublish", revisionID, build.WithFullRebuild())
		} else {
			h.publishWorkspaceBuild(c, content.TenantID, "publish", revisionID, build.WithFullRebuild())
		}
	}

	response.Success(c, gin.H{"content": content, "build_queued": buildQueued(c)})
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
	userID, _ := middleware.GetUserID(c)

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
		editable, editableErr := h.workspaceEditableForTenant(c.Request.Context(), content.TenantID)
		if editableErr != nil {
			failed = append(failed, failedItem{ID: id, Error: "读取 workspace 能力失败"})
			continue
		}
		if !editable {
			failed = append(failed, failedItem{ID: id, Error: "当前导入站点为 site-locked，仅允许预览/构建/发布"})
			continue
		}

		if err := h.svc.UpdateStatus(content, UpdateStatusRequest{
			Status:      req.Status,
			ScheduledAt: req.ScheduledAt,
			ExpiredAt:   req.ExpiredAt,
		}, true); err != nil {
			failed = append(failed, failedItem{ID: id, Error: err.Error()})
			continue
		}
		rev, err := h.bindContentWorkspaceRevision(c, content, userID)
		if err != nil {
			failed = append(failed, failedItem{ID: id, Error: "关联 workspace revision 失败"})
			continue
		}
		if rev != nil && h.workspaceSvc != nil && h.mdSvc != nil {
			if markdown, mdErr := h.mdSvc.GetMarkdown(c.Request.Context(), content.ID); mdErr == nil {
				if syncErr := h.workspaceSvc.SyncOverlayContent(c.Request.Context(), rev.ID, content.ID, markdown); syncErr != nil {
					failed = append(failed, failedItem{ID: id, Error: "回写 workspace overlay 失败"})
					continue
				}
			}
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
			userID, _ := middleware.GetUserID(c)
			rev, err := h.bindTenantWorkspaceRevision(c, tenantID, userID)
			if err != nil {
				response.InternalError(c, "关联 workspace revision 失败: "+err.Error())
				return
			}
			var revisionID *uint64
			if rev != nil {
				revisionID = &rev.ID
			}
			if anyUnpublished {
				h.publishWorkspaceBuild(c, tenantID, "batch_unpublish", revisionID, build.WithFullRebuild())
			} else {
				h.publishWorkspaceBuild(c, tenantID, "batch_publish", revisionID, build.WithFullRebuild())
			}
		}
	}

	response.Success(c, gin.H{
		"total":        len(req.IDs),
		"success":      success,
		"failed":       failed,
		"build_queued": buildQueued(c),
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

	tenantID := content.TenantID
	if !h.ensureWorkspaceEditable(c, tenantID) {
		return
	}

	userID, _ := middleware.GetUserID(c)
	rev, err := h.bindContentWorkspaceRevision(c, content, userID)
	if err != nil {
		response.InternalError(c, "关联 workspace revision 失败: "+err.Error())
		return
	}
	if rev != nil && h.workspaceSvc != nil {
		if delErr := h.workspaceSvc.DeleteOverlayContent(c.Request.Context(), rev.ID, content.ID); delErr != nil {
			response.InternalError(c, "清理 workspace overlay 失败: "+delErr.Error())
			return
		}
	}
	if err := h.svc.Delete(content.ID); err != nil {
		response.InternalError(c, "删除内容失败")
		return
	}

	// Deleting any content that may have live output (published OR hidden/archived)
	// requires a rebuild so lists/taxonomy/sitemap stop referencing it and the
	// static file is removed. Base this on the tenant, not the just-changed status.
	if tenantID > 0 && h.buildPublisher != nil {
		var revisionID *uint64
		if rev != nil {
			revisionID = &rev.ID
		}
		h.publishWorkspaceBuild(c, tenantID, "content_delete", revisionID, build.WithFullRebuild())
	}

	response.Success(c, nil)
}

// RestoreContent handles POST /admin/contents/:id/restore.
// Required role: admin+.
func (h *ContentHandler) RestoreContent(c *gin.Context) {
	uuid := c.Param("id")
	content, err := h.svc.RestoreByUUID(uuid)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "内容不存在")
			return
		}
		response.InternalError(c, "恢复内容失败")
		return
	}
	if content.TenantID > 0 && h.buildPublisher != nil {
		h.publishWorkspaceBuild(c, content.TenantID, "content_restore", nil, build.WithFullRebuild())
	}
	response.Success(c, content)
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
	hadPublishedByTenant := map[uint64]bool{}
	userID, _ := middleware.GetUserID(c)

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
		editable, editableErr := h.workspaceEditableForTenant(c.Request.Context(), content.TenantID)
		if editableErr != nil {
			failed = append(failed, failedItem{ID: id, Error: "读取 workspace 能力失败"})
			continue
		}
		if !editable {
			failed = append(failed, failedItem{ID: id, Error: "当前导入站点为 site-locked，仅允许预览/构建/发布"})
			continue
		}
		if content.Status == "published" {
			hadPublishedByTenant[content.TenantID] = true
		}
		rev, err := h.bindContentWorkspaceRevision(c, content, userID)
		if err != nil {
			failed = append(failed, failedItem{ID: id, Error: "关联 workspace revision 失败"})
			continue
		}
		if rev != nil && h.workspaceSvc != nil {
			if delErr := h.workspaceSvc.DeleteOverlayContent(c.Request.Context(), rev.ID, content.ID); delErr != nil {
				failed = append(failed, failedItem{ID: id, Error: "清理 workspace overlay 失败"})
				continue
			}
		}
		if err := h.svc.Delete(content.ID); err != nil {
			failed = append(failed, failedItem{ID: id, Error: "删除失败"})
			continue
		}
		success++
	}

	if h.buildPublisher != nil && success > 0 {
		for tenantID, hadPublished := range hadPublishedByTenant {
			if !hadPublished {
				continue
			}
			rev, err := h.bindTenantWorkspaceRevision(c, tenantID, userID)
			if err != nil {
				response.InternalError(c, "关联 workspace revision 失败: "+err.Error())
				return
			}
			var revisionID *uint64
			if rev != nil {
				revisionID = &rev.ID
			}
			h.publishWorkspaceBuild(c, tenantID, "batch_delete", revisionID, build.WithFullRebuild())
		}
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
	if !h.ensureWorkspaceEditable(c, content.TenantID) {
		return
	}

	userID, _ := middleware.GetUserID(c)
	if err := h.svc.RollbackVersion(content, req.Version, userID); err != nil {
		if errors.Is(err, ErrVersionConflict) {
			response.Conflict(c, "内容已被其他会话修改，请刷新后重试")
			return
		}
		response.UnprocessableEntity(c, 42202, err.Error())
		return
	}

	rev, err := h.bindContentWorkspaceRevision(c, content, userID)
	if err != nil {
		response.InternalError(c, "关联 workspace revision 失败: "+err.Error())
		return
	}
	if rev != nil && h.workspaceSvc != nil && h.mdSvc != nil {
		if md, mdErr := h.mdSvc.GetMarkdown(c.Request.Context(), content.ID); mdErr == nil {
			if syncErr := h.workspaceSvc.SyncOverlayContent(c.Request.Context(), rev.ID, content.ID, md); syncErr != nil {
				response.InternalError(c, "回写 workspace overlay 失败: "+syncErr.Error())
				return
			}
		}
	}
	if content.Status == "published" {
		var revisionID *uint64
		if rev != nil {
			revisionID = &rev.ID
		}
		h.publishWorkspaceBuild(c, content.TenantID, "content_rollback", revisionID, build.WithFullRebuild())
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
	markdown := ""
	if h.mdSvc != nil {
		if md, mdErr := h.mdSvc.GetMarkdown(c.Request.Context(), content.ID); mdErr == nil {
			markdown = md
		}
	}

	resp := gin.H{
		"content":  content,
		"markdown": markdown,
	}

	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	if h.workspaceSvc != nil && h.buildPublisher != nil && content.TenantID > 0 {
		draftWorkspace, draftRevision, draftErr := h.workspaceSvc.CreateDraftRevisionForTenant(
			c.Request.Context(),
			content.TenantID,
			workspace.RevisionSourceEditor,
			&userID,
		)
		if draftErr != nil {
			response.InternalError(c, "创建预览 revision 失败: "+draftErr.Error())
			return
		}
		if draftWorkspace != nil && draftRevision != nil {
			jobID, buildErr := h.buildPublisher.PublishBuild(
				c.Request.Context(),
				content.TenantID,
				"preview",
				build.WithWorkspaceRevision(draftRevision.ID),
				build.WithBuildInputMode(build.BuildInputModeOverlay),
				build.WithFullRebuild(),
			)
			if buildErr != nil {
				response.InternalError(c, "触发预览构建失败: "+buildErr.Error())
				return
			}
			resp["workspace_id"] = draftWorkspace.ID
			resp["workspace_revision_id"] = draftRevision.ID
			resp["build_job_id"] = jobID
			resp["preview_status_url"] = "/api/v1/admin/workspace/revisions/" + strconv.FormatUint(draftRevision.ID, 10)
			resp["preview_url"] = "/api/v1/admin/workspace/revisions/" + strconv.FormatUint(draftRevision.ID, 10) + "/preview/"
		}
	}

	response.Success(c, resp)
}

func (h *ContentHandler) bindContentWorkspaceRevision(c *gin.Context, content *Content, editorID uint64) (*workspace.WorkspaceRevision, error) {
	if h.workspaceSvc == nil || content == nil || content.TenantID == 0 {
		return nil, nil
	}
	ws, rev, err := h.workspaceSvc.CreateDraftRevisionForTenant(
		c.Request.Context(),
		content.TenantID,
		workspace.RevisionSourceEditor,
		&editorID,
	)
	if err != nil {
		return nil, err
	}
	if ws == nil || rev == nil {
		return nil, nil
	}
	if err := h.db.Model(&Content{}).Where("id = ?", content.ID).Update("workspace_revision_id", rev.ID).Error; err != nil {
		return nil, err
	}
	content.WorkspaceRevisionID = &rev.ID
	return rev, nil
}

func (h *ContentHandler) respondVisualEditorProfile(c *gin.Context, content *Content) {
	markdown := ""
	if h.mdSvc != nil {
		if md, err := h.mdSvc.GetMarkdown(c.Request.Context(), content.ID); err == nil {
			markdown = md
		}
	}
	response.Success(c, BuildVisualEditorContentProfile(content, markdown))
}

func (h *ContentHandler) updateVisualEditorFrontMatterComponent(c *gin.Context, content *Content, userID uint64, componentID string, patch VisualEditorComponentPatchRequest) {
	updateReq, err := BuildVisualEditorUpdateRequest(content, componentID, patch.Fields)
	if err != nil {
		response.BadRequest(c, "组件更新参数无效: "+err.Error())
		return
	}
	if err := h.svc.Update(content, updateReq, userID); err != nil {
		response.InternalError(c, "保存组件失败: "+err.Error())
		return
	}
	rev, err := h.bindContentWorkspaceRevision(c, content, userID)
	if err != nil {
		response.InternalError(c, "关联 workspace revision 失败: "+err.Error())
		return
	}
	if rev != nil && h.workspaceSvc != nil && h.mdSvc != nil {
		if markdown, mdErr := h.mdSvc.GetMarkdown(c.Request.Context(), content.ID); mdErr == nil {
			if syncErr := h.workspaceSvc.SyncOverlayContent(c.Request.Context(), rev.ID, content.ID, markdown); syncErr != nil {
				response.InternalError(c, "回写 workspace overlay 失败: "+syncErr.Error())
				return
			}
		}
	}
	if content.Status == "published" {
		var revisionID *uint64
		if rev != nil {
			revisionID = &rev.ID
		}
		h.publishWorkspaceBuild(c, content.TenantID, "visual_editor_component_save", revisionID, build.WithFullRebuild())
	}
	h.respondVisualEditorProfile(c, content)
}

func (h *ContentHandler) updateVisualEditorMarkdownComponent(c *gin.Context, content *Content, userID uint64, patch VisualEditorComponentPatchRequest) {
	if h.mdSvc == nil {
		response.InternalError(c, "Markdown 服务未启用")
		return
	}
	markdown := ""
	if current, mdErr := h.mdSvc.GetMarkdown(c.Request.Context(), content.ID); mdErr == nil {
		markdown = current
	}
	if nextMarkdown, handled, opErr := ApplyVisualEditorBlockOperation("article_blocks", markdown, patch.Fields); opErr != nil {
		response.BadRequest(c, "组件更新参数无效: "+opErr.Error())
		return
	} else if handled {
		markdown = nextMarkdown
	} else {
		nextMarkdown, _, err := ExtractVisualEditorMarkdown("article_blocks", patch.Fields)
		if err != nil {
			response.BadRequest(c, "组件更新参数无效: "+err.Error())
			return
		}
		markdown = nextMarkdown
	}
	if err := h.mdSvc.SaveMarkdown(c.Request.Context(), content.ID, userID, markdown, patch.AutoSave); err != nil {
		if errors.Is(err, block.ErrVersionConflict) {
			response.Conflict(c, "内容已在其他会话被修改，请刷新后重试")
			return
		}
		response.InternalError(c, "保存组件失败")
		return
	}
	if !patch.AutoSave {
		rev, err := h.bindContentWorkspaceRevision(c, content, userID)
		if err != nil {
			response.InternalError(c, "关联 workspace revision 失败: "+err.Error())
			return
		}
		if rev != nil && h.workspaceSvc != nil {
			if syncErr := h.workspaceSvc.SyncOverlayContent(c.Request.Context(), rev.ID, content.ID, markdown); syncErr != nil {
				response.InternalError(c, "回写 workspace overlay 失败: "+syncErr.Error())
				return
			}
		}
		if content.Status == "published" {
			var revisionID *uint64
			if rev != nil {
				revisionID = &rev.ID
			}
			h.publishWorkspaceBuild(c, content.TenantID, "visual_editor_markdown_save", revisionID, build.WithFullRebuild())
		}
	}
	h.respondVisualEditorProfile(c, content)
}

func (h *ContentHandler) bindTenantWorkspaceRevision(c *gin.Context, tenantID, editorID uint64) (*workspace.WorkspaceRevision, error) {
	if h.workspaceSvc == nil || tenantID == 0 {
		return nil, nil
	}
	_, rev, err := h.workspaceSvc.CreateDraftRevisionForTenant(
		c.Request.Context(),
		tenantID,
		workspace.RevisionSourceEditor,
		&editorID,
	)
	if err != nil {
		return nil, err
	}
	return rev, nil
}

func (h *ContentHandler) publishWorkspaceBuild(c *gin.Context, tenantID uint64, reason string, revisionID *uint64, opts ...build.BuildOption) {
	if h.buildPublisher == nil || tenantID == 0 {
		return
	}
	if revisionID != nil && *revisionID > 0 {
		opts = append(opts,
			build.WithWorkspaceRevision(*revisionID),
			build.WithBuildInputMode(build.BuildInputModeOverlay),
			build.WithFullRebuild(),
		)
	}
	if _, err := h.buildPublisher.PublishBuild(c.Request.Context(), tenantID, reason, opts...); err != nil {
		// Don't let a failed enqueue read as a successful publish (report 12 §P1).
		log.Printf("[content] build enqueue failed: tenant=%d reason=%s err=%v", tenantID, reason, err)
		c.Set("build_enqueue_failed", true)
	}
}

// buildQueued reports whether the rebuild for this request enqueued successfully.
// Callers surface it so a stale live site is never reported as a clean success.
func buildQueued(c *gin.Context) bool {
	failed, _ := c.Get("build_enqueue_failed")
	b, _ := failed.(bool)
	return !b
}

func (h *ContentHandler) ensureWorkspaceEditable(c *gin.Context, tenantID uint64) bool {
	editable, err := h.workspaceEditableForTenant(c.Request.Context(), tenantID)
	if err != nil {
		response.InternalError(c, "读取 workspace 能力失败")
		return false
	}
	if !editable {
		response.Forbidden(c, "当前导入站点为 site-locked workspace，仅允许预览、构建和发布")
		return false
	}
	return true
}

func (h *ContentHandler) workspaceEditableForTenant(ctx context.Context, tenantID uint64) (bool, error) {
	if h.workspaceSvc == nil || tenantID == 0 {
		return true, nil
	}
	profile, err := h.workspaceSvc.LoadWorkspaceCapabilityProfile(ctx, tenantID)
	if err != nil {
		return false, err
	}
	return profile == nil || profile.AllowsPlatformContentEditing(), nil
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
	contentKind := c.Query("kind")
	categorySlug := c.Query("category")
	tagSlug := c.Query("tag")

	// Get tenant_id from middleware (0 = show all/main site)
	tenantID, _ := c.Get("tenant_id")
	tid, _ := tenantID.(uint64)

	contents, total, err := h.svc.ListPublished(PublishedContentListParams{
		Page:         page,
		PerPage:      perPage,
		Type:         contentType,
		ContentKind:  contentKind,
		TenantID:     tid,
		CategorySlug: categorySlug,
		TagSlug:      tagSlug,
	})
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

	// Only publicly-visible content (published, not hidden, in schedule window,
	// not expired) is accessible publicly. Unify with the static builder.
	if !contentpolicy.Visible(content.Status, content.Visibility, content.DeletedAt.Valid, content.ScheduledAt, content.ExpiredAt, time.Now()) {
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

	// Do not reveal the existence of draft/hidden/scheduled/expired content through
	// the dynamic-block endpoint.
	if !contentpolicy.Visible(content.Status, content.Visibility, content.DeletedAt.Valid, content.ScheduledAt, content.ExpiredAt, time.Now()) {
		response.NotFound(c, "内容不存在")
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
		adminContents.GET("/:id/visual-editor", middleware.RequireRole("author"), h.GetVisualEditorProfile)
		adminContents.PUT("/:id/visual-editor/components/:component", middleware.RequireRole("author"), h.UpdateVisualEditorComponent)
		adminContents.PUT("/:id", middleware.RequireRole("author"), h.UpdateContent)
		adminContents.PUT("/:id/status", middleware.RequireRole("editor"), h.UpdateContentStatus)
		adminContents.DELETE("/:id", middleware.RequireRole("admin"), h.DeleteContent)
		adminContents.POST("/:id/restore", middleware.RequireRole("admin"), h.RestoreContent)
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
