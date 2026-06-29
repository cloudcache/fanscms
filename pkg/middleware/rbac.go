package middleware

import (
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
)

// Role weight map (higher = more privilege)
var roleWeight = map[string]int{
	"guest":   0,
	"member":  1,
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
