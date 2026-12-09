package middleware

import (
	"strconv"
	"sync"
	"time"

	"cms/pkg/response"

	"github.com/gin-gonic/gin"
)

type rateLimiter struct {
	mu       sync.Mutex
	counters map[string]*counter
	limit    int
	window   time.Duration
}

type counter struct {
	count    int
	windowAt time.Time
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return &rateLimiter{
		counters: make(map[string]*counter),
		limit:    limit,
		window:   window,
	}
}

func (rl *rateLimiter) allow(key string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	// Bound memory: without eviction an attacker rotating source keys (e.g. spoofed
	// X-Forwarded-For) grows the map forever. Sweep expired windows periodically.
	if len(rl.counters) > 8192 {
		for k, c := range rl.counters {
			if now.Sub(c.windowAt) > rl.window {
				delete(rl.counters, k)
			}
		}
	}
	c, ok := rl.counters[key]
	if !ok || now.Sub(c.windowAt) > rl.window {
		rl.counters[key] = &counter{count: 1, windowAt: now}
		return true
	}
	c.count++
	return c.count <= rl.limit
}

// IPRateLimit limits requests by client IP.
func IPRateLimit(limit int, window time.Duration) gin.HandlerFunc {
	rl := newRateLimiter(limit, window)
	return func(c *gin.Context) {
		if !rl.allow(c.ClientIP()) {
			response.TooManyRequests(c)
			c.Abort()
			return
		}
		c.Next()
	}
}

// UserRateLimit limits requests by authenticated user ID.
func UserRateLimit(limit int, window time.Duration) gin.HandlerFunc {
	rl := newRateLimiter(limit, window)
	return func(c *gin.Context) {
		uid, ok := GetUserID(c)
		if !ok {
			c.Next()
			return
		}
		key := strconv.FormatUint(uid, 10)
		if !rl.allow(key) {
			response.TooManyRequests(c)
			c.Abort()
			return
		}
		c.Next()
	}
}
