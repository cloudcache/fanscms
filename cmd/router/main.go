package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"cms/internal/router"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func main() {
	// Determine config file path: CMS_ROUTER_CONFIG env or default
	configPath := os.Getenv("CMS_ROUTER_CONFIG")
	if configPath == "" {
		configPath = "config/router.yaml"
	}

	cfg, err := router.LoadConfig(configPath)
	if err != nil {
		log.Fatalf("[router] failed to load config %s: %v", configPath, err)
	}

	// Open DB for tenant resolution queries
	db, err := gorm.Open(mysql.Open(cfg.DSN), &gorm.Config{})
	if err != nil {
		log.Fatalf("[router] failed to connect to database: %v", err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(cfg.Database.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.Database.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(cfg.Database.ConnMaxLifetime)

	r := router.New(*cfg, db)

	srv := &http.Server{
		Addr:         cfg.Listen,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	log.Printf("[router] config loaded from %s", configPath)
	log.Printf("[router] listening on %s (public_root=%s, backend=%s)", cfg.Listen, cfg.PublicRoot, cfg.BackendAddr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("[router] server failed: %v", err)
	}
}
