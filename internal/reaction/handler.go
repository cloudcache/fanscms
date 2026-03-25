package reaction

import (
	"net/http"

	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
)

// ReactionHandler holds HTTP handlers for reaction endpoints.
type ReactionHandler struct {
	svc *ReactionService
}

// NewReactionHandler creates a new ReactionHandler.
func NewReactionHandler(svc *ReactionService) *ReactionHandler {
	return &ReactionHandler{svc: svc}
}

// RegisterRoutes registers reaction routes on the given router group.
// Assumes auth middleware is already applied to the group.
func (h *ReactionHandler) RegisterRoutes(rg *gin.RouterGroup) {
	rg.POST("/contents/:slug/reactions", h.ToggleReaction)
	rg.DELETE("/contents/:slug/reactions", h.CancelReaction)
	rg.GET("/contents/:slug/reactions/me", h.GetMyReaction)
}

// ToggleReaction handles POST /contents/:slug/reactions.
func (h *ReactionHandler) ToggleReaction(c *gin.Context) {
	slug := c.Param("slug")

	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "需要登录")
		return
	}

	contentID, err := h.svc.GetContentIDBySlug(slug)
	if err != nil {
		response.NotFound(c, "内容不存在")
		return
	}

	var req ToggleReactionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}

	reaction, cancelled, err := h.svc.ToggleReaction(contentID, userID, req.Type)
	if err != nil {
		response.InternalError(c, "操作失败")
		return
	}

	if cancelled {
		response.Success(c, gin.H{"cancelled": true})
		return
	}

	c.JSON(http.StatusOK, response.Response{
		Code:    0,
		Message: "success",
		Data:    reaction,
	})
}

// CancelReaction handles DELETE /contents/:slug/reactions.
func (h *ReactionHandler) CancelReaction(c *gin.Context) {
	slug := c.Param("slug")

	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "需要登录")
		return
	}

	contentID, err := h.svc.GetContentIDBySlug(slug)
	if err != nil {
		response.NotFound(c, "内容不存在")
		return
	}

	if err := h.svc.CancelReaction(contentID, userID); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	response.Success(c, nil)
}

// GetMyReaction handles GET /contents/:slug/reactions/me.
func (h *ReactionHandler) GetMyReaction(c *gin.Context) {
	slug := c.Param("slug")

	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "需要登录")
		return
	}

	contentID, err := h.svc.GetContentIDBySlug(slug)
	if err != nil {
		response.NotFound(c, "内容不存在")
		return
	}

	reaction, err := h.svc.GetMyReaction(contentID, userID)
	if err != nil {
		response.InternalError(c, "获取反应失败")
		return
	}

	if reaction == nil {
		response.Success(c, gin.H{"reaction": nil})
		return
	}

	response.Success(c, reaction)
}
