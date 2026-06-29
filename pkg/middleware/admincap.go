package middleware

import (
	"sync"

	"cms/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Admin-domain capability gating (report 11 §A).
//
// Financial / content-moderation admin endpoints are gated by capability codes
// (e.g. "admin.action.finance.read") instead of a flat RequireRole("admin"), so
// functional roles like `finance` and `editor` can be granted scoped access.
//
// admin and super_admin auto-pass every admin capability (backward compatible).
// All other roles must hold the capability via role_capabilities.

var (
	adminCapMu sync.RWMutex
	// adminCaps: role_name → set of allowed capability codes.
	adminCaps = map[string]map[string]bool{}
)

// InitAdminCapabilities loads role_capabilities into the in-memory cache. Called
// once at startup; the table is tiny and effectively static, so a full load with
// no live invalidation is sufficient (a process restart picks up changes).
func InitAdminCapabilities(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	var rows []struct {
		RoleName       string
		CapabilityCode string
		Effect         string
	}
	if err := db.Table("role_capabilities").
		Select("role_name, capability_code, effect").
		Find(&rows).Error; err != nil {
		return err
	}
	m := make(map[string]map[string]bool, 8)
	for _, r := range rows {
		if r.Effect != "allow" {
			continue
		}
		if m[r.RoleName] == nil {
			m[r.RoleName] = map[string]bool{}
		}
		m[r.RoleName][r.CapabilityCode] = true
	}
	adminCapMu.Lock()
	adminCaps = m
	adminCapMu.Unlock()
	return nil
}

// roleHasAdminCap reports whether a role holds a capability (cache lookup).
func roleHasAdminCap(role, code string) bool {
	adminCapMu.RLock()
	defer adminCapMu.RUnlock()
	if m := adminCaps[role]; m != nil {
		return m[code]
	}
	return false
}

// RequireAdminCapability gates a route by an admin-domain capability code.
// admin / super_admin always pass; other roles must hold the capability.
func RequireAdminCapability(code string) gin.HandlerFunc {
	return func(c *gin.Context) {
		role := GetRole(c)
		if role == "admin" || role == "super_admin" {
			c.Next()
			return
		}
		if roleHasAdminCap(role, code) {
			c.Next()
			return
		}
		response.Forbidden(c, "权限不足")
		c.Abort()
	}
}
