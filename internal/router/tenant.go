package router

import (
	"log"
	"strings"
	"sync"
	"time"
)

// TenantInfo holds the minimal tenant data needed by the router.
type TenantInfo struct {
	ID     uint64
	Slug   string
	Status string // "active" | "suspended" | "blocked" | …
}

// IsServable returns true when the tenant's site should be served normally.
func (t *TenantInfo) IsServable() bool {
	return t != nil && t.Status == "active"
}

// tenantCache is a simple TTL cache for domain→tenant lookups.
type tenantCache struct {
	mu      sync.RWMutex
	entries map[string]*tenantCacheEntry
	ttl     time.Duration
}

type tenantCacheEntry struct {
	info      *TenantInfo
	expiresAt time.Time
}

func newTenantCache(ttl time.Duration) *tenantCache {
	return &tenantCache{
		entries: make(map[string]*tenantCacheEntry),
		ttl:     ttl,
	}
}

func (c *tenantCache) get(host string) (*TenantInfo, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	e, ok := c.entries[host]
	if !ok || time.Now().After(e.expiresAt) {
		return nil, false
	}
	return e.info, true
}

func (c *tenantCache) set(host string, info *TenantInfo) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[host] = &tenantCacheEntry{
		info:      info,
		expiresAt: time.Now().Add(c.ttl),
	}
}

// resolveTenant maps a Host header to a TenantInfo. Results are cached.
func (r *Router) resolveTenant(host string) *TenantInfo {
	host = normalizeHost(host)

	if info, ok := r.tenants.get(host); ok {
		return info
	}

	info := r.queryTenant(host)
	r.tenants.set(host, info) // cache even nil (negative cache)
	return info
}

// queryTenant performs the actual DB lookup.
func (r *Router) queryTenant(host string) *TenantInfo {
	// Try platform subdomain first (e.g. alice.263x.com).
	// If the subdomain exists but doesn't match any tenant (e.g. a *.263x.com
	// address that was bound as a custom domain instead of a platform subdomain),
	// fall through to the custom-domain lookup so both cases are covered.
	if sub := extractSubdomain(host, r.cfg.PlatformDomain); sub != "" {
		if info := r.queryTenantBySubdomain(sub); info != nil {
			return info
		}
	}
	// Try custom domain (tenant_domains table)
	return r.queryTenantByDomain(host)
}

func (r *Router) queryTenantBySubdomain(sub string) *TenantInfo {
	var info TenantInfo
	err := r.db.Raw(`
		SELECT id, slug, status FROM tenants
		WHERE (platform_subdomain = ? OR slug = ?)
		  AND status IN ('active', 'suspended', 'blocked')
		  AND deleted_at IS NULL
		LIMIT 1
	`, sub, sub).Scan(&info).Error
	if err != nil {
		log.Printf("[router] queryTenantBySubdomain failed: sub=%q err=%v", sub, err)
		return nil
	}
	if info.ID == 0 {
		log.Printf("[router] queryTenantBySubdomain miss: sub=%q", sub)
		return nil
	}
	return &info
}

func (r *Router) queryTenantByDomain(domain string) *TenantInfo {
	var info TenantInfo
	err := r.db.Raw(`
		SELECT t.id, t.slug, t.status FROM tenant_domains td
		JOIN tenants t ON t.id = td.tenant_id
		WHERE td.domain = ?
		  AND td.ssl_status IN ('active', 'verifying')
		  AND t.status IN ('active', 'suspended', 'blocked')
		  AND t.deleted_at IS NULL
		LIMIT 1
	`, domain).Scan(&info).Error
	if err != nil {
		log.Printf("[router] queryTenantByDomain failed: domain=%q err=%v", domain, err)
		return nil
	}
	if info.ID == 0 {
		log.Printf("[router] queryTenantByDomain miss: domain=%q", domain)
		return nil
	}
	return &info
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// normalizeHost strips port and lowercases.
func normalizeHost(host string) string {
	if idx := strings.LastIndex(host, ":"); idx > 0 {
		// Make sure it's a port, not part of IPv6
		if !strings.Contains(host[idx:], "]") {
			host = host[:idx]
		}
	}
	return strings.ToLower(strings.TrimSpace(host))
}

// extractSubdomain returns the subdomain portion if host is *.platformDomain.
// E.g. extractSubdomain("alice.263x.com", "263x.com") → "alice".
// Returns "" if host is the platform domain itself or not a subdomain.
func extractSubdomain(host, platformDomain string) string {
	platformDomain = strings.ToLower(platformDomain)
	if !strings.HasSuffix(host, "."+platformDomain) {
		return ""
	}
	sub := strings.TrimSuffix(host, "."+platformDomain)
	// Reject multi-level subdomains (e.g. "a.b.263x.com")
	if strings.Contains(sub, ".") {
		return ""
	}
	// Reject empty or platform-level subdomains
	if sub == "" || sub == "www" || sub == "app" {
		return ""
	}
	return sub
}
