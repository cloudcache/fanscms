// Package migrate applies versioned SQL migrations and tracks them in a
// schema_migrations table — the versioned-upgrade mechanism the platform lacked
// (report 12 §P0-6).
//
// Model (non-breaking with the existing init.sql install flow):
//   - Fresh install still runs migrations/init.sql (full baseline schema), then
//     Baseline records every current migration as applied — init.sql is the
//     consolidated head of the migration set, so none should re-run.
//   - On the first run against a LEGACY install (users table present but
//     schema_migrations empty), migrations up to baselineThrough are recorded as
//     a baseline (they predate the runner) and never executed. Newer migrations
//     are executed, unless their schema is already present — which happens when
//     the DB was installed from an init.sql that already embedded them.
//   - Thereafter, any migration file not yet recorded is executed in order.
//
// The version key is the full filename, not just the numeric prefix: two files
// may share a prefix (e.g. 038_content_kind… and 038_webhook…), and keying on
// the prefix would silently skip the second one.
package migrate

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gorm.io/gorm"
)

var migrationFile = regexp.MustCompile(`^(\d{3,})_.*\.sql$`)

// baselineThrough is the highest migration number assumed already applied on a
// legacy install that predates schema_migrations. Newer migrations are applied
// on first sight (unless their schema is already present).
const baselineThrough = 37

// Run ensures schema_migrations exists, baselines a legacy install on first run,
// then applies any pending migrations from dir in order.
func Run(db *gorm.DB, dir string) error {
	if err := ensureTable(db); err != nil {
		return err
	}

	files, err := listMigrations(dir)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return nil
	}

	applied, err := appliedVersions(db)
	if err != nil {
		return err
	}

	// First run against a legacy install. Baseline historical migrations and any
	// newer migration whose schema is already present; leave genuinely new ones
	// pending so the apply loop below runs them (this is what makes upgrades work).
	if len(applied) == 0 && isInstalled(db) {
		for _, f := range files {
			if f.num <= baselineThrough || schemaAlreadyPresent(db, f.base) {
				if err := record(db, f.version); err != nil {
					return err
				}
				applied[f.version] = true
			}
		}
	}

	// Apply pending migrations in order.
	for _, f := range files {
		if applied[f.version] {
			continue
		}
		body, rerr := os.ReadFile(f.path)
		if rerr != nil {
			return fmt.Errorf("read %s: %w", f.path, rerr)
		}
		if err := db.Exec(string(body)).Error; err != nil {
			return fmt.Errorf("apply migration %s: %w", f.version, err)
		}
		if err := record(db, f.version); err != nil {
			return err
		}
	}
	return nil
}

// Baseline records every migration in dir as already applied. The installer calls
// it immediately after running init.sql, which produces a schema at the head of
// the migration set, so the runner must not re-execute those migrations later.
func Baseline(db *gorm.DB, dir string) error {
	if err := ensureTable(db); err != nil {
		return err
	}
	files, err := listMigrations(dir)
	if err != nil {
		return err
	}
	for _, f := range files {
		if err := record(db, f.version); err != nil {
			return err
		}
	}
	return nil
}

type migFile struct {
	version string // full filename (unique even when numeric prefixes collide)
	base    string // filename, used for schema probes
	num     int    // numeric prefix, for ordering and the legacy baseline cutoff
	path    string
}

func listMigrations(dir string) ([]migFile, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read migrations dir %s: %w", dir, err)
	}
	var out []migFile
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		m := migrationFile.FindStringSubmatch(name)
		if m == nil {
			continue // skip init.sql and non-numbered files
		}
		num, _ := strconv.Atoi(m[1])
		out = append(out, migFile{
			version: name,
			base:    name,
			num:     num,
			path:    filepath.Join(dir, name),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].num != out[j].num {
			return out[i].num < out[j].num
		}
		return out[i].version < out[j].version
	})
	return out, nil
}

func appliedVersions(db *gorm.DB) (map[string]bool, error) {
	var versions []string
	if err := db.Raw("SELECT version FROM schema_migrations").Scan(&versions).Error; err != nil {
		return nil, err
	}
	m := make(map[string]bool, len(versions))
	for _, v := range versions {
		m[v] = true
	}
	return m, nil
}

func record(db *gorm.DB, version string) error {
	// INSERT IGNORE-style upsert that works on both MySQL and SQLite.
	if err := db.Exec("INSERT INTO schema_migrations (version) VALUES (?)", version).Error; err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") || strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil
		}
		return fmt.Errorf("record migration %s: %w", version, err)
	}
	return nil
}

func ensureTable(db *gorm.DB) error {
	if err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version VARCHAR(255) NOT NULL PRIMARY KEY,
		applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`).Error; err != nil {
		return fmt.Errorf("ensure schema_migrations: %w", err)
	}
	return nil
}

// schemaAlreadyPresent reports whether a known migration's schema changes are
// already in the DB. Used only on the first legacy-baseline run so a DB installed
// from a newer init.sql does not re-execute conflicting ALTERs. Unknown migrations
// return false and are applied.
func schemaAlreadyPresent(db *gorm.DB, name string) bool {
	switch {
	case strings.HasPrefix(name, "038_content_kind"):
		return db.Migrator().HasColumn("contents", "content_kind")
	case strings.HasPrefix(name, "038_webhook"):
		return db.Migrator().HasIndex("creator_plan_subscriptions", "uk_cps_order") ||
			db.Migrator().HasIndex("visitor_subscriptions", "uk_vs_order")
	case strings.HasPrefix(name, "039_email_verification"):
		return db.Migrator().HasTable("email_verification_tokens")
	case strings.HasPrefix(name, "039_media_upload_limit"):
		var n int64
		db.Table("site_configs").Where("config_key = ?", "platform.media.max_upload_size_mb").Count(&n)
		return n > 0
	case strings.HasPrefix(name, "040_account_deletion"):
		return db.Migrator().HasColumn("users", "deactivated_at")
	case strings.HasPrefix(name, "042_content_version"):
		return db.Migrator().HasIndex("content_versions", "uk_content_versions_content_version")
	case strings.HasPrefix(name, "043_content_version_snapshot"):
		return db.Migrator().HasColumn("content_versions", "snapshot_json")
	case strings.HasPrefix(name, "044_membership_lifecycle"):
		return db.Migrator().HasColumn("visitor_subscriptions", "cancel_at_period_end")
	case strings.HasPrefix(name, "045_magic_link"):
		return db.Migrator().HasTable("magic_link_tokens")
	case strings.HasPrefix(name, "046_member_billing"):
		return db.Migrator().HasTable("member_billing_customers")
	case strings.HasPrefix(name, "047_visitor_auto_renew"):
		return db.Migrator().HasColumn("visitor_subscriptions", "auto_renew")
	case strings.HasPrefix(name, "048_newsletter"):
		return db.Migrator().HasTable("newsletter_campaigns")
	case strings.HasPrefix(name, "049_member_webhooks"):
		return db.Migrator().HasTable("member_webhooks")
	case strings.HasPrefix(name, "050_newsletter_retry"):
		return db.Migrator().HasColumn("newsletter_deliveries", "attempts")
	case strings.HasPrefix(name, "051_gateway_subscriptions"):
		return db.Migrator().HasTable("gateway_subscriptions")
	case strings.HasPrefix(name, "052_webhook_deliveries"):
		return db.Migrator().HasTable("member_webhook_deliveries") && db.Migrator().HasTable("member_segments")
	case strings.HasPrefix(name, "053_analytics"):
		return db.Migrator().HasColumn("visitor_subscriptions", "source") && db.Migrator().HasColumn("newsletter_deliveries", "opened_at")
	case strings.HasPrefix(name, "054_build_job_generation"):
		return db.Migrator().HasColumn("build_jobs", "generation")
	}
	return false
}

// isInstalled reports whether the DB already has the baseline schema (users table).
func isInstalled(db *gorm.DB) bool {
	return db.Migrator().HasTable("users")
}
