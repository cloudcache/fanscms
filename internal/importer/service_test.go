package importer

import (
	"archive/zip"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"cms/internal/build"
	"cms/internal/tenant"
	"cms/internal/workspace"
	"cms/pkg/tenantfs"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestDetectSourceType(t *testing.T) {
	cases := []struct {
		name      string
		filename  string
		preferred string
		want      string
	}{
		{"preferred hugo", "any.bin", "hugo", "hugo"},
		{"preferred ghost", "any.bin", "ghost", "ghost"},
		{"xml wordpress", "export.xml", "", "wordpress"},
		{"json ghost", "export.json", "", "ghost"},
		{"zip hugo", "site.zip", "", "hugo"},
		{"unknown", "site.tar.gz", "", "unknown"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := detectSourceType(tc.filename, tc.preferred)
			if got != tc.want {
				t.Fatalf("detectSourceType(%q,%q)=%q want=%q", tc.filename, tc.preferred, got, tc.want)
			}
		})
	}
}

func TestParseHugoArchive_MultiLanguage(t *testing.T) {
	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "hugo.zip")
	if err := writeZip(zipPath, map[string]string{
		"config.yaml": `menu:
  main:
    - name: "Home"
      url: "/"
    - name: "Docs"
      url: "/docs"
`,
		"content/posts/hello.md": `---
title: "你好"
slug: "ni-hao"
lang: "zh-CN"
weight: 7
---
hello zh
`,
		"content/en/posts/world.en.md": `---
title: "World"
slug: "world"
---
hello en
`,
	}); err != nil {
		t.Fatalf("write zip: %v", err)
	}

	got, err := parseImportArtifact("hugo", zipPath)
	if err != nil {
		t.Fatalf("parseImportArtifact(hugo) error: %v", err)
	}
	if got.SourceType != "hugo" {
		t.Fatalf("source type = %s, want hugo", got.SourceType)
	}
	if len(got.Navigation) != 2 {
		t.Fatalf("navigation count = %d, want 2", len(got.Navigation))
	}
	if got.LanguageCounts["zh-cn"] != 1 || got.LanguageCounts["en"] != 1 {
		t.Fatalf("language counts = %#v, want zh-cn=1 en=1", got.LanguageCounts)
	}
	weightPreserved := false
	for _, entry := range got.Entries {
		if entry.Slug == "ni-hao" && strings.Contains(entry.MetaJSON, `"weight":7`) {
			weightPreserved = true
		}
	}
	if !weightPreserved {
		t.Fatalf("expected Hugo weight preserved in meta_json, entries=%#v", got.Entries)
	}
}

func TestParseHugoArchive_PreservesFrontMatterTypeAndSingularTaxonomies(t *testing.T) {
	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "hugo.zip")
	if err := writeZip(zipPath, map[string]string{
		"content/status/bgp/index.md": `---
title: "BGP"
type: "status"
layout: "network"
category: "动态"
tag: "BGP"
weight: -200
---
network body
`,
	}); err != nil {
		t.Fatalf("write zip: %v", err)
	}

	got, err := parseImportArtifact("hugo", zipPath)
	if err != nil {
		t.Fatalf("parseImportArtifact(hugo) error: %v", err)
	}
	if len(got.Entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(got.Entries))
	}
	entry := got.Entries[0]
	if entry.Type != "status" {
		t.Fatalf("type = %q, want status", entry.Type)
	}
	if entry.Layout != "network" {
		t.Fatalf("layout = %q, want network", entry.Layout)
	}
	if strings.Join(entry.Categories, ",") != "动态" {
		t.Fatalf("categories = %#v, want 动态", entry.Categories)
	}
	if strings.Join(entry.FrontMatterTags, ",") != "BGP" {
		t.Fatalf("tags = %#v, want BGP", entry.FrontMatterTags)
	}
	if !strings.Contains(entry.MetaJSON, `"weight":-200`) {
		t.Fatalf("expected weight in meta_json, got %s", entry.MetaJSON)
	}
}

func TestParseHugoArchive_CapturesWorkspaceRoots(t *testing.T) {
	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "workspace.zip")
	if err := writeZip(zipPath, map[string]string{
		"config/_default/hugo.yaml":    "baseURL: \"https://example.com/\"\noutputs:\n  home: [\"HTML\",\"RSS\"]\nmodule:\n  mounts:\n    - source: assets\n      target: assets\n",
		"layouts/_default/baseof.html": `{{ block "main" . }}{{ end }}`,
		"assets/css/site.css":          `body{}`,
		"data/site.json":               `{"name":"demo"}`,
		"i18n/en.yaml":                 `hello: Hello`,
		"archetypes/default.md":        `---`,
		"static/logo.svg":              `<svg></svg>`,
		"content/posts/hello.md":       "---\ntitle: Hello\n---\nbody\n",
		"package.json":                 `{"name":"demo"}`,
		"package-lock.json":            `{"lockfileVersion":3}`,
		"postcss.config.js":            `module.exports = {};`,
		"tailwind.config.js":           `module.exports = {};`,
		"node_modules/.bin/postcss":    "#!/bin/sh\nexit 0\n",
		"go.mod":                       `module demo`,
		"_vendor/github.com/example/theme/layouts/index.html": `{{ define "main" }}vendor{{ end }}`,
		"themes/custom/layouts/list.html":                     `{{ define "main" }}{{ end }}`,
	}); err != nil {
		t.Fatalf("write zip: %v", err)
	}

	got, err := parseImportArtifact("hugo", zipPath)
	if err != nil {
		t.Fatalf("parseImportArtifact(hugo) error: %v", err)
	}
	for _, root := range []string{"config", "layouts", "assets", "data", "i18n", "archetypes", "static", "content", "themes", "root"} {
		if got.WorkspaceRoots[root] == 0 {
			t.Fatalf("workspace root %s not detected: %#v", root, got.WorkspaceRoots)
		}
	}
	if !got.HasPackageJSON || !got.HasPackageLock || !got.HasNodeModules || !got.HasVendorModules || !got.HasPostCSS || !got.HasTailwind || !got.HasGoMod {
		t.Fatalf("workspace capability flags not detected: package=%v packageLock=%v nodeModules=%v vendorModules=%v postcss=%v tailwind=%v goMod=%v", got.HasPackageJSON, got.HasPackageLock, got.HasNodeModules, got.HasVendorModules, got.HasPostCSS, got.HasTailwind, got.HasGoMod)
	}
	if !got.UsesModules || !got.UsesMounts || !got.UsesOutputs {
		t.Fatalf("workspace advanced flags not detected: modules=%v mounts=%v outputs=%v", got.UsesModules, got.UsesMounts, got.UsesOutputs)
	}
	if len(got.WorkspaceFiles) == 0 {
		t.Fatalf("workspace files should be captured")
	}
}

func TestParseGhostJSON_MultiLanguage(t *testing.T) {
	tmp := t.TempDir()
	jsonPath := filepath.Join(tmp, "ghost.json")
	raw := `{
  "db": [{
    "data": {
      "posts": [
        {"id":"1","title":"中文文章","slug":"cn-post","html":"<p>cn</p>","status":"published","locale":"zh-CN"}
      ],
      "pages": [
        {"id":"2","title":"About","slug":"about","html":"<p>en</p>","status":"draft","locale":"en"}
      ]
    }
  }]
}`
	if err := os.WriteFile(jsonPath, []byte(raw), 0o644); err != nil {
		t.Fatalf("write ghost json: %v", err)
	}

	got, err := parseImportArtifact("ghost", jsonPath)
	if err != nil {
		t.Fatalf("parseImportArtifact(ghost) error: %v", err)
	}
	if got.LanguageCounts["zh-cn"] != 1 || got.LanguageCounts["en"] != 1 {
		t.Fatalf("language counts = %#v, want zh-cn=1 en=1", got.LanguageCounts)
	}
}

func TestParseWordPressXML_MultiLanguage(t *testing.T) {
	tmp := t.TempDir()
	xmlPath := filepath.Join(tmp, "wp.xml")
	raw := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:content="http://purl.org/rss/1.0/modules/content/" xmlns:wp="http://wordpress.org/export/1.2/">
  <channel>
    <language>zh-CN</language>
    <item>
      <title>Hello</title>
      <wp:post_id>101</wp:post_id>
      <wp:post_type>post</wp:post_type>
      <wp:post_name>hello</wp:post_name>
      <wp:status>publish</wp:status>
      <content:encoded><![CDATA[hello body]]></content:encoded>
      <wp:postmeta>
        <wp:meta_key>language</wp:meta_key>
        <wp:meta_value><![CDATA[en]]></wp:meta_value>
      </wp:postmeta>
    </item>
    <item>
      <title>默认语言文章</title>
      <wp:post_id>102</wp:post_id>
      <wp:post_type>post</wp:post_type>
      <wp:post_name>default-lang</wp:post_name>
      <wp:status>publish</wp:status>
      <content:encoded><![CDATA[cn body]]></content:encoded>
    </item>
  </channel>
</rss>`
	if err := os.WriteFile(xmlPath, []byte(raw), 0o644); err != nil {
		t.Fatalf("write wp xml: %v", err)
	}

	got, err := parseImportArtifact("wordpress", xmlPath)
	if err != nil {
		t.Fatalf("parseImportArtifact(wordpress) error: %v", err)
	}
	if got.LanguageCounts["en"] != 1 || got.LanguageCounts["zh-cn"] != 1 {
		t.Fatalf("language counts = %#v, want en=1 zh-cn=1", got.LanguageCounts)
	}
}

func TestResolveEntryLanguage(t *testing.T) {
	mapped := map[string]string{"zh-cn": "zh", "en": "en-us"}
	if got := resolveEntryLanguage("zh-CN", "keep_source", "en", nil); got != "zh-cn" {
		t.Fatalf("keep_source got=%s want=zh-cn", got)
	}
	if got := resolveEntryLanguage("zh-CN", "map", "en", mapped); got != "zh" {
		t.Fatalf("map got=%s want=zh", got)
	}
	if got := resolveEntryLanguage("xx", "map", "en", mapped); got != "en" {
		t.Fatalf("map fallback got=%s want=en", got)
	}
	if got := resolveEntryLanguage("zh-CN", "default", "en", mapped); got != "en" {
		t.Fatalf("default got=%s want=en", got)
	}
}

func TestServiceExecute_MultiLanguageMap(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:importer-multilang?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	createTables := []string{
		`CREATE TABLE import_jobs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			tenant_id INTEGER,
			source_type TEXT,
			source_mode TEXT,
			status TEXT,
			artifact_id INTEGER,
			import_mode TEXT,
			target_mode TEXT,
			workspace_revision_id INTEGER,
			options_json TEXT,
			summary_json TEXT,
			preflight_report_json TEXT,
			error_message TEXT,
			created_by INTEGER,
			started_at DATETIME,
			finished_at DATETIME,
			created_at DATETIME,
			updated_at DATETIME
		);`,
		`CREATE TABLE import_artifacts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			job_id INTEGER,
			storage_path TEXT,
			original_name TEXT,
			mime_type TEXT,
			size_bytes INTEGER,
			sha256 TEXT,
			detected_type TEXT,
			artifact_role TEXT,
			created_at DATETIME
		);`,
		`CREATE TABLE import_mappings (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			job_id INTEGER,
			entity_type TEXT,
			source_id TEXT,
			source_slug TEXT,
			source_path TEXT,
			target_table TEXT,
			target_id INTEGER,
			target_slug TEXT,
			action TEXT,
			message TEXT,
			created_at DATETIME
		);`,
		`CREATE UNIQUE INDEX uk_import_mapping ON import_mappings(job_id, entity_type, source_id, source_slug);`,
		`CREATE TABLE import_warnings (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			job_id INTEGER,
			severity TEXT,
			code TEXT,
			message TEXT,
			entity_type TEXT,
			source_ref TEXT,
			context_json TEXT,
			created_at DATETIME
		);`,
		`CREATE TABLE tenants (
			id INTEGER PRIMARY KEY,
			creator_id INTEGER,
			slug TEXT,
			name TEXT,
			plan TEXT,
			status TEXT,
			language TEXT,
			settings TEXT,
			created_at DATETIME,
			updated_at DATETIME,
			deleted_at DATETIME
		);`,
		`CREATE TABLE contents (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			uuid TEXT,
			tenant_id INTEGER,
			title TEXT,
			slug TEXT,
			excerpt TEXT,
			cover_image_url TEXT,
			author_id INTEGER,
			type TEXT,
			status TEXT,
			render_mode TEXT,
			visibility TEXT,
			admin_note TEXT,
			access_policy TEXT,
			pricing_rule TEXT,
			single_price REAL,
			single_currency TEXT,
			language TEXT,
			version INTEGER,
			seo_meta TEXT,
			layout TEXT,
			meta_json TEXT,
			source_path TEXT,
			logical_path TEXT,
			bundle_kind TEXT,
			section_path TEXT,
			source_front_matter TEXT,
			source_format TEXT,
			workspace_revision_id INTEGER,
			block_file_path TEXT,
			content_hash TEXT,
			published_at DATETIME,
			scheduled_at DATETIME,
			expired_at DATETIME,
			created_at DATETIME,
			updated_at DATETIME,
			deleted_at DATETIME
		);`,
		`CREATE UNIQUE INDEX idx_contents_tenant_slug ON contents(tenant_id, slug);`,
		`CREATE TABLE categories (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			tenant_id INTEGER,
			name TEXT,
			slug TEXT,
			parent_id INTEGER,
			sort_order INTEGER,
			created_at DATETIME
		);`,
		`CREATE TABLE tags (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			tenant_id INTEGER,
			name TEXT,
			slug TEXT,
			created_at DATETIME
		);`,
		`CREATE TABLE content_categories (
			content_id INTEGER,
			category_id INTEGER
		);`,
		`CREATE TABLE content_tags (
			content_id INTEGER,
			tag_id INTEGER
		);`,
	}
	for _, ddl := range createTables {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatalf("create table failed: %v", err)
		}
	}

	const tenantID uint64 = 1
	const creatorID uint64 = 10
	if err := db.Exec(`INSERT INTO tenants (id, creator_id, slug, name, plan, status, language, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, datetime('now'), datetime('now'))`,
		tenantID, creatorID, "creator-a", "Creator A", "free", "active", "zh").Error; err != nil {
		t.Fatalf("seed tenant: %v", err)
	}

	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "hugo.zip")
	if err := writeZip(zipPath, map[string]string{
		"content/posts/zh.md": `---
title: "中文"
slug: "zh-post"
lang: "zh-CN"
---
zh body
`,
		"content/en/posts/en.md": `---
title: "English"
slug: "en-post"
---
en body
`,
	}); err != nil {
		t.Fatalf("write zip: %v", err)
	}

	artifact := &ImportArtifact{
		StoragePath:  zipPath,
		OriginalName: "hugo.zip",
		SizeBytes:    128,
		SHA256:       "abc",
		DetectedType: "hugo",
	}
	if err := db.Create(artifact).Error; err != nil {
		t.Fatalf("seed artifact: %v", err)
	}

	job := &ImportJob{
		TenantID:   tenantID,
		SourceType: "hugo",
		SourceMode: "upload_file",
		Status:     "draft",
		ArtifactID: &artifact.ID,
		CreatedBy:  creatorID,
	}
	if err := db.Create(job).Error; err != nil {
		t.Fatalf("seed job: %v", err)
	}

	svc := NewService(db, tenant.NewService(db), nil, filepath.Join(tmp, "imports"), filepath.Join(tmp, "content"))
	ctx := context.Background()

	pf, err := svc.Preflight(ctx, tenantID, job.ID, &PreflightRequest{
		ScanNavigation: true,
		ScanMediaLinks: true,
		ScanShortcodes: true,
	})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	token, _ := pf["confirm_token"].(string)
	if token == "" {
		t.Fatalf("preflight confirm_token empty")
	}

	_, err = svc.Execute(ctx, tenantID, job.ID, &ExecuteRequest{
		ConfirmToken:     token,
		SlugStrategy:     "suffix",
		NavigationMode:   "replace",
		LanguageStrategy: "map",
		DefaultLanguage:  "zh",
		LanguageMap: map[string]string{
			"zh-cn": "zh",
			"en":    "en-us",
		},
		DryRun: false,
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	var rows []contentRow
	if err := db.Where("tenant_id = ?", tenantID).Order("slug ASC").Find(&rows).Error; err != nil {
		t.Fatalf("query contents: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("content count = %d, want 2", len(rows))
	}
	langs := []string{rows[0].Language, rows[1].Language}
	sort.Strings(langs)
	got := langs[0] + "," + langs[1]
	if got != "en-us,zh" {
		t.Fatalf("languages = %s, want en-us,zh", got)
	}
	if rows[0].SourcePath == nil || rows[0].LogicalPath == nil || rows[0].BundleKind == nil || rows[0].SourceFormat == nil {
		t.Fatalf("imported rows should retain source structure: %#v", rows[0])
	}
}

func TestServiceExecute_HybridPersistsWorkspaceBaseAndBuildJob(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:importer-hybrid?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	createTables := []string{
		`CREATE TABLE import_jobs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			tenant_id INTEGER,
			source_type TEXT,
			source_mode TEXT,
			status TEXT,
			artifact_id INTEGER,
			import_mode TEXT,
			target_mode TEXT,
			workspace_revision_id INTEGER,
			options_json TEXT,
			summary_json TEXT,
			preflight_report_json TEXT,
			error_message TEXT,
			created_by INTEGER,
			started_at DATETIME,
			finished_at DATETIME,
			created_at DATETIME,
			updated_at DATETIME
		);`,
		`CREATE TABLE import_artifacts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			job_id INTEGER,
			storage_path TEXT,
			original_name TEXT,
			mime_type TEXT,
			size_bytes INTEGER,
			sha256 TEXT,
			detected_type TEXT,
			artifact_role TEXT,
			created_at DATETIME
		);`,
		`CREATE TABLE import_mappings (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			job_id INTEGER,
			entity_type TEXT,
			source_id TEXT,
			source_slug TEXT,
			source_path TEXT,
			target_table TEXT,
			target_id INTEGER,
			target_slug TEXT,
			action TEXT,
			message TEXT,
			created_at DATETIME
		);`,
		`CREATE UNIQUE INDEX uk_import_mapping ON import_mappings(job_id, entity_type, source_id, source_slug);`,
		`CREATE TABLE import_warnings (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			job_id INTEGER,
			severity TEXT,
			code TEXT,
			message TEXT,
			entity_type TEXT,
			source_ref TEXT,
			context_json TEXT,
			created_at DATETIME
		);`,
		`CREATE TABLE tenants (
			id INTEGER PRIMARY KEY,
			creator_id INTEGER,
			slug TEXT,
			name TEXT,
			plan TEXT,
			status TEXT,
			language TEXT,
			settings TEXT,
			created_at DATETIME,
			updated_at DATETIME,
			deleted_at DATETIME
		);`,
		`CREATE TABLE tenant_theme_config (
			tenant_id INTEGER PRIMARY KEY,
			theme_mode TEXT,
			theme_name TEXT,
			theme_id INTEGER,
			theme_params TEXT,
			custom_css TEXT,
			created_at DATETIME,
			updated_at DATETIME
		);`,
		`CREATE TABLE contents (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			uuid TEXT,
			tenant_id INTEGER,
			title TEXT,
			slug TEXT,
			excerpt TEXT,
			cover_image_url TEXT,
			author_id INTEGER,
			type TEXT,
			status TEXT,
			render_mode TEXT,
			visibility TEXT,
			admin_note TEXT,
			access_policy TEXT,
			pricing_rule TEXT,
			single_price REAL,
			single_currency TEXT,
			language TEXT,
			version INTEGER,
			seo_meta TEXT,
			layout TEXT,
			meta_json TEXT,
			source_path TEXT,
			logical_path TEXT,
			bundle_kind TEXT,
			section_path TEXT,
			source_front_matter TEXT,
			source_format TEXT,
			workspace_revision_id INTEGER,
			block_file_path TEXT,
			content_hash TEXT,
			published_at DATETIME,
			scheduled_at DATETIME,
			expired_at DATETIME,
			created_at DATETIME,
			updated_at DATETIME,
			deleted_at DATETIME
		);`,
		`CREATE UNIQUE INDEX idx_contents_tenant_slug ON contents(tenant_id, slug);`,
		`CREATE TABLE categories (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			tenant_id INTEGER,
			name TEXT,
			slug TEXT,
			parent_id INTEGER,
			sort_order INTEGER,
			created_at DATETIME
		);`,
		`CREATE TABLE tags (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			tenant_id INTEGER,
			name TEXT,
			slug TEXT,
			created_at DATETIME
		);`,
		`CREATE TABLE content_categories (
			content_id INTEGER,
			category_id INTEGER
		);`,
		`CREATE TABLE content_tags (
			content_id INTEGER,
			tag_id INTEGER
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
		`CREATE UNIQUE INDEX uk_workspace_tenant ON tenant_site_workspaces(tenant_id);`,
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
		`CREATE UNIQUE INDEX uk_workspace_revision_no ON tenant_workspace_revisions(workspace_id, revision_no);`,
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
	}
	for _, ddl := range createTables {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatalf("create table failed: %v", err)
		}
	}

	const tenantID uint64 = 2
	const creatorID uint64 = 20
	if err := db.Exec(`INSERT INTO tenants (id, creator_id, slug, name, plan, status, language, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, datetime('now'), datetime('now'))`,
		tenantID, creatorID, "creator-b", "Creator B", "free", "active", "zh").Error; err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	if err := db.Exec(`INSERT INTO tenant_theme_config (tenant_id, theme_mode, theme_name, created_at, updated_at) VALUES (?, ?, ?, datetime('now'), datetime('now'))`,
		tenantID, "platform", "default").Error; err != nil {
		t.Fatalf("seed tenant theme: %v", err)
	}

	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "full-site.zip")
	if err := writeZip(zipPath, map[string]string{
		"config/_default/hugo.yaml":    `baseURL: "https://example.com/"`,
		"layouts/_default/baseof.html": `{{ block "main" . }}{{ end }}`,
		"static/logo.svg":              `<svg></svg>`,
		"content/posts/hello.md": `---
title: "Hello"
slug: "hello"
---
hello body
`,
	}); err != nil {
		t.Fatalf("write zip: %v", err)
	}

	artifact := &ImportArtifact{
		StoragePath:  zipPath,
		OriginalName: "full-site.zip",
		SizeBytes:    128,
		SHA256:       "def",
		DetectedType: "hugo",
	}
	if err := db.Create(artifact).Error; err != nil {
		t.Fatalf("seed artifact: %v", err)
	}

	job := &ImportJob{
		TenantID:   tenantID,
		SourceType: "hugo",
		SourceMode: "upload_file",
		Status:     "draft",
		ArtifactID: &artifact.ID,
		CreatedBy:  creatorID,
	}
	if err := db.Create(job).Error; err != nil {
		t.Fatalf("seed job: %v", err)
	}

	manager := tenantfs.NewManager(filepath.Join(tmp, "tenants"), filepath.Join(tmp, "themes"))
	if _, err := manager.EnsureDirs("creator-b"); err != nil {
		t.Fatalf("ensure tenant dirs: %v", err)
	}
	workspaceSvc := workspace.NewService(db, manager)
	buildPublisher := build.NewBuildPublisher(db, nil)
	buildPublisher.SetWorkspaceService(workspaceSvc)
	svc := NewService(db, tenant.NewService(db), buildPublisher, filepath.Join(tmp, "imports"), filepath.Join(tmp, "content"))
	svc.SetTenantFS(manager)
	svc.SetWorkspaceService(workspaceSvc)
	ctx := context.Background()

	pf, err := svc.Preflight(ctx, tenantID, job.ID, &PreflightRequest{})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	token, _ := pf["confirm_token"].(string)
	if token == "" {
		t.Fatalf("preflight confirm_token empty")
	}

	executed, err := svc.Execute(ctx, tenantID, job.ID, &ExecuteRequest{
		ConfirmToken: token,
		ImportMode:   ImportModeHybrid,
		DryRun:       false,
	})
	if err != nil {
		t.Fatalf("execute hybrid: %v", err)
	}
	if executed.WorkspaceRevisionID == nil || *executed.WorkspaceRevisionID == 0 {
		t.Fatalf("execute should bind workspace revision: %#v", executed)
	}

	baseDir := filepath.Join(manager.WorkspaceSourceDir("creator-b", *executed.WorkspaceRevisionID), "base")
	if _, err := os.Stat(filepath.Join(baseDir, "config", "_default", "hugo.yaml")); err != nil {
		t.Fatalf("expected config preserved in source/base: %v", err)
	}
	if _, err := os.Stat(filepath.Join(baseDir, "layouts", "_default", "baseof.html")); err != nil {
		t.Fatalf("expected layouts preserved in source/base: %v", err)
	}
	if _, err := os.Stat(filepath.Join(baseDir, "content", "posts", "hello.md")); !os.IsNotExist(err) {
		t.Fatalf("hybrid mode should not preserve content in source/base")
	}

	var rows []contentRow
	if err := db.Where("tenant_id = ?", tenantID).Order("slug ASC").Find(&rows).Error; err != nil {
		t.Fatalf("query contents: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("content count = %d, want 1", len(rows))
	}
	if rows[0].WorkspaceRevisionID == nil || *rows[0].WorkspaceRevisionID != *executed.WorkspaceRevisionID {
		t.Fatalf("content should bind workspace revision: %#v", rows[0])
	}
	if rows[0].LogicalPath == nil || *rows[0].LogicalPath != "posts/hello.md" {
		t.Fatalf("content should retain logical path: %#v", rows[0])
	}

	var buildJob build.BuildJob
	if err := db.Where("tenant_id = ? AND reason = ?", tenantID, "import_execute").Order("id DESC").First(&buildJob).Error; err != nil {
		t.Fatalf("query build job: %v", err)
	}
	if buildJob.WorkspaceRevisionID == nil || *buildJob.WorkspaceRevisionID != *executed.WorkspaceRevisionID {
		t.Fatalf("build job should target workspace revision: %#v", buildJob)
	}
	if buildJob.BuildInputMode == nil || *buildJob.BuildInputMode != build.BuildInputModeOverlay {
		t.Fatalf("build job should use workspace overlay mode: %#v", buildJob)
	}
	if !buildJob.FullRebuild {
		t.Fatalf("build job should be full rebuild for import execute")
	}
	if executed.SummaryJSON == nil {
		t.Fatalf("expected execute summary json to be present")
	}
	var summary map[string]interface{}
	if err := json.Unmarshal([]byte(*executed.SummaryJSON), &summary); err != nil {
		t.Fatalf("unmarshal execute summary: %v", err)
	}
	buildSummary, _ := summary["build"].(map[string]interface{})
	if buildSummary["stage"] != "build_queued" || buildSummary["status"] != "queued" {
		t.Fatalf("unexpected build orchestration summary: %#v", buildSummary)
	}
	if uint64(buildSummary["build_job_id"].(float64)) != buildJob.ID {
		t.Fatalf("summary build_job_id mismatch: %#v", buildSummary)
	}

	type workspaceRow struct {
		Mode             string  `gorm:"column:mode"`
		SourceType       string  `gorm:"column:source_type"`
		ImportArtifactID *uint64 `gorm:"column:import_artifact_id"`
		CapabilitiesJSON *string `gorm:"column:capabilities_json"`
		WorkspaceStatus  string  `gorm:"column:workspace_status"`
	}
	var ws workspaceRow
	if err := db.Raw(`SELECT mode, source_type, import_artifact_id, capabilities_json, workspace_status FROM tenant_site_workspaces WHERE tenant_id = ? LIMIT 1`, tenantID).Scan(&ws).Error; err != nil {
		t.Fatalf("query workspace: %v", err)
	}
	if ws.Mode != workspace.ModeImportedSite || ws.SourceType != workspace.SourceFullSiteZip {
		t.Fatalf("workspace import metadata mismatch: %#v", ws)
	}
	if ws.ImportArtifactID == nil || *ws.ImportArtifactID != artifact.ID {
		t.Fatalf("workspace should keep import artifact id: %#v", ws)
	}
	if ws.CapabilitiesJSON == nil || !strings.Contains(*ws.CapabilitiesJSON, `"compatible_workspace":true`) {
		t.Fatalf("workspace should persist preflight capabilities: %#v", ws)
	}
	if ws.WorkspaceStatus != workspace.WorkspaceStatusMigrating {
		t.Fatalf("workspace should move to migrating while import build is queued: %#v", ws)
	}
}

func mustCreateImporterExecutionSchema(t *testing.T, db *gorm.DB) {
	t.Helper()

	createTables := []string{
		`CREATE TABLE import_jobs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			tenant_id INTEGER,
			source_type TEXT,
			source_mode TEXT,
			status TEXT,
			artifact_id INTEGER,
			import_mode TEXT,
			target_mode TEXT,
			workspace_revision_id INTEGER,
			options_json TEXT,
			summary_json TEXT,
			preflight_report_json TEXT,
			error_message TEXT,
			created_by INTEGER,
			started_at DATETIME,
			finished_at DATETIME,
			created_at DATETIME,
			updated_at DATETIME
		);`,
		`CREATE TABLE import_artifacts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			job_id INTEGER,
			storage_path TEXT,
			original_name TEXT,
			mime_type TEXT,
			size_bytes INTEGER,
			sha256 TEXT,
			detected_type TEXT,
			artifact_role TEXT,
			created_at DATETIME
		);`,
		`CREATE TABLE import_mappings (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			job_id INTEGER,
			entity_type TEXT,
			source_id TEXT,
			source_slug TEXT,
			source_path TEXT,
			target_table TEXT,
			target_id INTEGER,
			target_slug TEXT,
			action TEXT,
			message TEXT,
			created_at DATETIME
		);`,
		`CREATE UNIQUE INDEX uk_import_mapping_source ON import_mappings (job_id, entity_type, source_id, source_slug);`,
		`CREATE TABLE import_warnings (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			job_id INTEGER,
			severity TEXT,
			code TEXT,
			message TEXT,
			entity_type TEXT,
			source_ref TEXT,
			context_json TEXT,
			created_at DATETIME
		);`,
		`CREATE TABLE tenants (
			id INTEGER PRIMARY KEY,
			creator_id INTEGER,
			slug TEXT,
			name TEXT,
			plan TEXT,
			status TEXT,
			language TEXT,
			theme TEXT,
			per_page INTEGER,
			created_at DATETIME,
			updated_at DATETIME,
			deleted_at DATETIME
		);`,
		`CREATE TABLE contents (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			uuid TEXT,
			tenant_id INTEGER,
			title TEXT,
			slug TEXT,
			author_id INTEGER,
			type TEXT,
			status TEXT,
			render_mode TEXT,
			visibility TEXT,
			language TEXT,
			layout TEXT,
			excerpt TEXT,
			cover_image_url TEXT,
			meta_json TEXT,
			source_path TEXT,
			logical_path TEXT,
			bundle_kind TEXT,
			section_path TEXT,
			source_front_matter TEXT,
			source_format TEXT,
			version INTEGER,
			block_file_path TEXT,
			content_hash TEXT,
			published_at DATETIME,
			workspace_revision_id INTEGER,
			created_at DATETIME,
			updated_at DATETIME,
			deleted_at DATETIME
		);`,
		`CREATE UNIQUE INDEX uk_tenant_slug ON contents (tenant_id, slug);`,
		`CREATE TABLE categories (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			tenant_id INTEGER,
			name TEXT,
			slug TEXT,
			sort_order INTEGER,
			created_at DATETIME
		);`,
		`CREATE TABLE content_categories (
			content_id INTEGER,
			category_id INTEGER
		);`,
		`CREATE TABLE tags (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			tenant_id INTEGER,
			name TEXT,
			slug TEXT,
			created_at DATETIME
		);`,
		`CREATE TABLE content_tags (
			content_id INTEGER,
			tag_id INTEGER
		);`,
		`CREATE TABLE users (
			id INTEGER PRIMARY KEY,
			display_name TEXT,
			avatar_url TEXT
		);`,
		`CREATE TABLE tenant_theme_config (
			tenant_id INTEGER PRIMARY KEY,
			theme_mode TEXT,
			theme_name TEXT,
			theme_id INTEGER,
			created_at DATETIME,
			updated_at DATETIME
		);`,
		`CREATE TABLE tenant_domains (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			tenant_id INTEGER,
			domain TEXT,
			is_primary INTEGER,
			ssl_status TEXT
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
		`CREATE UNIQUE INDEX uk_workspace_revision_no ON tenant_workspace_revisions(workspace_id, revision_no);`,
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
	}
	for _, ddl := range createTables {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatalf("create table failed: %v\nsql=%s", err, ddl)
		}
	}
}

func TestImportOneEntryOverwriteSyncsTaxonomies(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:importer-overwrite-taxonomies?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	mustCreateImporterExecutionSchema(t, db)

	const tenantID uint64 = 21
	const creatorID uint64 = 210
	if err := db.Exec(`INSERT INTO tenants (id, creator_id, slug, name, plan, status, language, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		tenantID, creatorID, "creator-tax", "Creator Tax", "free", "active", "zh").Error; err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	if err := db.Exec(`INSERT INTO contents (id, uuid, tenant_id, title, slug, author_id, type, status, render_mode, visibility, language, version, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		901, "existing-tax", tenantID, "Old", "hello", creatorID, "post", "published", "static", "public", "zh", 1).Error; err != nil {
		t.Fatalf("seed content: %v", err)
	}
	if err := db.Exec(`INSERT INTO categories (id, tenant_id, name, slug, sort_order, created_at) VALUES (?, ?, ?, ?, 0, CURRENT_TIMESTAMP)`,
		301, tenantID, "Old Category", "old").Error; err != nil {
		t.Fatalf("seed category: %v", err)
	}
	if err := db.Exec(`INSERT INTO content_categories (content_id, category_id) VALUES (?, ?)`, 901, 301).Error; err != nil {
		t.Fatalf("seed content category: %v", err)
	}

	tmp := t.TempDir()
	svc := NewService(db, nil, nil, filepath.Join(tmp, "imports"), filepath.Join(tmp, "content"))
	job := &ImportJob{CreatedBy: creatorID}
	entry := importEntry{
		Title:           "Hello",
		Slug:            "hello",
		Type:            "post",
		Status:          "published",
		Language:        "zh",
		Body:            "new body",
		Categories:      []string{"docs"},
		FrontMatterTags: []string{"hugo"},
	}

	action, targetID, _, err := svc.importOneEntry(context.Background(), db, job, tenantID, "overwrite", entry, map[string]string{"docs": "Docs"}, nil)
	if err != nil {
		t.Fatalf("import overwrite: %v", err)
	}
	if action != "updated" || targetID == nil || *targetID != 901 {
		t.Fatalf("unexpected import result action=%s targetID=%v", action, targetID)
	}

	var oldCount int64
	if err := db.Table("content_categories cc").
		Joins("JOIN categories c ON c.id = cc.category_id").
		Where("cc.content_id = ? AND c.slug = ?", 901, "old").
		Count(&oldCount).Error; err != nil {
		t.Fatalf("count old category: %v", err)
	}
	if oldCount != 0 {
		t.Fatalf("old category should be replaced, got %d rows", oldCount)
	}

	var newCount int64
	if err := db.Table("content_categories cc").
		Joins("JOIN categories c ON c.id = cc.category_id").
		Where("cc.content_id = ? AND c.slug = ? AND c.name = ?", 901, "docs", "Docs").
		Count(&newCount).Error; err != nil {
		t.Fatalf("count new category: %v", err)
	}
	if newCount != 1 {
		t.Fatalf("expected new category relation, got %d", newCount)
	}

	var tagCount int64
	if err := db.Table("content_tags ct").
		Joins("JOIN tags t ON t.id = ct.tag_id").
		Where("ct.content_id = ? AND t.slug = ?", 901, "hugo").
		Count(&tagCount).Error; err != nil {
		t.Fatalf("count tag: %v", err)
	}
	if tagCount != 1 {
		t.Fatalf("expected new tag relation, got %d", tagCount)
	}
}

func TestBackfillTaxonomiesFromArtifact(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:importer-taxonomy-backfill?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	mustCreateImporterExecutionSchema(t, db)

	const tenantID uint64 = 22
	const creatorID uint64 = 220
	if err := db.Exec(`INSERT INTO tenants (id, creator_id, slug, name, plan, status, language, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		tenantID, creatorID, "creator-backfill", "Creator Backfill", "free", "active", "zh").Error; err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	if err := db.Exec(`INSERT INTO contents (id, uuid, tenant_id, title, slug, author_id, type, status, render_mode, visibility, language, version, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		902, "existing-backfill", tenantID, "Hello", "hello", creatorID, "post", "published", "static", "public", "zh", 1).Error; err != nil {
		t.Fatalf("seed content: %v", err)
	}

	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "content.zip")
	if err := writeZip(zipPath, map[string]string{
		"content/posts/_index.md": "---\ntitle: Posts\n---\n",
		"content/posts/hello.md": `---
title: "Hello"
slug: "hello"
weight: 42
tags: ["hugo", "cms"]
---
hello body
`,
	}); err != nil {
		t.Fatalf("write zip: %v", err)
	}
	artifact := &ImportArtifact{
		StoragePath:  zipPath,
		OriginalName: "content.zip",
		DetectedType: "hugo",
	}
	if err := db.Create(artifact).Error; err != nil {
		t.Fatalf("seed artifact: %v", err)
	}

	svc := NewService(db, nil, nil, filepath.Join(tmp, "imports"), filepath.Join(tmp, "content"))
	report, err := svc.BackfillTaxonomiesFromArtifact(context.Background(), TaxonomyBackfillOptions{
		TenantID:   tenantID,
		ArtifactID: artifact.ID,
		DryRun:     true,
	})
	if err != nil {
		t.Fatalf("dry-run backfill: %v", err)
	}
	if report.Changed != 1 || !report.DryRun {
		t.Fatalf("unexpected dry-run report: %#v", report)
	}
	hasRelations, err := contentHasTaxonomyRelations(context.Background(), db, 902)
	if err != nil {
		t.Fatalf("check dry-run relations: %v", err)
	}
	if hasRelations {
		t.Fatalf("dry-run should not persist taxonomy relations")
	}
	var dryMeta string
	if err := db.Raw(`SELECT COALESCE(meta_json, '') FROM contents WHERE id = ?`, 902).Scan(&dryMeta).Error; err != nil {
		t.Fatalf("query dry-run meta_json: %v", err)
	}
	if dryMeta != "" {
		t.Fatalf("dry-run should not persist meta_json, got %s", dryMeta)
	}

	report, err = svc.BackfillTaxonomiesFromArtifact(context.Background(), TaxonomyBackfillOptions{
		TenantID:   tenantID,
		ArtifactID: artifact.ID,
	})
	if err != nil {
		t.Fatalf("backfill: %v", err)
	}
	if report.Changed != 1 || report.Matched != 1 {
		t.Fatalf("unexpected report: %#v", report)
	}
	if report.MetadataChanged != 1 {
		t.Fatalf("metadata changed = %d, want 1", report.MetadataChanged)
	}

	var catCount int64
	if err := db.Table("content_categories cc").
		Joins("JOIN categories c ON c.id = cc.category_id").
		Where("cc.content_id = ? AND c.slug = ? AND c.name = ?", 902, "posts", "Posts").
		Count(&catCount).Error; err != nil {
		t.Fatalf("count category: %v", err)
	}
	if catCount != 1 {
		t.Fatalf("expected posts category relation, got %d", catCount)
	}

	var tagCount int64
	if err := db.Table("content_tags ct").
		Joins("JOIN tags t ON t.id = ct.tag_id").
		Where("ct.content_id = ? AND t.slug IN ?", 902, []string{"hugo", "cms"}).
		Count(&tagCount).Error; err != nil {
		t.Fatalf("count tags: %v", err)
	}
	if tagCount != 2 {
		t.Fatalf("expected two tag relations, got %d", tagCount)
	}

	var metaJSON string
	if err := db.Raw(`SELECT COALESCE(meta_json, '') FROM contents WHERE id = ?`, 902).Scan(&metaJSON).Error; err != nil {
		t.Fatalf("query meta_json: %v", err)
	}
	if !strings.Contains(metaJSON, `"weight":42`) {
		t.Fatalf("expected imported weight in meta_json, got %s", metaJSON)
	}
}

func TestServiceExecute_FullSiteComplexWorkspacePreservesBaseAndQueuesBuild(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:importer-fullsite-complex?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	mustCreateImporterExecutionSchema(t, db)

	const tenantID uint64 = 12
	const creatorID uint64 = 120
	if err := db.Exec(`INSERT INTO users (id, display_name, avatar_url) VALUES (?, ?, ?)`, creatorID, "Creator D", "").Error; err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := db.Exec(`INSERT INTO tenants (id, creator_id, slug, name, plan, status, language, theme, per_page, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		tenantID, creatorID, "creator-d", "Creator D", "free", "active", "zh", "default", 10).Error; err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	if err := db.Exec(`INSERT INTO tenant_theme_config (tenant_id, theme_mode, theme_name, created_at, updated_at) VALUES (?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		tenantID, "platform", "default").Error; err != nil {
		t.Fatalf("seed tenant theme: %v", err)
	}

	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "full-site-complex.zip")
	if err := writeZip(zipPath, map[string]string{
		"config.toml": `baseURL = "https://example.com/"
defaultContentLanguage = "zh"
theme = "custom"
`,
		"config/_default/hugo.yaml": `outputs:
  home: ["HTML", "RSS", "JSON"]
module:
  mounts:
    - source: assets
      target: assets
`,
		"config/_default/languages.yaml": `zh:
  languageName: "中文"
en:
  languageName: "English"
`,
		"layouts/_default/baseof.html": `{{ block "main" . }}{{ end }}`,
		"assets/css/site.css":          `body{color:#111}`,
		"data/site.json":               `{"name":"demo"}`,
		"i18n/en.yaml":                 `hello: Hello`,
		"i18n/zh.yaml":                 `hello: 你好`,
		"archetypes/default.md":        `---`,
		"static/logo.svg":              `<svg></svg>`,
		"package.json":                 `{"name":"demo"}`,
		"package-lock.json":            `{"lockfileVersion":3}`,
		"postcss.config.js":            `module.exports = {};`,
		"node_modules/.bin/postcss":    "#!/bin/sh\nexit 0\n",
		"go.mod":                       `module demo`,
		"_vendor/github.com/example/theme/layouts/index.html": `{{ define "main" }}vendor{{ end }}`,
		"themes/custom/layouts/list.html":                     `{{ define "main" }}list{{ end }}`,
		"content/docs/_index.md": `---
title: "Docs"
---
`,
		"content/docs/guide/index.md": `---
title: "指南"
slug: "guide"
---
zh guide
`,
		"content/en/docs/guide/index.md": `---
title: "Guide"
slug: "guide"
---
en guide
`,
	}); err != nil {
		t.Fatalf("write zip: %v", err)
	}

	artifact := &ImportArtifact{
		StoragePath:  zipPath,
		OriginalName: "full-site-complex.zip",
		SizeBytes:    512,
		SHA256:       "xyz",
		DetectedType: "hugo",
	}
	if err := db.Create(artifact).Error; err != nil {
		t.Fatalf("seed artifact: %v", err)
	}
	job := &ImportJob{
		TenantID:   tenantID,
		SourceType: "hugo",
		SourceMode: "upload_file",
		Status:     "draft",
		ArtifactID: &artifact.ID,
		CreatedBy:  creatorID,
	}
	if err := db.Create(job).Error; err != nil {
		t.Fatalf("seed job: %v", err)
	}

	manager := tenantfs.NewManager(filepath.Join(tmp, "tenants"), filepath.Join(tmp, "themes"))
	if _, err := manager.EnsureDirs("creator-d"); err != nil {
		t.Fatalf("ensure tenant dirs: %v", err)
	}
	workspaceSvc := workspace.NewService(db, manager)
	buildPublisher := build.NewBuildPublisher(db, nil)
	buildPublisher.SetWorkspaceService(workspaceSvc)
	svc := NewService(db, tenant.NewService(db), buildPublisher, filepath.Join(tmp, "imports"), filepath.Join(tmp, "content"))
	svc.SetTenantFS(manager)
	svc.SetWorkspaceService(workspaceSvc)
	svc.SetBuilderHugoConfig(build.HugoConfig{})
	ctx := context.Background()

	pf, err := svc.Preflight(ctx, tenantID, job.ID, &PreflightRequest{})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if pf["can_queue_build"] != true {
		t.Fatalf("expected full site with vendored deps to queue build: %#v", pf)
	}
	workspaceReport, _ := pf["workspace"].(map[string]interface{})
	if workspaceReport["recommended_import_mode"] != ImportModeFullSite {
		t.Fatalf("recommended mode = %v, want %s", workspaceReport["recommended_import_mode"], ImportModeFullSite)
	}
	token, _ := pf["confirm_token"].(string)

	executed, err := svc.Execute(ctx, tenantID, job.ID, &ExecuteRequest{
		ConfirmToken: token,
		ImportMode:   ImportModeFullSite,
		DryRun:       false,
	})
	if err != nil {
		t.Fatalf("execute full_site: %v", err)
	}
	if executed.WorkspaceRevisionID == nil || *executed.WorkspaceRevisionID == 0 {
		t.Fatalf("execute should bind workspace revision: %#v", executed)
	}

	baseDir := filepath.Join(manager.WorkspaceSourceDir("creator-d", *executed.WorkspaceRevisionID), "base")
	for _, rel := range []string{
		"config.toml",
		"config/_default/hugo.yaml",
		"config/_default/languages.yaml",
		"layouts/_default/baseof.html",
		"assets/css/site.css",
		"data/site.json",
		"i18n/en.yaml",
		"archetypes/default.md",
		"static/logo.svg",
		"package.json",
		"package-lock.json",
		"postcss.config.js",
		"node_modules/.bin/postcss",
		"go.mod",
		"_vendor/github.com/example/theme/layouts/index.html",
		"content/docs/_index.md",
		"content/docs/guide/index.md",
		"content/en/docs/guide/index.md",
	} {
		if _, err := os.Stat(filepath.Join(baseDir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected %s preserved in source/base: %v", rel, err)
		}
	}

	var rows []contentRow
	if err := db.Where("tenant_id = ?", tenantID).Order("id ASC").Find(&rows).Error; err != nil {
		t.Fatalf("query contents: %v", err)
	}
	if len(rows) < 2 {
		t.Fatalf("expected imported content rows, got %d", len(rows))
	}
	logicalPaths := map[string]bool{}
	for _, row := range rows {
		if row.WorkspaceRevisionID == nil || *row.WorkspaceRevisionID != *executed.WorkspaceRevisionID {
			t.Fatalf("content should bind workspace revision: %#v", row)
		}
		if row.LogicalPath != nil {
			logicalPaths[*row.LogicalPath] = true
		}
	}
	for _, want := range []string{"docs/guide/index.md", "en/docs/guide/index.md"} {
		if !logicalPaths[want] {
			t.Fatalf("missing logical path %s in imported contents: %#v", want, logicalPaths)
		}
	}
	if logicalPaths["docs/_index.md"] {
		t.Fatalf("branch bundle _index.md should stay in source/base metadata, not imported as content: %#v", logicalPaths)
	}

	var buildJob build.BuildJob
	if err := db.Where("tenant_id = ? AND reason = ?", tenantID, "import_execute").Order("id DESC").First(&buildJob).Error; err != nil {
		t.Fatalf("query build job: %v", err)
	}
	if buildJob.WorkspaceRevisionID == nil || *buildJob.WorkspaceRevisionID != *executed.WorkspaceRevisionID {
		t.Fatalf("build job should target workspace revision: %#v", buildJob)
	}
	if buildJob.BuildInputMode == nil || *buildJob.BuildInputMode != build.BuildInputModeOverlay {
		t.Fatalf("build job should use workspace overlay mode: %#v", buildJob)
	}

	if executed.SummaryJSON == nil {
		t.Fatalf("expected execute summary")
	}
	var summary map[string]interface{}
	if err := json.Unmarshal([]byte(*executed.SummaryJSON), &summary); err != nil {
		t.Fatalf("unmarshal execute summary: %v", err)
	}
	buildSummary, _ := summary["build"].(map[string]interface{})
	if buildSummary["stage"] != "build_queued" || buildSummary["status"] != "queued" {
		t.Fatalf("unexpected build summary: %#v", buildSummary)
	}

	type workspaceRow struct {
		Mode             string  `gorm:"column:mode"`
		SourceType       string  `gorm:"column:source_type"`
		ImportArtifactID *uint64 `gorm:"column:import_artifact_id"`
		CapabilitiesJSON *string `gorm:"column:capabilities_json"`
		WorkspaceStatus  string  `gorm:"column:workspace_status"`
	}
	var ws workspaceRow
	if err := db.Raw(`SELECT mode, source_type, import_artifact_id, capabilities_json, workspace_status FROM tenant_site_workspaces WHERE tenant_id = ? LIMIT 1`, tenantID).Scan(&ws).Error; err != nil {
		t.Fatalf("query workspace: %v", err)
	}
	if ws.Mode != workspace.ModeImportedSite || ws.SourceType != workspace.SourceFullSiteZip {
		t.Fatalf("workspace import metadata mismatch: %#v", ws)
	}
	if ws.ImportArtifactID == nil || *ws.ImportArtifactID != artifact.ID {
		t.Fatalf("workspace should keep import artifact id: %#v", ws)
	}
	if ws.CapabilitiesJSON == nil || !strings.Contains(*ws.CapabilitiesJSON, `"site_locked_workspace":true`) || !strings.Contains(*ws.CapabilitiesJSON, `"build_ready_in_current_builder":true`) {
		t.Fatalf("workspace should persist full-site capability report: %#v", ws)
	}
	if ws.WorkspaceStatus != workspace.WorkspaceStatusMigrating {
		t.Fatalf("workspace should move to migrating while full_site build is queued: %#v", ws)
	}
}

func TestServiceRollback_FullSiteReactivatesParentRevisionAndQueuesWorkspaceBuild(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:importer-fullsite-rollback?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	mustCreateImporterExecutionSchema(t, db)

	const tenantID uint64 = 13
	const creatorID uint64 = 130
	if err := db.Exec(`INSERT INTO users (id, display_name, avatar_url) VALUES (?, ?, ?)`, creatorID, "Creator Rollback", "").Error; err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := db.Exec(`INSERT INTO tenants (id, creator_id, slug, name, plan, status, language, theme, per_page, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		tenantID, creatorID, "creator-rollback", "Creator Rollback", "free", "active", "zh", "default", 10).Error; err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	if err := db.Exec(`INSERT INTO tenant_theme_config (tenant_id, theme_mode, theme_name, created_at, updated_at) VALUES (?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		tenantID, "platform", "default").Error; err != nil {
		t.Fatalf("seed tenant theme: %v", err)
	}

	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "rollback-full-site.zip")
	if err := writeZip(zipPath, map[string]string{
		"config.toml": `baseURL = "https://example.com/"
theme = "custom"
`,
		"layouts/_default/baseof.html": `{{ block "main" . }}{{ end }}`,
		"content/posts/hello.md": `---
title: "Hello"
slug: "hello"
---
hello body
`,
		"go.mod":                    `module demo`,
		"_vendor/example/theme/a":   `ok`,
		"package.json":              `{"name":"demo"}`,
		"package-lock.json":         `{"lockfileVersion":3}`,
		"node_modules/.bin/postcss": "#!/bin/sh\nexit 0\n",
		"postcss.config.js":         `module.exports = {};`,
	}); err != nil {
		t.Fatalf("write zip: %v", err)
	}

	artifact := &ImportArtifact{
		StoragePath:  zipPath,
		OriginalName: "rollback-full-site.zip",
		SizeBytes:    512,
		SHA256:       "rollback",
		DetectedType: "hugo",
	}
	if err := db.Create(artifact).Error; err != nil {
		t.Fatalf("seed artifact: %v", err)
	}
	job := &ImportJob{
		TenantID:   tenantID,
		SourceType: "hugo",
		SourceMode: "upload_file",
		Status:     "draft",
		ArtifactID: &artifact.ID,
		CreatedBy:  creatorID,
	}
	if err := db.Create(job).Error; err != nil {
		t.Fatalf("seed job: %v", err)
	}

	manager := tenantfs.NewManager(filepath.Join(tmp, "tenants"), filepath.Join(tmp, "themes"))
	if _, err := manager.EnsureDirs("creator-rollback"); err != nil {
		t.Fatalf("ensure tenant dirs: %v", err)
	}
	workspaceSvc := workspace.NewService(db, manager)
	buildPublisher := build.NewBuildPublisher(db, nil)
	buildPublisher.SetWorkspaceService(workspaceSvc)
	svc := NewService(db, tenant.NewService(db), buildPublisher, filepath.Join(tmp, "imports"), filepath.Join(tmp, "content"))
	svc.SetTenantFS(manager)
	svc.SetWorkspaceService(workspaceSvc)
	svc.SetBuilderHugoConfig(build.HugoConfig{})

	ctx := context.Background()
	pf, err := svc.Preflight(ctx, tenantID, job.ID, &PreflightRequest{})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	token, _ := pf["confirm_token"].(string)
	executed, err := svc.Execute(ctx, tenantID, job.ID, &ExecuteRequest{
		ConfirmToken: token,
		ImportMode:   ImportModeFullSite,
	})
	if err != nil {
		t.Fatalf("execute full_site: %v", err)
	}
	if executed.WorkspaceRevisionID == nil || *executed.WorkspaceRevisionID == 0 {
		t.Fatalf("execute should bind workspace revision: %#v", executed)
	}

	type revisionRef struct {
		ParentRevisionID *uint64 `gorm:"column:parent_revision_id"`
	}
	var current revisionRef
	if err := db.Raw(`SELECT parent_revision_id FROM tenant_workspace_revisions WHERE id = ? LIMIT 1`, *executed.WorkspaceRevisionID).Scan(&current).Error; err != nil {
		t.Fatalf("load current revision parent: %v", err)
	}
	if current.ParentRevisionID == nil || *current.ParentRevisionID == 0 {
		t.Fatalf("expected imported revision to have a parent: %#v", current)
	}

	rolledBack, err := svc.Rollback(ctx, tenantID, job.ID, &RollbackRequest{
		Mode:   "strict",
		Reason: "revert imported site",
	})
	if err != nil {
		t.Fatalf("rollback full_site: %v", err)
	}
	if rolledBack.Status != "rolled_back" {
		t.Fatalf("rollback status = %s, want rolled_back", rolledBack.Status)
	}
	if rolledBack.SummaryJSON == nil {
		t.Fatalf("expected rollback summary")
	}
	var summary map[string]interface{}
	if err := json.Unmarshal([]byte(*rolledBack.SummaryJSON), &summary); err != nil {
		t.Fatalf("unmarshal rollback summary: %v", err)
	}
	buildSummary, _ := summary["build"].(map[string]interface{})
	if buildSummary["stage"] != "build_queued" || buildSummary["reason"] != "import_rollback" {
		t.Fatalf("unexpected rollback build summary: %#v", buildSummary)
	}
	if got, ok := buildSummary["workspace_revision_id"].(float64); !ok || uint64(got) != *current.ParentRevisionID {
		t.Fatalf("rollback should target parent workspace revision, summary=%#v parent=%d", buildSummary, *current.ParentRevisionID)
	}

	var rollbackBuildJob build.BuildJob
	if err := db.Where("tenant_id = ? AND reason = ?", tenantID, "import_rollback").Order("id DESC").First(&rollbackBuildJob).Error; err != nil {
		t.Fatalf("query rollback build job: %v", err)
	}
	if rollbackBuildJob.WorkspaceRevisionID == nil || *rollbackBuildJob.WorkspaceRevisionID != *current.ParentRevisionID {
		t.Fatalf("rollback build job should target parent revision: %#v", rollbackBuildJob)
	}
	if rollbackBuildJob.BuildInputMode == nil || *rollbackBuildJob.BuildInputMode != build.BuildInputModeOverlay {
		t.Fatalf("rollback build job should use workspace overlay mode: %#v", rollbackBuildJob)
	}

	type workspaceState struct {
		ActiveRevisionID *uint64 `gorm:"column:active_revision_id"`
		WorkspaceStatus  string  `gorm:"column:workspace_status"`
	}
	var ws workspaceState
	if err := db.Raw(`SELECT active_revision_id, workspace_status FROM tenant_site_workspaces WHERE tenant_id = ? LIMIT 1`, tenantID).Scan(&ws).Error; err != nil {
		t.Fatalf("query workspace after rollback: %v", err)
	}
	if ws.ActiveRevisionID == nil || *ws.ActiveRevisionID != *current.ParentRevisionID {
		t.Fatalf("workspace should reactivate parent revision after rollback: %#v", ws)
	}
	if ws.WorkspaceStatus != workspace.WorkspaceStatusMigrating {
		t.Fatalf("workspace should move to migrating while rollback build is queued: %#v", ws)
	}
}

func TestServiceExecute_BlocksBuildWhenExternalDependenciesUnresolved(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:importer-external-blocked?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	mustCreateImporterExecutionSchema(t, db)

	tenantID := uint64(9)
	creatorID := uint64(9001)
	if err := db.Exec(`INSERT INTO users (id, display_name, avatar_url) VALUES (?, ?, ?)`, creatorID, "Creator C", "").Error; err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := db.Exec(`INSERT INTO tenants (id, creator_id, slug, name, plan, status, language, theme, per_page, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		tenantID, creatorID, "creator-c", "Creator C", "free", "active", "zh", "default", 10).Error; err != nil {
		t.Fatalf("seed tenant: %v", err)
	}

	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "blocked.zip")
	if err := writeZip(zipPath, map[string]string{
		"config.toml":                  `baseURL = "https://example.com/"`,
		"layouts/_default/baseof.html": `{{ block "main" . }}{{ end }}`,
		"content/posts/hello.md": `---
title: "Hello"
slug: "hello"
---
hello body
`,
		"package.json":      `{"name":"demo"}`,
		"package-lock.json": `{"lockfileVersion":3}`,
		"postcss.config.js": `module.exports = {};`,
		"go.mod":            `module demo`,
	}); err != nil {
		t.Fatalf("write zip: %v", err)
	}

	artifact := &ImportArtifact{
		StoragePath:  zipPath,
		OriginalName: "blocked.zip",
		SizeBytes:    256,
		SHA256:       "ghi",
		DetectedType: "hugo",
	}
	if err := db.Create(artifact).Error; err != nil {
		t.Fatalf("seed artifact: %v", err)
	}
	job := &ImportJob{
		TenantID:   tenantID,
		SourceType: "hugo",
		SourceMode: "upload_file",
		Status:     "draft",
		ArtifactID: &artifact.ID,
		CreatedBy:  creatorID,
	}
	if err := db.Create(job).Error; err != nil {
		t.Fatalf("seed job: %v", err)
	}

	manager := tenantfs.NewManager(filepath.Join(tmp, "tenants"), filepath.Join(tmp, "themes"))
	if _, err := manager.EnsureDirs("creator-c"); err != nil {
		t.Fatalf("ensure tenant dirs: %v", err)
	}
	workspaceSvc := workspace.NewService(db, manager)
	buildPublisher := build.NewBuildPublisher(db, nil)
	buildPublisher.SetWorkspaceService(workspaceSvc)
	svc := NewService(db, tenant.NewService(db), buildPublisher, filepath.Join(tmp, "imports"), filepath.Join(tmp, "content"))
	svc.SetTenantFS(manager)
	svc.SetWorkspaceService(workspaceSvc)
	svc.SetBuilderHugoConfig(build.HugoConfig{})

	ctx := context.Background()
	pf, err := svc.Preflight(ctx, tenantID, job.ID, &PreflightRequest{})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if pf["can_queue_build"] != false {
		t.Fatalf("expected can_queue_build=false when external deps unresolved: %#v", pf)
	}
	token, _ := pf["confirm_token"].(string)
	executed, err := svc.Execute(ctx, tenantID, job.ID, &ExecuteRequest{
		ConfirmToken: token,
		ImportMode:   ImportModeHybrid,
	})
	if err != nil {
		t.Fatalf("execute hybrid blocked build: %v", err)
	}
	if executed.WorkspaceRevisionID == nil || *executed.WorkspaceRevisionID == 0 {
		t.Fatalf("execute should still bind workspace revision: %#v", executed)
	}
	if executed.SummaryJSON == nil {
		t.Fatalf("expected execute summary")
	}
	var summary map[string]interface{}
	if err := json.Unmarshal([]byte(*executed.SummaryJSON), &summary); err != nil {
		t.Fatalf("unmarshal execute summary: %v", err)
	}
	buildSummary, _ := summary["build"].(map[string]interface{})
	if buildSummary["stage"] != "build_blocked" || buildSummary["status"] != "blocked" {
		t.Fatalf("unexpected blocked build summary: %#v", buildSummary)
	}
	var buildJobCount int64
	if err := db.Raw(`SELECT COUNT(*) FROM build_jobs WHERE tenant_id = ? AND reason = ?`, tenantID, "import_execute").Scan(&buildJobCount).Error; err != nil {
		t.Fatalf("count build jobs: %v", err)
	}
	if buildJobCount != 0 {
		t.Fatalf("build job should not be queued when external dependencies are unresolved, got %d", buildJobCount)
	}

	type workspaceRow struct {
		WorkspaceStatus  string  `gorm:"column:workspace_status"`
		CapabilitiesJSON *string `gorm:"column:capabilities_json"`
	}
	var ws workspaceRow
	if err := db.Raw(`SELECT workspace_status, capabilities_json FROM tenant_site_workspaces WHERE tenant_id = ? LIMIT 1`, tenantID).Scan(&ws).Error; err != nil {
		t.Fatalf("query workspace: %v", err)
	}
	if ws.WorkspaceStatus != workspace.WorkspaceStatusLocked {
		t.Fatalf("workspace should be locked when build is dependency-blocked: %#v", ws)
	}
	if ws.CapabilitiesJSON == nil || !strings.Contains(*ws.CapabilitiesJSON, `"build_ready_in_current_builder":false`) {
		t.Fatalf("workspace capabilities should record blocked builder state: %#v", ws)
	}

	svc.SetBuilderHugoConfig(build.HugoConfig{
		GoProxy:     "https://goproxy.cn,direct",
		NPMRegistry: "https://registry.npmmirror.com",
	})
	retried, err := svc.RetryBuild(ctx, tenantID, job.ID)
	if err != nil {
		t.Fatalf("retry build: %v", err)
	}
	if retried.SummaryJSON == nil {
		t.Fatalf("expected retry summary")
	}
	var retriedSummary map[string]interface{}
	if err := json.Unmarshal([]byte(*retried.SummaryJSON), &retriedSummary); err != nil {
		t.Fatalf("unmarshal retry summary: %v", err)
	}
	retryBuildSummary, _ := retriedSummary["build"].(map[string]interface{})
	if retryBuildSummary["stage"] != "build_queued" || retryBuildSummary["status"] != "queued" {
		t.Fatalf("unexpected retry build summary: %#v", retryBuildSummary)
	}
	var queuedBuildJob build.BuildJob
	if err := db.Where("tenant_id = ? AND reason = ?", tenantID, "import_execute").Order("id DESC").First(&queuedBuildJob).Error; err != nil {
		t.Fatalf("query queued build job after retry: %v", err)
	}
	if queuedBuildJob.WorkspaceRevisionID == nil || *queuedBuildJob.WorkspaceRevisionID != *retried.WorkspaceRevisionID {
		t.Fatalf("queued build job should target retried workspace revision: %#v", queuedBuildJob)
	}
	if queuedBuildJob.BuildInputMode == nil || *queuedBuildJob.BuildInputMode != build.BuildInputModeOverlay {
		t.Fatalf("queued build job should use workspace overlay mode after retry: %#v", queuedBuildJob)
	}

	var retriedWorkspace workspaceRow
	if err := db.Raw(`SELECT workspace_status, capabilities_json FROM tenant_site_workspaces WHERE tenant_id = ? LIMIT 1`, tenantID).Scan(&retriedWorkspace).Error; err != nil {
		t.Fatalf("query workspace after retry: %v", err)
	}
	if retriedWorkspace.WorkspaceStatus != workspace.WorkspaceStatusMigrating {
		t.Fatalf("workspace should move back to migrating after retry build: %#v", retriedWorkspace)
	}
	if retriedWorkspace.CapabilitiesJSON == nil || !strings.Contains(*retriedWorkspace.CapabilitiesJSON, `"build_ready_in_current_builder":true`) {
		t.Fatalf("workspace capabilities should refresh to ready builder state: %#v", retriedWorkspace)
	}
}

func TestBuildPreflightReportAndPersistWorkspaceBase(t *testing.T) {
	parsed := &parsedImportData{
		SourceType: "hugo",
		WorkspaceRoots: map[string]int{
			"config":  1,
			"layouts": 1,
			"assets":  1,
			"data":    1,
			"i18n":    1,
			"static":  1,
			"content": 1,
		},
		WorkspaceFiles: []importWorkspaceFile{
			{Path: "config/_default/hugo.yaml", Body: []byte("baseURL: https://example.com/")},
			{Path: "layouts/_default/baseof.html", Body: []byte("{{ block \"main\" . }}{{ end }}")},
			{Path: "content/posts/hello.md", Body: []byte("---\ntitle: Hello\n---\nbody\n")},
			{Path: "static/logo.svg", Body: []byte("<svg></svg>")},
			{Path: "package.json", Body: []byte(`{"name":"demo"}`)},
			{Path: "package-lock.json", Body: []byte(`{"lockfileVersion":3}`)},
			{Path: "node_modules/.bin/postcss", Body: []byte("#!/bin/sh\nexit 0\n")},
			{Path: "_vendor/github.com/example/theme/layouts/index.html", Body: []byte("{{ define \"main\" }}vendor{{ end }}")},
		},
		HasPackageJSON:   true,
		HasPackageLock:   true,
		HasNodeModules:   true,
		HasVendorModules: true,
		UsesMounts:       true,
	}

	report := buildPreflightReport(parsed, ImportModeHybrid, "compatible_workspace", nil)
	if report["recommended_import_mode"] != ImportModeFullSite {
		t.Fatalf("recommended mode = %v, want %s", report["recommended_import_mode"], ImportModeFullSite)
	}
	if report["requires_npm"] != true {
		t.Fatalf("requires_npm should be true: %#v", report)
	}
	if report["has_vendored_hugo_modules"] != true {
		t.Fatalf("has_vendored_hugo_modules should be true: %#v", report)
	}
	if report["requires_hugo_module_download"] != false {
		t.Fatalf("requires_hugo_module_download should be false with vendored modules: %#v", report)
	}
	if report["requires_module_mounts"] != true {
		t.Fatalf("requires_module_mounts should be true: %#v", report)
	}
	if report["has_vendored_node_modules"] != true {
		t.Fatalf("has_vendored_node_modules should be true: %#v", report)
	}
	if report["requires_frontend_install"] != false {
		t.Fatalf("requires_frontend_install should be false when node_modules is vendored: %#v", report)
	}
	if report["frontend_package_manager"] != "npm" {
		t.Fatalf("frontend_package_manager = %v, want npm", report["frontend_package_manager"])
	}
	lockfiles, _ := report["frontend_lockfiles"].([]string)
	if len(lockfiles) != 1 || lockfiles[0] != "package-lock.json" {
		t.Fatalf("frontend_lockfiles = %#v, want package-lock.json", lockfiles)
	}
	unsupported, _ := report["unsupported_workspace_features"].([]string)
	if len(unsupported) != 0 {
		t.Fatalf("unsupported features = %#v, want empty when vendored node_modules exists", unsupported)
	}
	if report["build_ready_in_current_builder"] != true {
		t.Fatalf("build should be ready when workspace vendors deps: %#v", report)
	}

	root := t.TempDir()
	fs := tenantfs.NewManager(filepath.Join(root, "tenants"), filepath.Join(root, "themes"))
	svc := &Service{tenantFS: fs}
	if _, err := fs.EnsureDirs("alice"); err != nil {
		t.Fatalf("ensure tenant dirs: %v", err)
	}
	written, err := svc.persistWorkspaceBase("alice", 91, ImportModeHybrid, parsed)
	if err != nil {
		t.Fatalf("persistWorkspaceBase(hybrid): %v", err)
	}
	if written["config"] == 0 || written["layouts"] == 0 || written["static"] == 0 {
		t.Fatalf("expected workspace files to be written, got %#v", written)
	}
	if written["_vendor"] == 0 {
		t.Fatalf("expected _vendor workspace files to be written, got %#v", written)
	}
	if written["node_modules"] == 0 {
		t.Fatalf("expected node_modules workspace files to be written, got %#v", written)
	}
	if _, err := os.Stat(filepath.Join(fs.WorkspaceSourceDir("alice", 91), "base", "content", "posts", "hello.md")); !os.IsNotExist(err) {
		t.Fatalf("hybrid mode should not preserve content into source/base")
	}
	if _, err := svc.persistWorkspaceBase("alice", 92, ImportModeFullSite, parsed); err != nil {
		t.Fatalf("persistWorkspaceBase(full_site): %v", err)
	}
	body, err := os.ReadFile(filepath.Join(fs.WorkspaceSourceDir("alice", 92), "base", "content", "posts", "hello.md"))
	if err != nil {
		t.Fatalf("full_site content should be written: %v", err)
	}
	if !strings.Contains(string(body), "title: Hello") {
		t.Fatalf("unexpected full_site content body: %s", string(body))
	}
}

func writeZip(path string, files map[string]string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			_ = zw.Close()
			return err
		}
		if _, err := w.Write([]byte(content)); err != nil {
			_ = zw.Close()
			return err
		}
	}
	return zw.Close()
}
