package memberhook

import (
	"context"
	"strconv"

	"cms/internal/tenant"
	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Handler exposes member webhook management endpoints.
type Handler struct {
	svc *Service
	db  *gorm.DB
}

func NewHandler(svc *Service, db *gorm.DB) *Handler { return &Handler{svc: svc, db: db} }

func (h *Handler) RegisterRoutes(creator *gin.RouterGroup) {
	// Webhook endpoints deliver member PII to arbitrary URLs and can be abused to
	// probe internal networks; restrict to owner/admin collaborators.
	adminOnly := middleware.RequireMemberRole("admin")
	creator.GET("/member-webhooks", adminOnly, h.List)
	creator.POST("/member-webhooks", adminOnly, h.Create)
	creator.PUT("/member-webhooks/:id", adminOnly, h.Update)
	creator.DELETE("/member-webhooks/:id", adminOnly, h.Delete)
	creator.POST("/member-webhooks/:id/test", adminOnly, h.Test)
	creator.GET("/member-webhook-deliveries", adminOnly, h.ListDeliveries)
	creator.POST("/member-webhook-deliveries/:id/retry", adminOnly, h.RetryDelivery)
}

func (h *Handler) tenantID(c *gin.Context) uint64 {
	if tid, ok := tenant.GetTenantID(c); ok && tid > 0 {
		return tid
	}
	uid, _ := middleware.GetUserID(c)
	if uid == 0 || h.db == nil {
		return 0
	}
	var tid uint64
	h.db.Raw("SELECT id FROM tenants WHERE creator_id = ? AND deleted_at IS NULL LIMIT 1", uid).Scan(&tid)
	return tid
}

func (h *Handler) List(c *gin.Context) {
	tid := h.tenantID(c)
	if tid == 0 {
		response.Forbidden(c, "请先开通站点")
		return
	}
	items, err := h.svc.List(tid)
	if err != nil {
		response.InternalError(c, "加载 webhook 失败")
		return
	}
	response.Success(c, items)
}

func (h *Handler) Create(c *gin.Context) {
	tid := h.tenantID(c)
	if tid == 0 {
		response.Forbidden(c, "请先开通站点")
		return
	}
	var req struct {
		URL    string   `json:"url" binding:"required"`
		Secret string   `json:"secret" binding:"required"`
		Events []string `json:"events"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数无效")
		return
	}
	w, err := h.svc.Create(tid, req.URL, req.Secret, req.Events)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, w)
}

func (h *Handler) Update(c *gin.Context) {
	tid := h.tenantID(c)
	if tid == 0 {
		response.Forbidden(c, "请先开通站点")
		return
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	var req struct {
		URL    string   `json:"url"`
		Secret string   `json:"secret"`
		Events []string `json:"events"`
		Active *bool    `json:"active"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数无效")
		return
	}
	w, err := h.svc.Update(tid, id, req.URL, req.Secret, req.Events, req.Active)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, w)
}

func (h *Handler) Delete(c *gin.Context) {
	tid := h.tenantID(c)
	if tid == 0 {
		response.Forbidden(c, "请先开通站点")
		return
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	if err := h.svc.Delete(tid, id); err != nil {
		response.InternalError(c, "删除 webhook 失败")
		return
	}
	response.Success(c, nil)
}

func (h *Handler) ListDeliveries(c *gin.Context) {
	tid := h.tenantID(c)
	if tid == 0 {
		response.Forbidden(c, "请先开通站点")
		return
	}
	webhookID, _ := strconv.ParseUint(c.Query("webhook_id"), 10, 64)
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	perPage, _ := strconv.Atoi(c.DefaultQuery("per_page", "20"))
	items, total, err := h.svc.ListDeliveries(tid, webhookID, c.Query("status"), page, perPage)
	if err != nil {
		response.InternalError(c, "加载投递记录失败")
		return
	}
	if items == nil {
		items = []MemberWebhookDeliveryView{}
	}
	response.Success(c, gin.H{"items": items, "total": total, "page": page, "per_page": perPage})
}

func (h *Handler) RetryDelivery(c *gin.Context) {
	tid := h.tenantID(c)
	if tid == 0 {
		response.Forbidden(c, "请先开通站点")
		return
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	if id == 0 {
		response.BadRequest(c, "无效的投递记录")
		return
	}
	if err := h.svc.RetryDelivery(tid, id); err != nil {
		response.InternalError(c, "重试失败")
		return
	}
	go func() { _, _ = h.svc.RetryPending(context.Background()) }()
	response.Success(c, gin.H{"message": "已重新排队"})
}

func (h *Handler) Test(c *gin.Context) {
	tid := h.tenantID(c)
	if tid == 0 {
		response.Forbidden(c, "请先开通站点")
		return
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	if err := h.svc.Test(c.Request.Context(), tid, id); err != nil {
		// Do not echo dial/DNS details (used as a network oracle).
		response.BadRequest(c, "测试发送失败，请检查 webhook 地址与网络")
		return
	}
	response.Success(c, gin.H{"message": "已发送测试事件"})
}
