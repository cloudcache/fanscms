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

func TestSyncOverlaySiteConfigWritesWorkspaceOverlayConfig(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:workspace-overlay-site-config?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	for _, ddl := range []string{
		`CREATE TABLE tenants (
			id INTEGER PRIMARY KEY,
			slug TEXT,
			name TEXT,
			tagline TEXT,
			description TEXT,
			logo_url TEXT,
			favicon_url TEXT,
			cover_url TEXT,
			accent_color TEXT,
			language TEXT,
			locale TEXT,
			timezone TEXT,
			per_page INTEGER,
			settings TEXT,
			deleted_at DATETIME
		);`,
		`CREATE TABLE tenant_theme_config (
			tenant_id INTEGER PRIMARY KEY,
			theme_mode TEXT,
			theme_engine TEXT,
			theme_name TEXT,
			theme_params TEXT,
			custom_css TEXT
		);`,
	} {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatalf("create table: %v", err)
		}
	}
	settings := `{
		"seo":{"meta_title":"Docs SEO","meta_description":"SEO Desc","og_image":"https://example.com/og.png"},
		"localization":{"enabled":true,"supported_languages":["zh","en"],"default_language":"zh","auto_detect":true,"home_slugs":{"zh":"home","en":"welcome"}},
		"navigation":{"main":{"zh":[{"name":"首页","url":"/","weight":10}],"en":[{"name":"Home","url":"/welcome/","weight":10}]}}
	}`
	themeParams := `{"social":{"github":"demo"},"features":{"toc":true}}`
	customCSS := `body { color: #111; }`
	if err := db.Exec(`INSERT INTO tenants
		(id, slug, name, tagline, description, logo_url, favicon_url, cover_url, accent_color, language, locale, timezone, per_page, settings)
		VALUES (1, 'alice', 'Alice Site', 'Hello', 'Desc', '/logo.png', '/favicon.ico', '/cover.png', '#15803d', 'zh', 'zh-CN', 'Asia/Shanghai', 12, ?)`, settings).Error; err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	if err := db.Exec(`INSERT INTO tenant_theme_config
		(tenant_id, theme_mode, theme_engine, theme_name, theme_params, custom_css)
		VALUES (1, 'platform', 'go', 'default', ?, ?)`, themeParams, customCSS).Error; err != nil {
		t.Fatalf("seed theme config: %v", err)
	}

	tmp := t.TempDir()
	manager := tenantfs.NewManager(filepath.Join(tmp, "tenants"), filepath.Join(tmp, "themes"))
	if _, err := manager.EnsureWorkspaceRevisionDirs("alice", 51); err != nil {
		t.Fatalf("ensure workspace dirs: %v", err)
	}
	svc := NewService(db, manager)

	if err := svc.SyncOverlaySiteConfig(context.Background(), 51, 1); err != nil {
		t.Fatalf("SyncOverlaySiteConfig: %v", err)
	}

	overlayRoot := filepath.Join(manager.WorkspaceSourceDir("alice", 51), "overlay")
	assertContainsFile(t, filepath.Join(overlayRoot, "config", "_default", "hugo.yaml"),
		"title: Alice Site",
		"defaultContentLanguage: zh",
		"pagerSize: 12",
	)
	assertContainsFile(t, filepath.Join(overlayRoot, "config", "_default", "languages.yaml"),
		"languages:",
		"zh:",
		"en:",
		"menus:",
		"- name: Home",
	)
	assertContainsFile(t, filepath.Join(overlayRoot, "config", "_default", "menus.yaml"),
		"menus: {}",
	)
	assertContainsFile(t, filepath.Join(overlayRoot, "config", "_default", "params.yaml"),
		"description: Desc",
		"tagline: Hello",
		"customCSS: /css/custom.css",
		"meta_title: Docs SEO",
		"github: demo",
		"toc: true",
		"runtime_enabled: true",
	)
	assertContainsFile(t, filepath.Join(overlayRoot, "static", "css", "custom.css"),
		"body { color: #111; }",
	)
	assertContainsFile(t, filepath.Join(overlayRoot, "data", "site.json"),
		`"title": "Alice Site"`,
		`"slug": "alice"`,
		`"theme": {`,
		`"name": "default"`,
		`"per_page": 12`,
	)
	assertContainsFile(t, filepath.Join(overlayRoot, "data", "platform.json"),
		`"tenant_slug": "alice"`,
		`"default_language": "zh"`,
		`"theme_engine": "go"`,
		`"navigation": {`,
	)
}

func assertContainsFile(t *testing.T, path string, parts ...string) {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	text := string(body)
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Fatalf("%s missing %q\n%s", path, part, text)
		}
	}
}
