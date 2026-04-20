package block

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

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
	svc *MarkdownService
}

// NewMarkdownHandler creates a new MarkdownHandler.
func NewMarkdownHandler(svc *MarkdownService) *MarkdownHandler {
	return &MarkdownHandler{svc: svc}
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
	admin.GET("/contents/:id/markdown", h.GetMarkdown)
	admin.PUT("/contents/:id/markdown", h.SaveMarkdown)
	admin.POST("/contents/:id/markdown/upload-image", h.UploadImage)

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

	if err := h.svc.SaveMarkdown(c.Request.Context(), contentID, editorID, req.Content, req.AutoSave); err != nil {
		if err.Error() == "content not found" {
			response.NotFound(c, "content not found")
			return
		}
		response.InternalError(c, "failed to save markdown")
		return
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

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.BadRequest(c, "file is required")
		return
	}
	defer file.Close()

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

	// Look up content by slug.
	var content Content
	if err := h.svc.db.Where("slug = ?", slug).Select("id").First(&content).Error; err != nil {
		response.NotFound(c, "content not found")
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

	response.Success(c, gin.H{"content": filtered})
}
