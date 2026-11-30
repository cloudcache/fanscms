package config

import (
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server      ServerConfig      `yaml:"server"`
	Database    DatabaseConfig    `yaml:"database"`
	JWT         JWTConfig         `yaml:"jwt"`
	Storage     StorageConfig     `yaml:"storage"`
	ContentFile ContentFileConfig `yaml:"content_file"`
	Media       MediaConfig       `yaml:"media"`
	Security    SecurityConfig    `yaml:"security"`
	Comment     CommentConfig     `yaml:"comment"`
	Cache       CacheConfig       `yaml:"cache"`
	Template    TemplateConfig    `yaml:"template"`
	TenantData  TenantDataConfig  `yaml:"tenant_data"`
	RabbitMQ    RabbitMQConfig    `yaml:"rabbitmq"`
	Git         GitConfig         `yaml:"git"`
	Caddy       CaddyConfig       `yaml:"caddy"`
	Email       EmailConfig       `yaml:"email"`
	// Payment gateway configuration is managed by admin via /admin/configs (site_configs table).
	// Do NOT configure payment credentials in config.yaml.
}

type CaddyConfig struct {
	AdminAPI            string               `yaml:"admin_api"`              // Caddy admin API URL
	BackendAddr         string               `yaml:"backend_addr"`           // Backend upstream address
	FrontendAddr        string               `yaml:"frontend_addr"`          // Legacy frontend upstream fallback
	PublicRoot          string               `yaml:"public_root"`            // Static output base path
	StaticBindings      []CaddyStaticBinding `yaml:"static_bindings"`        // Static host bindings managed by cms-server
	Enabled             bool                 `yaml:"enabled"`                // If false, Caddy integration is disabled
	OnDemandEnabled     bool                 `yaml:"on_demand_enabled"`      // Enable on-demand TLS policy
	OnDemandAskURL      string               `yaml:"on_demand_ask_url"`      // Ask endpoint URL
	OnDemandAskToken    string               `yaml:"on_demand_ask_token"`    // Shared token for ask endpoint
	OnDemandRateLimit   int                  `yaml:"on_demand_rate_limit"`   // Ask requests per minute per source
	OnDemandAllowedIPs  []string             `yaml:"on_demand_allowed_ips"`  // Allowed source IP/CIDR list for ask endpoint
	OnDemandAllowSuffix []string             `yaml:"on_demand_allow_suffix"` // Optional allowed domain suffix list
}

type CaddyStaticBinding struct {
	Domain     string `yaml:"domain"`
	TenantSlug string `yaml:"tenant_slug"` // empty = proxy to frontend_addr; non-empty = static tenant site
}

type RabbitMQConfig struct {
	URL     string `yaml:"url"`
	Enabled bool   `yaml:"enabled"` // false = fallback to in-process build
}

type GitConfig struct {
	RepoBasePath string `yaml:"repo_base_path"`
}

// EmailConfig holds SMTP settings for transactional mail (password reset,
// verification, notifications). Host empty ⇒ mailer disabled (log fallback).
type EmailConfig struct {
	// Provider selects the transport: "smtp" (default) or "resend".
	Provider string `yaml:"provider"`
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
	From     string `yaml:"from"`
	FromName string `yaml:"from_name"`
	TLS      string `yaml:"tls"` // starttls (default) | tls | none
	// Resend API (used when provider=resend). From/FromName are shared above.
	ResendAPIKey  string `yaml:"resend_api_key"`
	ResendBaseURL string `yaml:"resend_base_url"`
}

type TemplateConfig struct {
	Engine      string `yaml:"engine"`       // "go" (only Go html/template supported)
	Theme       string `yaml:"theme"`        // active theme name
	ThemesDir   string `yaml:"themes_dir"`   // default "./themes" (platform base themes)
	OutputDir   string `yaml:"output_dir"`   // default "./public"
	BaseURL     string `yaml:"base_url"`     // e.g. "https://example.com"
	PlatformURL string `yaml:"platform_url"` // platform frontend URL, e.g. "https://app.example.com"
	PerPage     int    `yaml:"per_page"`     // default 20
}

// TenantDataConfig controls per-tenant isolated data directories.
// Layout: {TenantDataRoot}/{slug}/themes/{theme_name}/layouts/
//
//	{TenantDataRoot}/{slug}/public/   (build output)
//	{TenantDataRoot}/{slug}/uploads/  (media)
type TenantDataConfig struct {
	TenantDataRoot string `yaml:"tenant_data_root"` // default "./data/tenants"
}

type ServerConfig struct {
	Port           int    `yaml:"port"`
	Mode           string `yaml:"mode"`
	PlatformDomain string `yaml:"platform_domain"` // e.g. "example.com" for subdomain tenant resolution
	InternalKey    string `yaml:"internal_key"`    // shared secret for internal API calls (e.g. router→server)
}

type DatabaseConfig struct {
	DSN             string        `yaml:"dsn"`
	MaxOpenConns    int           `yaml:"max_open_conns"`
	MaxIdleConns    int           `yaml:"max_idle_conns"`
	ConnMaxLifetime time.Duration `yaml:"conn_max_lifetime"`
}

type JWTConfig struct {
	Secret          string        `yaml:"secret"`
	AccessTokenTTL  time.Duration `yaml:"access_token_ttl"`
	RefreshTokenTTL time.Duration `yaml:"refresh_token_ttl"`
}

type StorageConfig struct {
	Driver string      `yaml:"driver"`
	Local  LocalConfig `yaml:"local"`
	S3     S3Config    `yaml:"s3"`
}

type LocalConfig struct {
	BasePath string `yaml:"base_path"`
}

type S3Config struct {
	Bucket   string `yaml:"bucket"`
	Region   string `yaml:"region"`
	Endpoint string `yaml:"endpoint"`
}

type ContentFileConfig struct {
	BasePath string `yaml:"base_path"`
}

type MediaConfig struct {
	MaxImageSize      int64    `yaml:"max_image_size"`
	MaxVideoSize      int64    `yaml:"max_video_size"`
	AllowedImageTypes []string `yaml:"allowed_image_types"`
}

type SecurityConfig struct {
	BcryptCost         int `yaml:"bcrypt_cost"`
	LoginMaxFailures   int `yaml:"login_max_failures"`
	AccountLockMinutes int `yaml:"account_lock_minutes"`
}

type CommentConfig struct {
	AllowGuest         bool `yaml:"allow_guest"`
	ModerationRequired bool `yaml:"moderation_required"`
}

type CacheConfig struct {
	Driver string      `yaml:"driver"`
	Redis  RedisConfig `yaml:"redis"`
}

type RedisConfig struct {
	Addr       string        `yaml:"addr"`
	TTLContent time.Duration `yaml:"ttl_content"`
	TTLStatic  time.Duration `yaml:"ttl_static"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	// Expand environment variables
	expanded := os.ExpandEnv(string(data))

	cfg := &Config{}
	if err := yaml.Unmarshal([]byte(expanded), cfg); err != nil {
		return nil, err
	}

	setDefaults(cfg)
	return cfg, nil
}

func setDefaults(cfg *Config) {
	if cfg.Server.Port == 0 {
		cfg.Server.Port = 8080
	}
	if cfg.Server.Mode == "" {
		cfg.Server.Mode = "debug"
	}
	if cfg.Server.PlatformDomain == "" {
		cfg.Server.PlatformDomain = "localhost"
	}
	if cfg.JWT.AccessTokenTTL == 0 {
		cfg.JWT.AccessTokenTTL = 15 * time.Minute
	}
	if cfg.JWT.RefreshTokenTTL == 0 {
		cfg.JWT.RefreshTokenTTL = 7 * 24 * time.Hour
	}
	if cfg.Security.BcryptCost == 0 {
		cfg.Security.BcryptCost = 12
	}
	if cfg.Security.LoginMaxFailures == 0 {
		cfg.Security.LoginMaxFailures = 5
	}
	if cfg.Security.AccountLockMinutes == 0 {
		cfg.Security.AccountLockMinutes = 15
	}
	if cfg.Media.MaxImageSize == 0 {
		cfg.Media.MaxImageSize = 200 * 1024 * 1024
	}
	if cfg.Media.MaxVideoSize == 0 {
		cfg.Media.MaxVideoSize = 200 * 1024 * 1024
	}
	if cfg.ContentFile.BasePath == "" {
		cfg.ContentFile.BasePath = "./content-files"
	}
	if cfg.Storage.Driver == "" {
		cfg.Storage.Driver = "local"
	}
	if cfg.Storage.Local.BasePath == "" {
		cfg.Storage.Local.BasePath = "./storage"
	}
	if cfg.Template.Engine == "" {
		cfg.Template.Engine = "go"
	}
	if cfg.Template.Theme == "" {
		cfg.Template.Theme = "default"
	}
	if cfg.Template.ThemesDir == "" {
		cfg.Template.ThemesDir = "./themes"
	}
	if cfg.Template.OutputDir == "" {
		cfg.Template.OutputDir = "./public"
	}
	if cfg.Template.PerPage == 0 {
		cfg.Template.PerPage = 20
	}
	if cfg.Template.PlatformURL == "" && cfg.Server.PlatformDomain != "" {
		domain := strings.TrimSpace(strings.ToLower(cfg.Server.PlatformDomain))
		if domain == "localhost" {
			cfg.Template.PlatformURL = "http://localhost:3000"
		} else {
			cfg.Template.PlatformURL = "https://app." + domain
		}
	}
	if cfg.TenantData.TenantDataRoot == "" {
		cfg.TenantData.TenantDataRoot = "./data/tenants"
	}
	if cfg.Caddy.AdminAPI == "" {
		cfg.Caddy.AdminAPI = "http://localhost:2019"
	}
	if cfg.Caddy.BackendAddr == "" {
		cfg.Caddy.BackendAddr = "localhost:8080"
	}
	if cfg.Caddy.FrontendAddr == "" {
		cfg.Caddy.FrontendAddr = "localhost:3000"
	}
	if cfg.Caddy.PublicRoot == "" {
		cfg.Caddy.PublicRoot = "./public"
	}
	if len(cfg.Caddy.StaticBindings) == 0 {
		platformDomain := strings.TrimSpace(strings.ToLower(cfg.Server.PlatformDomain))
		if platformDomain != "" {
			cfg.Caddy.StaticBindings = append(cfg.Caddy.StaticBindings,
				CaddyStaticBinding{Domain: "app." + platformDomain, TenantSlug: ""},
				CaddyStaticBinding{Domain: platformDomain, TenantSlug: "platform"},
			)
			if platformDomain != "localhost" {
				cfg.Caddy.StaticBindings = append(cfg.Caddy.StaticBindings,
					CaddyStaticBinding{Domain: "www." + platformDomain, TenantSlug: "platform"},
				)
			}
		}
	}
	_ = strings.ToLower // prevent unused import
}
