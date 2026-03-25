package middleware

import (
	"log"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const CtxKeyRequestID = "request_id"

// RequestID injects a unique request ID into each request.
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		rid := c.GetHeader("X-Request-ID")
		if rid == "" {
			rid = uuid.NewString()
		}
		c.Set(CtxKeyRequestID, rid)
		c.Header("X-Request-ID", rid)
		c.Next()
	}
}

// Logger logs each request with timing info.
func Logger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		latency := time.Since(start)

		rid, _ := c.Get(CtxKeyRequestID)
		log.Printf("[%s] %s %s %d %v",
			rid, c.Request.Method, c.Request.URL.Path,
			c.Writer.Status(), latency,
		)
	}
}
