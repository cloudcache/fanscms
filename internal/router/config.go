package router

import "time"

// Config holds all configuration for the cms-router service.
type Config struct {
	Listen             string        `yaml:"listen"`
	PublicRoot         string        `yaml:"public_root"`          // root dir containing @{slug}/ dirs
	BackendAddr        string        `yaml:"backend_addr"`         // cms-server address (e.g. "localhost:8080")
	FrontendAddr       string        `yaml:"frontend_addr"`        // Next.js address (e.g. "localhost:3000")
	FrontendDomains    []string      `yaml:"frontend_domains"`     // domains forwarded to frontend
	PlatformDomain     string        `yaml:"platform_domain"`      // e.g. "263x.com"
	AccessCheckTimeout time.Duration `yaml:"access_check_timeout"` // timeout for backend access-check call
	ManifestCacheTTL   time.Duration `yaml:"manifest_cache_ttl"`   // manifest reload interval
	TenantCacheTTL     time.Duration `yaml:"tenant_cache_ttl"`     // domain→tenant cache TTL
	InternalKey        string        `yaml:"internal_key"`         // shared secret for internal API calls
	DSN                string        `yaml:"dsn"`                  // MySQL DSN for tenant resolution
}

// DefaultConfig returns sensible defaults for local development.
func DefaultConfig() Config {
	return Config{
		Listen:             ":9000",
		PublicRoot:         "./public",
		BackendAddr:        "localhost:8080",
		FrontendAddr:       "localhost:3000",
		PlatformDomain:     "263x.com",
		AccessCheckTimeout: 3 * time.Second,
		ManifestCacheTTL:   30 * time.Second,
		TenantCacheTTL:     60 * time.Second,
	}
}
