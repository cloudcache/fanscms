package router

import (
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// Config holds all configuration for the cms-router service.
type Config struct {
	Listen             string        `yaml:"listen"`
	Database           DBConfig      `yaml:"database"`
	PlatformDomain     string        `yaml:"platform_domain"`
	PublicRoot         string        `yaml:"public_root"`
	BackendAddr        string        `yaml:"backend_addr"`
	FrontendAddr       string        `yaml:"frontend_addr"`
	FrontendDomains    []string      `yaml:"frontend_domains"`
	InternalKey        string        `yaml:"internal_key"`
	Cache              CacheConfig   `yaml:"cache"`
	AccessCheckTimeout time.Duration `yaml:"access_check_timeout"`

	// DSN is kept for backward compatibility; prefer Database.DSN.
	// Populated from Database.DSN after loading.
	DSN string `yaml:"-"`
}

// DBConfig holds database connection settings.
type DBConfig struct {
	DSN             string        `yaml:"dsn"`
	MaxOpenConns    int           `yaml:"max_open_conns"`
	MaxIdleConns    int           `yaml:"max_idle_conns"`
	ConnMaxLifetime time.Duration `yaml:"conn_max_lifetime"`
}

// CacheConfig holds cache TTL settings.
type CacheConfig struct {
	TenantTTL   time.Duration `yaml:"tenant_ttl"`
	ManifestTTL time.Duration `yaml:"manifest_ttl"`
}

// DefaultConfig returns sensible defaults for local development.
func DefaultConfig() Config {
	return Config{
		Listen:         ":9000",
		PublicRoot:      "./public",
		BackendAddr:     "localhost:8080",
		FrontendAddr:    "localhost:3000",
		PlatformDomain:  "263x.com",
		AccessCheckTimeout: 3 * time.Second,
		Database: DBConfig{
			MaxOpenConns:    10,
			MaxIdleConns:    5,
			ConnMaxLifetime: 5 * time.Minute,
		},
		Cache: CacheConfig{
			TenantTTL:   60 * time.Second,
			ManifestTTL:  30 * time.Second,
		},
	}
}

// LoadConfig reads a YAML config file with environment variable expansion,
// consistent with how cms-server and cms-builder load their configs.
func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	expanded := os.ExpandEnv(string(data))

	cfg := DefaultConfig()
	if err := yaml.Unmarshal([]byte(expanded), &cfg); err != nil {
		return nil, err
	}

	setRouterDefaults(&cfg)
	return &cfg, nil
}

func setRouterDefaults(cfg *Config) {
	if cfg.Listen == "" {
		cfg.Listen = ":9000"
	}
	if cfg.PublicRoot == "" {
		cfg.PublicRoot = "./public"
	}
	if cfg.BackendAddr == "" {
		cfg.BackendAddr = "localhost:8080"
	}
	if cfg.FrontendAddr == "" {
		cfg.FrontendAddr = "localhost:3000"
	}
	if cfg.PlatformDomain == "" {
		cfg.PlatformDomain = "263x.com"
	}
	if cfg.AccessCheckTimeout == 0 {
		cfg.AccessCheckTimeout = 3 * time.Second
	}
	if cfg.Database.MaxOpenConns == 0 {
		cfg.Database.MaxOpenConns = 10
	}
	if cfg.Database.MaxIdleConns == 0 {
		cfg.Database.MaxIdleConns = 5
	}
	if cfg.Database.ConnMaxLifetime == 0 {
		cfg.Database.ConnMaxLifetime = 5 * time.Minute
	}
	if cfg.Cache.TenantTTL == 0 {
		cfg.Cache.TenantTTL = 60 * time.Second
	}
	if cfg.Cache.ManifestTTL == 0 {
		cfg.Cache.ManifestTTL = 30 * time.Second
	}

	// Sync convenience DSN field
	cfg.DSN = cfg.Database.DSN
}
