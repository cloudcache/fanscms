package audit

import (
	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
)

// Handler holds HTTP handlers for audit endpoints.
type Handler struct {
	svc *Service
}

// NewHandler creates a new audit Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// RegisterRoutes registers audit-related routes on the admin router group.
func (h *Handler) RegisterRoutes(admin *gin.RouterGroup) {
	admin.GET("/audit-logs", middleware.RequireRole("admin"), h.ListAuditLogs)
}

// ListAuditLogs handles GET /admin/audit-logs [admin+].
func (h *Handler) ListAuditLogs(c *gin.Context) {
	var params ListParams
	if err := c.ShouldBindQuery(&params); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}

	logs, total, err := h.svc.List(c.Request.Context(), params)
	if err != nil {
		response.InternalError(c, "查询审计日志失败")
		return
	}

	response.SuccessWithMeta(c, logs, &response.Meta{
		Page:    params.Page,
		PerPage: params.PerPage,
		Total:   total,
	})
}
