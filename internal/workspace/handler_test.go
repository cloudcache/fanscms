package workspace

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cms/pkg/tenantfs"
	"cms/pkg/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestRollbackRevisionHandlerReactivatesTarget(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	db := openWorkspaceHandlerTestDB(t)
	svc := NewService(db, nil)
	h := NewHandler(db, svc, nil)

	mustWorkspaceHandlerExec(t, db, `INSERT INTO tenant_site_workspaces (id, tenant_id, active_revision_id, mode, source_type, workspace_status) VALUES (1, 9, 91, 'managed_theme', 'platform_theme', 'active')`)
	mustWorkspaceHandlerExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, source, storage_path, status) VALUES (90, 1, 9, 1, 'bootstrap', '/tmp/rev90', 'archived')`)
	mustWorkspaceHandlerExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, source, storage_path, status) VALUES (91, 1, 9, 2, 'editor', '/tmp/rev91', 'published')`)

	r := gin.New()
	group := r.Group("/api/v1/creator")
	group.Use(func(c *gin.Context) {
		c.Set("creator_tenant_id", uint64(9))
		c.Next()
	})
	h.RegisterRoutes(group)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/creator/workspace/revisions/90/rollback", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}

	var payload map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if code, ok := payload["code"].(float64); !ok || code != 0 {
		t.Fatalf("unexpected response payload: %#v", payload)
	}

	var workspace SiteWorkspace
	if err := db.First(&workspace, 1).Error; err != nil {
		t.Fatalf("load workspace: %v", err)
	}
	if workspace.ActiveRevisionID == nil || *workspace.ActiveRevisionID != 90 {
		t.Fatalf("active revision = %v, want 90", workspace.ActiveRevisionID)
	}
}

func TestPublishRevisionHandlerQueuesWorkspaceBuild(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	db := openWorkspaceHandlerTestDB(t)
	svc := NewService(db, nil)
	h := NewHandler(db, svc, nil)

	var queuedTenantID uint64
	var queuedRevisionID uint64
	h.SetPublishBuildTrigger(func(_ context.Context, tenantID uint64, revisionID uint64) (uint64, error) {
		queuedTenantID = tenantID
		queuedRevisionID = revisionID
		return 702, nil
	})

	mustWorkspaceHandlerExec(t, db, `INSERT INTO tenants (id, creator_id, slug) VALUES (9, 1001, 'alice')`)
	mustWorkspaceHandlerExec(t, db, `INSERT INTO tenant_site_workspaces (id, tenant_id, active_revision_id, mode, source_type, workspace_status) VALUES (1, 9, 90, 'managed_theme', 'platform_theme', 'active')`)
	mustWorkspaceHandlerExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, source, storage_path, status) VALUES (90, 1, 9, 1, 'bootstrap', '/tmp/rev90', 'published')`)
	mustWorkspaceHandlerExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, parent_revision_id, source, storage_path, status) VALUES (91, 1, 9, 2, 90, 'editor', '/tmp/rev91', 'draft')`)

	r := gin.New()
	group := r.Group("/api/v1/creator")
	group.Use(func(c *gin.Context) {
		c.Set("user_id", uint64(1001))
		c.Next()
	})
	h.RegisterRoutes(group)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/creator/workspace/revisions/91/publish", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if queuedTenantID != 9 || queuedRevisionID != 91 {
		t.Fatalf("queued tenant/revision = %d/%d, want 9/91", queuedTenantID, queuedRevisionID)
	}
	if !strings.Contains(w.Body.String(), `"build_job_id":702`) {
		t.Fatalf("expected build_job_id in body: %s", w.Body.String())
	}
}

func TestGetCurrentRevisionReturnsReusableDraftAndLatestBuild(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	db := openWorkspaceHandlerTestDB(t)
	svc := NewService(db, nil)
	h := NewHandler(db, svc, nil)

	mustWorkspaceHandlerExec(t, db, `INSERT INTO tenants (id, creator_id, slug) VALUES (9, 1001, 'alice')`)
	mustWorkspaceHandlerExec(t, db, `INSERT INTO tenant_site_workspaces (id, tenant_id, active_revision_id, mode, source_type, workspace_status, updated_at) VALUES (1, 9, 90, 'managed_theme', 'platform_theme', 'active', CURRENT_TIMESTAMP)`)
	mustWorkspaceHandlerExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, source, storage_path, status, updated_at) VALUES (90, 1, 9, 1, 'bootstrap', '/tmp/rev90', 'published', CURRENT_TIMESTAMP)`)
	mustWorkspaceHandlerExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, parent_revision_id, source, storage_path, status, updated_at) VALUES (91, 1, 9, 2, 90, 'editor', '/tmp/rev91', 'previewed', CURRENT_TIMESTAMP)`)
	mustWorkspaceHandlerExec(t, db, `INSERT INTO build_jobs (id, tenant_id, status, reason, workspace_revision_id, build_input_mode, render_summary_json, created_at) VALUES (501, 9, 'success', 'preview', 91, 'workspace_overlay', '{\"pages_total\":3}', CURRENT_TIMESTAMP)`)

	r := gin.New()
	group := r.Group("/api/v1/creator")
	group.Use(func(c *gin.Context) {
		c.Set("user_id", uint64(1001))
		c.Next()
	})
	h.RegisterRoutes(group)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/creator/workspace/revisions/current", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "\"workspace_revision\"") || !strings.Contains(w.Body.String(), "\"latest_build\"") {
		t.Fatalf("unexpected body: %s", w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "\"id\":91") || !strings.Contains(w.Body.String(), "\"id\":501") {
		t.Fatalf("expected revision/build ids in body: %s", w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "\"preview_url\":\"/_preview/revisions/91/\"") {
		t.Fatalf("expected preview_url in body: %s", w.Body.String())
	}
}

func TestServePreviewServesPersistedRevisionOutput(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	root := t.TempDir()
	manager := tenantfs.NewManager(filepath.Join(root, "tenants"), filepath.Join(root, "themes"))
	if _, err := manager.EnsureWorkspaceRevisionDirs("alice", 91); err != nil {
		t.Fatalf("ensure revision dirs: %v", err)
	}
	previewFile := filepath.Join(manager.WorkspacePreviewDir("alice", 91), "protected", "full", "posts", "hello", "index.html")
	if err := os.MkdirAll(filepath.Dir(previewFile), 0o755); err != nil {
		t.Fatalf("mkdir preview file dir: %v", err)
	}
	if err := os.WriteFile(previewFile, []byte("preview page"), 0o644); err != nil {
		t.Fatalf("write preview file: %v", err)
	}

	db := openWorkspaceHandlerTestDB(t)
	svc := NewService(db, manager)
	h := NewHandler(db, svc, nil)

	mustWorkspaceHandlerExec(t, db, `INSERT INTO tenants (id, creator_id, slug) VALUES (9, 1001, 'alice')`)
	mustWorkspaceHandlerExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, parent_revision_id, source, storage_path, status, updated_at) VALUES (91, 1, 9, 2, 90, 'editor', '/tmp/rev91', 'previewed', CURRENT_TIMESTAMP)`)

	r := gin.New()
	group := r.Group("/api/v1/creator")
	group.Use(func(c *gin.Context) {
		c.Set("user_id", uint64(1001))
		c.Next()
	})
	h.RegisterRoutes(group)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/creator/workspace/revisions/91/preview/posts/hello/", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "preview page") {
		t.Fatalf("unexpected body: %s", w.Body.String())
	}
}

func TestServePreviewSiteAcceptsAccessTokenQuery(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	root := t.TempDir()
	manager := tenantfs.NewManager(filepath.Join(root, "tenants"), filepath.Join(root, "themes"))
	if _, err := manager.EnsureWorkspaceRevisionDirs("alice", 91); err != nil {
		t.Fatalf("ensure revision dirs: %v", err)
	}
	previewFile := filepath.Join(manager.WorkspacePreviewDir("alice", 91), "protected", "full", "posts", "hello", "index.html")
	if err := os.MkdirAll(filepath.Dir(previewFile), 0o755); err != nil {
		t.Fatalf("mkdir preview file dir: %v", err)
	}
	if err := os.WriteFile(previewFile, []byte("preview site page"), 0o644); err != nil {
		t.Fatalf("write preview file: %v", err)
	}

	db := openWorkspaceHandlerTestDB(t)
	svc := NewService(db, manager)
	h := NewHandler(db, svc, nil)
	h.SetPreviewJWTSecret("test-secret")

	mustWorkspaceHandlerExec(t, db, `INSERT INTO tenants (id, creator_id, slug) VALUES (9, 1001, 'alice')`)
	mustWorkspaceHandlerExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, parent_revision_id, source, storage_path, status, updated_at) VALUES (91, 1, 9, 2, 90, 'editor', '/tmp/rev91', 'previewed', CURRENT_TIMESTAMP)`)

	token, err := utils.GenerateAccessToken("test-secret", 1001, "creator", time.Minute)
	if err != nil {
		t.Fatalf("generate access token: %v", err)
	}

	r := gin.New()
	h.RegisterPreviewSiteRoutes(r)

	req := httptest.NewRequest(http.MethodGet, "/_preview/revisions/91/posts/hello/?access_token="+token, nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "preview site page") {
		t.Fatalf("unexpected body: %s", w.Body.String())
	}
}

func TestGetVisualEditorProfileReturnsManagedEditableTier(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	db := openWorkspaceHandlerTestDB(t)
	svc := NewService(db, nil)
	h := NewHandler(db, svc, nil)

	mustWorkspaceHandlerExec(t, db, `INSERT INTO tenants (id, creator_id, slug) VALUES (9, 1001, 'alice')`)
	mustWorkspaceHandlerExec(t, db, `INSERT INTO tenant_site_workspaces (id, tenant_id, active_revision_id, mode, source_type, workspace_status, capabilities_json, updated_at)
		VALUES (1, 9, 90, 'managed_theme', 'platform_theme', 'active', '{"target_mode":"managed_editable","managed_editable":true}', CURRENT_TIMESTAMP)`)
	mustWorkspaceHandlerExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, source, storage_path, status, updated_at)
		VALUES (90, 1, 9, 1, 'bootstrap', '/tmp/rev90', 'published', CURRENT_TIMESTAMP)`)
	mustWorkspaceHandlerExec(t, db, `INSERT INTO tenant_workspace_revisions (id, workspace_id, tenant_id, revision_no, parent_revision_id, source, storage_path, status, updated_at)
		VALUES (91, 1, 9, 2, 90, 'editor', '/tmp/rev91', 'previewed', CURRENT_TIMESTAMP)`)

	r := gin.New()
	group := r.Group("/api/v1/creator")
	group.Use(func(c *gin.Context) {
		c.Set("user_id", uint64(1001))
		c.Next()
	})
	h.RegisterRoutes(group)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/creator/workspace/visual-editor", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	for _, want := range []string{
		`"capability_tier":"platform-native"`,
		`"target_mode":"managed_editable"`,
		`"workspace_revision_id":91`,
		`"preview_url":"/_preview/revisions/91/"`,
		`"editable_surfaces":["content","templates","site_config","navigation","localization","access_rules"]`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected body to contain %q, got %s", want, body)
		}
	}
}

func openWorkspaceHandlerTestDB(t *testing.T) *gorm.DB {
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
			import_artifact_id INTEGER NULL,
			workspace_status TEXT,
			capabilities_json TEXT,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE TABLE tenants (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			creator_id INTEGER NULL,
			slug TEXT NOT NULL
		);`,
		`CREATE TABLE tenant_workspace_revisions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			workspace_id INTEGER NOT NULL,
			tenant_id INTEGER NOT NULL,
			revision_no INTEGER NOT NULL,
			parent_revision_id INTEGER NULL,
			source TEXT,
			storage_path TEXT NOT NULL,
			status TEXT,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE TABLE build_jobs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			tenant_id INTEGER NOT NULL,
			status TEXT,
			reason TEXT,
			workspace_revision_id INTEGER NULL,
			build_input_mode TEXT NULL,
			render_summary_json TEXT NULL,
			workspace_hash TEXT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			started_at DATETIME NULL,
			finished_at DATETIME NULL
		);`,
	}
	for _, stmt := range stmts {
		mustWorkspaceHandlerExec(t, db, stmt)
	}
	return db
}

func mustWorkspaceHandlerExec(t *testing.T, db *gorm.DB, sql string) {
	t.Helper()
	if err := db.Exec(sql).Error; err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}
