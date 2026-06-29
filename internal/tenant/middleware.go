package tenant

import (
	"net"
	"strings"

	"cms/pkg/tenantctx"

	"github.com/gin-gonic/gin"
)

const (
	// ContextKeyTenantID is the gin context key for the resolved tenant ID.
	ContextKeyTenantID = "tenant_id"
	// ContextKeyTenant is the gin context key for the full tenant object.
	ContextKeyTenant = "tenant"
)

// Middleware resolves the current tenant from the request.
//
// Resolution priority:
//  1. Custom domain (X-Forwarded-Host or Host header) → tenant_domains lookup
//  2. Subdomain: alice.platform.com → slug="alice"
//  3. Path prefix: /@alice → slug="alice"
//  4. Default: main site tenant (id=1)
func Middleware(svc *Service, platformDomain string) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		var t *Tenant
		var err error
		normalizedPlatformDomain := normalizeLookupHost(platformDomain)

		// 1. Try custom domain or subdomain
		host := c.GetHeader("X-Forwarded-Host")
		if host == "" {
			host = c.Request.Host
		}
		// Strip port
		if idx := strings.LastIndex(host, ":"); idx > 0 {
			host = host[:idx]
		}

		lookupHost := normalizeLookupHost(host)
		if lookupHost != "" && !strings.HasPrefix(lookupHost, "localhost") && !strings.HasPrefix(lookupHost, "127.") && !isIPHost(lookupHost) {
			if isPlatformAppHost(lookupHost, normalizedPlatformDomain) {
				c.Set(ContextKeyTenantID, uint64(0))
				c.Next()
				return
			}

			// Custom domain (including platform-like host explicitly bound in tenant_domains).
			if lookupHost != normalizedPlatformDomain {
				t, err = svc.GetByDomain(ctx, lookupHost)
				if err == nil {
					setTenant(c, t)
					c.Next()
					return
				}
			}

			// Check if it's a subdomain of the platform domain.
			if lookupHost != normalizedPlatformDomain && strings.HasSuffix(lookupHost, "."+normalizedPlatformDomain) {
				subdomain := strings.TrimSuffix(lookupHost, "."+normalizedPlatformDomain)
				if subdomain != "" && subdomain != "www" {
					t, err = svc.GetByPlatformSubdomain(ctx, subdomain)
					if err == nil {
						setTenant(c, t)
						c.Next()
						return
					}
					// Backward compatibility for old data where platform_subdomain is empty.
					t, err = svc.GetBySlug(ctx, subdomain)
					if err == nil {
						setTenant(c, t)
						c.Next()
						return
					}
				}
			}
		}

		// 2. Try path prefix /@slug
		path := c.Request.URL.Path
		if strings.HasPrefix(path, "/@") {
			parts := strings.SplitN(path[2:], "/", 2)
			slug := parts[0]
			if slug != "" {
				t, err = svc.GetBySlug(ctx, slug)
				if err == nil {
					setTenant(c, t)
					c.Next()
					return
				}
			}
		}

		// 3. Default to main site
		t, err = svc.ResolveTenant(ctx, "", "")
		if err == nil && t != nil && t.ID > 0 {
			setTenant(c, t)
		} else {
			// Fallback: set tenant_id=1 (main site)
			c.Set(ContextKeyTenantID, uint64(1))
		}
		c.Next()
	}
}

func isPlatformAppHost(host, platformDomain string) bool {
	if host == "" || platformDomain == "" {
		return false
	}
	return host == "app."+platformDomain || host == "www."+platformDomain
}

func normalizeLookupHost(host string) string {
	h := strings.TrimSpace(strings.ToLower(host))
	return strings.Trim(h, "[]")
}

func isIPHost(host string) bool {
	return net.ParseIP(host) != nil
}

func setTenant(c *gin.Context, t *Tenant) {
	c.Set(ContextKeyTenantID, t.ID)
	c.Set(ContextKeyTenant, t)
	// Also carry the tenant on the request context so the GORM tenant-isolation plugin
	// can scope queries that use db.WithContext(c.Request.Context()).
	c.Request = c.Request.WithContext(tenantctx.With(c.Request.Context(), t.ID))
}

// GetTenantID extracts the tenant ID from the gin context.
func GetTenantID(c *gin.Context) (uint64, bool) {
	val, exists := c.Get(ContextKeyTenantID)
	if !exists {
		return 0, false
	}
	id, ok := val.(uint64)
	return id, ok
}

// GetTenant extracts the full tenant from the gin context.
func GetTenant(c *gin.Context) (*Tenant, bool) {
	val, exists := c.Get(ContextKeyTenant)
	if !exists {
		return nil, false
	}
	t, ok := val.(*Tenant)
	return t, ok
}
