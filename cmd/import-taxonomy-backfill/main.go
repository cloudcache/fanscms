package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"

	"cms/internal/config"
	"cms/internal/importer"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func main() {
	var (
		configPath      = flag.String("config", defaultConfigPath(), "path to CMS config")
		tenantID        = flag.Uint64("tenant-id", 0, "tenant id to repair")
		artifactID      = flag.Uint64("artifact-id", 0, "import artifact id to replay taxonomy metadata from")
		dryRun          = flag.Bool("dry-run", true, "rollback after reporting planned changes")
		replaceExisting = flag.Bool("replace-existing", false, "replace categories/tags even when content already has taxonomy relations")
	)
	flag.Parse()

	cfg, err := config.Load(*configPath)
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

	svc := importer.NewService(db, nil, nil, "", "")
	report, err := svc.BackfillTaxonomiesFromArtifact(context.Background(), importer.TaxonomyBackfillOptions{
		TenantID:        *tenantID,
		ArtifactID:      *artifactID,
		DryRun:          *dryRun,
		ReplaceExisting: *replaceExisting,
	})
	if err != nil {
		log.Fatalf("backfill taxonomies: %v", err)
	}

	fmt.Printf(
		"import-taxonomy-backfill tenant=%d artifact=%d entries=%d matched=%d changed=%d metadata_changed=%d skipped_existing=%d skipped_missing=%d skipped_no_slug=%d dry_run=%t replace_existing=%t\n",
		report.TenantID,
		report.ArtifactID,
		report.Entries,
		report.Matched,
		report.Changed,
		report.MetadataChanged,
		report.SkippedExisting,
		report.SkippedMissing,
		report.SkippedNoSlug,
		report.DryRun,
		*replaceExisting,
	)
}

func defaultConfigPath() string {
	if path := os.Getenv("CMS_CONFIG"); path != "" {
		return path
	}
	return "config/config.yaml"
}
