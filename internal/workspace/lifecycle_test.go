package workspace

import (
	"context"
	"path/filepath"
	"testing"

	"cms/pkg/tenantfs"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestPublishRevisionActivatesAndArchivesOlderRevision(t *testing.T) {
	t.Parallel()

	db := openLifecycleTestDB(t)
	svc := NewService(db, nil)

	mustLifecycleExec(t, db, `INSERT INTO tenant_site_workspaces (id, tenant_id, active_revision_id, mode, source_type, workspace_status) VALUES (1, 1, 10, 'managed_theme', 'platform_theme', 'active')`)
	mustLifecycleExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, source, storage_path, status) VALUES (10, 1, 1, 1, 'bootstrap', '/tmp/rev10', 'published')`)
	mustLifecycleExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, source, storage_path, status) VALUES (11, 1, 1, 2, 'editor', '/tmp/rev11', 'ready')`)

	summary := `{"pages_total":3}`
	manifest := `{"manifest_version":2}`
	hash := "abc123"
	if err := svc.PublishRevision(context.Background(), ptrUint64(11), &RevisionArtifacts{
		SummaryJSON:   &summary,
		ManifestJSON:  &manifest,
		WorkspaceHash: &hash,
	}); err != nil {
		t.Fatalf("PublishRevision: %v", err)
	}

	var workspace SiteWorkspace
	if err := db.First(&workspace, 1).Error; err != nil {
		t.Fatalf("load workspace: %v", err)
	}
	if workspace.ActiveRevisionID == nil || *workspace.ActiveRevisionID != 11 {
		t.Fatalf("active revision = %v, want 11", workspace.ActiveRevisionID)
	}

	var oldRev WorkspaceRevision
	if err := db.First(&oldRev, 10).Error; err != nil {
		t.Fatalf("load old revision: %v", err)
	}
	if oldRev.Status != RevisionStatusArchived {
		t.Fatalf("old revision status = %q, want archived", oldRev.Status)
	}

	var newRev WorkspaceRevision
	if err := db.First(&newRev, 11).Error; err != nil {
		t.Fatalf("load new revision: %v", err)
	}
	if newRev.Status != RevisionStatusPublished {
		t.Fatalf("new revision status = %q, want published", newRev.Status)
	}
	if newRev.SummaryJSON == nil || *newRev.SummaryJSON != summary {
		t.Fatalf("summary_json = %v, want %s", newRev.SummaryJSON, summary)
	}
	if newRev.ManifestJSON == nil || *newRev.ManifestJSON != manifest {
		t.Fatalf("manifest_json = %v, want %s", newRev.ManifestJSON, manifest)
	}
	if newRev.WorkspaceHash == nil || *newRev.WorkspaceHash != hash {
		t.Fatalf("workspace_hash = %v, want %s", newRev.WorkspaceHash, hash)
	}
}

func TestPublishRevisionArchivesShadowedLegacyPublishedContents(t *testing.T) {
	t.Parallel()

	db := openLifecycleTestDB(t)
	svc := NewService(db, nil)

	mustLifecycleExec(t, db, `INSERT INTO tenant_site_workspaces (id, tenant_id, active_revision_id, mode, source_type, workspace_status) VALUES (1, 1, 10, 'managed_theme', 'platform_theme', 'active')`)
	mustLifecycleExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, source, storage_path, status) VALUES (10, 1, 1, 1, 'bootstrap', '/tmp/rev10', 'published')`)
	mustLifecycleExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, parent_revision_id, source, storage_path, status) VALUES (11, 1, 1, 2, 10, 'editor', '/tmp/rev11', 'draft')`)
	mustLifecycleExec(t, db, `INSERT INTO contents (id, tenant_id, title, slug, type, language, author_id, status, excerpt, content_hash, workspace_revision_id, updated_at)
		VALUES (33, 1, '东晓南奇观之烧烤摊', 'untitled-2', 'post', 'zh', 7, 'published', '', '', NULL, '2026-05-08 00:39:18')`)
	mustLifecycleExec(t, db, `INSERT INTO contents (id, tenant_id, title, slug, type, language, author_id, status, excerpt, content_hash, workspace_revision_id, updated_at)
		VALUES (129, 1, '东晓南奇观之烧烤摊', 'untitled-13', 'post', 'zh', 7, 'published', '', '', 11, '2026-05-12 02:11:24')`)

	if err := svc.PublishRevision(context.Background(), ptrUint64(11), nil); err != nil {
		t.Fatalf("PublishRevision: %v", err)
	}

	var legacy struct {
		Status string `gorm:"column:status"`
	}
	if err := db.Raw(`SELECT status FROM contents WHERE id = 33`).Scan(&legacy).Error; err != nil {
		t.Fatalf("load legacy content: %v", err)
	}
	if legacy.Status != "archived" {
		t.Fatalf("legacy content status = %q, want archived", legacy.Status)
	}
}

func TestScanResidualLegacyContentsReturnsActiveRevisionShadowMatches(t *testing.T) {
	t.Parallel()

	db := openLifecycleTestDB(t)
	svc := NewService(db, nil)

	mustLifecycleExec(t, db, `INSERT INTO tenant_site_workspaces (id, tenant_id, active_revision_id, mode, source_type, workspace_status) VALUES (1, 1, 11, 'managed_theme', 'platform_theme', 'active')`)
	mustLifecycleExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, source, storage_path, status) VALUES (10, 1, 1, 1, 'bootstrap', '/tmp/rev10', 'archived')`)
	mustLifecycleExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, parent_revision_id, source, storage_path, status) VALUES (11, 1, 1, 2, 10, 'editor', '/tmp/rev11', 'published')`)
	mustLifecycleExec(t, db, `INSERT INTO contents (id, tenant_id, title, slug, type, language, author_id, status, excerpt, content_hash, workspace_revision_id, updated_at)
		VALUES (33, 1, '东晓南奇观之烧烤摊', 'untitled-2', 'post', 'zh', 7, 'published', '', '', NULL, '2026-05-08 00:39:18')`)
	mustLifecycleExec(t, db, `INSERT INTO contents (id, tenant_id, title, slug, type, language, author_id, status, excerpt, content_hash, logical_path, workspace_revision_id, updated_at)
		VALUES (129, 1, '东晓南奇观之烧烤摊', 'untitled-13', 'post', 'zh', 7, 'published', '', '', 'status/untitled-13/index.md', 11, '2026-05-12 02:11:24')`)

	rows, err := svc.ScanResidualLegacyContents(context.Background(), 1)
	if err != nil {
		t.Fatalf("ScanResidualLegacyContents: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	if rows[0].LegacyContentID != 33 || rows[0].WorkspaceContentID != 129 {
		t.Fatalf("unexpected row: %#v", rows[0])
	}
	if rows[0].ActiveRevisionID != 11 {
		t.Fatalf("active revision = %d, want 11", rows[0].ActiveRevisionID)
	}
}

func TestMarkRevisionBuildingAndFailed(t *testing.T) {
	t.Parallel()

	db := openLifecycleTestDB(t)
	svc := NewService(db, nil)

	mustLifecycleExec(t, db, `INSERT INTO tenant_site_workspaces (id, tenant_id, mode, source_type, workspace_status) VALUES (2, 2, 'managed_theme', 'platform_theme', 'active')`)
	mustLifecycleExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, source, storage_path, status) VALUES (21, 2, 2, 1, 'bootstrap', '/tmp/rev21', 'ready')`)

	if err := svc.MarkRevisionBuilding(context.Background(), ptrUint64(21)); err != nil {
		t.Fatalf("MarkRevisionBuilding: %v", err)
	}
	if err := svc.MarkRevisionFailed(context.Background(), ptrUint64(21)); err != nil {
		t.Fatalf("MarkRevisionFailed: %v", err)
	}

	var rev WorkspaceRevision
	if err := db.First(&rev, 21).Error; err != nil {
		t.Fatalf("load revision: %v", err)
	}
	if rev.Status != RevisionStatusFailed {
		t.Fatalf("revision status = %q, want failed", rev.Status)
	}
}

func TestMarkRevisionLifecyclePhases(t *testing.T) {
	t.Parallel()

	db := openLifecycleTestDB(t)
	svc := NewService(db, nil)

	mustLifecycleExec(t, db, `INSERT INTO tenant_site_workspaces (id, tenant_id, mode, source_type, workspace_status) VALUES (3, 3, 'managed_theme', 'platform_theme', 'active')`)
	mustLifecycleExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, source, storage_path, status) VALUES (31, 3, 3, 1, 'bootstrap', '/tmp/rev31', 'draft')`)

	for _, step := range []struct {
		name   string
		status string
		fn     func(context.Context, *uint64) error
	}{
		{name: "materialized", status: RevisionStatusMaterialized, fn: svc.MarkRevisionMaterialized},
		{name: "built", status: RevisionStatusBuilt, fn: svc.MarkRevisionBuilt},
		{name: "verified", status: RevisionStatusVerified, fn: svc.MarkRevisionVerified},
	} {
		if err := step.fn(context.Background(), ptrUint64(31)); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		var rev WorkspaceRevision
		if err := db.First(&rev, 31).Error; err != nil {
			t.Fatalf("load revision after %s: %v", step.name, err)
		}
		if rev.Status != step.status {
			t.Fatalf("revision status after %s = %q, want %q", step.name, rev.Status, step.status)
		}
	}
}

func TestCreateDraftRevisionIncrementsRevisionNumber(t *testing.T) {
	t.Parallel()

	db := openLifecycleTestDB(t)
	svc := NewService(db, nil)

	mustLifecycleExec(t, db, `INSERT INTO tenant_site_workspaces (id, tenant_id, mode, source_type, workspace_status) VALUES (4, 4, 'managed_theme', 'platform_theme', 'active')`)
	mustLifecycleExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, source, storage_path, status) VALUES (40, 4, 4, 1, 'bootstrap', '/tmp/rev40', 'published')`)

	createdBy := uint64(99)
	parentID := uint64(40)
	rev, err := svc.CreateDraftRevision(context.Background(), CreateDraftRevisionInput{
		WorkspaceID:        4,
		TenantID:           4,
		ParentRevisionID:   &parentID,
		Source:             RevisionSourceEditor,
		CreatedBy:          &createdBy,
		InitialStoragePath: "/tmp/rev41",
	})
	if err != nil {
		t.Fatalf("CreateDraftRevision: %v", err)
	}
	if rev == nil {
		t.Fatalf("expected draft revision")
	}
	if rev.RevisionNo != 2 {
		t.Fatalf("revision_no = %d, want 2", rev.RevisionNo)
	}
	if rev.Status != RevisionStatusDraft {
		t.Fatalf("status = %q, want draft", rev.Status)
	}
	if rev.ParentRevisionID == nil || *rev.ParentRevisionID != 40 {
		t.Fatalf("parent_revision_id = %v, want 40", rev.ParentRevisionID)
	}
}

func TestRollbackToRevisionReactivatesTarget(t *testing.T) {
	t.Parallel()

	db := openLifecycleTestDB(t)
	svc := NewService(db, nil)

	mustLifecycleExec(t, db, `INSERT INTO tenant_site_workspaces (id, tenant_id, active_revision_id, mode, source_type, workspace_status) VALUES (5, 5, 51, 'managed_theme', 'platform_theme', 'active')`)
	mustLifecycleExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, source, storage_path, status) VALUES (50, 5, 5, 1, 'bootstrap', '/tmp/rev50', 'archived')`)
	mustLifecycleExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, source, storage_path, status) VALUES (51, 5, 5, 2, 'editor', '/tmp/rev51', 'published')`)
	mustLifecycleExec(t, db, `INSERT INTO contents (id, tenant_id, slug, status, workspace_revision_id) VALUES (900, 5, 'live-article', 'published', 51)`)

	if err := svc.RollbackToRevision(context.Background(), ptrUint64(50)); err != nil {
		t.Fatalf("RollbackToRevision: %v", err)
	}

	var workspace SiteWorkspace
	if err := db.First(&workspace, 5).Error; err != nil {
		t.Fatalf("load workspace: %v", err)
	}
	if workspace.ActiveRevisionID == nil || *workspace.ActiveRevisionID != 50 {
		t.Fatalf("active revision = %v, want 50", workspace.ActiveRevisionID)
	}

	var rev50 WorkspaceRevision
	if err := db.First(&rev50, 50).Error; err != nil {
		t.Fatalf("load rev50: %v", err)
	}
	if rev50.Status != RevisionStatusPublished {
		t.Fatalf("rev50 status = %q, want published", rev50.Status)
	}

	var rev51 WorkspaceRevision
	if err := db.First(&rev51, 51).Error; err != nil {
		t.Fatalf("load rev51: %v", err)
	}
	if rev51.Status != RevisionStatusArchived {
		t.Fatalf("rev51 status = %q, want archived", rev51.Status)
	}

	var contentRevisionID uint64
	if err := db.Table("contents").Select("workspace_revision_id").Where("id = ?", 900).Scan(&contentRevisionID).Error; err != nil {
		t.Fatalf("load content revision: %v", err)
	}
	if contentRevisionID != 50 {
		t.Fatalf("content workspace_revision_id = %d, want 50 (re-pointed from archived revision)", contentRevisionID)
	}
}

func TestCreateDraftRevisionForTenantUsesActiveRevisionAndStoragePath(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	mgr := tenantfs.NewManager(filepath.Join(root, "tenants"), filepath.Join(root, "themes"))
	db := openLifecycleTestDB(t)
	svc := NewService(db, mgr)

	mustLifecycleExec(t, db, `INSERT INTO tenants (id, slug, deleted_at) VALUES (6, 'alice', NULL)`)
	mustLifecycleExec(t, db, `INSERT INTO tenant_theme_config (tenant_id, theme_mode, theme_name) VALUES (6, 'platform', 'default')`)
	mustLifecycleExec(t, db, `INSERT INTO tenant_site_workspaces (id, tenant_id, active_revision_id, mode, source_type, workspace_status) VALUES (6, 6, 60, 'managed_theme', 'platform_theme', 'active')`)
	mustLifecycleExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, source, storage_path, status) VALUES (60, 6, 6, 1, 'bootstrap', '/tmp/rev60', 'published')`)

	userID := uint64(88)
	ws, rev, err := svc.CreateDraftRevisionForTenant(context.Background(), 6, RevisionSourceEditor, &userID)
	if err != nil {
		t.Fatalf("CreateDraftRevisionForTenant: %v", err)
	}
	if ws == nil || rev == nil {
		t.Fatalf("expected workspace and revision")
	}
	if rev.RevisionNo != 2 {
		t.Fatalf("revision_no = %d, want 2", rev.RevisionNo)
	}
	if rev.ParentRevisionID == nil || *rev.ParentRevisionID != 60 {
		t.Fatalf("parent_revision_id = %v, want 60", rev.ParentRevisionID)
	}
	wantStorage := mgr.WorkspaceRevisionDir("alice", rev.ID)
	if rev.StoragePath != wantStorage {
		t.Fatalf("storage_path = %q, want %q", rev.StoragePath, wantStorage)
	}

	var layerCount int64
	if err := db.Table("tenant_workspace_layers").Where("revision_id = ?", rev.ID).Count(&layerCount).Error; err != nil {
		t.Fatalf("count layers: %v", err)
	}
	if layerCount < 2 {
		t.Fatalf("layer_count = %d, want at least 2", layerCount)
	}
}

func TestCreateDraftRevisionForTenantReusesLatestDraftForSameParent(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	mgr := tenantfs.NewManager(filepath.Join(root, "tenants"), filepath.Join(root, "themes"))
	db := openLifecycleTestDB(t)
	svc := NewService(db, mgr)

	mustLifecycleExec(t, db, `INSERT INTO tenants (id, slug, deleted_at) VALUES (7, 'bruce', NULL)`)
	mustLifecycleExec(t, db, `INSERT INTO tenant_theme_config (tenant_id, theme_mode, theme_name) VALUES (7, 'platform', 'default')`)
	mustLifecycleExec(t, db, `INSERT INTO tenant_site_workspaces (id, tenant_id, active_revision_id, mode, source_type, workspace_status) VALUES (7, 7, 70, 'managed_theme', 'platform_theme', 'active')`)
	mustLifecycleExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, source, storage_path, status) VALUES (70, 7, 7, 1, 'bootstrap', '/tmp/rev70', 'published')`)
	mustLifecycleExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, parent_revision_id, source, storage_path, status) VALUES (71, 7, 7, 2, 70, 'editor', '/tmp/rev71', 'previewed')`)

	ws, rev, err := svc.CreateDraftRevisionForTenant(context.Background(), 7, RevisionSourceEditor, nil)
	if err != nil {
		t.Fatalf("CreateDraftRevisionForTenant: %v", err)
	}
	if ws == nil || rev == nil {
		t.Fatalf("expected workspace and revision")
	}
	if rev.ID != 71 {
		t.Fatalf("revision id = %d, want 71", rev.ID)
	}

	var count int64
	if err := db.Table("tenant_workspace_revisions").Where("workspace_id = ?", 7).Count(&count).Error; err != nil {
		t.Fatalf("count revisions: %v", err)
	}
	if count != 2 {
		t.Fatalf("revision count = %d, want 2", count)
	}
}

func openLifecycleTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	stmts := []string{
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
			read_only BOOLEAN DEFAULT 0,
			checksum TEXT NULL,
			meta_json TEXT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE TABLE tenants (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			slug TEXT NOT NULL,
			deleted_at DATETIME NULL
		);`,
		`CREATE TABLE contents (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			tenant_id INTEGER NOT NULL,
			title TEXT,
			slug TEXT,
			type TEXT,
			language TEXT,
			author_id INTEGER,
			status TEXT,
			excerpt TEXT NULL,
			content_hash TEXT NULL,
			source_path TEXT NULL,
			logical_path TEXT NULL,
			workspace_revision_id INTEGER NULL,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			deleted_at DATETIME NULL
		);`,
		`CREATE TABLE tenant_theme_config (
			tenant_id INTEGER PRIMARY KEY,
			theme_mode TEXT,
			theme_name TEXT,
			theme_id INTEGER NULL
		);`,
	}
	for _, stmt := range stmts {
		mustLifecycleExec(t, db, stmt)
	}
	return db
}

func mustLifecycleExec(t *testing.T, db *gorm.DB, sql string) {
	t.Helper()
	if err := db.Exec(sql).Error; err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

func ptrUint64(v uint64) *uint64 {
	return &v
}

// A stale build that finishes after a newer revision is already active must not
// move the active pointer backwards or archive the newer revision.
func TestPublishRevisionIgnoresOlderRevision(t *testing.T) {
	t.Parallel()

	db := openLifecycleTestDB(t)
	svc := NewService(db, nil)

	mustLifecycleExec(t, db, `INSERT INTO tenant_site_workspaces (id, tenant_id, active_revision_id, mode, source_type, workspace_status) VALUES (1, 1, 11, 'managed_theme', 'platform_theme', 'active')`)
	mustLifecycleExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, source, storage_path, status) VALUES (10, 1, 1, 1, 'editor', '/tmp/rev10', 'built')`)
	mustLifecycleExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, source, storage_path, status) VALUES (11, 1, 1, 2, 'editor', '/tmp/rev11', 'published')`)

	if err := svc.PublishRevision(context.Background(), ptrUint64(10), nil); err != nil {
		t.Fatalf("PublishRevision: %v", err)
	}

	var ws SiteWorkspace
	db.First(&ws, 1)
	if ws.ActiveRevisionID == nil || *ws.ActiveRevisionID != 11 {
		t.Fatalf("active revision = %v, want 11 (newer must win)", ws.ActiveRevisionID)
	}
	var oldRev, newRev WorkspaceRevision
	db.First(&oldRev, 10)
	db.First(&newRev, 11)
	if oldRev.Status == RevisionStatusPublished {
		t.Fatal("older revision must not be published")
	}
	if newRev.Status != RevisionStatusPublished {
		t.Fatalf("newer revision status = %q, want published", newRev.Status)
	}
}

// A stale preview/failed/building transition must not downgrade an already
// published revision (e.g. preview build finishes after a publish).
func TestRevisionStatusDoesNotDowngradePublished(t *testing.T) {
	t.Parallel()

	db := openLifecycleTestDB(t)
	svc := NewService(db, nil)
	mustLifecycleExec(t, db, `INSERT INTO tenant_site_workspaces (id, tenant_id, active_revision_id, mode, source_type, workspace_status) VALUES (1, 1, 10, 'managed_theme', 'platform_theme', 'active')`)
	mustLifecycleExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, source, storage_path, status) VALUES (10, 1, 1, 1, 'editor', '/tmp/rev10', 'published')`)

	for _, fn := range []func(context.Context, *uint64) error{
		svc.MarkRevisionBuilding,
		svc.MarkRevisionPreviewed,
		svc.MarkRevisionFailed,
	} {
		if err := fn(context.Background(), ptrUint64(10)); err != nil {
			t.Fatalf("status transition: %v", err)
		}
		var rev WorkspaceRevision
		db.First(&rev, 10)
		if rev.Status != RevisionStatusPublished {
			t.Fatalf("status = %q, want published", rev.Status)
		}
	}
}
