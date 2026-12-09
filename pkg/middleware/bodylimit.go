package middleware

import (
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

const defaultUploadLimitBytes int64 = 1 << 30 // 1 GiB hard cap

// UploadLimitBytes returns the absolute server-side upload cap. Per-plan limits
// are still enforced in the handlers; this only prevents an unbounded body from
// filling memory/temp disk before those checks run. Override with
// CMS_MAX_UPLOAD_BYTES.
func UploadLimitBytes() int64 {
	if v := strings.TrimSpace(os.Getenv("CMS_MAX_UPLOAD_BYTES")); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			return n
		}
	}
	return defaultUploadLimitBytes
}

// MaxBodyBytes caps the request body before multipart parsing.
func MaxBodyBytes(limit int64) gin.HandlerFunc {
	if limit <= 0 {
		limit = defaultUploadLimitBytes
	}
	return func(c *gin.Context) {
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		}
		c.Next()
	}
}

// LimitUploadBody is MaxBodyBytes with the configured upload cap.
func LimitUploadBody() gin.HandlerFunc { return MaxBodyBytes(UploadLimitBytes()) }
