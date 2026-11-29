package middleware

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RequireVerifiedEmail hard-gates mutating actions behind email verification
// (report 12 §P1). GET/HEAD/OPTIONS pass (so the dashboard and the verify prompt
// still load); any mutation by a user whose email_verified_at is NULL is rejected
// with a machine-readable flag the frontend uses to show the verification gate.
func RequireVerifiedEmail(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			c.Next()
			return
		}
		uid, ok := GetUserID(c)
		if !ok {
			c.Next() // the auth middleware is responsible for authentication
			return
		}
		var verifiedAt *time.Time
		if err := db.Raw("SELECT email_verified_at FROM users WHERE id = ?", uid).Scan(&verifiedAt).Error; err != nil {
			// Fail open on a lookup error — don't block legitimate users on a DB blip;
			// the action still passes the normal authz checks.
			c.Next()
			return
		}
		if verifiedAt == nil {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"code":                        40301,
				"message":                     "请先验证邮箱后再进行此操作",
				"email_verification_required": true,
			})
			return
		}
		c.Next()
	}
}
