package workspace

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"cms/pkg/tenantfs"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestBackfillTenantWorkspacesCreatesBootstrapWorkspace(t *testing.T) {
	t.Parallel()

	db := openWorkspaceTestDB(t)
	root := t.TempDir()
	mgr := tenantfs.NewManager(filepath.Join(root, "tenants"), filepath.Join(root, "themes"))
	svc := NewService(db, mgr)

	mustExec(t, db, `INSERT INTO tenants (id, slug) VALUES (1, 'alice')`)
	mustExec(t, db, `INSERT INTO tenant_theme_config (tenant_id, theme_mode, theme_name) VALUES (1, 'marketplace', 'PaperMod')`)

	report, err := svc.BackfillTenantWorkspaces(context.Background(), BackfillOptions{})
	if err != nil {
		t.Fatalf("BackfillTenantWorkspaces: %v", err)
	}
	if report.Scanned != 1 || report.Changed != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
	if len(report.Results) != 1 {
		t.Fatalf("results = %d, want 1", len(report.Results))
	}
	result := report.Results[0]
	if !result.WorkspaceCreated || !result.RevisionCreated || result.LayersEnsured != 2 {
		t.Fatalf("unexpected result: %+v", result)
	}

	var workspaces int64
	if err := db.Table("tenant_site_workspaces").Count(&workspaces).Error; err != nil {
		t.Fatalf("count workspaces: %v", err)
	}
	if workspaces != 1 {
		t.Fatalf("workspace count = %d, want 1", workspaces)
	}

	baseThemeFile := filepath.Join(mgr.WorkspaceSourceDir("alice", result.RevisionID), "base")
	if _, err := os.Stat(baseThemeFile); err != nil {
		t.Fatalf("workspace source dir missing: %v", err)
	}
}

func TestBackfillTenantWorkspacesHealsExistingWorkspace(t *testing.T) {
	t.Parallel()

	db := openWorkspaceTestDB(t)
	root := t.TempDir()
	mgr := tenantfs.NewManager(filepath.Join(root, "tenants"), filepath.Join(root, "themes"))
	svc := NewService(db, mgr)

	mustExec(t, db, `INSERT INTO tenants (id, slug) VALUES (2, 'bruce')`)
	mustExec(t, db, `INSERT INTO tenant_theme_config (tenant_id, theme_mode, theme_name) VALUES (2, 'custom', 'Doks')`)
	mustExec(t, db, `INSERT INTO tenant_site_workspaces (id, tenant_id, mode, source_type, workspace_status) VALUES (10, 2, '', '', 'active')`)
	mustExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, source, storage_path, status) VALUES (20, 10, 2, 1, 'bootstrap', 'workspaces/revisions/bootstrap-pending', 'ready')`)

	report, err := svc.BackfillTenantWorkspaces(context.Background(), BackfillOptions{TenantID: 2})
	if err != nil {
		t.Fatalf("BackfillTenantWorkspaces: %v", err)
	}
	if report.Changed != 1 {
		t.Fatalf("expected changed report: %+v", report)
	}
	result := report.Results[0]
	if !result.RevisionActivated || !result.StorageEnsured || result.LayersEnsured != 2 {
		t.Fatalf("unexpected result: %+v", result)
	}

	var workspace SiteWorkspace
	if err := db.First(&workspace, 10).Error; err != nil {
		t.Fatalf("load workspace: %v", err)
	}
	if workspace.ActiveRevisionID == nil || *workspace.ActiveRevisionID != 20 {
		t.Fatalf("active revision = %v, want 20", workspace.ActiveRevisionID)
	}
	if workspace.Mode != ModeHugoTheme || workspace.SourceType != SourceCustomZip {
		t.Fatalf("workspace mode/source = %s/%s", workspace.Mode, workspace.SourceType)
	}

	var revision WorkspaceRevision
	if err := db.First(&revision, 20).Error; err != nil {
		t.Fatalf("load revision: %v", err)
	}
	wantStorage := mgr.WorkspaceRevisionDir("bruce", 20)
	if revision.StoragePath != wantStorage {
		t.Fatalf("storage_path = %q, want %q", revision.StoragePath, wantStorage)
	}

	var layerCount int64
	if err := db.Table("tenant_workspace_layers").Where("revision_id = ?", 20).Count(&layerCount).Error; err != nil {
		t.Fatalf("count layers: %v", err)
	}
	if layerCount != 2 {
		t.Fatalf("layer count = %d, want 2", layerCount)
	}
}

func TestBackfillTenantWorkspacesDryRunDoesNotPersist(t *testing.T) {
	t.Parallel()

	db := openWorkspaceTestDB(t)
	root := t.TempDir()
	mgr := tenantfs.NewManager(filepath.Join(root, "tenants"), filepath.Join(root, "themes"))
	svc := NewService(db, mgr)

	mustExec(t, db, `INSERT INTO tenants (id, slug) VALUES (3, 'dryrun')`)

	report, err := svc.BackfillTenantWorkspaces(context.Background(), BackfillOptions{DryRun: true})
	if err != nil {
		t.Fatalf("BackfillTenantWorkspaces dry-run: %v", err)
	}
	if report.Changed != 1 {
		t.Fatalf("dry-run report = %+v", report)
	}

	var workspaces int64
	if err := db.Table("tenant_site_workspaces").Count(&workspaces).Error; err != nil {
		t.Fatalf("count workspaces: %v", err)
	}
	if workspaces != 0 {
		t.Fatalf("workspace count after dry-run = %d, want 0", workspaces)
	}
}

func openWorkspaceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}

	stmts := []string{
		`CREATE TABLE tenants (
			id INTEGER PRIMARY KEY,
			slug TEXT NOT NULL,
			deleted_at DATETIME NULL
		);`,
		`CREATE TABLE tenant_theme_config (
			tenant_id INTEGER PRIMARY KEY,
			theme_mode TEXT,
			theme_name TEXT,
			theme_id INTEGER NULL
		);`,
		`CREATE TABLE tenant_site_workspaces (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			tenant_id INTEGER NOT NULL,
			mode TEXT,
			source_type TEXT,
			active_revision_id INTEGER NULL,
			base_theme_id INTEGER NULL,
			base_theme_name TEXT NULL,
			import_artifact_id INTEGER NULL,
			repo_url TEXT NULL,
			repo_branch TEXT NULL,
			workspace_status TEXT,
			capabilities_json TEXT NULL,
			settings_json TEXT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE TABLE tenant_workspace_revisions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			workspace_id INTEGER NOT NULL,
			tenant_id INTEGER NOT NULL,
			revision_no INTEGER NOT NULL,
			parent_revision_id INTEGER NULL,
			source TEXT,
			storage_path TEXT NOT NULL,
			workspace_hash TEXT NULL,
			summary_json TEXT NULL,
			manifest_json TEXT NULL,
			status TEXT,
			created_by INTEGER NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE TABLE tenant_workspace_layers (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			revision_id INTEGER NOT NULL,
			tenant_id INTEGER NOT NULL,
			layer_type TEXT NOT NULL,
			source_ref TEXT NULL,
			mount_target TEXT,
			priority INTEGER NOT NULL,
			read_only INTEGER NOT NULL,
			checksum TEXT NULL,
			meta_json TEXT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);`,
	}
	for _, stmt := range stmts {
		mustExec(t, db, stmt)
	}
	return db
}

func mustExec(t *testing.T, db *gorm.DB, sql string) {
	t.Helper()
	if err := db.Exec(sql).Error; err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}
