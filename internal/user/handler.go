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
	svc        *UserService
	bcryptCost int
}

// NewUserHandler creates a new UserHandler.
func NewUserHandler(svc *UserService, bcryptCost ...int) *UserHandler {
	cost := 12 // default
	if len(bcryptCost) > 0 && bcryptCost[0] > 0 {
		cost = bcryptCost[0]
	}
	return &UserHandler{svc: svc, bcryptCost: cost}
}

// RegisterRoutes sets up user routes on the given router groups.
// authed requires authentication; pub is the public group (no auth required).
func (h *UserHandler) RegisterRoutes(authed *gin.RouterGroup, pub *gin.RouterGroup) {
	// Current user endpoints (member+)
	authed.GET("/users/me", middleware.RequireRole("member"), h.GetMe)
	authed.PUT("/users/me", middleware.RequireRole("member"), h.UpdateMe)
	authed.PUT("/users/me/password", middleware.RequireRole("member"), h.ChangeMyPassword)
	authed.POST("/users/me/close", middleware.RequireRole("member"), h.CloseMyAccount)

	// Admin endpoints
	authed.GET("/users", middleware.RequireRole("admin"), h.ListUsers)
	authed.GET("/users/:id", middleware.RequireRole("member"), h.GetUser)
	authed.PUT("/users/:id", middleware.RequireRole("admin"), h.AdminUpdateUser)
	authed.PUT("/users/:id/status", middleware.RequireRole("admin"), h.UpdateUserStatus)
	authed.PUT("/users/batch/status", middleware.RequireRole("admin"), h.BatchUpdateUserStatus)
	authed.PUT("/users/:id/roles", middleware.RequireRole("super_admin"), h.UpdateUserRoles)
	authed.PUT("/users/:id/password", middleware.RequireRole("admin"), h.AdminResetPassword)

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

// AdminUpdateUser handles PUT /users/:id [admin].
// Allows admin to update user fields: display_name, avatar_url, email, username.
func (h *UserHandler) AdminUpdateUser(c *gin.Context) {
	uuid := c.Param("id")

	var req AdminUpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}

	if err := h.svc.AdminUpdateUser(c.Request.Context(), uuid, req); err != nil {
		msg := err.Error()
		switch msg {
		case "email already in use", "username already in use", "email cannot be empty", "username cannot be empty":
			response.BadRequest(c, msg)
		default:
			if msg == "record not found" {
				response.NotFound(c, "user not found")
			} else {
				response.InternalError(c, "failed to update user")
			}
		}
		return
	}

	// Return the updated user
	user, err := h.svc.GetUserByUUID(c.Request.Context(), uuid)
	if err != nil {
		response.Success(c, gin.H{"message": "user updated"})
		return
	}
	response.Success(c, user)
}

// AdminResetPassword handles PUT /users/:id/password [admin].
// Allows admin to reset any user's password without knowing the old one.
func (h *UserHandler) AdminResetPassword(c *gin.Context) {
	uuid := c.Param("id")

	var req AdminResetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "password is required (min 6 characters)")
		return
	}

	if err := h.svc.AdminResetPassword(c.Request.Context(), uuid, req.Password, h.bcryptCost); err != nil {
		if err.Error() == "record not found" {
			response.NotFound(c, "user not found")
			return
		}
		response.InternalError(c, "failed to reset password")
		return
	}

	response.Success(c, gin.H{"message": "password reset successfully"})
}

// CloseMyAccount handles POST /users/me/close — self-service account closure.
func (h *UserHandler) CloseMyAccount(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	if err := h.svc.CloseAccount(c.Request.Context(), userID); err != nil {
		response.InternalError(c, "关闭账户失败")
		return
	}
	response.Success(c, gin.H{"message": "账户已停用，将在保留期后永久删除；如需恢复请联系支持"})
}

// ChangeMyPassword handles PUT /users/me/password [member+].
// Allows a user to change their own password by providing the old one.
func (h *UserHandler) ChangeMyPassword(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "authentication required")
		return
	}

	var req ChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "old_password and new_password required (min 6 characters)")
		return
	}

	if err := h.svc.ChangePassword(c.Request.Context(), userID, req.OldPassword, req.NewPassword, h.bcryptCost); err != nil {
		msg := err.Error()
		if msg == "incorrect current password" {
			response.Error(c, http.StatusForbidden, 40303, msg)
			return
		}
		response.InternalError(c, "failed to change password")
		return
	}

	response.Success(c, gin.H{"message": "password changed successfully"})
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

// BatchUpdateUserStatus handles PUT /users/batch/status [admin].
// Accepts { "ids": []uint64, "status": "active"|"disabled"|"banned" } and updates each user.
// Returns { "total": N, "success": N, "failed": [{id, error}] }.
func (h *UserHandler) BatchUpdateUserStatus(c *gin.Context) {
	var req struct {
		IDs    []uint64 `json:"ids"    binding:"required"`
		Status string   `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body: ids and status are required")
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

	type failedItem struct {
		ID    uint64 `json:"id"`
		Error string `json:"error"`
	}

	var failed []failedItem
	successCount := 0

	for _, id := range req.IDs {
		if err := h.svc.UpdateStatusByID(c.Request.Context(), id, req.Status); err != nil {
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
