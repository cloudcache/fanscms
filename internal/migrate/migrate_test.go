package migrate

import (
	"os"
	"path/filepath"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func writeMig(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func openDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func count(db *gorm.DB, table string) int64 {
	var n int64
	db.Table(table).Count(&n)
	return n
}

// Installed DB (users present) + empty schema_migrations → baseline the current
// set WITHOUT executing (so the historical "DROP TABLE" below is never run).
func TestRun_BaselinesExistingInstall(t *testing.T) {
	dir := t.TempDir()
	writeMig(t, dir, "001_init.sql", "DROP TABLE users;") // would error if executed
	writeMig(t, dir, "init.sql", "SELECT 1;")             // ignored (not numbered)

	db := openDB(t)
	db.Exec("CREATE TABLE users (id INTEGER PRIMARY KEY)")

	if err := Run(db, dir); err != nil {
		t.Fatalf("run: %v", err)
	}
	// users table survived (001 was baselined, not executed)
	if !db.Migrator().HasTable("users") {
		t.Fatal("users table should survive baselining")
	}
	if count(db, "schema_migrations") != 1 {
		t.Fatalf("expected 1 baselined version, got %d", count(db, "schema_migrations"))
	}
}

// Duplicate numeric prefixes (038_a / 038_b) must both apply — version is keyed by
// filename, not just the prefix, so the second is not silently skipped.
func TestRun_AppliesDuplicateNumericPrefixes(t *testing.T) {
	dir := t.TempDir()
	writeMig(t, dir, "001_init.sql", "SELECT 1;")
	db := openDB(t)
	db.Exec("CREATE TABLE users (id INTEGER PRIMARY KEY)")

	if err := Run(db, dir); err != nil {
		t.Fatalf("baseline run: %v", err)
	}
	writeMig(t, dir, "038_a.sql", "CREATE TABLE widgets_a (id INTEGER PRIMARY KEY);")
	writeMig(t, dir, "038_b.sql", "CREATE TABLE widgets_b (id INTEGER PRIMARY KEY);")
	if err := Run(db, dir); err != nil {
		t.Fatalf("apply run: %v", err)
	}
	if !db.Migrator().HasTable("widgets_a") || !db.Migrator().HasTable("widgets_b") {
		t.Fatal("both 038 migrations should have applied")
	}
}

// A fresh install baselined by the installer must not re-execute its migrations.
func TestRun_SkipsBaselinedFreshInstall(t *testing.T) {
	dir := t.TempDir()
	writeMig(t, dir, "001_init.sql", "CREATE TABLE would_error (id INT);")
	writeMig(t, dir, "041_backfill.sql", "CREATE TABLE reexecuted_marker (id INT);")
	db := openDB(t)
	db.Exec("CREATE TABLE users (id INTEGER PRIMARY KEY)")

	if err := Baseline(db, dir); err != nil {
		t.Fatalf("baseline: %v", err)
	}
	if err := Run(db, dir); err != nil {
		t.Fatalf("run after baseline: %v", err)
	}
	if db.Migrator().HasTable("reexecuted_marker") {
		t.Fatal("baselined migration should not execute on a fresh install")
	}
}

// After baseline, a newly-added migration is applied exactly once.
func TestRun_AppliesNewMigration(t *testing.T) {
	dir := t.TempDir()
	writeMig(t, dir, "001_init.sql", "DROP TABLE users;")
	db := openDB(t)
	db.Exec("CREATE TABLE users (id INTEGER PRIMARY KEY)")

	// First run baselines 001.
	if err := Run(db, dir); err != nil {
		t.Fatalf("baseline run: %v", err)
	}
	// Add a new migration and re-run.
	writeMig(t, dir, "039_add_widgets.sql", "CREATE TABLE widgets (id INTEGER PRIMARY KEY);")
	if err := Run(db, dir); err != nil {
		t.Fatalf("apply run: %v", err)
	}
	if !db.Migrator().HasTable("widgets") {
		t.Fatal("039 should have created widgets")
	}
	if count(db, "schema_migrations") != 2 {
		t.Fatalf("expected 2 versions recorded, got %d", count(db, "schema_migrations"))
	}
	// Idempotent: running again does nothing and doesn't error.
	if err := Run(db, dir); err != nil {
		t.Fatalf("re-run: %v", err)
	}
	if count(db, "schema_migrations") != 2 {
		t.Fatalf("re-run should not re-record, got %d", count(db, "schema_migrations"))
	}
}
