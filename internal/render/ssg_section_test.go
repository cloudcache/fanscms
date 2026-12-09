package render

// Section tree tests — Package B
//
// Tests cover:
//   - sectionSlugFromBundle: branch bundle slug → section slug
//   - pageSection: regular page slug → parent section slug
//   - parentSectionSlug: section slug → parent slug
//   - buildSectionTree: tree construction, metadata propagation, parent↔child wiring
//   - toSectionContext: node → template context conversion
//   - buildSectionListPages: per-section HTML generation (integration)
//   - PageContext.Section / CurrentSection / Parent: field population
//   - ListContext.CurrentSection / Sections: field population in home / list pages

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cms/internal/template"
)

// ── Unit: helper functions ───────────────────────────────────────────────────

func TestSectionSlugFromBundle(t *testing.T) {
	cases := []struct {
		slug     string
		wantType string // c.Type (not used in detection here)
		want     string
	}{
		{"_index", "", ""},
		{"index", "", ""},
		{"", "", ""},
		{"blog/_index", "", "blog"},
		{"blog/index", "", "blog"},
		{"blog/tutorials/_index", "", "blog/tutorials"},
		{"docs/v2/_index", "", "docs/v2"},
	}
	for _, tc := range cases {
		c := ContentRecord{Slug: tc.slug, Type: tc.wantType}
		got := sectionSlugFromBundle(c)
		if got != tc.want {
			t.Errorf("sectionSlugFromBundle(%q) = %q, want %q", tc.slug, got, tc.want)
		}
	}
}

func TestPageSection(t *testing.T) {
	cases := []struct {
		slug string
		want string
	}{
		{"my-post", ""},
		{"blog/my-post", "blog"},
		{"blog/tutorials/deep-dive", "blog/tutorials"},
		{"/blog/my-post/", "blog"},
	}
	for _, tc := range cases {
		c := ContentRecord{Slug: tc.slug}
		got := pageSection(c)
		if got != tc.want {
			t.Errorf("pageSection(%q) = %q, want %q", tc.slug, got, tc.want)
		}
	}
}

func TestParentSectionSlug(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"blog", ""},
		{"blog/tutorials", "blog"},
		{"a/b/c", "a/b"},
	}
	for _, tc := range cases {
		got := parentSectionSlug(tc.in)
		if got != tc.want {
			t.Errorf("parentSectionSlug(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// ── Unit: buildSectionTree ───────────────────────────────────────────────────

// newNoDBBuilder returns a minimal SSGBuilder for unit tests (no DB, no theme).
func newNoDBBuilder(t *testing.T) *SSGBuilder {
	t.Helper()
	dir := t.TempDir()
	cfg := &SSGConfig{
		ThemesDir:   dir,
		ActiveTheme: "test",
		OutputDir:   dir,
		BaseURL:     "https://example.com",
		ContentDir:  dir,
		PerPage:     10,
	}
	return NewSSGBuilder(nil, cfg)
}

func ptr(t time.Time) *time.Time { return &t }
var epoch = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

func TestBuildSectionTree_Basic(t *testing.T) {
	b := newNoDBBuilder(t)

	contents := []ContentRecord{
		// branch bundle → root
		{Slug: "_index", Type: "section", Title: "Home", Excerpt: "Home desc"},
		// branch bundle → blog section
		{Slug: "blog/_index", Type: "section", Title: "Blog", Excerpt: "Blog desc", CoverImage: "blog.jpg", BlockFilePath: "nonexistent"},
		// regular pages in root section
		{Slug: "about", Type: "page", Title: "About", PublishedAt: ptr(epoch)},
		// regular pages in blog section
		{Slug: "blog/post-1", Type: "article", Title: "Post 1", PublishedAt: ptr(epoch)},
		{Slug: "blog/post-2", Type: "article", Title: "Post 2", PublishedAt: ptr(epoch)},
	}

	tree := b.buildSectionTree(contents)

	// Root node
	root, ok := tree[""]
	if !ok {
		t.Fatal("root section node missing")
	}
	if root.Title != "Home" {
		t.Errorf("root.Title = %q, want %q", root.Title, "Home")
	}

	// Blog node
	blog, ok := tree["blog"]
	if !ok {
		t.Fatal("blog section node missing")
	}
	if blog.Title != "Blog" {
		t.Errorf("blog.Title = %q, want %q", blog.Title, "Blog")
	}
	if blog.CoverImage != "blog.jpg" {
		t.Errorf("blog.CoverImage = %q, want %q", blog.CoverImage, "blog.jpg")
	}
	if blog.Parent != root {
		t.Error("blog.Parent should point to root")
	}

	// Children
	if len(root.Children) != 1 || root.Children[0].Slug != "blog" {
		t.Errorf("root.Children = %v, want [blog]", root.Children)
	}

	// Pages
	if len(root.Pages) != 1 || root.Pages[0].Title != "About" {
		t.Errorf("root.Pages = %v, want [About]", root.Pages)
	}
	if len(blog.Pages) != 2 {
		t.Errorf("blog.Pages len = %d, want 2", len(blog.Pages))
	}
}

func TestBuildSectionTree_ImplicitSection(t *testing.T) {
	// A section with pages but no _index branch bundle is created implicitly.
	b := newNoDBBuilder(t)

	contents := []ContentRecord{
		{Slug: "docs/getting-started", Type: "article", Title: "Getting Started", PublishedAt: ptr(epoch)},
	}

	tree := b.buildSectionTree(contents)

	docs, ok := tree["docs"]
	if !ok {
		t.Fatal("implicit docs section missing")
	}
	if docs.Title != "" {
		t.Errorf("implicit section should have empty title, got %q", docs.Title)
	}
	if len(docs.Pages) != 1 {
		t.Errorf("docs.Pages len = %d, want 1", len(docs.Pages))
	}
}

func TestBuildSectionTree_DeepHierarchy(t *testing.T) {
	b := newNoDBBuilder(t)

	contents := []ContentRecord{
		{Slug: "blog/_index", Type: "section", Title: "Blog", BlockFilePath: "nonexistent"},
		{Slug: "blog/tutorials/_index", Type: "section", Title: "Tutorials", BlockFilePath: "nonexistent"},
		{Slug: "blog/tutorials/go-basics", Type: "article", Title: "Go Basics", PublishedAt: ptr(epoch)},
	}

	tree := b.buildSectionTree(contents)

	tuts, ok := tree["blog/tutorials"]
	if !ok {
		t.Fatal("blog/tutorials section missing")
	}
	if tuts.Parent == nil || tuts.Parent.Slug != "blog" {
		t.Errorf("blog/tutorials.Parent should be blog")
	}
	if len(tuts.Pages) != 1 {
		t.Errorf("tutorials.Pages len = %d, want 1", len(tuts.Pages))
	}
}

// ── Unit: toSectionContext ───────────────────────────────────────────────────

func TestToSectionContext(t *testing.T) {
	b := newNoDBBuilder(t)

	child := &sectionNode{Slug: "blog/tutorials", Title: "Tutorials"}
	blog := &sectionNode{
		Slug:        "blog",
		Title:       "Blog",
		Description: "The blog",
		CoverImage:  "cover.jpg",
		Children:    []*sectionNode{child},
	}
	child.Parent = blog

	sc := b.toSectionContext(blog)

	if sc.Title != "Blog" {
		t.Errorf("Title = %q", sc.Title)
	}
	if sc.RelPermalink != "/blog/" {
		t.Errorf("RelPermalink = %q, want /blog/", sc.RelPermalink)
	}
	if sc.Permalink != "https://example.com/blog/" {
		t.Errorf("Permalink = %q", sc.Permalink)
	}
	if len(sc.Sections) != 1 || sc.Sections[0].Slug != "blog/tutorials" {
		t.Errorf("Sections = %v", sc.Sections)
	}
}

func TestToSectionContext_Root(t *testing.T) {
	b := newNoDBBuilder(t)
	root := &sectionNode{Slug: "", Title: "Home"}
	sc := b.toSectionContext(root)
	if sc.RelPermalink != "/" {
		t.Errorf("root RelPermalink = %q, want /", sc.RelPermalink)
	}
}

// ── Integration: section list page generation ────────────────────────────────

// writeContentFileDeep is like writeContentFile but creates parent subdirectories.
func writeContentFileDeep(t *testing.T, contentDir, slug, body string) string {
	t.Helper()
	p := filepath.Join(contentDir, filepath.FromSlash(slug)+".md")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("writeContentFileDeep MkdirAll %s: %v", slug, err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatalf("writeContentFileDeep %s: %v", slug, err)
	}
	return p
}

// buildSiteForSectionTest sets up a minimal builder with a real theme that has
// a list template, populates sectionTree, and calls buildSectionListPages.
func buildSiteForSectionTest(t *testing.T) (b *SSGBuilder, outDir string) {
	t.Helper()

	themeDir := t.TempDir()
	outDir = t.TempDir()
	contentDir := t.TempDir()

	// Minimal list template that exposes section context fields.
	writeThemeFile(t, themeDir, "layouts/_default/list.html",
		`<!DOCTYPE html><html><body>`+
			`<h1>{{ .Title }}</h1>`+
			`<p class="kind">{{ .Kind }}</p>`+
			`{{ if .CurrentSection }}<p class="section-slug">{{ .CurrentSection.Slug }}</p>{{ end }}`+
			`{{ range .Pages }}<a href="{{ .RelPermalink }}">{{ .Title }}</a>{{ end }}`+
			`</body></html>`,
	)
	writeThemeFile(t, themeDir, "layouts/_default/single.html",
		`<!DOCTYPE html><html><body>`+
			`<h1>{{ .Title }}</h1>`+
			`<p class="section">{{ .Section }}</p>`+
			`{{ if .CurrentSection }}<p class="cur-sec">{{ .CurrentSection.Slug }}</p>{{ end }}`+
			`</body></html>`,
	)

	// Write content files (slug contains a subdirectory, so use deep helper).
	writeContentFileDeep(t, contentDir, "blog/post-1",
		"---\ntitle: Post 1\n---\nContent of post 1.")
	writeContentFileDeep(t, contentDir, "blog/post-2",
		"---\ntitle: Post 2\n---\nContent of post 2.")

	cfg := &SSGConfig{
		ThemesDir:   filepath.Dir(themeDir),
		ActiveTheme: filepath.Base(themeDir),
		OutputDir:   outDir,
		BaseURL:     "https://example.com",
		ContentDir:  contentDir,
		PerPage:     10,
	}
	b = NewSSGBuilder(nil, cfg)

	// Pre-fetched data: two blog posts.
	now := time.Now()
	b.preFetched = &PreFetchedData{
		Contents: []ContentRecord{
			{
				ID: 1, Slug: "blog/post-1", Type: "article", Title: "Post 1",
				PublishedAt: &now, BlockFilePath: "blog/post-1.md",
			},
			{
				ID: 2, Slug: "blog/post-2", Type: "article", Title: "Post 2",
				PublishedAt: &now, BlockFilePath: "blog/post-2.md",
			},
		},
	}

	// Manually init engine and section tree (mirrors what Build() does).
	eng, err := b.initEngine()
	if err != nil {
		t.Fatalf("initEngine: %v", err)
	}
	b.engine = eng
	b.sectionTree = b.buildSectionTree(b.preFetched.Contents)

	return b, outDir
}

func TestBuildSectionListPages_GeneratesHTML(t *testing.T) {
	b, outDir := buildSiteForSectionTest(t)

	site := &template.SiteContext{
		Title:     "Test Site",
		BaseURL:   "https://example.com",
		BuildTime: time.Now(),
		Params:    map[string]interface{}{},
		Menus:     map[string][]template.MenuItem{},
	}

	n, err := b.buildSectionListPages(site)
	if err != nil {
		t.Fatalf("buildSectionListPages: %v", err)
	}
	if n == 0 {
		t.Fatal("expected at least one section page written, got 0")
	}

	// Expect /blog/index.html
	blogIndex := filepath.Join(outDir, "blog", "index.html")
	data, err := os.ReadFile(blogIndex)
	if err != nil {
		t.Fatalf("blog/index.html not found: %v", err)
	}
	html := string(data)

	if !strings.Contains(html, `<p class="kind">section</p>`) {
		t.Errorf("Kind field not 'section': %s", html)
	}
	if !strings.Contains(html, `<p class="section-slug">blog</p>`) {
		t.Errorf("CurrentSection.Slug not 'blog': %s", html)
	}
	if !strings.Contains(html, "Post 1") || !strings.Contains(html, "Post 2") {
		t.Errorf("blog pages missing from list: %s", html)
	}
}

// ── Integration: PageContext.Section / CurrentSection ────────────────────────

func TestPageContext_SectionFields(t *testing.T) {
	themeDir := t.TempDir()
	outDir := t.TempDir()
	contentDir := t.TempDir()

	writeThemeFile(t, themeDir, "layouts/_default/single.html",
		`{{ .Section }}|{{ if .CurrentSection }}{{ .CurrentSection.Slug }}{{ end }}|{{ if .Parent }}{{ .Parent.Slug }}{{ end }}`)

	body := "---\ntitle: My Post\n---\nHello."
	writeContentFileDeep(t, contentDir, "blog/my-post", body)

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
		ID: 1, Slug: "blog/my-post", Type: "article", Title: "My Post",
		PublishedAt: &now, BlockFilePath: "blog/my-post.md",
	}}
	b.preFetched = &PreFetchedData{Contents: contents}

	eng, err := b.initEngine()
	if err != nil {
		t.Fatalf("initEngine: %v", err)
	}
	b.engine = eng
	b.sectionTree = b.buildSectionTree(contents)

	site := &template.SiteContext{
		Title: "Test", BaseURL: "https://example.com",
		BuildTime: time.Now(), Params: map[string]interface{}{},
		Menus: map[string][]template.MenuItem{},
	}

	if _, err := b.buildSinglePages(site, contents); err != nil {
		t.Fatalf("buildSinglePages: %v", err)
	}

	// In legacy (no-manifest) mode, output goes to outputDir directly.
	outPath := filepath.Join(outDir, "blog", "my-post", "index.html")
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("single page not found: %v", err)
	}
	got := strings.TrimSpace(string(data))
	// Expected: "blog|blog|blog" — Section, CurrentSection.Slug, Parent.Slug
	want := "blog|blog|blog"
	if got != want {
		t.Errorf("PageContext section fields = %q, want %q", got, want)
	}
}

// ── Integration: collectSectionPages (recursive) ─────────────────────────────

func TestCollectSectionPages_Recursive(t *testing.T) {
	b := newNoDBBuilder(t)

	tuts := &sectionNode{
		Slug: "blog/tutorials",
		Pages: []template.PageSummary{
			{Title: "Tutorial A"},
		},
	}
	blog := &sectionNode{
		Slug: "blog",
		Pages: []template.PageSummary{
			{Title: "Post 1"},
			{Title: "Post 2"},
		},
		Children: []*sectionNode{tuts},
	}
	tuts.Parent = blog

	pages := b.collectSectionPages(blog)
	if len(pages) != 3 {
		t.Errorf("collectSectionPages len = %d, want 3 (2 direct + 1 child)", len(pages))
	}

	titles := make(map[string]bool)
	for _, p := range pages {
		titles[p.Title] = true
	}
	for _, want := range []string{"Post 1", "Post 2", "Tutorial A"} {
		if !titles[want] {
			t.Errorf("missing page %q in collected pages", want)
		}
	}
}

// ── Integration: pagination for section list pages ───────────────────────────

func TestBuildSectionListPages_Pagination(t *testing.T) {
	themeDir := t.TempDir()
	outDir := t.TempDir()
	contentDir := t.TempDir()

	writeThemeFile(t, themeDir, "layouts/_default/list.html",
		`{{ .Paginator.CurrentPage }}/{{ .Paginator.TotalPages }}`)

	cfg := &SSGConfig{
		ThemesDir:   filepath.Dir(themeDir),
		ActiveTheme: filepath.Base(themeDir),
		OutputDir:   outDir,
		BaseURL:     "https://example.com",
		ContentDir:  contentDir,
		PerPage:     2, // small page size to force pagination
	}
	b := NewSSGBuilder(nil, cfg)

	now := time.Now()
	contents := make([]ContentRecord, 5)
	for i := range contents {
		slug := fmt.Sprintf("blog/post-%d", i+1)
		writeContentFileDeep(t, contentDir, slug, fmt.Sprintf("---\ntitle: Post %d\n---\n", i+1))
		contents[i] = ContentRecord{
			ID: uint64(i + 1), Slug: slug, Type: "article",
			Title: fmt.Sprintf("Post %d", i+1), PublishedAt: &now,
			BlockFilePath: slug + ".md",
		}
	}
	b.preFetched = &PreFetchedData{Contents: contents}

	eng, err := b.initEngine()
	if err != nil {
		t.Fatalf("initEngine: %v", err)
	}
	b.engine = eng
	b.sectionTree = b.buildSectionTree(contents)

	site := &template.SiteContext{
		Title: "Test", BaseURL: "https://example.com",
		BuildTime: time.Now(), Params: map[string]interface{}{},
		Menus: map[string][]template.MenuItem{},
	}

	n, err := b.buildSectionListPages(site)
	if err != nil {
		t.Fatalf("buildSectionListPages: %v", err)
	}
	// 5 posts / 2 per page = 3 pages
	if n != 3 {
		t.Errorf("expected 3 pages written, got %d", n)
	}

	// Check page 1
	p1, _ := os.ReadFile(filepath.Join(outDir, "blog", "index.html"))
	if strings.TrimSpace(string(p1)) != "1/3" {
		t.Errorf("page 1: %q", string(p1))
	}
	// Check page 2
	p2, _ := os.ReadFile(filepath.Join(outDir, "blog", "page", "2", "index.html"))
	if strings.TrimSpace(string(p2)) != "2/3" {
		t.Errorf("page 2: %q", string(p2))
	}
	// Check page 3
	p3, _ := os.ReadFile(filepath.Join(outDir, "blog", "page", "3", "index.html"))
	if strings.TrimSpace(string(p3)) != "3/3" {
		t.Errorf("page 3: %q", string(p3))
	}
}
