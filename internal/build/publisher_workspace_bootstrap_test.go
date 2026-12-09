package build

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cms/internal/workspace"
	"cms/pkg/tenantfs"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func mustCreatePublisherWorkspaceSchema(t *testing.T, db *gorm.DB) {
	t.Helper()
	for _, ddl := range []string{
		`CREATE TABLE tenants (
			id INTEGER PRIMARY KEY,
			creator_id INTEGER,
			slug TEXT,
			name TEXT,
			plan TEXT,
			status TEXT,
			language TEXT,
			created_at DATETIME,
			updated_at DATETIME,
			deleted_at DATETIME
		);`,
		`CREATE TABLE tenant_theme_config (
			tenant_id INTEGER PRIMARY KEY,
			theme_mode TEXT,
			theme_name TEXT,
			theme_id INTEGER,
			created_at DATETIME,
			updated_at DATETIME
		);`,
		`CREATE TABLE build_jobs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			tenant_id INTEGER,
			status TEXT,
			priority INTEGER,
			reason TEXT,
			git_mode TEXT,
			commit_hash TEXT,
			git_repo_url TEXT,
			git_branch TEXT,
			workspace_revision_id INTEGER,
			build_input_mode TEXT,
			manifest_version INTEGER,
			workspace_hash TEXT,
			content_ids TEXT,
			full_rebuild INTEGER,
			generation INTEGER DEFAULT 1,
			worker_id TEXT,
			started_at DATETIME,
			finished_at DATETIME,
			duration_ms INTEGER,
			pages_built INTEGER,
			output_commit TEXT,
			error_log TEXT,
			diagnostics_json TEXT,
			render_summary_json TEXT,
			error_file TEXT,
			error_line INTEGER,
			retry_count INTEGER,
			max_retry INTEGER,
			created_at DATETIME,
			updated_at DATETIME
		);`,
		`CREATE TABLE tenant_site_workspaces (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			tenant_id INTEGER,
			mode TEXT,
			source_type TEXT,
			active_revision_id INTEGER,
			base_theme_id INTEGER,
			base_theme_name TEXT,
			import_artifact_id INTEGER,
			repo_url TEXT,
			repo_branch TEXT,
			workspace_status TEXT,
			capabilities_json TEXT,
			settings_json TEXT,
			created_at DATETIME,
			updated_at DATETIME
		);`,
		`CREATE UNIQUE INDEX uk_workspace_tenant_pub ON tenant_site_workspaces(tenant_id);`,
		`CREATE TABLE tenant_workspace_revisions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			workspace_id INTEGER,
			tenant_id INTEGER,
			revision_no INTEGER,
			parent_revision_id INTEGER,
			source TEXT,
			storage_path TEXT,
			workspace_hash TEXT,
			summary_json TEXT,
			manifest_json TEXT,
			status TEXT,
			created_by INTEGER,
			created_at DATETIME
		);`,
		`CREATE UNIQUE INDEX uk_workspace_revision_no_pub ON tenant_workspace_revisions(workspace_id, revision_no);`,
		`CREATE TABLE tenant_workspace_layers (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			revision_id INTEGER,
			tenant_id INTEGER,
			layer_type TEXT,
			source_ref TEXT,
			mount_target TEXT,
			priority INTEGER,
			read_only INTEGER,
			checksum TEXT,
			meta_json TEXT,
			created_at DATETIME
		);`,
	} {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatalf("create table failed: %v\nsql=%s", err, ddl)
		}
	}
}

func TestPublishBuildEnsuresBootstrapWorkspaceRevisionWhenMissing(t *testing.T) {
	t.Parallel()

	db, err := gorm.Open(sqlite.Open("file:publisher-bootstrap?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	mustCreatePublisherWorkspaceSchema(t, db)

	if err := db.Exec(`INSERT INTO tenants (id, creator_id, slug, name, plan, status, language, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		2, 22, "alice", "Alice", "free", "active", "zh").Error; err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	if err := db.Exec(`INSERT INTO tenant_theme_config (tenant_id, theme_mode, theme_name, created_at, updated_at) VALUES (?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		2, "platform", "default").Error; err != nil {
		t.Fatalf("seed tenant theme: %v", err)
	}

	root := t.TempDir()
	manager := tenantfs.NewManager(filepath.Join(root, "tenants"), filepath.Join(root, "themes"))
	wsSvc := workspace.NewService(db, manager)
	publisher := NewBuildPublisher(db, nil)
	publisher.SetWorkspaceService(wsSvc)

	buildID, err := publisher.PublishBuild(context.Background(), 2, "manual_publish", WithFullRebuild())
	if err != nil && !errors.Is(err, ErrBuildQueueDisabled) {
		t.Fatalf("PublishBuild: %v", err)
	}
	if buildID == 0 {
		t.Fatalf("expected build id")
	}

	var row struct {
		WorkspaceRevisionID *uint64 `gorm:"column:workspace_revision_id"`
		BuildInputMode      string  `gorm:"column:build_input_mode"`
	}
	if err := db.Raw(`SELECT workspace_revision_id, build_input_mode FROM build_jobs WHERE id = ?`, buildID).Scan(&row).Error; err != nil {
		t.Fatalf("query build job: %v", err)
	}
	if row.WorkspaceRevisionID == nil || *row.WorkspaceRevisionID == 0 {
		t.Fatalf("expected bootstrap workspace revision on build job: %#v", row)
	}
	if row.BuildInputMode != BuildInputModeOverlay {
		t.Fatalf("build input mode = %q, want %q", row.BuildInputMode, BuildInputModeOverlay)
	}

	var ws struct {
		ActiveRevisionID *uint64 `gorm:"column:active_revision_id"`
	}
	if err := db.Raw(`SELECT active_revision_id FROM tenant_site_workspaces WHERE tenant_id = ? LIMIT 1`, 2).Scan(&ws).Error; err != nil {
		t.Fatalf("query workspace: %v", err)
	}
	if ws.ActiveRevisionID == nil || row.WorkspaceRevisionID == nil || *ws.ActiveRevisionID != *row.WorkspaceRevisionID {
		t.Fatalf("workspace active revision = %#v, build job revision = %#v", ws, row)
	}

	if _, err := os.Stat(manager.WorkspaceMaterializedDir("alice", *row.WorkspaceRevisionID)); err != nil {
		t.Fatalf("expected bootstrap materialized dir: %v", err)
	}
}

func TestPublishBuildWithoutWorkspaceTablesKeepsLegacyMode(t *testing.T) {
	t.Parallel()

	db, err := gorm.Open(sqlite.Open("file:publisher-legacy?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.Exec(`CREATE TABLE build_jobs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		tenant_id INTEGER,
		status TEXT,
		priority INTEGER,
		reason TEXT,
		git_mode TEXT,
		commit_hash TEXT,
		git_repo_url TEXT,
		git_branch TEXT,
		workspace_revision_id INTEGER,
		build_input_mode TEXT,
		manifest_version INTEGER,
		workspace_hash TEXT,
		content_ids TEXT,
		full_rebuild INTEGER,
		generation INTEGER DEFAULT 1,
		worker_id TEXT,
		started_at DATETIME,
		finished_at DATETIME,
		duration_ms INTEGER,
		pages_built INTEGER,
		output_commit TEXT,
		error_log TEXT,
		diagnostics_json TEXT,
		render_summary_json TEXT,
		error_file TEXT,
		error_line INTEGER,
		retry_count INTEGER,
		max_retry INTEGER,
		created_at DATETIME,
		updated_at DATETIME
	);`).Error; err != nil {
		t.Fatalf("create build_jobs: %v", err)
	}

	publisher := NewBuildPublisher(db, nil)
	buildID, err := publisher.PublishBuild(context.Background(), 9, "manual_publish", WithFullRebuild())
	if err != nil && !errors.Is(err, ErrBuildQueueDisabled) {
		t.Fatalf("PublishBuild legacy: %v", err)
	}

	var row struct {
		WorkspaceRevisionID *uint64   `gorm:"column:workspace_revision_id"`
		BuildInputMode      string    `gorm:"column:build_input_mode"`
		Status              string    `gorm:"column:status"`
		CreatedAt           time.Time `gorm:"column:created_at"`
	}
	if err := db.Raw(`SELECT workspace_revision_id, build_input_mode, status, created_at FROM build_jobs WHERE id = ?`, buildID).Scan(&row).Error; err != nil {
		t.Fatalf("query build job: %v", err)
	}
	if row.WorkspaceRevisionID != nil {
		t.Fatalf("expected nil workspace revision in pure legacy mode: %#v", row)
	}
	if row.BuildInputMode != BuildInputModeLegacy {
		t.Fatalf("build input mode = %q, want %q", row.BuildInputMode, BuildInputModeLegacy)
	}
	if row.Status != StatusMQFailed {
		t.Fatalf("status = %q, want %q (MQ disabled)", row.Status, StatusMQFailed)
	}
}

func TestPublishBuildFullRebuildDetectsPublishedContentOutsideActiveRevision(t *testing.T) {
	t.Parallel()

	db, err := gorm.Open(sqlite.Open("file:publisher-stale-workspace?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	mustCreatePublisherWorkspaceSchema(t, db)
	if err := db.Exec(`CREATE TABLE contents (
		id INTEGER PRIMARY KEY,
		tenant_id INTEGER,
		title TEXT,
		slug TEXT,
		status TEXT,
		workspace_revision_id INTEGER,
		updated_at DATETIME,
		deleted_at DATETIME
	);`).Error; err != nil {
		t.Fatalf("create contents: %v", err)
	}
	if err := db.Exec(`INSERT INTO tenant_site_workspaces (id, tenant_id, mode, source_type, active_revision_id, workspace_status)
		VALUES (1, 1, 'managed_theme', 'platform_theme', 9, 'active')`).Error; err != nil {
		t.Fatalf("seed workspace: %v", err)
	}
	if err := db.Exec(`INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, parent_revision_id, source, storage_path, status, created_at)
		VALUES (9, 1, 1, 7, NULL, 'editor', '/tmp/rev9', 'published', CURRENT_TIMESTAMP),
		       (10, 1, 1, 8, 9, 'editor', '/tmp/rev10', 'draft', CURRENT_TIMESTAMP)`).Error; err != nil {
		t.Fatalf("seed revisions: %v", err)
	}
	if err := db.Exec(`INSERT INTO contents (id, tenant_id, title, slug, status, workspace_revision_id, updated_at)
		VALUES (15, 1, 'CentOS', 'centos7-update-gcc-glibc', 'published', 10, CURRENT_TIMESTAMP)`).Error; err != nil {
		t.Fatalf("seed content: %v", err)
	}

	publisher := NewBuildPublisher(db, nil)
	if _, err := publisher.PublishBuild(context.Background(), 1, "full_rebuild", WithFullRebuild()); err == nil {
		t.Fatalf("expected stale workspace content error")
	} else if !strings.Contains(err.Error(), "content_id=15") || !strings.Contains(err.Error(), "workspace_revision_id=10") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPublishBuildFullRebuildAllowsExplicitWorkspaceRevision(t *testing.T) {
	t.Parallel()

	db, err := gorm.Open(sqlite.Open("file:publisher-explicit-workspace?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	mustCreatePublisherWorkspaceSchema(t, db)
	if err := db.Exec(`CREATE TABLE contents (
		id INTEGER PRIMARY KEY,
		tenant_id INTEGER,
		title TEXT,
		slug TEXT,
		status TEXT,
		workspace_revision_id INTEGER,
		updated_at DATETIME,
		deleted_at DATETIME
	);`).Error; err != nil {
		t.Fatalf("create contents: %v", err)
	}
	if err := db.Exec(`INSERT INTO tenant_site_workspaces (id, tenant_id, mode, source_type, active_revision_id, workspace_status)
		VALUES (1, 1, 'managed_theme', 'platform_theme', 9, 'active')`).Error; err != nil {
		t.Fatalf("seed workspace: %v", err)
	}
	if err := db.Exec(`INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, parent_revision_id, source, storage_path, status, created_at)
		VALUES (9, 1, 1, 7, NULL, 'editor', '/tmp/rev9', 'published', CURRENT_TIMESTAMP),
		       (10, 1, 1, 8, 9, 'editor', '/tmp/rev10', 'draft', CURRENT_TIMESTAMP)`).Error; err != nil {
		t.Fatalf("seed revisions: %v", err)
	}
	if err := db.Exec(`INSERT INTO contents (id, tenant_id, title, slug, status, workspace_revision_id, updated_at)
		VALUES (15, 1, 'CentOS', 'centos7-update-gcc-glibc', 'published', 10, CURRENT_TIMESTAMP)`).Error; err != nil {
		t.Fatalf("seed content: %v", err)
	}

	publisher := NewBuildPublisher(db, nil)
	buildID, err := publisher.PublishBuild(context.Background(), 1, "workspace_publish",
		WithWorkspaceRevision(10),
		WithBuildInputMode(BuildInputModeOverlay),
		WithFullRebuild(),
	)
	if err != nil && !errors.Is(err, ErrBuildQueueDisabled) {
		t.Fatalf("PublishBuild explicit revision: %v", err)
	}
	var row struct {
		WorkspaceRevisionID *uint64 `gorm:"column:workspace_revision_id"`
	}
	if err := db.Raw(`SELECT workspace_revision_id FROM build_jobs WHERE id = ?`, buildID).Scan(&row).Error; err != nil {
		t.Fatalf("query build job: %v", err)
	}
	if row.WorkspaceRevisionID == nil || *row.WorkspaceRevisionID != 10 {
		t.Fatalf("workspace_revision_id = %#v, want 10", row.WorkspaceRevisionID)
	}
}

func TestPublishBuildFullRebuildAllowsOlderRevisionContent(t *testing.T) {
	t.Parallel()

	db, err := gorm.Open(sqlite.Open("file:publisher-older-workspace?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	mustCreatePublisherWorkspaceSchema(t, db)
	if err := db.Exec(`CREATE TABLE contents (
		id INTEGER PRIMARY KEY,
		tenant_id INTEGER,
		title TEXT,
		slug TEXT,
		status TEXT,
		workspace_revision_id INTEGER,
		updated_at DATETIME,
		deleted_at DATETIME
	);`).Error; err != nil {
		t.Fatalf("create contents: %v", err)
	}
	if err := db.Exec(`INSERT INTO tenant_site_workspaces (id, tenant_id, mode, source_type, active_revision_id, workspace_status)
		VALUES (1, 1, 'managed_theme', 'platform_theme', 10, 'active')`).Error; err != nil {
		t.Fatalf("seed workspace: %v", err)
	}
	if err := db.Exec(`INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, parent_revision_id, source, storage_path, status, created_at)
		VALUES (9, 1, 1, 7, NULL, 'editor', '/tmp/rev9', 'archived', CURRENT_TIMESTAMP),
		       (10, 1, 1, 8, 9, 'editor', '/tmp/rev10', 'published', CURRENT_TIMESTAMP)`).Error; err != nil {
		t.Fatalf("seed revisions: %v", err)
	}
	if err := db.Exec(`INSERT INTO contents (id, tenant_id, title, slug, status, workspace_revision_id, updated_at)
		VALUES (15, 1, 'Old', 'old-post', 'published', 9, CURRENT_TIMESTAMP)`).Error; err != nil {
		t.Fatalf("seed content: %v", err)
	}

	publisher := NewBuildPublisher(db, nil)
	if _, err := publisher.PublishBuild(context.Background(), 1, "full_rebuild", WithFullRebuild()); err != nil && !errors.Is(err, ErrBuildQueueDisabled) {
		t.Fatalf("PublishBuild should allow older revision content: %v", err)
	}
}
