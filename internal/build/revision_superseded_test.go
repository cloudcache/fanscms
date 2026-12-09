package build

import (
	"context"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupSupersededDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.Exec(`CREATE TABLE tenant_site_workspaces (tenant_id INTEGER PRIMARY KEY, active_revision_id INTEGER)`).Error; err != nil {
		t.Fatalf("create workspaces: %v", err)
	}
	if err := db.Exec(`CREATE TABLE tenant_workspace_revisions (id INTEGER PRIMARY KEY, workspace_id INTEGER, revision_no INTEGER)`).Error; err != nil {
		t.Fatalf("create revisions: %v", err)
	}
	return db
}

func TestRevisionSuperseded(t *testing.T) {
	db := setupSupersededDB(t)
	e := &Executor{db: db}
	ctx := context.Background()

	db.Exec(`INSERT INTO tenant_site_workspaces (tenant_id, active_revision_id) VALUES (1, 11)`)
	db.Exec(`INSERT INTO tenant_workspace_revisions (id, workspace_id, revision_no) VALUES (10, 1, 1), (11, 1, 2)`)

	rev10 := uint64(10)
	rev11 := uint64(11)
	if !e.revisionSuperseded(ctx, 1, &rev10) {
		t.Fatal("rev10 should be superseded by active rev11")
	}
	if e.revisionSuperseded(ctx, 1, &rev11) {
		t.Fatal("rev11 is the active revision and is not superseded")
	}
	var none uint64
	if e.revisionSuperseded(ctx, 1, &none) {
		t.Fatal("zero revision should not be treated as superseded")
	}
}

func TestReleaseContentFromFailedRevision(t *testing.T) {
	db := setupSupersededDB(t)
	// Extra tables for the release path.
	if err := db.Exec(`CREATE TABLE contents (id INTEGER PRIMARY KEY, tenant_id INTEGER, workspace_revision_id INTEGER, status TEXT, deleted_at DATETIME)`).Error; err != nil {
		t.Fatalf("create contents: %v", err)
	}
	db.Exec(`ALTER TABLE tenant_site_workspaces ADD COLUMN active_revision_id INTEGER`)
	db.Exec(`ALTER TABLE tenant_workspace_revisions ADD COLUMN tenant_id INTEGER`)
	db.Exec(`ALTER TABLE tenant_workspace_revisions ADD COLUMN parent_revision_id INTEGER`)

	db.Exec(`INSERT INTO tenant_site_workspaces (tenant_id, active_revision_id) VALUES (1, 47)`)
	db.Exec(`INSERT INTO tenant_workspace_revisions (id, workspace_id, revision_no, tenant_id, parent_revision_id) VALUES (47, 1, 1, 1, NULL), (48, 1, 2, 1, 47)`)
	db.Exec(`INSERT INTO contents (id, tenant_id, workspace_revision_id, status) VALUES (1, 1, 48, 'published')`)

	e := &Executor{db: db}
	failed := uint64(48)
	e.releaseContentFromFailedRevision(context.Background(), &failed)

	var ptr *uint64
	db.Raw(`SELECT workspace_revision_id FROM contents WHERE id = 1`).Scan(&ptr)
	if ptr == nil || *ptr != 47 {
		t.Fatalf("content pointer = %v, want 47", ptr)
	}
}
