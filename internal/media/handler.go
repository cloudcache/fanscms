package media

import (
	"net/http"
	"strconv"

	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
)

// MediaHandler holds HTTP handlers for media endpoints.
type MediaHandler struct {
	svc *MediaService
}

// NewMediaHandler creates a new MediaHandler.
func NewMediaHandler(svc *MediaService) *MediaHandler {
	return &MediaHandler{svc: svc}
}

// RegisterRoutes registers media routes.
// authGroup should already have Auth middleware applied.
// publicGroup is for unauthenticated file serving with optional auth.
func (h *MediaHandler) RegisterRoutes(authGroup *gin.RouterGroup, publicGroup *gin.RouterGroup) {
	// Authenticated routes (author+).
	authGroup.POST("/media", h.UploadMedia)
	authGroup.GET("/media", h.ListMedia)
	authGroup.GET("/media/:id", h.GetMedia)
	authGroup.DELETE("/media/:id", h.DeleteMedia)

	// Public route with optional auth for access control.
	publicGroup.GET("/media/:id/file", h.ServeMediaFile)
}

// UploadMedia handles POST /media.
// Accepts multipart/form-data with fields: file, alt_text, access_level.
func (h *MediaHandler) UploadMedia(c *gin.Context) {
	uploaderID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "user not authenticated")
		return
	}

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.BadRequest(c, "file is required")
		return
	}
	defer file.Close()

	altText := c.PostForm("alt_text")
	accessLevel := c.PostForm("access_level")

	m, err := h.svc.Upload(c.Request.Context(), uploaderID, file, header, altText, accessLevel)
	if err != nil {
		if isUploadValidationError(err) {
			response.UnprocessableEntity(c, 42206, err.Error())
			return
		}
		response.InternalError(c, "failed to upload media")
		return
	}

	c.JSON(http.StatusCreated, response.Response{
		Code:    0,
		Message: "success",
		Data:    m,
	})
}

// ListMedia handles GET /media.
// Query parameters: mime_type, keyword, page, per_page.
func (h *MediaHandler) ListMedia(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	perPage, _ := strconv.Atoi(c.DefaultQuery("per_page", "20"))

	params := ListParams{
		MimeType: c.Query("mime_type"),
		Keyword:  c.Query("keyword"),
		Page:     page,
		PerPage:  perPage,
	}

	items, total, err := h.svc.List(c.Request.Context(), params)
	if err != nil {
		response.InternalError(c, "failed to list media")
		return
	}

	response.SuccessWithMeta(c, items, &response.Meta{
		Page:    page,
		PerPage: perPage,
		Total:   total,
	})
}

// GetMedia handles GET /media/:id.
func (h *MediaHandler) GetMedia(c *gin.Context) {
	m, err := h.svc.GetByUUID(c.Request.Context(), c.Param("id"))
	if err != nil {
		response.NotFound(c, "media not found")
		return
	}

	response.Success(c, m)
}

// DeleteMedia handles DELETE /media/:id.
// Authors can delete their own media; admins can delete any.
func (h *MediaHandler) DeleteMedia(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "user not authenticated")
		return
	}
	userRole := middleware.GetRole(c)

	err := h.svc.Delete(c.Request.Context(), c.Param("id"), userID, userRole)
	if err != nil {
		switch err.Error() {
		case "media not found":
			response.NotFound(c, "media not found")
		case "forbidden: you can only delete your own media":
			response.Forbidden(c, err.Error())
		default:
			response.InternalError(c, "failed to delete media")
		}
		return
	}

	response.Success(c, nil)
}

// ServeMediaFile handles GET /media/:id/file.
// It checks access control and returns the file or a redirect to its public URL.
func (h *MediaHandler) ServeMediaFile(c *gin.Context) {
	userID, _ := middleware.GetUserID(c)
	userRole := middleware.GetRole(c)

	storagePath, mimeType, err := h.svc.GetFileAccess(c.Request.Context(), c.Param("id"), userID, userRole)
	if err != nil {
		switch err.Error() {
		case "media not found":
			response.NotFound(c, "media not found")
		case "authentication required":
			response.Unauthorized(c, "authentication required to access this file")
		default:
			response.Forbidden(c, "access denied")
		}
		return
	}

	data, err := h.svc.storage.Read(storagePath)
	if err != nil {
		response.InternalError(c, "failed to read file")
		return
	}

	c.Data(http.StatusOK, mimeType, data)
}

// isUploadValidationError checks if the error is from upload validation.
func isUploadValidationError(err error) bool {
	msg := err.Error()
	return len(msg) > 11 && (msg[:11] == "unsupported" || msg[:5] == "image" || msg[:5] == "video")
}
