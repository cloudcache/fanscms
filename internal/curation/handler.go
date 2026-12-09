package curation

import (
	"strconv"

	"cms/internal/tenant"
	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
)

// Handler holds HTTP handlers for curation endpoints.
type Handler struct {
	svc       *Service
	tenantSvc *tenant.Service
}

// NewHandler creates a new curation Handler.
func NewHandler(svc *Service, tenantSvc *tenant.Service) *Handler {
	return &Handler{svc: svc, tenantSvc: tenantSvc}
}

func (h *Handler) csvc(c *gin.Context) *Service {
	return h.svc.WithContext(c.Request.Context())
}

// RegisterCreatorRoutes registers per-site curation routes for creators.
// requireCap is the creator-domain capability middleware factory; writes are
// gated by action.curation.manage.
func (h *Handler) RegisterCreatorRoutes(rg *gin.RouterGroup, requireCap func(string) gin.HandlerFunc) {
	manage := requireCap("action.curation.manage")
	rg.GET("/contents/:id/curations", h.GetContentCurations)
	rg.PUT("/contents/:id/curations", manage, h.SetContentCurations)
	rg.GET("/curations", h.ListScope)
	rg.PUT("/curations/reorder", manage, h.Reorder)
}

// RegisterAdminRoutes registers platform-wide curation routes (owner=platform).
func (h *Handler) RegisterAdminRoutes(rg *gin.RouterGroup) {
	g := rg.Group("")
	g.Use(middleware.RequireRole("editor"))
	g.GET("/contents/:id/curations", h.GetContentCurationsAdmin)
	g.PUT("/contents/:id/curations", h.SetContentCurationsAdmin)
	g.GET("/curations", h.ListScopeAdmin)
	g.PUT("/curations/reorder", h.ReorderAdmin)
}

// ---- creator (owner=creator) ----

func (h *Handler) GetContentCurations(c *gin.Context) {
	tid, ok := h.resolveTenantID(c)
	if !ok {
		response.BadRequest(c, "无法解析租户信息")
		return
	}
	cid, err := h.csvc(c).ResolveContentID(c.Param("id"), tid)
	if err != nil {
		response.NotFound(c, "内容不存在")
		return
	}
	rows, err := h.csvc(c).GetForContent(OwnerCreator, tid, cid)
	if err != nil {
		response.InternalError(c, "获取运营标记失败")
		return
	}
	response.Success(c, rows)
}

func (h *Handler) SetContentCurations(c *gin.Context) {
	tid, ok := h.resolveTenantID(c)
	if !ok {
		response.BadRequest(c, "无法解析租户信息")
		return
	}
	cid, err := h.csvc(c).ResolveContentID(c.Param("id"), tid)
	if err != nil {
		response.NotFound(c, "内容不存在")
		return
	}
	var req SetCurationsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}
	uid, _ := middleware.GetUserID(c)
	if err := h.csvc(c).SetForContent(OwnerCreator, tid, cid, uid, &req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, nil)
}

func (h *Handler) ListScope(c *gin.Context) {
	tid, ok := h.resolveTenantID(c)
	if !ok {
		response.BadRequest(c, "无法解析租户信息")
		return
	}
	rows, err := h.csvc(c).ListScope(OwnerCreator, tid, c.Query("kind"), c.Query("scope_type"), parseUint(c.Query("scope_id")), c.Query("scope_key"))
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, rows)
}

func (h *Handler) Reorder(c *gin.Context) {
	tid, ok := h.resolveTenantID(c)
	if !ok {
		response.BadRequest(c, "无法解析租户信息")
		return
	}
	var req ReorderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}
	if err := h.csvc(c).Reorder(OwnerCreator, tid, &req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, nil)
}

// ---- platform (owner=platform, tenant=0) ----

func (h *Handler) GetContentCurationsAdmin(c *gin.Context) {
	cid, err := h.csvc(c).ResolveContentID(c.Param("id"), 0)
	if err != nil {
		response.NotFound(c, "内容不存在")
		return
	}
	rows, err := h.csvc(c).GetForContent(OwnerPlatform, 0, cid)
	if err != nil {
		response.InternalError(c, "获取运营标记失败")
		return
	}
	response.Success(c, rows)
}

func (h *Handler) SetContentCurationsAdmin(c *gin.Context) {
	cid, err := h.csvc(c).ResolveContentID(c.Param("id"), 0)
	if err != nil {
		response.NotFound(c, "内容不存在")
		return
	}
	var req SetCurationsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}
	uid, _ := middleware.GetUserID(c)
	if err := h.csvc(c).SetForContent(OwnerPlatform, 0, cid, uid, &req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, nil)
}

func (h *Handler) ListScopeAdmin(c *gin.Context) {
	rows, err := h.csvc(c).ListScope(OwnerPlatform, 0, c.Query("kind"), c.Query("scope_type"), 0, c.Query("scope_key"))
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, rows)
}

func (h *Handler) ReorderAdmin(c *gin.Context) {
	var req ReorderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}
	if err := h.csvc(c).Reorder(OwnerPlatform, 0, &req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, nil)
}

// ---- helpers ----

func parseUint(s string) uint {
	v, _ := strconv.ParseUint(s, 10, 32)
	return uint(v)
}

func (h *Handler) resolveTenantID(c *gin.Context) (uint64, bool) {
	if _, exists := c.Get(tenant.ContextKeyTenantID); exists {
		if tid, ok := tenant.GetTenantID(c); ok {
			return tid, true
		}
	}
	userID, ok := middleware.GetUserID(c)
	if !ok || h.tenantSvc == nil {
		return 0, false
	}
	t, err := h.tenantSvc.GetByCreatorID(c.Request.Context(), userID)
	if err != nil {
		return 0, false
	}
	return t.ID, true
}
