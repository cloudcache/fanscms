package main

import (
	"cms/internal/build"
	"cms/internal/workspace"
	"cms/pkg/mq"
	"cms/pkg/tenantfs"
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	log.Println("[builder] starting CMS build service...")

	// Load config
	cfgPath := os.Getenv("CMS_BUILDER_CONFIG")
	if cfgPath == "" {
		cfgPath = "config/builder.yaml"
	}
	cfg, err := build.LoadBuilderConfig(cfgPath)
	if err != nil {
		log.Fatalf("[builder] failed to load config: %v", err)
	}

	// Connect to MySQL
	db, err := gorm.Open(mysql.Open(cfg.Database.DSN), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		log.Fatalf("[builder] failed to connect to database: %v", err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(cfg.Database.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.Database.MaxIdleConns)
	log.Println("[builder] database connected")

	// Connect to RabbitMQ
	mqConn, err := mq.NewConnection(cfg.RabbitMQ.URL)
	if err != nil {
		log.Fatalf("[builder] failed to connect to RabbitMQ: %v", err)
	}
	defer mqConn.Close()
	log.Println("[builder] RabbitMQ connected")

	// Declare topology (idempotent)
	if err := mq.DeclareTopology(mqConn); err != nil {
		log.Fatalf("[builder] failed to declare MQ topology: %v", err)
	}

	// Create AMQP consumer
	consumer, err := mq.NewConsumer(mqConn, cfg.Build.WorkerCount)
	if err != nil {
		log.Fatalf("[builder] failed to create consumer: %v", err)
	}
	defer consumer.Close()

	// Create executor
	hostname, _ := os.Hostname()
	workerID := fmt.Sprintf("%s:%d", hostname, os.Getpid())

	tfs := tenantfs.NewManager(cfg.Template.TenantDataRoot, cfg.Template.ThemesDir)
	workspaceSvc := workspace.NewService(db, tfs)
	executor := build.NewExecutor(build.ExecutorConfig{
		DB:             db,
		RepoBasePath:   cfg.Git.RepoBasePath,
		OutputBase:     cfg.Build.OutputPath,
		ContentBase:    cfg.Build.ContentPath,
		ThemesDir:      cfg.Template.ThemesDir,
		BaseURL:        cfg.Template.BaseURL,        // site root URL; SSGBuilder appends /@slug per tenant
		PlatformURL:    cfg.Template.PlatformURL,    // platform frontend URL for auth/subscribe links
		PlatformDomain: cfg.Template.PlatformDomain, // root domain for cross-subdomain cookie sharing
		BuildTimeout:   cfg.Build.Timeout,
		WorkerID:       workerID,
		TenantFS:       tfs,
		WorkspaceSvc:   workspaceSvc,
		Hugo:           cfg.Build.Hugo, // Hugo binary path + extra args
	})

	// Create worker pool
	pool := build.NewWorkerPool(build.WorkerPoolConfig{
		Executor: executor,
		Consumer: consumer,
		DB:       db,
		Size:     cfg.Build.WorkerCount,
	})

	// Graceful shutdown
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	log.Printf("[builder] build service ready (workers=%d, timeout=%v)", cfg.Build.WorkerCount, cfg.Build.Timeout)

	// Start consuming (blocks)
	go pool.Start(ctx)

	<-ctx.Done()
	log.Println("[builder] received shutdown signal")
	pool.Shutdown()
	log.Println("[builder] build service stopped")
}
