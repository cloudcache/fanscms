package user

import (
	"fmt"
	"net/http"

	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
)

// UserHandler holds HTTP handlers for user management.
type UserHandler struct {
	svc *UserService
}

// NewUserHandler creates a new UserHandler.
func NewUserHandler(svc *UserService) *UserHandler {
	return &UserHandler{svc: svc}
}

// RegisterRoutes sets up user routes on the given router groups.
// authed requires authentication; pub is the public group (no auth required).
func (h *UserHandler) RegisterRoutes(authed *gin.RouterGroup, pub *gin.RouterGroup) {
	// Current user endpoints (member+)
	authed.GET("/users/me", middleware.RequireRole("member"), h.GetMe)
	authed.PUT("/users/me", middleware.RequireRole("member"), h.UpdateMe)

	// Admin endpoints
	authed.GET("/users", middleware.RequireRole("admin"), h.ListUsers)
	authed.GET("/users/:id", middleware.RequireRole("member"), h.GetUser)
	authed.PUT("/users/:id/status", middleware.RequireRole("admin"), h.UpdateUserStatus)
	authed.PUT("/users/:id/roles", middleware.RequireRole("super_admin"), h.UpdateUserRoles)

	// Public profile routes (no auth required)
	pub.GET("/users/profile/:username", h.GetPublicProfile)
	pub.GET("/users/profile/:username/contents", h.GetPublicContents)
}

// ListUsers handles GET /users [admin].
// Query params: page, per_page, status, role, keyword.
func (h *UserHandler) ListUsers(c *gin.Context) {
	var params ListParams
	if err := c.ShouldBindQuery(&params); err != nil {
		response.BadRequest(c, "invalid query parameters")
		return
	}

	users, total, err := h.svc.ListUsers(c.Request.Context(), params)
	if err != nil {
		response.InternalError(c, "failed to list users")
		return
	}

	response.SuccessWithMeta(c, users, &response.Meta{
		Page:    params.Page,
		PerPage: params.PerPage,
		Total:   total,
	})
}

// GetUser handles GET /users/:id [admin|self].
func (h *UserHandler) GetUser(c *gin.Context) {
	uuid := c.Param("id")
	role := middleware.GetRole(c)
	currentUserID, _ := middleware.GetUserID(c)

	// Non-admin users can only view their own profile.
	if !middleware.HasMinRole(role, "admin") {
		user, err := h.svc.GetUserByUUID(c.Request.Context(), uuid)
		if err != nil {
			response.NotFound(c, "user not found")
			return
		}
		// Check if requesting own profile by comparing UUID.
		selfDTO, err := h.svc.GetUserByID(c.Request.Context(), currentUserID)
		if err != nil || selfDTO.ID != user.ID {
			response.Forbidden(c, "permission denied")
			return
		}
		response.Success(c, user)
		return
	}

	user, err := h.svc.GetUserByUUID(c.Request.Context(), uuid)
	if err != nil {
		response.NotFound(c, "user not found")
		return
	}

	response.Success(c, user)
}

// UpdateUserStatus handles PUT /users/:id/status [admin].
func (h *UserHandler) UpdateUserStatus(c *gin.Context) {
	uuid := c.Param("id")

	var req struct {
		Status string `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}

	if err := h.svc.UpdateStatus(c.Request.Context(), uuid, req.Status); err != nil {
		if err.Error() == "invalid status: must be active, disabled, or banned" {
			response.BadRequest(c, err.Error())
			return
		}
		response.InternalError(c, "failed to update user status")
		return
	}

	response.Success(c, gin.H{"message": "status updated"})
}

// UpdateUserRoles handles PUT /users/:id/roles [super_admin].
// Accepts either role names ({"roles": ["admin","creator"]}) or role IDs ({"role_ids": [1,2]}).
func (h *UserHandler) UpdateUserRoles(c *gin.Context) {
	uuid := c.Param("id")

	var req struct {
		RoleIDs   []uint   `json:"role_ids"`
		RoleNames []string `json:"roles"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}

	// If role names are provided, resolve them to IDs.
	if len(req.RoleNames) > 0 && len(req.RoleIDs) == 0 {
		roleIDs, err := h.svc.ResolveRoleNames(c.Request.Context(), req.RoleNames)
		if err != nil {
			response.BadRequest(c, "invalid role names: "+err.Error())
			return
		}
		req.RoleIDs = roleIDs
	}

	if len(req.RoleIDs) == 0 {
		response.BadRequest(c, "at least one role is required")
		return
	}

	if err := h.svc.UpdateRoles(c.Request.Context(), uuid, req.RoleIDs); err != nil {
		response.InternalError(c, "failed to update user roles")
		return
	}

	response.Success(c, gin.H{"message": "roles updated"})
}

// GetMe handles GET /users/me [member+].
func (h *UserHandler) GetMe(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "authentication required")
		return
	}

	user, err := h.svc.GetUserByID(c.Request.Context(), userID)
	if err != nil {
		response.NotFound(c, "user not found")
		return
	}

	response.Success(c, user)
}

// UpdateMe handles PUT /users/me [member+].
func (h *UserHandler) UpdateMe(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "authentication required")
		c.Abort()
		return
	}

	var req UpdateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}

	if err := h.svc.UpdateProfile(c.Request.Context(), userID, req); err != nil {
		response.InternalError(c, "failed to update profile")
		return
	}

	// Return the updated user.
	user, err := h.svc.GetUserByID(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, http.StatusOK, 0, "profile updated but failed to fetch updated data")
		return
	}

	response.Success(c, user)
}

// GetPublicProfile handles GET /users/profile/:username [public].
func (h *UserHandler) GetPublicProfile(c *gin.Context) {
	username := c.Param("username")
	profile, err := h.svc.GetPublicProfile(c.Request.Context(), username)
	if err != nil {
		response.NotFound(c, "用户不存在")
		return
	}
	response.Success(c, profile)
}

// GetPublicContents handles GET /users/profile/:username/contents [public].
func (h *UserHandler) GetPublicContents(c *gin.Context) {
	username := c.Param("username")
	page := 1
	perPage := 20
	if p := c.Query("page"); p != "" {
		fmt.Sscanf(p, "%d", &page)
	}
	if p := c.Query("per_page"); p != "" {
		fmt.Sscanf(p, "%d", &perPage)
	}
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}

	contents, total, err := h.svc.GetPublicContents(c.Request.Context(), username, page, perPage)
	if err != nil {
		response.NotFound(c, "用户不存在")
		return
	}
	response.SuccessWithMeta(c, contents, &response.Meta{
		Page:    page,
		PerPage: perPage,
		Total:   total,
	})
}
