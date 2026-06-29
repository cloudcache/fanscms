package collab

import (
	"strconv"

	"cms/internal/tenant"
	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
)

// Handler exposes collaborator endpoints.
type Handler struct {
	svc       *Service
	tenantSvc *tenant.Service
}

// NewHandler creates a collaborator Handler.
func NewHandler(svc *Service, tenantSvc *tenant.Service) *Handler {
	return &Handler{svc: svc, tenantSvc: tenantSvc}
}

// RegisterCreatorRoutes registers per-site member management (owner / admin member).
// requireCap gates writes by action.collaborator.manage.
func (h *Handler) RegisterCreatorRoutes(rg *gin.RouterGroup, requireCap func(string) gin.HandlerFunc) {
	manage := requireCap("action.collaborator.manage")
	rg.GET("/members", h.ListMembers)
	rg.POST("/members/invite", manage, h.Invite)
	rg.PUT("/members/:id/role", manage, h.UpdateRole)
	rg.DELETE("/members/:id", manage, h.RemoveMember)
	rg.GET("/invites", h.ListInvites)
	rg.DELETE("/invites/:id", manage, h.RevokeInvite)
}

// RegisterPublicRoutes registers the public invite-info lookup.
func (h *Handler) RegisterPublicRoutes(rg *gin.RouterGroup) {
	rg.GET("/invite/:token", h.GetInvite)
}

// RegisterAuthedRoutes registers accept + my-tenants for logged-in users.
func (h *Handler) RegisterAuthedRoutes(rg *gin.RouterGroup) {
	rg.POST("/invite/accept", h.Accept)
	rg.GET("/me/tenants", h.MyTenants)
}

// ---- creator (owner) ----

func (h *Handler) ListMembers(c *gin.Context) {
	tid, ok := h.ownerTenant(c)
	if !ok {
		response.BadRequest(c, "无法解析租户信息")
		return
	}
	members, err := h.svc.ListMembers(tid)
	if err != nil {
		response.InternalError(c, "获取成员失败")
		return
	}
	response.Success(c, members)
}

func (h *Handler) ListInvites(c *gin.Context) {
	tid, ok := h.ownerTenant(c)
	if !ok {
		response.BadRequest(c, "无法解析租户信息")
		return
	}
	invites, err := h.svc.ListPendingInvites(tid)
	if err != nil {
		response.InternalError(c, "获取邀请失败")
		return
	}
	response.Success(c, invites)
}

func (h *Handler) Invite(c *gin.Context) {
	tid, ok := h.ownerTenant(c)
	if !ok {
		response.BadRequest(c, "无法解析租户信息")
		return
	}
	var req InviteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}
	uid, _ := middleware.GetUserID(c)
	inv, err := h.svc.Invite(c.Request.Context(), tid, uid, req.Email, req.Role)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, inv)
}

func (h *Handler) UpdateRole(c *gin.Context) {
	tid, ok := h.ownerTenant(c)
	if !ok {
		response.BadRequest(c, "无法解析租户信息")
		return
	}
	mid, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的成员ID")
		return
	}
	var req UpdateRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}
	if err := h.svc.UpdateRole(tid, mid, req.Role); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, nil)
}

func (h *Handler) RemoveMember(c *gin.Context) {
	tid, ok := h.ownerTenant(c)
	if !ok {
		response.BadRequest(c, "无法解析租户信息")
		return
	}
	mid, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的成员ID")
		return
	}
	if err := h.svc.Remove(tid, mid); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, nil)
}

func (h *Handler) RevokeInvite(c *gin.Context) {
	tid, ok := h.ownerTenant(c)
	if !ok {
		response.BadRequest(c, "无法解析租户信息")
		return
	}
	iid, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的邀请ID")
		return
	}
	if err := h.svc.RevokeInvite(tid, iid); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, nil)
}

// ---- public / authed ----

func (h *Handler) GetInvite(c *gin.Context) {
	info, err := h.svc.GetInvite(c.Param("token"))
	if err != nil {
		response.NotFound(c, "邀请不存在")
		return
	}
	response.Success(c, info)
}

func (h *Handler) Accept(c *gin.Context) {
	var req AcceptRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}
	uid, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	email, err := h.svc.UserEmail(uid)
	if err != nil {
		response.InternalError(c, "读取账号失败")
		return
	}
	m, err := h.svc.Accept(c.Request.Context(), req.Token, uid, email)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, m)
}

func (h *Handler) MyTenants(c *gin.Context) {
	uid, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	tenants, err := h.svc.MyTenants(uid)
	if err != nil {
		response.InternalError(c, "获取站点失败")
		return
	}
	response.Success(c, tenants)
}

// ownerTenant resolves the owner's tenant from context (set by the creator group).
func (h *Handler) ownerTenant(c *gin.Context) (uint64, bool) {
	if _, exists := c.Get(tenant.ContextKeyTenantID); exists {
		if tid, ok := tenant.GetTenantID(c); ok {
			return tid, true
		}
	}
	uid, ok := middleware.GetUserID(c)
	if !ok || h.tenantSvc == nil {
		return 0, false
	}
	t, err := h.tenantSvc.GetByCreatorID(c.Request.Context(), uid)
	if err != nil {
		return 0, false
	}
	return t.ID, true
}
