package middleware

import (
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
)

// Role weight map (higher = more privilege)
var roleWeight = map[string]int{
	"guest":  0,
	"member": 1,
	// finance is an orthogonal functional role, not higher privilege: it gains
	// access to financial admin endpoints purely via capabilities (see admincap.go),
	// and must NOT pass RequireRole("admin")/("editor") on content routes. Low weight.
	"finance":     1,
	"creator":     2,
	"author":      2,
	"editor":      3,
	"admin":       4,
	"super_admin": 5,
}

// RequireRole returns a middleware that checks if the user's role meets the minimum required.
func RequireRole(minRole string) gin.HandlerFunc {
	minWeight := roleWeight[minRole]
	return func(c *gin.Context) {
		role := GetRole(c)
		weight, ok := roleWeight[role]
		if !ok || weight < minWeight {
			response.Forbidden(c, "权限不足")
			c.Abort()
			return
		}
		c.Next()
	}
}

// HasMinRole checks if the given role has at least the minimum role's privilege level.
func HasMinRole(role string, minRole string) bool {
	return roleWeight[role] >= roleWeight[minRole]
}

// RequireCreator allows creator, editor, admin, super_admin roles.
func RequireCreator() gin.HandlerFunc {
	return RequireRole("creator")
}

// memberRoleWeight ranks per-tenant collaborator roles (owner > admin > editor >
// author). It gates sensitive member/newsletter operations that must not be
// available to an author collaborator.
var memberRoleWeight = map[string]int{
	"author": 1,
	"editor": 2,
	"admin":  3,
	"owner":  4,
}

// HasMinMemberRole reports whether the active tenant member role meets the
// minimum. Platform admins acting cross-tenant resolve to "owner" upstream.
func HasMinMemberRole(role, minRole string) bool {
	return memberRoleWeight[role] >= memberRoleWeight[minRole]
}

// RequireMemberRole gates a route by the caller's per-tenant collaborator role.
func RequireMemberRole(minRole string) gin.HandlerFunc {
	minWeight := memberRoleWeight[minRole]
	return func(c *gin.Context) {
		role := GetMemberRole(c)
		if role == "" {
			// No tenant membership context: only platform admins may pass.
			if HasMinRole(GetRole(c), "admin") {
				c.Next()
				return
			}
			response.Forbidden(c, "权限不足")
			c.Abort()
			return
		}
		if memberRoleWeight[role] < minWeight {
			response.Forbidden(c, "当前站点角色无权执行此操作")
			c.Abort()
			return
		}
		c.Next()
	}
}
