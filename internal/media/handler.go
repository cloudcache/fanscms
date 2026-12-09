package media

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"cms/internal/tenant"
	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
)

// MediaHandler holds HTTP handlers for media endpoints.
type MediaHandler struct {
	svc       *MediaService
	tenantSvc *tenant.Service
}

// NewMediaHandler creates a new MediaHandler.
func NewMediaHandler(svc *MediaService, tenantSvc *tenant.Service) *MediaHandler {
	return &MediaHandler{svc: svc, tenantSvc: tenantSvc}
}

// RegisterRoutes registers media routes.
// authGroup should already have Auth middleware applied.
// publicGroup is for unauthenticated file serving with optional auth.
func (h *MediaHandler) RegisterRoutes(authGroup *gin.RouterGroup, publicGroup *gin.RouterGroup) {
	// Authenticated routes (author+).
	authGroup.POST("/media", h.UploadMedia)
	authGroup.GET("/media", h.ListMedia)
	authGroup.POST("/media/batch/delete", middleware.RequireRole("admin"), h.BatchDeleteMedia)
	authGroup.GET("/media/:id", h.GetMedia)
	authGroup.DELETE("/media/:id", h.DeleteMedia)

	// Public route with optional auth for access control.
	publicGroup.GET("/media/:id/file", h.ServeMediaFile)
}

// hardUploadLimitBytes is an absolute server-side cap applied before multipart
// parsing. The per-plan limit is still enforced after parsing (see MediaService.
// Upload); this only prevents an unbounded body from filling memory/disk before
// we ever get to that check. Override with CMS_MAX_UPLOAD_BYTES.
const defaultHardUploadLimitBytes int64 = 1 << 30 // 1 GiB

func hardUploadLimitBytes() int64 {
	if v := strings.TrimSpace(os.Getenv("CMS_MAX_UPLOAD_BYTES")); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			return n
		}
	}
	return defaultHardUploadLimitBytes
}

// UploadMedia handles POST /media.
// Accepts multipart/form-data with fields: file, alt_text, access_level.
func (h *MediaHandler) UploadMedia(c *gin.Context) {
	uploaderID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "user not authenticated")
		return
	}
	tenantID, ok := h.resolveTenantIDForWrite(c, uploaderID)
	if !ok {
		response.BadRequest(c, "无法解析租户信息")
		return
	}

	// Cap the raw body before parsing so a huge upload is rejected without being
	// spooled to memory/temp disk in full.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, hardUploadLimitBytes())
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		if strings.Contains(err.Error(), "request body too large") {
			response.Error(c, http.StatusRequestEntityTooLarge, 41301, "文件过大，超过服务器上传限制")
			return
		}
		response.BadRequest(c, "file is required")
		return
	}
	defer file.Close()

	altText := c.PostForm("alt_text")
	accessLevel := c.PostForm("access_level")

	m, err := h.svc.Upload(c.Request.Context(), tenantID, uploaderID, file, header, altText, accessLevel)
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

	tenantID, ok := h.resolveTenantIDForRead(c)
	if !ok {
		response.BadRequest(c, "无法解析租户信息")
		return
	}

	params := ListParams{
		TenantID: tenantID,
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
	tenantID, ok := h.resolveTenantIDForRead(c)
	if !ok {
		response.BadRequest(c, "无法解析租户信息")
		return
	}
	m, err := h.svc.GetByUUID(c.Request.Context(), c.Param("id"), tenantID)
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
	tenantID, ok := h.resolveTenantIDForRead(c)
	if !ok {
		response.BadRequest(c, "无法解析租户信息")
		return
	}

	err := h.svc.Delete(c.Request.Context(), c.Param("id"), userID, userRole, tenantID)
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
	tenantID, _ := tenant.GetTenantID(c)

	storagePath, mimeType, err := h.svc.GetFileAccess(c.Request.Context(), c.Param("id"), userID, userRole, tenantID)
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

	fullPath := filepath.Join(h.svc.storage.BasePath, storagePath)
	if !mediaPathUnder(h.svc.storage.BasePath, fullPath) {
		response.NotFound(c, "media not found")
		return
	}
	file, err := os.Open(fullPath)
	if err != nil {
		response.InternalError(c, "failed to read file")
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		response.InternalError(c, "failed to stat file")
		return
	}

	c.Header("Content-Type", mimeType)
	// Uploaded SVGs are user content. Served inline on the API origin they can carry
	// script; neutralize that with a no-script CSP and disable MIME sniffing. All
	// downloads also get nosniff so a mislabelled file cannot be reinterpreted.
	c.Header("X-Content-Type-Options", "nosniff")
	if mimeType == "image/svg+xml" {
		c.Header("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:")
	}
	http.ServeContent(c.Writer, c.Request, filepath.Base(storagePath), info.ModTime(), file)
}

func (h *MediaHandler) resolveTenantIDForRead(c *gin.Context) (uint64, bool) {
	uid, _ := middleware.GetUserID(c)
	if tid, present, valid := h.explicitTenant(c, uid); present {
		if !valid {
			return 0, false
		}
		return tid, true
	}
	if middleware.HasMinRole(middleware.GetRole(c), "admin") {
		if id, err := parseTenantIDQuery(c); err == nil {
			return id, true
		}
		return 0, true
	}
	return h.resolveTenantIDForWrite(c, 0)
}

func (h *MediaHandler) resolveTenantIDForWrite(c *gin.Context, userID uint64) (uint64, bool) {
	if tid, ok := tenant.GetTenantID(c); ok && tid > 0 {
		return tid, true
	}
	if userID == 0 {
		var ok bool
		userID, ok = middleware.GetUserID(c)
		if !ok {
			return 0, false
		}
	}
	// Active-site selection for collaborators: honor X-Tenant-ID only when the
	// caller owns the tenant, is an active member, or is a platform admin. An
	// invalid explicit tenant is rejected instead of silently falling back to the
	// user's own tenant (which would upload into the wrong site).
	if tid, present, valid := h.explicitTenant(c, userID); present {
		if !valid {
			return 0, false
		}
		return tid, true
	}
	if h.tenantSvc == nil {
		return 0, false
	}
	t, err := h.tenantSvc.GetByCreatorID(c.Request.Context(), userID)
	if err != nil {
		return 0, false
	}
	return t.ID, true
}

// explicitTenant resolves X-Tenant-ID with an ownership/membership check.
// Returns (tenantID, headerPresent, valid).
func (h *MediaHandler) explicitTenant(c *gin.Context, userID uint64) (uint64, bool, bool) {
	raw := strings.TrimSpace(c.GetHeader("X-Tenant-ID"))
	if raw == "" {
		return 0, false, false
	}
	tid, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || tid == 0 || h.svc == nil || h.svc.db == nil {
		return 0, true, false
	}
	// Platform admins may operate on any tenant.
	if middleware.HasMinRole(middleware.GetRole(c), "admin") {
		return tid, true, true
	}
	if userID == 0 {
		return 0, true, false
	}
	var n int64
	if err := h.svc.db.Raw(
		`SELECT COUNT(*) FROM tenants WHERE id = ? AND creator_id = ? AND deleted_at IS NULL`,
		tid, userID,
	).Scan(&n).Error; err == nil && n > 0 {
		return tid, true, true
	}
	if err := h.svc.db.Raw(
		`SELECT COUNT(*) FROM tenant_members WHERE tenant_id = ? AND user_id = ? AND status = 'active'`,
		tid, userID,
	).Scan(&n).Error; err == nil && n > 0 {
		return tid, true, true
	}
	return 0, true, false
}

func parseTenantIDQuery(c *gin.Context) (uint64, error) {
	if v := c.Query("tenant_id"); v != "" {
		id, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			return 0, err
		}
		return id, nil
	}
	return 0, nil
}

// BatchDeleteMedia handles POST /media/batch/delete [admin].
// Accepts { "ids": []string } (UUIDs) and deletes each media item.
// Returns { "total": N, "success": N, "failed": [{id, error}] }.
func (h *MediaHandler) BatchDeleteMedia(c *gin.Context) {
	var req struct {
		IDs []string `json:"ids" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body: ids is required")
		return
	}
	if len(req.IDs) == 0 {
		response.BadRequest(c, "ids must not be empty")
		return
	}
	if len(req.IDs) > 200 {
		response.BadRequest(c, "ids must not exceed 200")
		return
	}

	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "user not authenticated")
		return
	}
	userRole := middleware.GetRole(c)
	tenantID, _ := h.resolveTenantIDForRead(c)

	type failedItem struct {
		ID    string `json:"id"`
		Error string `json:"error"`
	}

	var failed []failedItem
	successCount := 0

	for _, id := range req.IDs {
		if err := h.svc.Delete(c.Request.Context(), id, userID, userRole, tenantID); err != nil {
			failed = append(failed, failedItem{ID: id, Error: err.Error()})
		} else {
			successCount++
		}
	}

	response.Success(c, gin.H{
		"total":   len(req.IDs),
		"success": successCount,
		"failed":  failed,
	})
}

// isUploadValidationError checks if the error is a user-visible upload validation error
// (unsupported type, or file-too-large). These are returned as 422; everything else is 500.
func isUploadValidationError(err error) bool {
	msg := err.Error()
	return strings.HasPrefix(msg, "unsupported") ||
		strings.HasPrefix(msg, "image") ||
		strings.HasPrefix(msg, "video") ||
		strings.HasPrefix(msg, "file exceeds")
}

// mediaPathUnder reports whether target resolves inside the storage base path.
func mediaPathUnder(base, target string) bool {
	absBase, err := filepath.Abs(base)
	if err != nil {
		return false
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
