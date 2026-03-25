package auth

import (
	"cms/pkg/middleware"

	"github.com/gin-gonic/gin"
)

// RequireAuth returns the JWT authentication middleware configured with the given secret.
// This is a convenience wrapper around middleware.Auth for use within the auth module.
func RequireAuth(jwtSecret string) gin.HandlerFunc {
	return middleware.Auth(jwtSecret)
}

// GetUserIDFromCtx extracts the authenticated user ID from the Gin context.
func GetUserIDFromCtx(c *gin.Context) (uint64, bool) {
	return middleware.GetUserID(c)
}

// GetRoleFromCtx extracts the authenticated user's role from the Gin context.
func GetRoleFromCtx(c *gin.Context) string {
	return middleware.GetRole(c)
}

// GetJTIFromCtx extracts the JWT ID (jti) from the Gin context.
func GetJTIFromCtx(c *gin.Context) string {
	val, exists := c.Get(middleware.CtxKeyJTI)
	if !exists {
		return ""
	}
	jti, _ := val.(string)
	return jti
}
