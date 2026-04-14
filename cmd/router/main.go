package main

import (
	_ "time/tzdata"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"cms/internal/router"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func main() {
	cfg := configFromEnv()

	// Open DB for tenant resolution queries
	db, err := gorm.Open(mysql.Open(cfg.DSN), &gorm.Config{})
	if err != nil {
		log.Fatalf("[router] failed to connect to database: %v", err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(10)
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetConnMaxLifetime(5 * time.Minute)

	r := router.New(cfg, db)

	srv := &http.Server{
		Addr:         cfg.Listen,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	log.Printf("[router] listening on %s (public_root=%s, backend=%s)", cfg.Listen, cfg.PublicRoot, cfg.BackendAddr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("[router] server failed: %v", err)
	}
}

// configFromEnv builds a Config from environment variables with sensible defaults.
func configFromEnv() router.Config {
	cfg := router.DefaultConfig()

	if v := os.Getenv("ROUTER_LISTEN"); v != "" {
		cfg.Listen = v
	}
	if v := os.Getenv("ROUTER_PUBLIC_ROOT"); v != "" {
		cfg.PublicRoot = v
	}
	if v := os.Getenv("ROUTER_BACKEND_ADDR"); v != "" {
		cfg.BackendAddr = v
	}
	if v := os.Getenv("ROUTER_FRONTEND_ADDR"); v != "" {
		cfg.FrontendAddr = v
	}
	if v := os.Getenv("ROUTER_FRONTEND_DOMAINS"); v != "" {
		cfg.FrontendDomains = splitCSV(v)
	}
	if v := os.Getenv("ROUTER_PLATFORM_DOMAIN"); v != "" {
		cfg.PlatformDomain = v
	}
	if v := os.Getenv("ROUTER_INTERNAL_KEY"); v != "" {
		cfg.InternalKey = v
	}

	// Database DSN (required)
	cfg.DSN = os.Getenv("CMS_DSN")
	if cfg.DSN == "" {
		cfg.DSN = os.Getenv("DB_DSN")
	}
	if cfg.DSN == "" {
		// Construct from individual vars
		user := envOr("DB_USER", "cms")
		pass := envOr("DB_PASSWORD", "cms_password")
		host := envOr("DB_HOST", "127.0.0.1")
		port := envOr("DB_PORT", "3306")
		name := envOr("DB_NAME", "cms")
		cfg.DSN = fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
			user, pass, host, port, name)
	}

	if v := os.Getenv("ROUTER_ACCESS_CHECK_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.AccessCheckTimeout = d
		}
	}
	if v := os.Getenv("ROUTER_MANIFEST_CACHE_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.ManifestCacheTTL = d
		}
	}
	if v := os.Getenv("ROUTER_TENANT_CACHE_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.TenantCacheTTL = d
		}
	}

	return cfg
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func splitCSV(s string) []string {
	parts := make([]string, 0)
	for _, p := range splitComma(s) {
		p = trim(p)
		if p != "" {
			parts = append(parts, p)
		}
	}
	return parts
}

func splitComma(s string) []string {
	result := make([]string, 0)
	for {
		idx := indexOf(s, ',')
		if idx < 0 {
			result = append(result, s)
			break
		}
		result = append(result, s[:idx])
		s = s[idx+1:]
	}
	return result
}

func indexOf(s string, c byte) int {
	for i := range len(s) {
		if s[i] == c {
			return i
		}
	}
	return -1
}

func trim(s string) string {
	start, end := 0, len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t') {
		end--
	}
	return s[start:end]
}
