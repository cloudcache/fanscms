package memberhook

import (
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
	creator.GET("/member-webhooks", h.List)
	creator.POST("/member-webhooks", h.Create)
	creator.PUT("/member-webhooks/:id", h.Update)
	creator.DELETE("/member-webhooks/:id", h.Delete)
	creator.POST("/member-webhooks/:id/test", h.Test)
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

func (h *Handler) Test(c *gin.Context) {
	tid := h.tenantID(c)
	if tid == 0 {
		response.Forbidden(c, "请先开通站点")
		return
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	if err := h.svc.Test(c.Request.Context(), tid, id); err != nil {
		response.BadRequest(c, "测试发送失败: "+err.Error())
		return
	}
	response.Success(c, gin.H{"message": "已发送测试事件"})
}
