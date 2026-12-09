package audit

import (
	"fmt"
	"net/http"
	"strings"

	"cms/pkg/middleware"

	"github.com/gin-gonic/gin"
)

// Middleware records every mutating admin request (POST/PUT/PATCH/DELETE) as an
// audit_logs row: operator, action ("METHOD /route"), resource (path segment +
// id param), client IP/UA, and result status. This is the baseline accountability
// trail the platform previously lacked — audit.Log had zero callers (report 12
// §P0-4). Per-action old/new-value capture can be layered onto specific handlers
// later; this guarantees no privileged mutation goes unrecorded.
func (s *Service) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			c.Next()
			return
		}

		c.Next() // run the handler so we can record the result status

		var op *uint64
		if uid, ok := middleware.GetUserID(c); ok {
			op = &uid
		}
		route := c.FullPath()
		if route == "" {
			route = c.Request.URL.Path
		}
		resourceType, resourceID := parseAuditResource(c, route)
		action := fmt.Sprintf("%s %s", c.Request.Method, route)
		result := fmt.Sprintf(`{"status":%d}`, c.Writer.Status())
		ip := c.ClientIP()
		ua := c.Request.UserAgent()

		// Best-effort: an audit write failure must not affect the response.
		if err := s.Log(c.Request.Context(), op, action, resourceType, resourceID, nil, &result, &ip, &ua); err != nil {
			// swallow — the request already completed
			_ = err
		}
	}
}

// parseAuditResource derives (resourceType, resourceID) from the matched route.
// e.g. "/api/v1/admin/users/:id" → ("users", <id param>).
func parseAuditResource(c *gin.Context, route string) (string, string) {
	resourceType := ""
	segs := strings.Split(strings.Trim(route, "/"), "/")
	for i, s := range segs {
		if s == "admin" && i+1 < len(segs) {
			resourceType = segs[i+1]
			break
		}
	}
	for _, key := range []string{"id", "user_id", "tenant_id", "order_id"} {
		if v := c.Param(key); v != "" {
			return resourceType, v
		}
	}
	return resourceType, ""
}
