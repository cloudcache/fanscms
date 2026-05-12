package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"

	appconfig "cms/internal/config"
	"cms/internal/workspace"
	"cms/pkg/tenantfs"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func main() {
	var (
		configPath = flag.String("config", defaultConfigPath(), "path to CMS config")
		tenantID   = flag.Uint64("tenant-id", 0, "backfill only one tenant")
		limit      = flag.Int("limit", 0, "max tenants to scan")
		dryRun     = flag.Bool("dry-run", false, "run in transaction rollback mode")
	)
	flag.Parse()

	cfg, err := appconfig.Load(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if cfg.Database.DSN == "" {
		log.Fatalf("database dsn is empty")
	}

	db, err := gorm.Open(mysql.Open(cfg.Database.DSN), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Error),
	})
	if err != nil {
		log.Fatalf("open database: %v", err)
	}

	fs := tenantfs.NewManager(cfg.TenantData.TenantDataRoot, cfg.Template.ThemesDir)
	svc := workspace.NewService(db, fs)
	report, err := svc.BackfillTenantWorkspaces(context.Background(), workspace.BackfillOptions{
		TenantID: *tenantID,
		Limit:    *limit,
		DryRun:   *dryRun,
	})
	if err != nil {
		log.Fatalf("workspace backfill failed: %v", err)
	}

	for _, result := range report.Results {
		fmt.Printf(
			"tenant=%d slug=%s workspace=%d revision=%d changed=%t workspace_created=%t revision_created=%t revision_activated=%t storage_ensured=%t layers_ensured=%d mode=%s source_type=%s\n",
			result.TenantID,
			result.Slug,
			result.WorkspaceID,
			result.RevisionID,
			result.Changed,
			result.WorkspaceCreated,
			result.RevisionCreated,
			result.RevisionActivated,
			result.StorageEnsured,
			result.LayersEnsured,
			result.WorkspaceMode,
			result.WorkspaceSourceType,
		)
	}
	fmt.Printf(
		"workspace-backfill summary scanned=%d changed=%d skipped=%d failed=%d dry_run=%t\n",
		report.Scanned,
		report.Changed,
		report.Skipped,
		report.Failed,
		*dryRun,
	)
}

func defaultConfigPath() string {
	if path := os.Getenv("CMS_CONFIG"); path != "" {
		return path
	}
	return "config/config.yaml"
}
