package render

// Package C tests — custom taxonomy
//
// Covers:
//   - slugifyTerm: name → URL slug
//   - extractStringSlice: frontmatter value → []string
//   - activeTaxonomyDefs: filters built-in categories/tags
//   - extractCustomTaxonomies: groups pages by taxonomy term
//   - pageCustomTaxonomies: per-page TaxonomyTerm slice
//   - buildCustomTaxonomyPages: generates list + term HTML pages
//   - PageContext.Taxonomies: populated during single page build
//   - site.Taxonomies: populated during taxonomy build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cms/internal/template"
)

// ── Unit: slugifyTerm ────────────────────────────────────────────────────────

func TestSlugifyTerm(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"Go Basics", "go-basics"},
		{"C++ Advanced", "c-advanced"},
		{"  Vue.js  ", "vue-js"},
		{"Machine Learning", "machine-learning"},
		{"100% Go", "100-go"},
		{"已有账号", ""},         // all non-ASCII → empty (safe fallback)
		{"hello-world", "hello-world"},
		{"UPPERCASE", "uppercase"},
	}
	for _, tc := range cases {
		got := slugifyTerm(tc.in)
		if got != tc.want {
			t.Errorf("slugifyTerm(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// ── Unit: extractStringSlice ─────────────────────────────────────────────────

func TestExtractStringSlice(t *testing.T) {
	fm := map[string]interface{}{
		"single":   "hello",
		"list":     []interface{}{"a", "b", "c"},
		"typed":    []string{"x", "y"},
		"empty":    "",
		"nonstr":   42,
	}

	got := extractStringSlice(fm, "single")
	if len(got) != 1 || got[0] != "hello" {
		t.Errorf("single: %v", got)
	}
	got = extractStringSlice(fm, "list")
	if len(got) != 3 || got[1] != "b" {
		t.Errorf("list: %v", got)
	}
	got = extractStringSlice(fm, "typed")
	if len(got) != 2 {
		t.Errorf("typed: %v", got)
	}
	got = extractStringSlice(fm, "missing")
	if len(got) != 0 {
		t.Errorf("missing: %v", got)
	}
	got = extractStringSlice(fm, "nonstr")
	if len(got) != 0 {
		t.Errorf("nonstr: %v", got)
	}
}

// ── Unit: activeTaxonomyDefs ─────────────────────────────────────────────────

func TestActiveTaxonomyDefs_FiltersBuiltins(t *testing.T) {
	b := newNoDBBuilder(t)
	b.activeThemeCfg = &template.ThemeConfig{
		Taxonomies: map[string]string{
			"series":   "series",
			"author":   "authors",
			"tag":      "tags",      // should be excluded
			"category": "categories", // should be excluded
		},
	}
	defs := b.activeTaxonomyDefs()
	if _, ok := defs["tag"]; ok {
		t.Error("built-in 'tag' should be excluded")
	}
	if _, ok := defs["category"]; ok {
		t.Error("built-in 'category' should be excluded")
	}
	if defs["series"] != "series" {
		t.Errorf("series not present: %v", defs)
	}
	if defs["author"] != "authors" {
		t.Errorf("author/authors not present: %v", defs)
	}
}

func TestActiveTaxonomyDefs_NilConfig(t *testing.T) {
	b := newNoDBBuilder(t)
	b.activeThemeCfg = nil
	if defs := b.activeTaxonomyDefs(); defs != nil {
		t.Errorf("expected nil defs, got %v", defs)
	}
}

// ── Unit: extractCustomTaxonomies ─────────────────────────────────────────────

func TestExtractCustomTaxonomies_Basic(t *testing.T) {
	contentDir := t.TempDir()

	// Write actual content files so readContentFile works.
	writeContentFileDeep(t, contentDir, "blog/post-1",
		"---\ntitle: Post 1\nseries:\n  - Go Basics\n---\nBody 1.")
	writeContentFileDeep(t, contentDir, "blog/post-2",
		"---\ntitle: Post 2\nseries:\n  - Go Basics\n  - Advanced Go\n---\nBody 2.")
	writeContentFileDeep(t, contentDir, "blog/post-3",
		"---\ntitle: Post 3\n---\nNo series.")

	now := time.Now()
	contents := []ContentRecord{
		{ID: 1, Slug: "blog/post-1", Title: "Post 1", PublishedAt: &now, BlockFilePath: "blog/post-1.md"},
		{ID: 2, Slug: "blog/post-2", Title: "Post 2", PublishedAt: &now, BlockFilePath: "blog/post-2.md"},
		{ID: 3, Slug: "blog/post-3", Title: "Post 3", PublishedAt: &now, BlockFilePath: "blog/post-3.md"},
	}

	b := newNoDBBuilder(t)
	b.contentDir = contentDir

	defs := map[string]string{"series": "series"}
	raw := b.extractCustomTaxonomies(contents, defs)

	bySeries := raw["series"]
	if bySeries == nil {
		t.Fatal("series taxonomy missing")
	}
	goBasics := bySeries["go-basics"]
	if goBasics == nil {
		t.Fatal("go-basics term missing")
	}
	if goBasics.name != "Go Basics" {
		t.Errorf("name = %q, want %q", goBasics.name, "Go Basics")
	}
	if len(goBasics.pages) != 2 {
		t.Errorf("go-basics pages = %d, want 2", len(goBasics.pages))
	}
	advGo := bySeries["advanced-go"]
	if advGo == nil {
		t.Fatal("advanced-go term missing")
	}
	if len(advGo.pages) != 1 {
		t.Errorf("advanced-go pages = %d, want 1", len(advGo.pages))
	}
	// post-3 has no series → no entry for it
	if len(bySeries) != 2 {
		t.Errorf("expected 2 terms, got %d", len(bySeries))
	}
}

func TestExtractCustomTaxonomies_PluralKeyFallback(t *testing.T) {
	// Some Hugo themes use the plural key in frontmatter, e.g.:
	//   authors:
	//     - Alice
	contentDir := t.TempDir()
	writeContentFileDeep(t, contentDir, "post-a",
		"---\ntitle: A\nauthors:\n  - Alice\n---\nHello.")

	now := time.Now()
	contents := []ContentRecord{{
		ID: 1, Slug: "post-a", Title: "A", PublishedAt: &now, BlockFilePath: "post-a.md",
	}}

	b := newNoDBBuilder(t)
	b.contentDir = contentDir

	defs := map[string]string{"author": "authors"}
	raw := b.extractCustomTaxonomies(contents, defs)

	alice := raw["authors"]["alice"]
	if alice == nil {
		t.Fatal("alice term missing (plural key fallback failed)")
	}
}

// ── Unit: pageCustomTaxonomies ───────────────────────────────────────────────

func TestPageCustomTaxonomies(t *testing.T) {
	b := newNoDBBuilder(t)

	fm := map[string]interface{}{
		"series": []interface{}{"Go Basics", "Advanced Go"},
	}
	defs := map[string]string{"series": "series"}

	got := b.pageCustomTaxonomies(fm, defs)
	if got == nil {
		t.Fatal("expected non-nil result")
	}
	terms := got["series"]
	if len(terms) != 2 {
		t.Fatalf("expected 2 series terms, got %d", len(terms))
	}
	if terms[0].Slug != "go-basics" {
		t.Errorf("term[0].Slug = %q", terms[0].Slug)
	}
	if !strings.HasSuffix(terms[0].Permalink, "/series/go-basics/") {
		t.Errorf("term[0].Permalink = %q", terms[0].Permalink)
	}
	if terms[0].RelPermalink != "/series/go-basics/" {
		t.Errorf("term[0].RelPermalink = %q", terms[0].RelPermalink)
	}
}

func TestPageCustomTaxonomies_Empty(t *testing.T) {
	b := newNoDBBuilder(t)
	got := b.pageCustomTaxonomies(map[string]interface{}{}, map[string]string{"series": "series"})
	if got != nil {
		t.Errorf("expected nil for empty frontmatter, got %v", got)
	}
}

// ── Integration: buildCustomTaxonomyPages ────────────────────────────────────

func setupCustomTaxBuilder(t *testing.T) (b *SSGBuilder, contentDir, outDir string) {
	t.Helper()
	themeDir := t.TempDir()
	outDir = t.TempDir()
	contentDir = t.TempDir()

	// taxonomy list template: shows all terms.
	// Use [Title] for pages to avoid html/template tag-parse issues with <>
	writeThemeFile(t, themeDir, "layouts/_default/list.html",
		`{{ .Kind }}|{{ .Taxonomy }}|{{ .Title }}`+
			`{{ range .Terms }}[{{ .Name }}:{{ .Count }}]{{ end }}`+
			`{{ range .Pages }}[{{ .Title }}]{{ end }}`)

	writeContentFileDeep(t, contentDir, "post-1",
		"---\ntitle: Post 1\nseries:\n  - Go Basics\n---\nBody.")
	writeContentFileDeep(t, contentDir, "post-2",
		"---\ntitle: Post 2\nseries:\n  - Go Basics\n  - Advanced Go\n---\nBody.")
	writeContentFileDeep(t, contentDir, "post-3",
		"---\ntitle: Post 3\nseries:\n  - Advanced Go\n---\nBody.")

	cfg := &SSGConfig{
		ThemesDir:   filepath.Dir(themeDir),
		ActiveTheme: filepath.Base(themeDir),
		OutputDir:   outDir,
		BaseURL:     "https://example.com",
		ContentDir:  contentDir,
		PerPage:     10,
	}
	b = NewSSGBuilder(nil, cfg)

	now := time.Now()
	b.preFetched = &PreFetchedData{
		Contents: []ContentRecord{
			{ID: 1, Slug: "post-1", Type: "article", Title: "Post 1", PublishedAt: &now, BlockFilePath: "post-1.md"},
			{ID: 2, Slug: "post-2", Type: "article", Title: "Post 2", PublishedAt: &now, BlockFilePath: "post-2.md"},
			{ID: 3, Slug: "post-3", Type: "article", Title: "Post 3", PublishedAt: &now, BlockFilePath: "post-3.md"},
		},
	}

	eng, err := b.initEngine()
	if err != nil {
		t.Fatalf("initEngine: %v", err)
	}
	b.engine = eng
	// Override activeThemeCfg to add taxonomy definition
	b.activeThemeCfg = &template.ThemeConfig{
		Taxonomies: map[string]string{"series": "series"},
	}
	return
}

func TestBuildCustomTaxonomyPages_ListPage(t *testing.T) {
	b, _, outDir := setupCustomTaxBuilder(t)

	site := &template.SiteContext{
		Title: "Test", BaseURL: "https://example.com",
		BuildTime: time.Now(), Params: map[string]interface{}{},
		Menus: map[string][]template.MenuItem{},
	}

	if err := b.buildCustomTaxonomyPages(site, b.preFetched.Contents); err != nil {
		t.Fatalf("buildCustomTaxonomyPages: %v", err)
	}

	// Check taxonomy list page /series/index.html
	listPath := filepath.Join(outDir, "series", "index.html")
	data, err := os.ReadFile(listPath)
	if err != nil {
		t.Fatalf("series/index.html not found: %v", err)
	}
	html := string(data)
	if !strings.Contains(html, "taxonomy|series|") {
		t.Errorf("taxonomy list page missing kind/taxonomy: %s", html)
	}
	// Both terms should appear with their counts
	if !strings.Contains(html, "Go Basics:2") {
		t.Errorf("Go Basics with count 2 not found: %s", html)
	}
	if !strings.Contains(html, "Advanced Go:2") {
		t.Errorf("Advanced Go with count 2 not found: %s", html)
	}
}

func TestBuildCustomTaxonomyPages_TermPage(t *testing.T) {
	b, _, outDir := setupCustomTaxBuilder(t)

	site := &template.SiteContext{
		Title: "Test", BaseURL: "https://example.com",
		BuildTime: time.Now(), Params: map[string]interface{}{},
		Menus: map[string][]template.MenuItem{},
	}

	if err := b.buildCustomTaxonomyPages(site, b.preFetched.Contents); err != nil {
		t.Fatalf("buildCustomTaxonomyPages: %v", err)
	}

	// Check /series/go-basics/index.html — 2 pages belong to "Go Basics"
	termPath := filepath.Join(outDir, "series", "go-basics", "index.html")
	data, err := os.ReadFile(termPath)
	if err != nil {
		t.Fatalf("series/go-basics/index.html not found: %v", err)
	}
	html := string(data)
	if !strings.Contains(html, "term|series|Go Basics") {
		t.Errorf("term page missing kind/taxonomy/title: %s", html)
	}
	if !strings.Contains(html, "[Post 1]") || !strings.Contains(html, "[Post 2]") {
		t.Errorf("term page missing expected posts: %s", html)
	}
	if strings.Contains(html, "[Post 3]") {
		t.Errorf("Post 3 should not appear in go-basics: %s", html)
	}
}

func TestBuildCustomTaxonomyPages_SiteTaxonomies(t *testing.T) {
	b, _, _ := setupCustomTaxBuilder(t)

	site := &template.SiteContext{
		Title: "Test", BaseURL: "https://example.com",
		BuildTime: time.Now(), Params: map[string]interface{}{},
		Menus: map[string][]template.MenuItem{},
	}

	if err := b.buildCustomTaxonomyPages(site, b.preFetched.Contents); err != nil {
		t.Fatalf("buildCustomTaxonomyPages: %v", err)
	}

	series := site.Taxonomies["series"]
	if len(series) != 2 {
		t.Fatalf("site.Taxonomies[series] len = %d, want 2", len(series))
	}
	// Terms are sorted by slug: "advanced-go" before "go-basics"
	if series[0].Slug != "advanced-go" {
		t.Errorf("first term = %q, want advanced-go", series[0].Slug)
	}
	if series[1].Slug != "go-basics" {
		t.Errorf("second term = %q, want go-basics", series[1].Slug)
	}
	if series[1].Count != 2 {
		t.Errorf("go-basics count = %d, want 2", series[1].Count)
	}
	if series[1].RelPermalink != "/series/go-basics/" {
		t.Errorf("RelPermalink = %q", series[1].RelPermalink)
	}
}

func TestBuildCustomTaxonomyPages_NoDefs(t *testing.T) {
	b := newNoDBBuilder(t)
	// No taxonomy defs → should be a no-op.
	b.activeThemeCfg = &template.ThemeConfig{}
	site := &template.SiteContext{Taxonomies: nil}
	err := b.buildCustomTaxonomyPages(site, nil)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if site.Taxonomies != nil {
		t.Error("Taxonomies should remain nil when no defs")
	}
}

// ── Integration: PageContext.Taxonomies via buildOneSinglePage ───────────────

func TestPageContext_CustomTaxonomies(t *testing.T) {
	themeDir := t.TempDir()
	outDir := t.TempDir()
	contentDir := t.TempDir()

	writeThemeFile(t, themeDir, "layouts/_default/single.html",
		`{{ range .Taxonomies.series }}{{ .Slug }}{{ end }}`)

	writeContentFileDeep(t, contentDir, "my-post",
		"---\ntitle: My Post\nseries:\n  - Go Basics\n  - Advanced Go\n---\nContent.")

	cfg := &SSGConfig{
		ThemesDir:   filepath.Dir(themeDir),
		ActiveTheme: filepath.Base(themeDir),
		OutputDir:   outDir,
		BaseURL:     "https://example.com",
		ContentDir:  contentDir,
		PerPage:     10,
	}
	b := NewSSGBuilder(nil, cfg)

	now := time.Now()
	contents := []ContentRecord{{
		ID: 1, Slug: "my-post", Type: "article", Title: "My Post",
		PublishedAt: &now, BlockFilePath: "my-post.md",
	}}
	b.preFetched = &PreFetchedData{Contents: contents}

	eng, err := b.initEngine()
	if err != nil {
		t.Fatalf("initEngine: %v", err)
	}
	b.engine = eng
	b.sectionTree = b.buildSectionTree(contents)
	b.activeThemeCfg = &template.ThemeConfig{
		Taxonomies: map[string]string{"series": "series"},
	}

	site := &template.SiteContext{
		Title: "Test", BaseURL: "https://example.com",
		BuildTime: time.Now(), Params: map[string]interface{}{},
		Menus: map[string][]template.MenuItem{},
	}

	if _, err := b.buildSinglePages(site, contents); err != nil {
		t.Fatalf("buildSinglePages: %v", err)
	}

	outPath := filepath.Join(outDir, "my-post", "index.html")
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("single page not found: %v", err)
	}
	got := strings.TrimSpace(string(data))
	// Template renders slugs; order follows Go map iteration so check presence.
	if !strings.Contains(got, "go-basics") {
		t.Errorf("go-basics not in output: %q", got)
	}
	if !strings.Contains(got, "advanced-go") {
		t.Errorf("advanced-go not in output: %q", got)
	}
}

// ── Integration: taxonomy term pagination ────────────────────────────────────

func TestBuildCustomTaxonomyPages_TermPagination(t *testing.T) {
	themeDir := t.TempDir()
	outDir := t.TempDir()
	contentDir := t.TempDir()

	writeThemeFile(t, themeDir, "layouts/_default/list.html",
		`{{ .Paginator.CurrentPage }}/{{ .Paginator.TotalPages }}`)

	const seriesName = "Go Basics"
	now := time.Now()
	contents := make([]ContentRecord, 5)
	for i := range contents {
		slug := "post-" + string(rune('a'+i))
		fm := "---\ntitle: Post " + slug + "\nseries:\n  - Go Basics\n---\n"
		writeContentFileDeep(t, contentDir, slug, fm)
		contents[i] = ContentRecord{
			ID: uint64(i + 1), Slug: slug, Type: "article",
			Title: "Post " + slug, PublishedAt: &now,
			BlockFilePath: slug + ".md",
		}
	}

	cfg := &SSGConfig{
		ThemesDir:   filepath.Dir(themeDir),
		ActiveTheme: filepath.Base(themeDir),
		OutputDir:   outDir,
		BaseURL:     "https://example.com",
		ContentDir:  contentDir,
		PerPage:     2,
	}
	b := NewSSGBuilder(nil, cfg)
	b.preFetched = &PreFetchedData{Contents: contents}

	eng, err := b.initEngine()
	if err != nil {
		t.Fatalf("initEngine: %v", err)
	}
	b.engine = eng
	b.activeThemeCfg = &template.ThemeConfig{
		Taxonomies: map[string]string{"series": "series"},
	}

	site := &template.SiteContext{
		Title: "Test", BaseURL: "https://example.com",
		BuildTime: time.Now(), Params: map[string]interface{}{},
		Menus: map[string][]template.MenuItem{},
	}
	_ = seriesName

	if err := b.buildCustomTaxonomyPages(site, contents); err != nil {
		t.Fatalf("buildCustomTaxonomyPages: %v", err)
	}

	// 5 posts, 2 per page → 3 pages
	p1, _ := os.ReadFile(filepath.Join(outDir, "series", "go-basics", "index.html"))
	p2, _ := os.ReadFile(filepath.Join(outDir, "series", "go-basics", "page", "2", "index.html"))
	p3, _ := os.ReadFile(filepath.Join(outDir, "series", "go-basics", "page", "3", "index.html"))
	if strings.TrimSpace(string(p1)) != "1/3" {
		t.Errorf("page 1: %q", string(p1))
	}
	if strings.TrimSpace(string(p2)) != "2/3" {
		t.Errorf("page 2: %q", string(p2))
	}
	if strings.TrimSpace(string(p3)) != "3/3" {
		t.Errorf("page 3: %q", string(p3))
	}
}
