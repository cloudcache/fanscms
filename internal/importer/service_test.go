package importer

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"cms/internal/tenant"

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
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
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
			options_json TEXT,
			summary_json TEXT,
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
			author_id INTEGER,
			type TEXT,
			status TEXT,
			render_mode TEXT,
			visibility TEXT,
			language TEXT,
			version INTEGER,
			block_file_path TEXT,
			content_hash TEXT,
			published_at DATETIME,
			created_at DATETIME,
			updated_at DATETIME,
			deleted_at DATETIME
		);`,
		`CREATE UNIQUE INDEX idx_contents_tenant_slug ON contents(tenant_id, slug);`,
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

	svc := NewService(db, tenant.NewService(db), nil, filepath.Join(tmp, "imports"))
	svc.contentDir = filepath.Join(tmp, "content")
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
