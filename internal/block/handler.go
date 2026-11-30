package block

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"cms/internal/workspace"
	"cms/pkg/mdrender"
	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
)

// SaveMarkdownRequest is the request body for saving markdown content.
type SaveMarkdownRequest struct {
	Content  string `json:"content" binding:"required"`
	AutoSave bool   `json:"auto_save"`
}

// MarkdownHandler holds HTTP handlers for markdown endpoints.
type MarkdownHandler struct {
	svc          *MarkdownService
	publishBuild func(ctx context.Context, tenantID uint64, reason string, contentIDs []uint64, revisionID *uint64)
	workspaceSvc *workspace.Service
}

// NewMarkdownHandler creates a new MarkdownHandler.
func NewMarkdownHandler(svc *MarkdownService, publishBuild func(context.Context, uint64, string, []uint64, *uint64), workspaceSvc *workspace.Service) *MarkdownHandler {
	return &MarkdownHandler{svc: svc, publishBuild: publishBuild, workspaceSvc: workspaceSvc}
}

// resolveContentID converts an ID string (numeric or UUID) to numeric content ID.
func (h *MarkdownHandler) resolveContentID(idStr string) (uint64, error) {
	// Try numeric ID first.
	if id, err := strconv.ParseUint(idStr, 10, 64); err == nil {
		return id, nil
	}
	// Fall back to UUID lookup.
	var contentID uint64
	err := h.svc.db.Table("contents").Where("uuid = ?", idStr).Pluck("id", &contentID).Error
	if err != nil || contentID == 0 {
		return 0, fmt.Errorf("content not found")
	}
	return contentID, nil
}

// RegisterRoutes registers markdown routes on the given router groups.
// admin routes are expected to be behind Auth and RequireRole("author") middleware.
// pub routes are for public (possibly unauthenticated) access.
func (h *MarkdownHandler) RegisterRoutes(admin *gin.RouterGroup, pub *gin.RouterGroup) {
	// Shared adminGroup enforces auth only; markdown editing is content authoring → author+.
	g := admin.Group("")
	g.Use(middleware.RequireRole("author"))
	g.GET("/contents/:id/markdown", h.GetMarkdown)
	g.PUT("/contents/:id/markdown", h.SaveMarkdown)
	g.POST("/contents/:id/markdown/upload-image", middleware.LimitUploadBody(), h.UploadImage)

	if pub != nil {
		pub.GET("/contents/:slug/markdown", h.GetPublicMarkdown)
	}
}

// GetMarkdown handles GET /admin/contents/:id/markdown.
// It reads the raw markdown file for the content and returns it.
func (h *MarkdownHandler) GetMarkdown(c *gin.Context) {
	contentID, err := h.resolveContentID(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid content id")
		return
	}
	if !h.authorizeContentAccess(c, contentID) {
		return
	}

	md, err := h.svc.GetMarkdown(c.Request.Context(), contentID)
	if err != nil {
		if err.Error() == "content not found" {
			response.NotFound(c, "content not found")
			return
		}
		response.InternalError(c, "failed to get markdown")
		return
	}

	response.Success(c, gin.H{"content": md})
}

// SaveMarkdown handles PUT /admin/contents/:id/markdown.
// It overwrites the markdown file, updates content_hash, and optionally tracks a version.
func (h *MarkdownHandler) SaveMarkdown(c *gin.Context) {
	contentID, err := h.resolveContentID(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid content id")
		return
	}
	if !h.authorizeContentAccess(c, contentID) {
		return
	}

	var req SaveMarkdownRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body: "+err.Error())
		return
	}

	editorID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "user not authenticated")
		return
	}
	if !h.ensureWorkspaceEditable(c, contentID) {
		return
	}

	if err := h.svc.SaveMarkdown(c.Request.Context(), contentID, editorID, req.Content, req.AutoSave); err != nil {
		if err.Error() == "content not found" {
			response.NotFound(c, "content not found")
			return
		}
		if errors.Is(err, ErrVersionConflict) {
			response.Conflict(c, "内容已在其他会话被修改，请刷新后重试")
			return
		}
		response.InternalError(c, "failed to save markdown")
		return
	}
	// Autosave must NOT create/move a workspace revision: moving a published
	// article onto a pending draft revision detaches it from the active revision
	// and makes later full rebuilds fail or drop the article. Only an explicit
	// save binds a revision and publishes.
	if !req.AutoSave {
		rev, err := h.bindContentWorkspaceRevision(c, contentID, editorID)
		if err != nil {
			response.InternalError(c, "failed to bind workspace revision")
			return
		}
		if rev != nil && h.workspaceSvc != nil {
			if syncErr := h.workspaceSvc.SyncOverlayContent(c.Request.Context(), rev.ID, contentID, req.Content); syncErr != nil {
				response.InternalError(c, "failed to sync workspace overlay")
				return
			}
		}
		if h.publishBuild != nil {
			var row struct {
				TenantID uint64 `gorm:"column:tenant_id"`
				Status   string `gorm:"column:status"`
			}
			if qerr := h.svc.db.Table("contents").Select("tenant_id, status").Where("id = ?", contentID).Scan(&row).Error; qerr == nil {
				if row.TenantID > 0 && row.Status == "published" {
					var revisionID *uint64
					if rev != nil {
						revisionID = &rev.ID
					}
					h.publishBuild(c.Request.Context(), row.TenantID, "markdown_save", nil, revisionID)
				}
			}
		}
	}

	response.Success(c, nil)
}

// UploadImage handles POST /admin/contents/:id/markdown/upload-image.
// It accepts a multipart form upload with the field name "file".
func (h *MarkdownHandler) UploadImage(c *gin.Context) {
	contentID, err := h.resolveContentID(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid content id")
		return
	}
	if !h.authorizeContentAccess(c, contentID) {
		return
	}

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.BadRequest(c, "file is required")
		return
	}
	defer file.Close()
	if !h.ensureWorkspaceEditable(c, contentID) {
		return
	}

	url, err := h.svc.UploadImage(c.Request.Context(), contentID, file, header)
	if err != nil {
		msg := err.Error()
		if strings.HasPrefix(msg, "unsupported image type") ||
			strings.HasPrefix(msg, "image exceeds") {
			response.UnprocessableEntity(c, 42205, msg)
			return
		}
		response.InternalError(c, "failed to upload image")
		return
	}

	c.JSON(http.StatusCreated, response.Response{
		Code:    0,
		Message: "success",
		Data: gin.H{
			"url": url,
		},
	})
}

// GetPublicMarkdown handles GET /contents/:slug/markdown.
// It returns markdown filtered by the requesting user's subscription access level.
func (h *MarkdownHandler) GetPublicMarkdown(c *gin.Context) {
	slug := c.Param("slug")
	if slug == "" {
		response.BadRequest(c, "slug is required")
		return
	}

	// Only published content is publicly readable. Scope to the active tenant when
	// one is resolved (slug is unique per tenant, not globally); on the platform
	// domain fall back to any published tenant, mirroring PublicGetContent.
	q := h.svc.db.Where("slug = ? AND status = ? AND deleted_at IS NULL", slug, "published")
	if v, ok := c.Get("tenant_id"); ok {
		if tid, _ := v.(uint64); tid > 0 {
			q = q.Where("tenant_id = ?", tid)
		}
	}
	var content Content
	if err := q.Select("id").First(&content).Error; err != nil {
		response.NotFound(c, "content not found")
		return
	}
	// Enforce page-level visibility/schedule/expiry so this endpoint cannot be
	// used to bypass the paywall (block tags alone are not access control).
	if !h.enforcePublicAccess(c, content.ID, 0) {
		return
	}

	// Build UserAccessInfo from request context.
	// These values would typically be set by auth middleware; defaults to anonymous.
	userAccess := &UserAccessInfo{}
	if _, ok := middleware.GetUserID(c); ok {
		userAccess.IsLoggedIn = true
		// Subscription details would be populated from middleware or a lookup.
		// For now, read from custom headers or context values set by upstream middleware.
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

	filtered, err := h.svc.GetFilteredContent(c.Request.Context(), content.ID, userAccess)
	if err != nil {
		response.InternalError(c, "failed to get content")
		return
	}

	response.Success(c, gin.H{"content": mdrender.ExpandPlatformShortcodes(filtered)})
}

func (h *MarkdownHandler) bindContentWorkspaceRevision(c *gin.Context, contentID, editorID uint64) (*workspace.WorkspaceRevision, error) {
	if h.workspaceSvc == nil || h.svc == nil || h.svc.db == nil || contentID == 0 {
		return nil, nil
	}
	var row struct {
		TenantID uint64 `gorm:"column:tenant_id"`
	}
	if err := h.svc.db.Table("contents").Select("tenant_id").Where("id = ?", contentID).Scan(&row).Error; err != nil {
		return nil, err
	}
	if row.TenantID == 0 {
		return nil, nil
	}
	_, rev, err := h.workspaceSvc.CreateDraftRevisionForTenant(
		c.Request.Context(),
		row.TenantID,
		workspace.RevisionSourceEditor,
		&editorID,
	)
	if err != nil || rev == nil {
		return nil, err
	}
	if err := h.svc.db.Table("contents").Where("id = ?", contentID).Update("workspace_revision_id", rev.ID).Error; err != nil {
		return nil, err
	}
	return rev, nil
}

func (h *MarkdownHandler) ensureWorkspaceEditable(c *gin.Context, contentID uint64) bool {
	if h.workspaceSvc == nil || h.svc == nil || h.svc.db == nil || contentID == 0 {
		return true
	}
	var row struct {
		TenantID uint64 `gorm:"column:tenant_id"`
	}
	if err := h.svc.db.Table("contents").Select("tenant_id").Where("id = ?", contentID).Scan(&row).Error; err != nil {
		response.InternalError(c, "读取 workspace 能力失败")
		return false
	}
	if row.TenantID == 0 {
		return true
	}
	profile, err := h.workspaceSvc.LoadWorkspaceCapabilityProfile(c.Request.Context(), row.TenantID)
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
