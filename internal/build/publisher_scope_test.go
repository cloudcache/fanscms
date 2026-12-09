package build

import (
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestResolveWorkspaceContentScopeImportedSiteDisablesLegacyNil(t *testing.T) {
	t.Parallel()

	db, err := gorm.Open(sqlite.Open("file:workspace-scope?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	for _, ddl := range []string{
		`CREATE TABLE tenant_site_workspaces (id INTEGER PRIMARY KEY, tenant_id INTEGER, mode TEXT, active_revision_id INTEGER);`,
		`CREATE TABLE tenant_workspace_revisions (id INTEGER PRIMARY KEY, workspace_id INTEGER, parent_revision_id INTEGER);`,
	} {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatalf("create table failed: %v", err)
		}
	}
	if err := db.Exec(`INSERT INTO tenant_site_workspaces (id, tenant_id, mode, active_revision_id) VALUES (11, 2, 'imported_site', 102)`).Error; err != nil {
		t.Fatalf("seed workspace: %v", err)
	}
	if err := db.Exec(`INSERT INTO tenant_workspace_revisions (id, workspace_id, parent_revision_id) VALUES (101, 11, NULL), (102, 11, 101)`).Error; err != nil {
		t.Fatalf("seed revisions: %v", err)
	}

	revisionID := uint64(102)
	scope, err := resolveWorkspaceContentScope(db, 2, &revisionID, BuildInputModeOverlay)
	if err != nil {
		t.Fatalf("resolveWorkspaceContentScope: %v", err)
	}
	if scope.AllowLegacyNil {
		t.Fatalf("imported_site should disable legacy nil content fallback: %+v", scope)
	}
	if len(scope.RevisionIDs) != 2 || scope.RevisionIDs[0] != 102 || scope.RevisionIDs[1] != 101 {
		t.Fatalf("unexpected revision chain: %+v", scope.RevisionIDs)
	}
}

func TestDedupeWorkspaceContentRowsPrefersNearestRevision(t *testing.T) {
	t.Parallel()

	now := time.Now()
	scope := &workspaceContentScope{
		AllowLegacyNil: false,
		RevisionPriority: map[uint64]int{
			102: 0,
			101: 1,
		},
	}
	older := uint64(101)
	newer := uint64(102)
	rows := []prefetchedContentRow{
		{
			ID:                  1,
			Title:               "Old Hello",
			Slug:                "hello",
			Type:                "post",
			LogicalPath:         "posts/hello.md",
			PublishedAt:         &now,
			UpdatedAt:           now,
			WorkspaceRevisionID: &older,
		},
		{
			ID:                  2,
			Title:               "New Hello",
			Slug:                "hello",
			Type:                "post",
			LogicalPath:         "posts/hello.md",
			PublishedAt:         &now,
			UpdatedAt:           now.Add(time.Minute),
			WorkspaceRevisionID: &newer,
		},
		{
			ID:          3,
			Title:       "Another",
			Slug:        "another",
			Type:        "post",
			LogicalPath: "posts/another.md",
			PublishedAt: &now,
			UpdatedAt:   now,
		},
	}

	got := dedupeWorkspaceContentRows(rows, scope)
	if len(got) != 2 {
		t.Fatalf("deduped rows = %d, want 2", len(got))
	}
	if got[0].Title != "New Hello" && got[1].Title != "New Hello" {
		t.Fatalf("expected nearest revision content to win, got %#v", got)
	}
}
