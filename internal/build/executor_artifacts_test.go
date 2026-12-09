package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cms/pkg/mq"
	"cms/pkg/tenantfs"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestReadBuildArtifactsFromOutputRoot(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	outputDir := filepath.Join(workDir, "_output")
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		t.Fatalf("mkdir output: %v", err)
	}
	if err := os.WriteFile(filepath.Join(outputDir, "build-summary.json"), []byte(`{"pages_total":2}`), 0o644); err != nil {
		t.Fatalf("write build-summary.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(outputDir, "manifest.v2.json"), []byte(`{"tenant_id":2,"entries":[]}`), 0o644); err != nil {
		t.Fatalf("write manifest.v2.json: %v", err)
	}

	exec := &Executor{}
	artifacts, err := exec.readBuildArtifacts(workDir)
	if err != nil {
		t.Fatalf("readBuildArtifacts: %v", err)
	}
	if artifacts == nil || artifacts.SummaryJSON == nil || artifacts.ManifestJSON == nil || artifacts.WorkspaceHash == nil {
		t.Fatalf("unexpected artifacts: %+v", artifacts)
	}
	if *artifacts.SummaryJSON != `{"pages_total":2}` {
		t.Fatalf("unexpected summary json: %s", *artifacts.SummaryJSON)
	}
	if *artifacts.ManifestJSON != `{"tenant_id":2,"entries":[]}` {
		t.Fatalf("unexpected manifest json: %s", *artifacts.ManifestJSON)
	}
	if len(*artifacts.WorkspaceHash) != 64 {
		t.Fatalf("unexpected workspace hash: %q", *artifacts.WorkspaceHash)
	}
}

func TestPersistPreviewOutputCopiesResolvedBuildOutput(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	manager := tenantfs.NewManager(filepath.Join(root, "tenants"), filepath.Join(root, "themes"))
	if _, err := manager.EnsureWorkspaceRevisionDirs("alice", 7); err != nil {
		t.Fatalf("ensure revision dirs: %v", err)
	}

	buildRoot := filepath.Join(root, "build")
	outDir := filepath.Join(buildRoot, "_output", "@alice", "public", "posts", "hello")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir output: %v", err)
	}
	if err := os.WriteFile(filepath.Join(outDir, "index.html"), []byte("preview-hello"), 0o644); err != nil {
		t.Fatalf("write preview file: %v", err)
	}

	exec := &Executor{tenantFS: manager}
	revisionID := uint64(7)
	if err := exec.persistPreviewOutput("alice", buildRoot, &revisionID); err != nil {
		t.Fatalf("persistPreviewOutput: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(manager.WorkspacePreviewDir("alice", 7), "public", "posts", "hello", "index.html"))
	if err != nil {
		t.Fatalf("read persisted preview: %v", err)
	}
	if string(got) != "preview-hello" {
		t.Fatalf("persisted preview = %q, want preview-hello", string(got))
	}
}

func TestSyncImportExecutionStateUpdatesImportJobAndWorkspace(t *testing.T) {
	t.Parallel()

	db, err := gorm.Open(sqlite.Open("file:build-import-sync?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	for _, ddl := range []string{
		`CREATE TABLE import_jobs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			tenant_id INTEGER,
			status TEXT,
			workspace_revision_id INTEGER,
			summary_json TEXT,
			error_message TEXT,
			finished_at DATETIME
		);`,
		`CREATE TABLE tenant_site_workspaces (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			tenant_id INTEGER,
			active_revision_id INTEGER,
			workspace_status TEXT
		);`,
	} {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatalf("create table failed: %v", err)
		}
	}
	if err := db.Exec(`INSERT INTO tenant_site_workspaces (id, tenant_id, active_revision_id, workspace_status) VALUES (1, 5, 77, 'migrating')`).Error; err != nil {
		t.Fatalf("seed workspace: %v", err)
	}
	if err := db.Exec(`INSERT INTO import_jobs (id, tenant_id, status, workspace_revision_id, summary_json) VALUES (9, 5, 'completed', 77, '{"build":{"stage":"build_queued","status":"queued","build_job_id":42}}')`).Error; err != nil {
		t.Fatalf("seed import job: %v", err)
	}

	exec := &Executor{db: db}
	revID := uint64(77)
	msg := mq.BuildMessage{TenantID: 5, BuildJobID: 42, Reason: "import_execute", WorkspaceRevisionID: &revID}
	hash := "abc123"
	if err := exec.syncImportExecutionSuccess(t.Context(), msg, &buildArtifacts{WorkspaceHash: &hash}); err != nil {
		t.Fatalf("syncImportExecutionSuccess: %v", err)
	}

	var status string
	var summary string
	if err := db.Raw(`SELECT status, summary_json FROM import_jobs WHERE id = 9`).Row().Scan(&status, &summary); err != nil {
		t.Fatalf("query import job: %v", err)
	}
	if status != "completed" {
		t.Fatalf("import job status = %s, want completed", status)
	}
	if !containsAll(summary, `"stage":"published"`, `"active_revision_id":77`, `"workspace_hash":"abc123"`) {
		t.Fatalf("unexpected import summary: %s", summary)
	}
	var workspaceStatus string
	if err := db.Raw(`SELECT workspace_status FROM tenant_site_workspaces WHERE id = 1`).Row().Scan(&workspaceStatus); err != nil {
		t.Fatalf("query workspace status: %v", err)
	}
	if workspaceStatus != "active" {
		t.Fatalf("workspace status = %s, want active", workspaceStatus)
	}

	if err := exec.syncImportExecutionFailure(t.Context(), msg, os.ErrPermission); err != nil {
		t.Fatalf("syncImportExecutionFailure: %v", err)
	}
	if err := db.Raw(`SELECT status, summary_json, error_message FROM import_jobs WHERE id = 9`).Row().Scan(&status, &summary, &workspaceStatus); err != nil {
		t.Fatalf("query failed import job: %v", err)
	}
	if status != "failed" {
		t.Fatalf("import job status after failure = %s, want failed", status)
	}
	if !containsAll(summary, `"stage":"build_failed"`, `"error":"permission denied"`) {
		t.Fatalf("unexpected failed import summary: %s", summary)
	}
	var brokenStatus string
	if err := db.Raw(`SELECT workspace_status FROM tenant_site_workspaces WHERE id = 1`).Row().Scan(&brokenStatus); err != nil {
		t.Fatalf("query broken workspace status: %v", err)
	}
	if brokenStatus != "broken" {
		t.Fatalf("workspace status after failure = %s, want broken", brokenStatus)
	}
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			return false
		}
	}
	return true
}
