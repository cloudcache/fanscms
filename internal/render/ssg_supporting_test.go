package render

// Package F — Remaining supporting capabilities
//
// Tests cover:
//   F.1: Full TOML front matter (tables, arrays, nested structures)
//   F.2: Multi-menu support (theme.yaml menus, content frontmatter menu:, priority merge)
//   F.3: GetPage / ref / relref cross-page reference functions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cms/internal/template"
)

// ---------------------------------------------------------------------------
// F.1: TOML front matter tests
// ---------------------------------------------------------------------------

func TestTOMLFrontMatter_Flat(t *testing.T) {
	raw := `+++
title = "My Post"
draft = false
weight = 42
+++
Body text.`
	params, body := parseFrontMatter(raw)

	if params["title"] != "My Post" {
		t.Errorf("title: got %v, want %q", params["title"], "My Post")
	}
	if params["draft"] != false {
		t.Errorf("draft: got %v, want false", params["draft"])
	}
	// go-toml/v2 unmarshals integers as int64 into interface{}.
	switch v := params["weight"].(type) {
	case int64:
		if v != 42 {
			t.Errorf("weight: got %d, want 42", v)
		}
	case float64:
		if v != 42 {
			t.Errorf("weight: got %v, want 42", v)
		}
	default:
		t.Errorf("weight: unexpected type %T value %v", params["weight"], params["weight"])
	}
	if !strings.Contains(body, "Body text.") {
		t.Errorf("body not preserved: %q", body)
	}
}

func TestTOMLFrontMatter_Table(t *testing.T) {
	raw := `+++
title = "With Params"

[params]
author = "Alice"
showTOC = true
+++
Body.`
	params, _ := parseFrontMatter(raw)

	if params["title"] != "With Params" {
		t.Errorf("title: got %v", params["title"])
	}
	pMap, ok := params["params"].(map[string]interface{})
	if !ok {
		t.Fatalf("params not a map: %T %v", params["params"], params["params"])
	}
	if pMap["author"] != "Alice" {
		t.Errorf("params.author: got %v", pMap["author"])
	}
	if pMap["showTOC"] != true {
		t.Errorf("params.showTOC: got %v", pMap["showTOC"])
	}
}

func TestTOMLFrontMatter_Arrays(t *testing.T) {
	raw := `+++
title = "Arrays"
tags = ["go", "toml", "hugo"]
categories = ["tech"]
+++
Body.`
	params, _ := parseFrontMatter(raw)

	tags, ok := params["tags"].([]interface{})
	if !ok {
		t.Fatalf("tags not a slice: %T %v", params["tags"], params["tags"])
	}
	if len(tags) != 3 {
		t.Errorf("tags len: got %d, want 3", len(tags))
	}
	if tags[0] != "go" {
		t.Errorf("tags[0]: got %v, want go", tags[0])
	}
}

func TestTOMLFrontMatter_NestedMenu(t *testing.T) {
	raw := `+++
title = "Page"

[menu]
  [menu.main]
    name = "Home"
    weight = 1
+++
Body.`
	params, _ := parseFrontMatter(raw)

	menu, ok := params["menu"].(map[string]interface{})
	if !ok {
		t.Fatalf("menu not a map: %T", params["menu"])
	}
	main, ok := menu["main"].(map[string]interface{})
	if !ok {
		t.Fatalf("menu.main not a map: %T", menu["main"])
	}
	if main["name"] != "Home" {
		t.Errorf("menu.main.name: got %v", main["name"])
	}
}

func TestTOMLFrontMatter_NoFrontMatter(t *testing.T) {
	raw := "Just a plain body without any front matter."
	params, body := parseFrontMatter(raw)
	if len(params) != 0 {
		t.Errorf("params should be empty, got %v", params)
	}
	if body != raw {
		t.Errorf("body modified: %q", body)
	}
}

// ---------------------------------------------------------------------------
// F.2: Multi-menu tests
// ---------------------------------------------------------------------------

// buildMenuTestFixture creates a minimal theme with a template that renders
// all menu items in site.Menus["main"] and "footer".
func buildMenuTestFixture(t *testing.T) (b *SSGBuilder, contentDir, outDir string) {
	t.Helper()
	themeDir := t.TempDir()
	contentDir = t.TempDir()
	outDir = t.TempDir()

	// Layouts
	layoutDir := filepath.Join(themeDir, "layouts", "_default")
	if err := os.MkdirAll(layoutDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// List template: render menus
	listTmpl := `<!DOCTYPE html><html><body>
<nav id="main">{{ range .Site.Menus.main }}<a href="{{ .URL }}">{{ .Name }}</a>{{ end }}</nav>
<nav id="footer">{{ range .Site.Menus.footer }}<a href="{{ .URL }}">{{ .Name }}</a>{{ end }}</nav>
{{ range .Pages }}<p>{{ .Title }}</p>{{ end }}
</body></html>`
	if err := os.WriteFile(filepath.Join(layoutDir, "list.html"), []byte(listTmpl), 0o644); err != nil {
		t.Fatal(err)
	}
	// Single template (minimal)
	singleTmpl := `<html><body>{{ .Title }}</body></html>`
	if err := os.WriteFile(filepath.Join(layoutDir, "single.html"), []byte(singleTmpl), 0o644); err != nil {
		t.Fatal(err)
	}
	// theme.yaml with default menus
	themeCfg := `name: menu-test
menus:
  main:
    - name: Home
      url: /
      weight: 1
    - name: Blog
      url: /blog/
      weight: 2
  footer:
    - name: Privacy
      url: /privacy/
      weight: 1
    - name: Contact
      url: /contact/
      weight: 2
`
	if err := os.WriteFile(filepath.Join(themeDir, "theme.yaml"), []byte(themeCfg), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &SSGConfig{
		ThemesDir:   filepath.Dir(themeDir),
		ActiveTheme: filepath.Base(themeDir),
		OutputDir:   outDir,
		BaseURL:     "https://example.com",
		ContentDir:  contentDir,
		PerPage:     10,
	}
	b = NewSSGBuilder(nil, cfg)
	return b, contentDir, outDir
}

func TestMenuF2_ThemeMenuDefaults(t *testing.T) {
	b, contentDir, outDir := buildMenuTestFixture(t)

	ts := time.Now()
	contents := []ContentRecord{
		{ID: 1, Slug: "hello", Title: "Hello", Type: "article", PublishedAt: &ts,
			BlockFilePath: "hello.md"},
	}
	writeContentFileDeep(t, contentDir, "hello", "---\ntitle: Hello\n---\nBody.")

	preFetched := &PreFetchedData{Contents: contents}
	site := buildFullSite(t, b, preFetched)

	// Theme default menus should be loaded.
	mainMenu := site.Menus["main"]
	if len(mainMenu) == 0 {
		t.Fatal("site.Menus[main] is empty; theme defaults not loaded")
	}
	if mainMenu[0].Name != "Home" {
		t.Errorf("Menus[main][0].Name: got %q, want Home", mainMenu[0].Name)
	}
	if mainMenu[1].URL != "/blog/" {
		t.Errorf("Menus[main][1].URL: got %q, want /blog/", mainMenu[1].URL)
	}

	footerMenu := site.Menus["footer"]
	if len(footerMenu) != 2 {
		t.Errorf("Menus[footer] len: got %d, want 2", len(footerMenu))
	}

	// Verify rendered HTML.
	html := readOutput(t, outDir, "index.html")
	assertContains(t, html, `<a href="/">Home</a>`, "main menu Home link")
	assertContains(t, html, `<a href="/blog/">Blog</a>`, "main menu Blog link")
	assertContains(t, html, `<a href="/privacy/">Privacy</a>`, "footer menu Privacy link")
}

func TestMenuF2_TenantNavOverridesTheme(t *testing.T) {
	b, contentDir, _ := buildMenuTestFixture(t)

	// Simulate tenant nav: pre-populate site.Menus["main"] before loadThemeMenus
	// runs (this happens via loadTenantNavigation in buildSiteContext for real builds).
	// We test the priority logic directly on the site context.
	ts := time.Now()
	contents := []ContentRecord{
		{ID: 1, Slug: "hello", Title: "Hello", Type: "article", PublishedAt: &ts,
			BlockFilePath: "hello.md"},
	}
	writeContentFileDeep(t, contentDir, "hello", "---\ntitle: Hello\n---\nBody.")

	preFetched := &PreFetchedData{Contents: contents}

	// buildFullSite calls loadThemeMenus; we pre-populate Menus["main"] to
	// simulate tenant nav priority before that call.
	b.preFetched = preFetched
	themeCfg, _ := b.themeManager.GetActiveTheme()
	b.activeThemeCfg = themeCfg
	eng, _ := b.initEngine()
	b.engine = eng
	site, _ := b.buildSiteContext()
	site.Title = "Test"
	site.Params = map[string]interface{}{}

	// Tenant nav already owns "main".
	site.Menus = map[string][]template.MenuItem{
		"main": {
			{Name: "Custom Home", URL: "/custom/", Weight: 1},
		},
	}

	contents2 := preFetched.Contents
	b.sectionTree = b.buildSectionTree(contents2)
	b.pageIndex = b.buildPageIndex(contents2)
	site.SetPageIndex(b.pageIndex)

	// loadThemeMenus should NOT overwrite "main" since it's already set.
	b.loadThemeMenus(site)

	main := site.Menus["main"]
	if len(main) != 1 || main[0].Name != "Custom Home" {
		t.Errorf("tenant nav was overwritten by theme defaults: %v", main)
	}
	// "footer" should still be populated from theme (not touched by tenant nav).
	footer := site.Menus["footer"]
	if len(footer) == 0 {
		t.Error("theme footer menu not loaded when main was pre-set by tenant")
	}
}

func TestMenuF2_ContentFrontmatterMenu(t *testing.T) {
	// Build a dedicated theme that has only a footer menu (no main), so the
	// content frontmatter menu: entry is the only source for "main".
	themeDir := t.TempDir()
	contentDir := t.TempDir()
	outDir := t.TempDir()

	layoutDir := filepath.Join(themeDir, "layouts", "_default")
	if err := os.MkdirAll(layoutDir, 0o755); err != nil {
		t.Fatal(err)
	}
	listTmpl := `<!DOCTYPE html><html><body>
<nav id="main">{{ range .Site.Menus.main }}<a href="{{ .URL }}">{{ .Name }}</a>{{ end }}</nav>
</body></html>`
	if err := os.WriteFile(filepath.Join(layoutDir, "list.html"), []byte(listTmpl), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layoutDir, "single.html"),
		[]byte(`<html><body>{{ .Title }}</body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	// theme.yaml with NO main menu — only footer.
	if err := os.WriteFile(filepath.Join(themeDir, "theme.yaml"), []byte(`name: content-menu-test
menus:
  footer:
    - name: Privacy
      url: /privacy/
      weight: 1
`), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &SSGConfig{
		ThemesDir:   filepath.Dir(themeDir),
		ActiveTheme: filepath.Base(themeDir),
		OutputDir:   outDir,
		BaseURL:     "https://example.com",
		ContentDir:  contentDir,
		PerPage:     10,
	}
	b := NewSSGBuilder(nil, cfg)

	ts := time.Now()
	// Content with a menu: entry in YAML front matter.
	contents := []ContentRecord{
		{ID: 1, Slug: "my-page", Title: "My Page", Type: "page", PublishedAt: &ts,
			BlockFilePath: "my-page.md"},
	}
	writeContentFileDeep(t, contentDir, "my-page",
		"---\ntitle: My Page\nmenu:\n  main:\n    name: My Page\n    weight: 99\n    url: /my-page/\n---\nBody.")

	site := buildFullSite(t, b, &PreFetchedData{Contents: contents})

	// Content frontmatter should populate "main" (since theme has no main menu).
	mainMenu := site.Menus["main"]
	if len(mainMenu) == 0 {
		t.Fatal("Menus[main] empty; content frontmatter menu not loaded")
	}
	if mainMenu[0].Name != "My Page" {
		t.Errorf("Menus[main][0].Name: got %q, want My Page", mainMenu[0].Name)
	}
	if mainMenu[0].URL != "/my-page/" {
		t.Errorf("Menus[main][0].URL: got %q, want /my-page/", mainMenu[0].URL)
	}

	html := readOutput(t, outDir, "index.html")
	assertContains(t, html, `<a href="/my-page/">My Page</a>`, "content menu item rendered in nav")
}

func TestMenuF2_ContentMenuSimpleString(t *testing.T) {
	// menu: "main" (string form) → page title and slug-based URL are used.
	// Use a theme with NO menus so the content frontmatter is the sole source.
	themeDir := t.TempDir()
	contentDir := t.TempDir()

	layoutDir := filepath.Join(themeDir, "layouts", "_default")
	if err := os.MkdirAll(layoutDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layoutDir, "list.html"),
		[]byte(`<html><body>{{ range .Site.Menus.main }}<a href="{{ .URL }}">{{ .Name }}</a>{{ end }}</body></html>`),
		0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layoutDir, "single.html"),
		[]byte(`<html><body>{{ .Title }}</body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	// theme.yaml with NO menus at all.
	if err := os.WriteFile(filepath.Join(themeDir, "theme.yaml"),
		[]byte("name: no-menu-theme\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &SSGConfig{
		ThemesDir:   filepath.Dir(themeDir),
		ActiveTheme: filepath.Base(themeDir),
		OutputDir:   t.TempDir(),
		BaseURL:     "https://example.com",
		ContentDir:  contentDir,
		PerPage:     10,
	}
	b := NewSSGBuilder(nil, cfg)

	ts := time.Now()
	contents := []ContentRecord{
		{ID: 1, Slug: "about", Title: "About Us", Type: "page", PublishedAt: &ts,
			BlockFilePath: "about.md"},
	}
	writeContentFileDeep(t, contentDir, "about",
		"---\ntitle: About Us\nmenu: main\n---\nBody.")

	site := buildFullSite(t, b, &PreFetchedData{Contents: contents})

	main := site.Menus["main"]
	if len(main) == 0 {
		t.Fatal("Menus[main] empty; string-form menu: not handled")
	}
	if main[0].Name != "About Us" {
		t.Errorf("Name: got %q, want About Us", main[0].Name)
	}
	if main[0].URL != "/about/" {
		t.Errorf("URL: got %q, want /about/", main[0].URL)
	}
}

// ---------------------------------------------------------------------------
// F.3: GetPage / ref / relref tests
// ---------------------------------------------------------------------------

func buildRefFixture(t *testing.T) (*SSGBuilder, string, string) {
	t.Helper()
	themeDir := t.TempDir()
	contentDir := t.TempDir()
	outDir := t.TempDir()

	layoutDir := filepath.Join(themeDir, "layouts", "_default")
	if err := os.MkdirAll(layoutDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// List template: renders GetPage and ref/relref
	listTmpl := `<!DOCTYPE html><html><body>
{{ $p := .Site.GetPage "/blog/hello" }}
{{ if $p }}<div id="getpage-title">{{ $p.Title }}</div><a id="getpage-link" href="{{ $p.RelPermalink }}">read</a>{{ end }}
{{ $refURL := ref . "/blog/hello" }}<div id="ref-url">{{ $refURL }}</div>
{{ $relURL := relref . "/blog/hello" }}<div id="relref-url">{{ $relURL }}</div>
</body></html>`
	if err := os.WriteFile(filepath.Join(layoutDir, "list.html"), []byte(listTmpl), 0o644); err != nil {
		t.Fatal(err)
	}

	// Single template with ref in it
	singleTmpl := `<html><body>
<h1>{{ .Title }}</h1>
{{ $p := .Site.GetPage "/about" }}
{{ if $p }}<a id="about-link" href="{{ $p.RelPermalink }}">About</a>{{ end }}
</body></html>`
	if err := os.WriteFile(filepath.Join(layoutDir, "single.html"), []byte(singleTmpl), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "theme.yaml"), []byte("name: ref-test\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &SSGConfig{
		ThemesDir:   filepath.Dir(themeDir),
		ActiveTheme: filepath.Base(themeDir),
		OutputDir:   outDir,
		BaseURL:     "https://example.com",
		ContentDir:  contentDir,
		PerPage:     10,
	}
	return NewSSGBuilder(nil, cfg), contentDir, outDir
}

func TestGetPage_Found(t *testing.T) {
	b, contentDir, outDir := buildRefFixture(t)

	ts := time.Now()
	contents := []ContentRecord{
		{ID: 1, Slug: "blog/hello", Title: "Hello World", Type: "article", PublishedAt: &ts,
			BlockFilePath: "blog/hello.md"},
		{ID: 2, Slug: "about", Title: "About", Type: "page", PublishedAt: &ts,
			BlockFilePath: "about.md"},
	}
	writeContentFileDeep(t, contentDir, "blog/hello", "---\ntitle: Hello World\n---\nBody.")
	writeContentFileDeep(t, contentDir, "about", "---\ntitle: About\n---\nBody.")

	site := buildFullSite(t, b, &PreFetchedData{Contents: contents})

	// Direct GetPage lookup on site context.
	p := site.GetPage("/blog/hello")
	if p == nil {
		t.Fatal("site.GetPage('/blog/hello') returned nil")
	}
	if p.Title != "Hello World" {
		t.Errorf("GetPage title: got %q, want Hello World", p.Title)
	}
	if p.RelPermalink != "/blog/hello/" {
		t.Errorf("GetPage RelPermalink: got %q, want /blog/hello/", p.RelPermalink)
	}
	if p.Permalink != "https://example.com/blog/hello/" {
		t.Errorf("GetPage Permalink: got %q, want https://example.com/blog/hello/", p.Permalink)
	}

	// list.html renders GetPage and ref/relref.
	html := readOutput(t, outDir, "index.html")
	assertContains(t, html, `<div id="getpage-title">Hello World</div>`, "GetPage title rendered")
	assertContains(t, html, `href="/blog/hello/"`, "GetPage RelPermalink rendered")
	assertContains(t, html, `<div id="ref-url">https://example.com/blog/hello/</div>`, "ref() full URL")
	assertContains(t, html, `<div id="relref-url">/blog/hello/</div>`, "relref() root-relative URL")
}

func TestGetPage_NotFound(t *testing.T) {
	b, contentDir, outDir := buildRefFixture(t)

	ts := time.Now()
	contents := []ContentRecord{
		{ID: 1, Slug: "blog/hello", Title: "Hello World", Type: "article", PublishedAt: &ts,
			BlockFilePath: "blog/hello.md"},
		{ID: 2, Slug: "about", Title: "About", Type: "page", PublishedAt: &ts,
			BlockFilePath: "about.md"},
	}
	writeContentFileDeep(t, contentDir, "blog/hello", "---\ntitle: Hello World\n---\nBody.")
	writeContentFileDeep(t, contentDir, "about", "---\ntitle: About\n---\nBody.")

	site := buildFullSite(t, b, &PreFetchedData{Contents: contents})

	// Non-existent page returns nil.
	p := site.GetPage("/does/not/exist")
	if p != nil {
		t.Errorf("GetPage missing page: expected nil, got %+v", p)
	}
	_ = outDir
}

func TestGetPage_SlugVariants(t *testing.T) {
	b, contentDir, _ := buildRefFixture(t)

	ts := time.Now()
	contents := []ContentRecord{
		{ID: 1, Slug: "blog/my-post", Title: "My Post", Type: "article", PublishedAt: &ts,
			BlockFilePath: "blog/my-post.md"},
	}
	writeContentFileDeep(t, contentDir, "blog/my-post", "---\ntitle: My Post\n---\nBody.")

	site := buildFullSite(t, b, &PreFetchedData{Contents: contents})

	// All variants should resolve.
	for _, key := range []string{"blog/my-post", "/blog/my-post", "/blog/my-post/"} {
		p := site.GetPage(key)
		if p == nil {
			t.Errorf("GetPage(%q) returned nil; expected My Post", key)
		}
	}
}

func TestGetPage_InSinglePageTemplate(t *testing.T) {
	b, contentDir, outDir := buildRefFixture(t)

	ts := time.Now()
	contents := []ContentRecord{
		{ID: 1, Slug: "blog/hello", Title: "Hello World", Type: "article", PublishedAt: &ts,
			BlockFilePath: "blog/hello.md"},
		{ID: 2, Slug: "about", Title: "About", Type: "page", PublishedAt: &ts,
			BlockFilePath: "about.md"},
	}
	writeContentFileDeep(t, contentDir, "blog/hello", "---\ntitle: Hello World\n---\nBody.")
	writeContentFileDeep(t, contentDir, "about", "---\ntitle: About\n---\nBody.")

	buildFullSite(t, b, &PreFetchedData{Contents: contents})

	// single.html for "blog/hello" has {{ .Site.GetPage "/about" }}.
	html := readOutput(t, outDir, "blog/hello/index.html")
	assertContains(t, html, `<a id="about-link" href="/about/">About</a>`, "GetPage in single template")
}

func TestRefFallback_UnknownSlug(t *testing.T) {
	// ref/relref for an unknown slug should return a best-effort URL, not panic.
	b, contentDir, outDir := buildRefFixture(t)

	ts := time.Now()
	// Build a site with no page at "/blog/hello" to trigger the fallback path.
	contents := []ContentRecord{
		{ID: 1, Slug: "about", Title: "About", Type: "page", PublishedAt: &ts,
			BlockFilePath: "about.md"},
	}
	writeContentFileDeep(t, contentDir, "about", "---\ntitle: About\n---\nBody.")
	// blog/hello.md doesn't exist but list.html calls ref "/blog/hello".
	// readContentFile will fail; write a placeholder so the list page renders.
	writeContentFileDeep(t, contentDir, "blog/hello", "---\ntitle: Missing\n---\nBody.")

	buildFullSite(t, b, &PreFetchedData{Contents: contents})

	html := readOutput(t, outDir, "index.html")
	// Fallback: ref returns "/blog/hello/" (constructed from the key).
	assertContains(t, html, `<div id="ref-url">`, "ref div present (no panic)")
	assertContains(t, html, `<div id="relref-url">`, "relref div present (no panic)")
	_ = outDir
}

// ---------------------------------------------------------------------------
// F.2 + F.3: Integration — menus + GetPage together
// ---------------------------------------------------------------------------

func TestMenuAndGetPage_Integration(t *testing.T) {
	// Theme has footer menu, content supplies main menu entries,
	// and the template uses GetPage to render a featured link.
	themeDir := t.TempDir()
	contentDir := t.TempDir()
	outDir := t.TempDir()

	layoutDir := filepath.Join(themeDir, "layouts", "_default")
	if err := os.MkdirAll(layoutDir, 0o755); err != nil {
		t.Fatal(err)
	}
	tmpl := `<!DOCTYPE html><html><body>
<nav id="main">{{ range .Site.Menus.main }}<a href="{{ .URL }}">{{ .Name }}</a>{{ end }}</nav>
<nav id="footer">{{ range .Site.Menus.footer }}<a href="{{ .URL }}">{{ .Name }}</a>{{ end }}</nav>
{{ $featured := .Site.GetPage "/featured" }}
{{ if $featured }}<div id="featured">{{ $featured.Title }}</div>{{ end }}
</body></html>`
	if err := os.WriteFile(filepath.Join(layoutDir, "list.html"), []byte(tmpl), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layoutDir, "single.html"),
		[]byte(`<html><body>{{ .Title }}</body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	// theme.yaml: footer only
	if err := os.WriteFile(filepath.Join(themeDir, "theme.yaml"), []byte(`name: integrated
menus:
  footer:
    - name: Privacy
      url: /privacy/
      weight: 1
`), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &SSGConfig{
		ThemesDir:   filepath.Dir(themeDir),
		ActiveTheme: filepath.Base(themeDir),
		OutputDir:   outDir,
		BaseURL:     "https://example.com",
		ContentDir:  contentDir,
		PerPage:     10,
	}
	b := NewSSGBuilder(nil, cfg)

	ts := time.Now()
	contents := []ContentRecord{
		{ID: 1, Slug: "featured", Title: "Featured Post", Type: "article", PublishedAt: &ts,
			BlockFilePath: "featured.md"},
		{ID: 2, Slug: "about", Title: "About", Type: "page", PublishedAt: &ts,
			BlockFilePath: "about.md"},
	}
	// "about" contributes to main menu via frontmatter.
	writeContentFileDeep(t, contentDir, "featured", "---\ntitle: Featured Post\n---\nBody.")
	writeContentFileDeep(t, contentDir, "about",
		"---\ntitle: About\nmenu:\n  main:\n    name: About Us\n    weight: 1\n    url: /about/\n---\nBody.")

	site := buildFullSite(t, b, &PreFetchedData{Contents: contents})

	// Footer from theme.
	if len(site.Menus["footer"]) == 0 {
		t.Error("footer menu not populated from theme")
	}
	// Main from content frontmatter.
	if len(site.Menus["main"]) == 0 {
		t.Error("main menu not populated from content frontmatter")
	}

	html := readOutput(t, outDir, "index.html")
	assertContains(t, html, `<a href="/about/">About Us</a>`, "content menu item in nav")
	assertContains(t, html, `<a href="/privacy/">Privacy</a>`, "theme footer item rendered")
	assertContains(t, html, `<div id="featured">Featured Post</div>`, "GetPage resolves featured page")
}
