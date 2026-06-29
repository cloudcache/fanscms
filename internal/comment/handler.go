package comment

import (
	"net/http"
	"strconv"

	"cms/internal/tenant"
	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
)

// CommentHandler holds HTTP handlers for comment endpoints.
type CommentHandler struct {
	svc *CommentService
}

// NewCommentHandler creates a new CommentHandler.
func NewCommentHandler(svc *CommentService) *CommentHandler {
	return &CommentHandler{svc: svc}
}

// csvc returns the comment service bound to the request context, so the
// tenant-isolation plugin scopes queries to the request's tenant.
func (h *CommentHandler) csvc(c *gin.Context) *CommentService {
	return h.svc.WithContext(c.Request.Context())
}

// RegisterPublicRoutes registers public comment routes.
func (h *CommentHandler) RegisterPublicRoutes(rg *gin.RouterGroup) {
	rg.GET("/contents/:slug/comments", h.ListPublicComments)
	rg.POST("/contents/:slug/comments", h.CreateComment)
}

// RegisterAdminRoutes registers admin comment routes.
// Assumes auth and role middleware are already applied to the group.
func (h *CommentHandler) RegisterAdminRoutes(rg *gin.RouterGroup) {
	// Shared adminGroup enforces auth only; require editor+ for comment moderation.
	g := rg.Group("")
	g.Use(middleware.RequireRole("editor"))
	g.GET("/comments", h.ListAdminComments)
	g.PUT("/comments/batch/status", h.BatchUpdateCommentStatus)
	g.POST("/comments/batch/delete", h.BatchDeleteComment)
	g.PUT("/comments/:id/status", h.UpdateCommentStatus)
	g.DELETE("/comments/:id", h.DeleteComment)
}

// ListPublicComments handles GET /contents/:slug/comments.
func (h *CommentHandler) ListPublicComments(c *gin.Context) {
	slug := c.Param("slug")

	contentID, err := h.csvc(c).GetContentIDBySlug(slug)
	if err != nil {
		response.NotFound(c, "内容不存在")
		return
	}

	comments, err := h.csvc(c).ListPublicComments(contentID)
	if err != nil {
		response.InternalError(c, "获取评论列表失败")
		return
	}

	response.Success(c, comments)
}

// CreateComment handles POST /contents/:slug/comments.
func (h *CommentHandler) CreateComment(c *gin.Context) {
	slug := c.Param("slug")

	contentID, err := h.csvc(c).GetContentIDBySlug(slug)
	if err != nil {
		response.NotFound(c, "内容不存在")
		return
	}

	var req CreateCommentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}

	// Try to get authenticated user ID; nil for guests
	var userID *uint64
	if uid, ok := middleware.GetUserID(c); ok {
		userID = &uid
	}

	ipAddress := c.ClientIP()

	tenantID, _ := tenant.GetTenantID(c)
	comment, err := h.csvc(c).CreateComment(contentID, tenantID, userID, &req, ipAddress)
	if err != nil {
		response.InternalError(c, "创建评论失败")
		return
	}

	c.JSON(http.StatusCreated, response.Response{
		Code:    0,
		Message: "success",
		Data:    comment,
	})
}

// ListAdminComments handles GET /admin/comments.
func (h *CommentHandler) ListAdminComments(c *gin.Context) {
	var params CommentListParams
	if err := c.ShouldBindQuery(&params); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}

	comments, total, err := h.csvc(c).ListAdminComments(&params)
	if err != nil {
		response.InternalError(c, "获取评论列表失败")
		return
	}

	response.SuccessWithMeta(c, comments, &response.Meta{
		Page:    params.Page,
		PerPage: params.PerPage,
		Total:   total,
	})
}

// UpdateCommentStatus handles PUT /admin/comments/:id/status.
func (h *CommentHandler) UpdateCommentStatus(c *gin.Context) {
	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的评论ID")
		return
	}

	var req UpdateStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}

	if err := h.csvc(c).UpdateCommentStatus(id, req.Status); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	response.Success(c, nil)
}

// BatchUpdateCommentStatus handles PUT /admin/comments/batch/status.
func (h *CommentHandler) BatchUpdateCommentStatus(c *gin.Context) {
	var req BatchUpdateStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}
	if len(req.IDs) > 500 {
		response.BadRequest(c, "单次最多处理 500 条评论")
		return
	}

	type failedItem struct {
		ID    uint64 `json:"id"`
		Error string `json:"error"`
	}
	failed := make([]failedItem, 0)
	seen := make(map[uint64]struct{}, len(req.IDs))
	success := 0

	for _, id := range req.IDs {
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		if err := h.csvc(c).UpdateCommentStatus(id, req.Status); err != nil {
			failed = append(failed, failedItem{ID: id, Error: err.Error()})
			continue
		}
		success++
	}

	response.Success(c, gin.H{
		"total":   len(seen),
		"success": success,
		"failed":  failed,
	})
}

// DeleteComment handles DELETE /admin/comments/:id.
func (h *CommentHandler) DeleteComment(c *gin.Context) {
	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的评论ID")
		return
	}

	if err := h.csvc(c).DeleteComment(id); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	response.Success(c, nil)
}

// BatchDeleteComment handles POST /admin/comments/batch/delete.
func (h *CommentHandler) BatchDeleteComment(c *gin.Context) {
	var req BatchDeleteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}
	if len(req.IDs) > 500 {
		response.BadRequest(c, "单次最多处理 500 条评论")
		return
	}

	type failedItem struct {
		ID    uint64 `json:"id"`
		Error string `json:"error"`
	}
	failed := make([]failedItem, 0)
	seen := make(map[uint64]struct{}, len(req.IDs))
	success := 0

	for _, id := range req.IDs {
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		if err := h.csvc(c).DeleteComment(id); err != nil {
			failed = append(failed, failedItem{ID: id, Error: err.Error()})
			continue
		}
		success++
	}

	response.Success(c, gin.H{
		"total":   len(seen),
		"success": success,
		"failed":  failed,
	})
}
