package build

import (
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// BuilderConfig is the configuration for the standalone build service.
type BuilderConfig struct {
	Database DatabaseConfig  `yaml:"database"`
	RabbitMQ RabbitMQConfig  `yaml:"rabbitmq"`
	Git      GitConfig       `yaml:"git"`
	Build    BuildConfig     `yaml:"build"`
	Template TemplateSection `yaml:"template"`
}

type DatabaseConfig struct {
	DSN          string `yaml:"dsn"`
	MaxOpenConns int    `yaml:"max_open_conns"`
	MaxIdleConns int    `yaml:"max_idle_conns"`
}

type RabbitMQConfig struct {
	URL string `yaml:"url"`
}

type GitConfig struct {
	RepoBasePath string `yaml:"repo_base_path"`
}

type BuildConfig struct {
	OutputPath  string        `yaml:"output_path"`
	ContentPath string        `yaml:"content_path"`
	TmpPath     string        `yaml:"tmp_path"`
	WorkerCount int           `yaml:"worker_count"`
	Timeout     time.Duration `yaml:"timeout"`
	Hugo        HugoConfig    `yaml:"hugo"`
}

// HugoConfig holds settings specific to the Hugo build plugin.
type HugoConfig struct {
	// Bin is the path to the hugo executable.
	// Defaults to "hugo" (resolved via $PATH).
	// Override when hugo lives outside $PATH, e.g. /usr/local/bin/hugo.
	Bin string `yaml:"bin"`

	// ExtraArgs are appended verbatim to every `hugo` invocation.
	// Useful for flags like ["--minify"] or ["--gc"].
	ExtraArgs []string `yaml:"extra_args"`

	// GoProxy configures GOPROXY for Hugo module resolution.
	GoProxy string `yaml:"go_proxy"`

	// GoNoSumDB configures GONOSUMDB for private module mirrors.
	GoNoSumDB string `yaml:"go_nosumdb"`

	// GoPrivate configures GOPRIVATE for private Hugo modules.
	GoPrivate string `yaml:"go_private"`

	// NPMRegistry configures npm-compatible registry access for frontend dependency installs.
	NPMRegistry string `yaml:"npm_registry"`
}

type TemplateSection struct {
	ThemesDir      string `yaml:"themes_dir"`
	TenantDataRoot string `yaml:"tenant_data_root"`
	BaseURL        string `yaml:"base_url"`        // site root URL, e.g. "https://example.com"
	PlatformURL    string `yaml:"platform_url"`    // platform frontend URL, e.g. "https://app.example.com"
	PlatformDomain string `yaml:"platform_domain"` // root domain for cross-subdomain cookies, e.g. "example.com"
}

func LoadBuilderConfig(path string) (*BuilderConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	expanded := os.ExpandEnv(string(data))

	cfg := &BuilderConfig{}
	if err := yaml.Unmarshal([]byte(expanded), cfg); err != nil {
		return nil, err
	}

	setBuilderDefaults(cfg)
	return cfg, nil
}

func setBuilderDefaults(cfg *BuilderConfig) {
	if cfg.Git.RepoBasePath == "" {
		cfg.Git.RepoBasePath = "./repos"
	}
	if cfg.Build.OutputPath == "" {
		cfg.Build.OutputPath = "./public"
	}
	if cfg.Build.ContentPath == "" {
		cfg.Build.ContentPath = "./content-files"
	}
	if cfg.Build.TmpPath == "" {
		cfg.Build.TmpPath = "./tmp"
	}
	if cfg.Build.WorkerCount == 0 {
		cfg.Build.WorkerCount = 4
	}
	if cfg.Build.Timeout == 0 {
		cfg.Build.Timeout = 5 * time.Minute
	}
	if cfg.Template.ThemesDir == "" {
		cfg.Template.ThemesDir = "./themes"
	}
	if cfg.Template.TenantDataRoot == "" {
		cfg.Template.TenantDataRoot = "./data/tenants"
	}
	if cfg.Database.MaxOpenConns == 0 {
		cfg.Database.MaxOpenConns = 20
	}
	if cfg.Database.MaxIdleConns == 0 {
		cfg.Database.MaxIdleConns = 5
	}
}
