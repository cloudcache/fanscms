package tenant

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cms/internal/workspace"
	"cms/pkg/middleware"
	"cms/pkg/tenantfs"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestCreatorTemplateRoutesWriteWorkspaceOverlayLayouts(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open("file:tenant-template-overlay?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	for _, ddl := range []string{
		`CREATE TABLE tenants (
			id INTEGER PRIMARY KEY,
			creator_id INTEGER,
			slug TEXT,
			name TEXT,
			status TEXT,
			language TEXT,
			theme TEXT,
			per_page INTEGER,
			settings TEXT,
			platform_subdomain TEXT,
			created_at DATETIME,
			updated_at DATETIME,
			deleted_at DATETIME
		);`,
		`CREATE TABLE tenant_theme_config (tenant_id INTEGER PRIMARY KEY, theme_mode TEXT, theme_name TEXT, theme_id INTEGER, created_at DATETIME, updated_at DATETIME);`,
		`CREATE TABLE tenant_site_workspaces (id INTEGER PRIMARY KEY AUTOINCREMENT, tenant_id INTEGER, mode TEXT, source_type TEXT, active_revision_id INTEGER, base_theme_id INTEGER, base_theme_name TEXT, import_artifact_id INTEGER, repo_url TEXT, repo_branch TEXT, workspace_status TEXT, capabilities_json TEXT, settings_json TEXT, created_at DATETIME, updated_at DATETIME);`,
		`CREATE TABLE tenant_workspace_revisions (id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER, tenant_id INTEGER, revision_no INTEGER, parent_revision_id INTEGER, source TEXT, storage_path TEXT, workspace_hash TEXT, summary_json TEXT, manifest_json TEXT, status TEXT, created_by INTEGER, created_at DATETIME);`,
		`CREATE UNIQUE INDEX uk_workspace_revision_no ON tenant_workspace_revisions(workspace_id, revision_no);`,
		`CREATE TABLE tenant_workspace_layers (id INTEGER PRIMARY KEY AUTOINCREMENT, revision_id INTEGER, tenant_id INTEGER, layer_type TEXT, source_ref TEXT, mount_target TEXT, priority INTEGER, read_only INTEGER, checksum TEXT, meta_json TEXT, created_at DATETIME);`,
	} {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatalf("create table: %v", err)
		}
	}
	mustExec := func(sql string, args ...interface{}) {
		t.Helper()
		if err := db.Exec(sql, args...).Error; err != nil {
			t.Fatalf("exec failed: %v sql=%s", err, sql)
		}
	}
	mustExec(`INSERT INTO tenants (id, creator_id, slug, name, status, language, theme, per_page, created_at, updated_at) VALUES (2, 21, 'alice', 'Alice', 'active', 'zh', 'default', 10, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`)
	mustExec(`INSERT INTO tenant_theme_config (tenant_id, theme_mode, theme_name, created_at, updated_at) VALUES (2, 'platform', 'default', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`)

	tmp := t.TempDir()
	themesDir := filepath.Join(tmp, "themes")
	layoutFile := filepath.Join(themesDir, "default", "layouts", "_default", "single.html")
	if err := os.MkdirAll(filepath.Dir(layoutFile), 0o755); err != nil {
		t.Fatalf("mkdir theme layouts: %v", err)
	}
	if err := os.WriteFile(layoutFile, []byte("base-single"), 0o644); err != nil {
		t.Fatalf("write theme file: %v", err)
	}

	manager := tenantfs.NewManager(filepath.Join(tmp, "tenants"), themesDir)
	if _, err := manager.EnsureDirs("alice"); err != nil {
		t.Fatalf("ensure tenant dirs: %v", err)
	}
	workspaceSvc := workspace.NewService(db, manager)
	handler := NewHandler(NewService(db), db, themesDir, "example.com", nil, nil, nil, nil, manager, workspaceSvc)

	r := gin.New()
	creator := r.Group("/creator")
	creator.Use(func(c *gin.Context) {
		c.Set(middleware.CtxKeyUserID, uint64(21))
		c.Next()
	})
	creator.GET("/template-tree", handler.ListTemplateFiles)
	creator.GET("/templates/*path", handler.ReadCreatorTemplate)
	creator.PUT("/templates/*path", handler.WriteCreatorTemplate)

	req := httptest.NewRequest(http.MethodGet, "/creator/template-tree", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("template tree status=%d body=%s", rec.Code, rec.Body.String())
	}
	var treeResp struct {
		Code int      `json:"code"`
		Data []string `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &treeResp); err != nil {
		t.Fatalf("unmarshal tree response: %v", err)
	}
	if len(treeResp.Data) != 1 || treeResp.Data[0] != "_default/single.html" {
		t.Fatalf("unexpected template tree: %#v", treeResp.Data)
	}

	req = httptest.NewRequest(http.MethodGet, "/creator/templates/_default/single.html", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("read template status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "base-single") {
		t.Fatalf("expected base template content, got %s", rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodPut, "/creator/templates/_default/single.html", bytes.NewBufferString(`{"content":"overlay-single"}`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("write template status=%d body=%s", rec.Code, rec.Body.String())
	}

	_, rev, err := workspaceSvc.CreateDraftRevisionForTenant(req.Context(), 2, workspace.RevisionSourceEditor, ptrUint64Tenant(21))
	if err != nil || rev == nil {
		t.Fatalf("load draft revision: rev=%v err=%v", rev, err)
	}
	target := filepath.Join(manager.WorkspaceSourceDir("alice", rev.ID), "overlay", "layouts", "_default", "single.html")
	body, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("expected overlay template file: %v", err)
	}
	if string(body) != "overlay-single" {
		t.Fatalf("overlay template body=%q want overlay-single", string(body))
	}

	req = httptest.NewRequest(http.MethodGet, "/creator/templates/_default/single.html", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("read overlay template status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "overlay-single") {
		t.Fatalf("expected overlay template content, got %s", rec.Body.String())
	}
}

func ptrUint64Tenant(v uint64) *uint64 { return &v }
