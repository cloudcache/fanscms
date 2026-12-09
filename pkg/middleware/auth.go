package middleware

import (
	"errors"
	"strings"

	"cms/pkg/response"
	"cms/pkg/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	CtxKeyUserID = "user_id"
	CtxKeyRole   = "role"
	CtxKeyJTI    = "jti"
	// CtxKeyMemberRole carries the caller's per-tenant collaborator role for the
	// active tenant on /creator routes: "owner" | "admin" | "editor" | "author".
	// Empty when not acting through a tenant membership (report 11 §B).
	CtxKeyMemberRole = "tenant_member_role"
)

// GetMemberRole returns the caller's per-tenant collaborator role for the active
// tenant ("owner"/"admin"/"editor"/"author"), or "" if not set.
func GetMemberRole(c *gin.Context) string {
	val, _ := c.Get(CtxKeyMemberRole)
	role, _ := val.(string)
	return role
}

// Auth is a JWT authentication middleware.
// It extracts and validates the Bearer token from the Authorization header.
func Auth(jwtSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if header == "" {
			response.Unauthorized(c, "缺少认证令牌")
			c.Abort()
			return
		}

		parts := strings.SplitN(header, " ", 2)
		if len(parts) != 2 || parts[0] != "Bearer" {
			response.Unauthorized(c, "认证令牌格式无效")
			c.Abort()
			return
		}

		claims, err := utils.ParseAccessToken(jwtSecret, parts[1])
		if err != nil {
			response.Error(c, 401, 40102, "认证令牌已过期或无效")
			c.Abort()
			return
		}

		c.Set(CtxKeyUserID, claims.UserID)
		c.Set(CtxKeyRole, claims.Role)
		c.Set(CtxKeyJTI, claims.ID)
		c.Next()
	}
}

// OptionalAuth tries to parse JWT but does not abort if missing.
func OptionalAuth(jwtSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if header == "" {
			c.Next()
			return
		}

		parts := strings.SplitN(header, " ", 2)
		if len(parts) == 2 && parts[0] == "Bearer" {
			claims, err := utils.ParseAccessToken(jwtSecret, parts[1])
			if err == nil {
				c.Set(CtxKeyUserID, claims.UserID)
				c.Set(CtxKeyRole, claims.Role)
				c.Set(CtxKeyJTI, claims.ID)
			}
		}
		c.Next()
	}
}

// RequireActiveUser re-validates the token subject against the database on each
// request so a ban, soft-delete or role change takes effect immediately instead
// of waiting for the access token to expire. It must run after Auth.
func RequireActiveUser(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid, ok := GetUserID(c)
		if !ok {
			c.Next() // Auth already handled unauthenticated requests
			return
		}
		var u struct {
			Status string `gorm:"column:status"`
			Role   string `gorm:"column:role"`
		}
		err := db.Table("users").
			Select("status, role").
			Where("id = ? AND deleted_at IS NULL", uid).
			Take(&u).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				response.Unauthorized(c, "账号不存在或已被停用")
				c.Abort()
				return
			}
			// Fail open on a DB blip: don't sign everyone out because of a transient
			// lookup error; normal authz checks still apply.
			c.Next()
			return
		}
		if u.Status != "" && u.Status != "active" {
			response.Forbidden(c, "账号已被停用或封禁")
			c.Abort()
			return
		}
		// Reflect the current DB role, not the role frozen in the token.
		if u.Role != "" {
			c.Set(CtxKeyRole, u.Role)
		}
		c.Next()
	}
}

// GetUserID retrieves the authenticated user ID from context.
func GetUserID(c *gin.Context) (uint64, bool) {
	val, exists := c.Get(CtxKeyUserID)
	if !exists {
		return 0, false
	}
	id, ok := val.(uint64)
	return id, ok
}

// GetRole retrieves the authenticated user's role from context.
func GetRole(c *gin.Context) string {
	val, _ := c.Get(CtxKeyRole)
	role, _ := val.(string)
	return role
}
