package siteconfig

import (
	"errors"

	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
)

// Handler holds HTTP handlers for site configuration endpoints.
type Handler struct {
	svc *Service
}

// NewHandler creates a new siteconfig Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// RegisterRoutes registers site config routes on the admin router group.
// These endpoints require super_admin role.
func (h *Handler) RegisterRoutes(admin *gin.RouterGroup) {
	configs := admin.Group("/configs")
	configs.Use(middleware.RequireRole("super_admin"))
	{
		configs.GET("", h.ListConfigs)
		configs.PUT("/:key", h.UpdateConfig)
	}
}

// ListConfigs handles GET /admin/configs [super_admin].
func (h *Handler) ListConfigs(c *gin.Context) {
	configs, err := h.svc.List(c.Request.Context())
	if err != nil {
		response.InternalError(c, "获取配置列表失败")
		return
	}
	response.Success(c, configs)
}

// UpdateConfig handles PUT /admin/configs/:key [super_admin].
func (h *Handler) UpdateConfig(c *gin.Context) {
	key := c.Param("key")

	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	var req UpdateConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}

	cfg, err := h.svc.Update(c.Request.Context(), key, &req, userID)
	if err != nil {
		switch {
		case errors.Is(err, ErrConfigNotFound):
			response.NotFound(c, "配置项不存在")
		case errors.Is(err, ErrInvalidValue):
			response.BadRequest(c, err.Error())
		default:
			response.InternalError(c, "更新配置失败")
		}
		return
	}

	response.Success(c, cfg)
}
