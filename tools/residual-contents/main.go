package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"text/tabwriter"

	"cms/internal/config"
	"cms/internal/workspace"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func main() {
	configPath := flag.String("config", "config/config.yaml", "path to config file")
	tenantID := flag.Uint64("tenant", 0, "tenant id to scan; 0 means all tenants")
	jsonOut := flag.Bool("json", false, "print JSON instead of table")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if cfg.Database.DSN == "" {
		log.Fatalf("database dsn is empty")
	}

	db, err := gorm.Open(mysql.Open(cfg.Database.DSN), &gorm.Config{})
	if err != nil {
		log.Fatalf("open database: %v", err)
	}

	svc := workspace.NewService(db, nil)
	rows, err := svc.ScanResidualLegacyContents(context.Background(), *tenantID)
	if err != nil {
		log.Fatalf("scan residual contents: %v", err)
	}

	if *jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(rows); err != nil {
			log.Fatalf("encode json: %v", err)
		}
		return
	}

	if len(rows) == 0 {
		fmt.Println("No residual legacy contents found.")
		return
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "tenant\tactive_rev\tlegacy_id\tlegacy_slug\tworkspace_id\tworkspace_rev\tworkspace_slug\tlogical_path\treason\ttitle")
	for _, row := range rows {
		fmt.Fprintf(w, "%d\t%d\t%d\t%s\t%d\t%d\t%s\t%s\t%s\t%s\n",
			row.TenantID,
			row.ActiveRevisionID,
			row.LegacyContentID,
			row.LegacySlug,
			row.WorkspaceContentID,
			row.WorkspaceRevisionID,
			row.WorkspaceSlug,
			row.WorkspaceLogicalPath,
			row.Reason,
			row.Title,
		)
	}
	if err := w.Flush(); err != nil {
		log.Fatalf("flush output: %v", err)
	}
}
