package workspace

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cms/pkg/tenantfs"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestSyncOverlayContentWritesWorkspaceOverlayFile(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:workspace-overlay-content?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	for _, ddl := range []string{
		`CREATE TABLE tenants (id INTEGER PRIMARY KEY, slug TEXT, deleted_at DATETIME);`,
		`CREATE TABLE users (id INTEGER PRIMARY KEY, display_name TEXT, avatar_url TEXT);`,
		`CREATE TABLE contents (
			id INTEGER PRIMARY KEY,
			tenant_id INTEGER,
			uuid TEXT,
			title TEXT,
			slug TEXT,
			type TEXT,
			excerpt TEXT,
			cover_image_url TEXT,
			author_id INTEGER,
			status TEXT,
			visibility TEXT,
			access_policy TEXT,
			pricing_rule TEXT,
			language TEXT,
			layout TEXT,
			meta_json TEXT,
			logical_path TEXT,
			bundle_kind TEXT,
			section_path TEXT,
			published_at DATETIME,
			updated_at DATETIME,
			deleted_at DATETIME
		);`,
		`CREATE TABLE categories (id INTEGER PRIMARY KEY, name TEXT, slug TEXT);`,
		`CREATE TABLE content_categories (content_id INTEGER, category_id INTEGER);`,
		`CREATE TABLE tags (id INTEGER PRIMARY KEY, name TEXT, slug TEXT);`,
		`CREATE TABLE content_tags (content_id INTEGER, tag_id INTEGER);`,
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
	mustExec(`INSERT INTO tenants (id, slug) VALUES (1, 'alice')`)
	mustExec(`INSERT INTO users (id, display_name, avatar_url) VALUES (7, 'Alice', '/avatar.png')`)
	mustExec(`INSERT INTO categories (id, name, slug) VALUES (3, 'Docs', 'docs')`)
	mustExec(`INSERT INTO tags (id, name, slug) VALUES (5, 'Guide', 'guide')`)
	mustExec(`INSERT INTO contents (id, tenant_id, uuid, title, slug, type, excerpt, cover_image_url, author_id, status, visibility, access_policy, language, layout, meta_json, logical_path, bundle_kind, section_path, published_at, updated_at)
		VALUES (11, 1, 'uuid-11', 'Guide', 'guide', 'page', 'short', '/cover.png', 7, 'published', 'tier_required', '{"required_tier":"pro"}', 'zh', 'landing', '{"show_toc":true}', 'docs/guide/index.md', 'leaf', 'docs', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`)
	mustExec(`INSERT INTO content_categories (content_id, category_id) VALUES (11, 3)`)
	mustExec(`INSERT INTO content_tags (content_id, tag_id) VALUES (11, 5)`)

	tmp := t.TempDir()
	manager := tenantfs.NewManager(filepath.Join(tmp, "tenants"), filepath.Join(tmp, "themes"))
	if _, err := manager.EnsureWorkspaceRevisionDirs("alice", 91); err != nil {
		t.Fatalf("ensure workspace dirs: %v", err)
	}
	svc := NewService(db, manager)

	markdown := "before\n<!-- paid tier=pro -->\ninside\n<!-- /paid -->\nafter\n"
	if err := svc.SyncOverlayContent(context.Background(), 91, 11, markdown); err != nil {
		t.Fatalf("sync overlay content: %v", err)
	}

	target := filepath.Join(manager.WorkspaceSourceDir("alice", 91), "overlay", "content", "docs", "guide", "index.md")
	body, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read overlay file: %v", err)
	}
	text := string(body)
	for _, want := range []string{
		`title: Guide`,
		`layout: landing`,
		`access_policy: tier_required`,
		`required_tier: pro`,
		`categories:`,
		`- Docs`,
		`tags:`,
		`- Guide`,
		`show_toc: true`,
		`<cms-paid-start type="paid" tier="pro"></cms-paid-start>`,
		`<cms-paid-end type="paid"></cms-paid-end>`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("expected overlay file to contain %q, got:\n%s", want, text)
		}
	}
}

func TestSyncOverlayContentNormalizesWrappedMarkdownTableHeader(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:workspace-overlay-normalize?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	for _, ddl := range []string{
		`CREATE TABLE tenants (id INTEGER PRIMARY KEY, slug TEXT, deleted_at DATETIME);`,
		`CREATE TABLE users (id INTEGER PRIMARY KEY, display_name TEXT, avatar_url TEXT);`,
		`CREATE TABLE contents (
			id INTEGER PRIMARY KEY,
			tenant_id INTEGER,
			uuid TEXT,
			title TEXT,
			slug TEXT,
			type TEXT,
			excerpt TEXT,
			cover_image_url TEXT,
			author_id INTEGER,
			status TEXT,
			visibility TEXT,
			access_policy TEXT,
			pricing_rule TEXT,
			language TEXT,
			layout TEXT,
			meta_json TEXT,
			logical_path TEXT,
			bundle_kind TEXT,
			section_path TEXT,
			published_at DATETIME,
			updated_at DATETIME,
			deleted_at DATETIME
		);`,
		`CREATE TABLE categories (id INTEGER PRIMARY KEY, name TEXT, slug TEXT);`,
		`CREATE TABLE content_categories (content_id INTEGER, category_id INTEGER);`,
		`CREATE TABLE tags (id INTEGER PRIMARY KEY, name TEXT, slug TEXT);`,
		`CREATE TABLE content_tags (content_id INTEGER, tag_id INTEGER);`,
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
	mustExec(`INSERT INTO tenants (id, slug) VALUES (1, 'alice')`)
	mustExec(`INSERT INTO users (id, display_name, avatar_url) VALUES (7, 'Alice', '/avatar.png')`)
	mustExec(`INSERT INTO contents (id, tenant_id, uuid, title, slug, type, author_id, status, visibility, language, layout, logical_path, bundle_kind, section_path, published_at, updated_at)
		VALUES (11, 1, 'uuid-11', 'Guide', 'guide', 'page', 7, 'published', 'public', 'zh', '', 'docs/guide/index.md', 'leaf', 'docs', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`)

	tmp := t.TempDir()
	manager := tenantfs.NewManager(filepath.Join(tmp, "tenants"), filepath.Join(tmp, "themes"))
	if _, err := manager.EnsureWorkspaceRevisionDirs("alice", 91); err != nil {
		t.Fatalf("ensure workspace dirs: %v", err)
	}
	svc := NewService(db, manager)

	markdown := "**| 列 1 | 列 2 |**\n| --- | --- |\n| 内容 1-1 | 内容 1-2 |\n"
	if err := svc.SyncOverlayContent(context.Background(), 91, 11, markdown); err != nil {
		t.Fatalf("sync overlay content: %v", err)
	}

	target := filepath.Join(manager.WorkspaceSourceDir("alice", 91), "overlay", "content", "docs", "guide", "index.md")
	body, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read overlay file: %v", err)
	}
	text := string(body)
	if strings.Contains(text, "**| 列 1 | 列 2 |**") {
		t.Fatalf("wrapped table header should be normalized, got:\n%s", text)
	}
	if !strings.Contains(text, "| 列 1 | 列 2 |") {
		t.Fatalf("normalized table header missing, got:\n%s", text)
	}
}

func TestDeleteOverlayContentRemovesWorkspaceOverlayFile(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:workspace-overlay-delete?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	for _, ddl := range []string{
		`CREATE TABLE tenants (id INTEGER PRIMARY KEY, slug TEXT, deleted_at DATETIME);`,
		`CREATE TABLE contents (
			id INTEGER PRIMARY KEY,
			tenant_id INTEGER,
			slug TEXT,
			type TEXT,
			logical_path TEXT,
			bundle_kind TEXT,
			section_path TEXT
		);`,
		`CREATE TABLE categories (id INTEGER PRIMARY KEY, name TEXT, slug TEXT);`,
		`CREATE TABLE content_categories (content_id INTEGER, category_id INTEGER);`,
	} {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatalf("create table: %v", err)
		}
	}
	if err := db.Exec(`INSERT INTO tenants (id, slug) VALUES (1, 'alice')`).Error; err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	if err := db.Exec(`INSERT INTO contents (id, tenant_id, slug, type, logical_path, bundle_kind, section_path) VALUES (11, 1, 'guide', 'page', 'docs/guide/index.md', 'leaf', 'docs')`).Error; err != nil {
		t.Fatalf("seed content: %v", err)
	}

	tmp := t.TempDir()
	manager := tenantfs.NewManager(filepath.Join(tmp, "tenants"), filepath.Join(tmp, "themes"))
	if _, err := manager.EnsureWorkspaceRevisionDirs("alice", 91); err != nil {
		t.Fatalf("ensure workspace dirs: %v", err)
	}
	target := filepath.Join(manager.WorkspaceSourceDir("alice", 91), "overlay", "content", "docs", "guide", "index.md")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(target, []byte("demo"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	svc := NewService(db, manager)
	if err := svc.DeleteOverlayContent(context.Background(), 91, 11); err != nil {
		t.Fatalf("DeleteOverlayContent: %v", err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("expected %s to be removed, got err=%v", target, err)
	}
}

func TestResolveOverlayRelativePathFallsBackToSectionFromType(t *testing.T) {
	t.Parallel()

	row := overlayContentRow{
		Slug: "untitled-2",
		Type: "post",
	}
	got := resolveOverlayRelativePath(row)
	if got != "posts/untitled-2/index.md" {
		t.Fatalf("resolveOverlayRelativePath() = %q, want %q", got, "posts/untitled-2/index.md")
	}
}

func TestResolveOverlayRelativePathPrefersCategorySlug(t *testing.T) {
	t.Parallel()

	category := "status"
	row := overlayContentRow{
		Slug:         "untitled-13",
		Type:         "post",
		CategorySlug: &category,
	}
	got := resolveOverlayRelativePath(row)
	if got != "status/untitled-13/index.md" {
		t.Fatalf("resolveOverlayRelativePath() = %q, want %q", got, "status/untitled-13/index.md")
	}
}
