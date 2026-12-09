package render

// ssg_gaps_test.go — Tests for the four gap implementations:
//
//  1. newScratch (template scratch pad)
//  2. .Paginate method on ListContext (Hugo API compatibility)
//  3. Incremental build optimization (structural data uses all content)
//  4. DynamicRenderer (on-demand rendering with user tier access)

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cms/internal/template"
)

// ---------------------------------------------------------------------------
// 1. newScratch / ScratchPad — tested via the template engine
// ---------------------------------------------------------------------------

func TestScratch_SetGet(t *testing.T) {
	s := template.NewScratchForTest()
	s.Set("k", "hello")
	if s.Get("k") != "hello" {
		t.Errorf("Get: got %v, want hello", s.Get("k"))
	}
}

func TestScratch_AddNumeric(t *testing.T) {
	s := template.NewScratchForTest()
	s.Add("count", 1)
	s.Add("count", 1)
	s.Add("count", 1)
	v, ok := s.Get("count").(int)
	if !ok || v != 3 {
		t.Errorf("Add int: got %v (%T), want 3 int", s.Get("count"), s.Get("count"))
	}
}

func TestScratch_AddString(t *testing.T) {
	s := template.NewScratchForTest()
	s.Add("buf", "hello")
	s.Add("buf", " world")
	if s.Get("buf") != "hello world" {
		t.Errorf("Add string: got %q", s.Get("buf"))
	}
}

func TestScratch_SetInMap_GetSortedMapValues(t *testing.T) {
	s := template.NewScratchForTest()
	s.SetInMap("m", "b", 2)
	s.SetInMap("m", "a", 1)
	s.SetInMap("m", "c", 3)
	vals := s.GetSortedMapValues("m")
	if len(vals) != 3 {
		t.Fatalf("GetSortedMapValues len: %d", len(vals))
	}
	if vals[0] != 1 || vals[1] != 2 || vals[2] != 3 {
		t.Errorf("sort order: %v", vals)
	}
}

func TestScratch_Delete(t *testing.T) {
	s := template.NewScratchForTest()
	s.Set("k", "v")
	s.Delete("k")
	if s.Get("k") != nil {
		t.Errorf("Delete: key still present: %v", s.Get("k"))
	}
}

func TestScratch_DeleteInMap(t *testing.T) {
	s := template.NewScratchForTest()
	s.SetInMap("m", "a", 1)
	s.SetInMap("m", "b", 2)
	s.DeleteInMap("m", "a")
	vals := s.GetSortedMapValues("m")
	if len(vals) != 1 {
		t.Errorf("DeleteInMap: expected 1 entry, got %d", len(vals))
	}
}

func TestScratch_InTemplate(t *testing.T) {
	// Integration: exercise newScratch via the Go template engine.
	themeDir := t.TempDir()
	contentDir := t.TempDir()
	outDir := t.TempDir()

	layoutDir := filepath.Join(themeDir, "layouts", "_default")
	if err := os.MkdirAll(layoutDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Template that uses Scratch to accumulate page titles.
	listTmpl := `<!DOCTYPE html><html><body>
{{ $s := newScratch }}
{{ $s.Set "count" 0 }}
{{ range .Pages }}{{ $s.Add "count" 1 }}{{ end }}
<div id="count">{{ $s.Get "count" }}</div>
{{ $s.SetInMap "types" "first" "alpha" }}
{{ $s.SetInMap "types" "second" "beta" }}
<div id="sorted">{{ range $s.GetSortedMapValues "types" }}{{ . }},{{ end }}</div>
</body></html>`
	if err := os.WriteFile(filepath.Join(layoutDir, "list.html"), []byte(listTmpl), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layoutDir, "single.html"),
		[]byte(`<html><body>{{ .Title }}</body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "theme.yaml"),
		[]byte("name: scratch-test\n"), 0o644); err != nil {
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
		{ID: 1, Slug: "page-a", Title: "A", Type: "article", PublishedAt: &ts, BlockFilePath: "page-a.md"},
		{ID: 2, Slug: "page-b", Title: "B", Type: "article", PublishedAt: &ts, BlockFilePath: "page-b.md"},
		{ID: 3, Slug: "page-c", Title: "C", Type: "article", PublishedAt: &ts, BlockFilePath: "page-c.md"},
	}
	for _, c := range contents {
		writeContentFileDeep(t, contentDir, c.Slug, "---\ntitle: "+c.Title+"\n---\nBody.")
	}

	buildFullSite(t, b, &PreFetchedData{Contents: contents})

	html := readOutput(t, outDir, "index.html")
	assertContains(t, html, `<div id="count">3</div>`, "scratch count")
	assertContains(t, html, `<div id="sorted">alpha,beta,</div>`, "scratch sorted map values")
}

// ---------------------------------------------------------------------------
// 2. .Paginate method on ListContext
// ---------------------------------------------------------------------------

func TestPaginateMethod_ReturnsPrecomputedPaginator(t *testing.T) {
	// .Paginate on ListContext must return the pre-built Paginator
	// so Hugo-style {{ $p := .Paginate .Pages }} works without error.
	themeDir := t.TempDir()
	contentDir := t.TempDir()
	outDir := t.TempDir()

	layoutDir := filepath.Join(themeDir, "layouts", "_default")
	if err := os.MkdirAll(layoutDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Template calls .Paginate in Hugo style.
	// Real Hugo usage: $p = paginator for navigation metadata;
	// content is still iterated via .Pages (the ListContext slice for this page).
	listTmpl := `<!DOCTYPE html><html><body>
{{ $p := .Paginate .Pages }}
<div id="total">{{ $p.TotalPages }}</div>
<div id="current">{{ $p.CurrentPage }}</div>
{{ if $p.HasNext }}<a id="next" href="{{ $p.NextURL }}">next</a>{{ end }}
{{ range .Pages }}<p>{{ .Title }}</p>{{ end }}
</body></html>`
	if err := os.WriteFile(filepath.Join(layoutDir, "list.html"), []byte(listTmpl), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layoutDir, "single.html"),
		[]byte(`<html><body>{{ .Title }}</body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "theme.yaml"),
		[]byte("name: paginate-test\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &SSGConfig{
		ThemesDir:   filepath.Dir(themeDir),
		ActiveTheme: filepath.Base(themeDir),
		OutputDir:   outDir,
		BaseURL:     "https://example.com",
		ContentDir:  contentDir,
		PerPage:     2, // 2 per page → 3 pages for 5 items
	}
	b := NewSSGBuilder(nil, cfg)

	ts := time.Now()
	var contents []ContentRecord
	for i := 1; i <= 5; i++ {
		slug := "post-" + strings.Repeat("0", 1) + string(rune('0'+i))
		contents = append(contents, ContentRecord{
			ID:            uint64(i),
			Slug:          slug,
			Title:         "Post " + string(rune('0'+i)),
			Type:          "article",
			PublishedAt:   &ts,
			BlockFilePath: slug + ".md",
		})
		writeContentFileDeep(t, contentDir, slug, "---\ntitle: Post "+string(rune('0'+i))+"\n---\nBody.")
	}

	buildFullSite(t, b, &PreFetchedData{Contents: contents})

	html := readOutput(t, outDir, "index.html")
	// Page 1 of 3 (5 items / 2 per page, rounded up = 3 total pages).
	assertContains(t, html, `<div id="total">3</div>`, ".Paginate total pages")
	assertContains(t, html, `<div id="current">1</div>`, ".Paginate current page")
	assertContains(t, html, `<a id="next"`, ".Paginate has next link")
}

// ---------------------------------------------------------------------------
// 3. Incremental build optimization
// ---------------------------------------------------------------------------

func TestIncrementalBuild_StructuralDataUsesAllContent(t *testing.T) {
	// The section tree and page index must reflect ALL published pages even
	// when only a subset of ContentIDs is requested for single-page rendering.
	themeDir := t.TempDir()
	contentDir := t.TempDir()
	outDir := t.TempDir()

	layoutDir := filepath.Join(themeDir, "layouts", "_default")
	if err := os.MkdirAll(layoutDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Single-page template: renders GetPage for a cross-reference.
	singleTmpl := `<html><body>
<h1>{{ .Title }}</h1>
{{ $other := .Site.GetPage "/other-page" }}
{{ if $other }}<a id="other-link" href="{{ $other.RelPermalink }}">Other</a>{{ end }}
</body></html>`
	if err := os.WriteFile(filepath.Join(layoutDir, "single.html"), []byte(singleTmpl), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layoutDir, "list.html"),
		[]byte(`<html><body>{{ range .Pages }}<p>{{ .Title }}</p>{{ end }}</body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "theme.yaml"),
		[]byte("name: incr-test\n"), 0o644); err != nil {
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
		{ID: 1, Slug: "my-page", Title: "My Page", Type: "article", PublishedAt: &ts,
			BlockFilePath: "my-page.md"},
		{ID: 2, Slug: "other-page", Title: "Other Page", Type: "article", PublishedAt: &ts,
			BlockFilePath: "other-page.md"},
	}
	for _, c := range contents {
		writeContentFileDeep(t, contentDir, c.Slug, "---\ntitle: "+c.Title+"\n---\nBody.")
	}

	// Simulate incremental build: full PreFetched but only ask to re-render page ID=1.
	// Structural data (page index) must still include page ID=2 for GetPage to work.
	b.preFetched = &PreFetchedData{Contents: contents}

	themeCfg, err := b.themeManager.GetActiveTheme()
	if err != nil {
		t.Fatalf("GetActiveTheme: %v", err)
	}
	b.activeThemeCfg = themeCfg

	eng, err := b.initEngine()
	if err != nil {
		t.Fatalf("initEngine: %v", err)
	}
	b.engine = eng

	site, err := b.buildSiteContext()
	if err != nil {
		t.Fatalf("buildSiteContext: %v", err)
	}
	site.Title = "Test"
	site.Params = map[string]interface{}{}
	site.Menus = map[string][]template.MenuItem{}

	if err := os.MkdirAll(b.outputDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	// Build structural data from ALL contents.
	b.sectionTree = b.buildSectionTree(contents)
	b.pageIndex = b.buildPageIndex(contents)
	site.SetPageIndex(b.pageIndex)
	b.loadThemeMenus(site)
	b.buildContentMenus(site, contents)

	// Incremental: only render page ID=1.
	renderContents := filterContentsByIDs(contents, []uint64{1})

	if _, err := b.buildSinglePages(site, renderContents); err != nil {
		t.Fatalf("buildSinglePages: %v", err)
	}

	// my-page should be rendered (in renderContents).
	html := readOutput(t, outDir, "my-page/index.html")
	// GetPage("/other-page") must resolve because pageIndex was built from ALL contents.
	assertContains(t, html, `<a id="other-link" href="/other-page/">Other</a>`, "GetPage resolves cross-page ref in incremental build")

	// other-page should NOT be rendered (not in renderContents).
	if _, err := os.Stat(filepath.Join(outDir, "other-page", "index.html")); err == nil {
		t.Error("other-page/index.html should not exist (not in incremental render set)")
	}
}

func TestIncrementalBuild_ListPageReflectsAllContent(t *testing.T) {
	// Even when ContentIDs is restricted to 1 page, the list page must show
	// ALL published content (not just the one in renderContents).
	themeDir := t.TempDir()
	contentDir := t.TempDir()
	outDir := t.TempDir()

	layoutDir := filepath.Join(themeDir, "layouts", "_default")
	if err := os.MkdirAll(layoutDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layoutDir, "list.html"),
		[]byte(`<html><body>{{ range .Pages }}<p>{{ .Title }}</p>{{ end }}</body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layoutDir, "single.html"),
		[]byte(`<html><body>{{ .Title }}</body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "theme.yaml"),
		[]byte("name: incr-list-test\n"), 0o644); err != nil {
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
		{ID: 1, Slug: "alpha", Title: "Alpha", Type: "article", PublishedAt: &ts, BlockFilePath: "alpha.md"},
		{ID: 2, Slug: "beta", Title: "Beta", Type: "article", PublishedAt: &ts, BlockFilePath: "beta.md"},
		{ID: 3, Slug: "gamma", Title: "Gamma", Type: "article", PublishedAt: &ts, BlockFilePath: "gamma.md"},
	}
	for _, c := range contents {
		writeContentFileDeep(t, contentDir, c.Slug, "---\ntitle: "+c.Title+"\n---\nBody.")
	}

	site := buildFullSite(t, b, &PreFetchedData{Contents: contents})

	// In a real incremental build, filterContentsByIDs would restrict single pages,
	// but buildListPages always receives allContents.
	// Verify the homepage lists all 3.
	html := readOutput(t, outDir, "index.html")
	_ = site
	assertContains(t, html, "<p>Alpha</p>", "list has Alpha")
	assertContains(t, html, "<p>Beta</p>", "list has Beta")
	assertContains(t, html, "<p>Gamma</p>", "list has Gamma")
}

// ---------------------------------------------------------------------------
// 4. DynamicRenderer
// ---------------------------------------------------------------------------

func buildDynamicFixture(t *testing.T) (*SSGBuilder, string, string) {
	t.Helper()
	themeDir := t.TempDir()
	contentDir := t.TempDir()
	outDir := t.TempDir()

	layoutDir := filepath.Join(themeDir, "layouts", "_default")
	if err := os.MkdirAll(layoutDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layoutDir, "single.html"),
		[]byte(`<html><body><h1>{{ .Title }}</h1>{{ .Content }}</body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layoutDir, "list.html"),
		[]byte(`<html><body>{{ range .Pages }}<p>{{ .Title }}</p>{{ end }}</body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "theme.yaml"),
		[]byte("name: dynamic-test\n"), 0o644); err != nil {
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

func TestDynamicRenderer_PublicContent(t *testing.T) {
	b, contentDir, _ := buildDynamicFixture(t)

	ts := time.Now()
	contents := []ContentRecord{
		{ID: 1, Slug: "public-post", Title: "Public Post", Type: "article",
			Visibility: "public", PublishedAt: &ts, BlockFilePath: "public-post.md"},
	}
	writeContentFileDeep(t, contentDir, "public-post",
		"---\ntitle: Public Post\n---\nHello world.")

	site := buildFullSite(t, b, &PreFetchedData{Contents: contents})

	dynR := NewDynamicRenderer(b, DefaultDynamicRendererConfig())

	result, err := dynR.Render(DynamicRenderRequest{
		Content:       contents[0],
		Site:          site,
		UserTierLevel: 0, // anonymous
		AllContents:   contents,
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if result.Blurred {
		t.Error("public content should not be blurred")
	}
	if !strings.Contains(result.HTML, "Public Post") {
		n := len(result.HTML)
		if n > 200 {
			n = 200
		}
		t.Errorf("HTML missing title: %q", result.HTML[:n])
	}
}

func TestDynamicRenderer_ProtectedContentAnonymous(t *testing.T) {
	b, contentDir, _ := buildDynamicFixture(t)

	ts := time.Now()
	contents := []ContentRecord{
		{ID: 1, Slug: "paid-post", Title: "Paid Post", Type: "article",
			Visibility: "subscribers_only", RequiredTier: "pro",
			PublishedAt: &ts, BlockFilePath: "paid-post.md"},
	}
	writeContentFileDeep(t, contentDir, "paid-post",
		"---\ntitle: Paid Post\n---\nSecret content.")

	site := buildFullSite(t, b, &PreFetchedData{
		Contents:   contents,
		TierLevels: map[string]uint{"pro": 2},
	})

	dynR := NewDynamicRenderer(b, DefaultDynamicRendererConfig())

	// Anonymous user (tier 0) → should see blurred version.
	result, err := dynR.Render(DynamicRenderRequest{
		Content:       contents[0],
		Site:          site,
		UserTierLevel: 0,
		AllContents:   contents,
	})
	if err != nil {
		t.Fatalf("Render anonymous: %v", err)
	}
	if !result.Blurred {
		t.Error("protected content for anonymous user should be blurred")
	}
}

func TestDynamicRenderer_ProtectedContentSubscriber(t *testing.T) {
	b, contentDir, _ := buildDynamicFixture(t)

	ts := time.Now()
	contents := []ContentRecord{
		{ID: 1, Slug: "paid-post", Title: "Paid Post", Type: "article",
			Visibility: "subscribers_only", RequiredTier: "pro",
			PublishedAt: &ts, BlockFilePath: "paid-post.md"},
	}
	writeContentFileDeep(t, contentDir, "paid-post",
		"---\ntitle: Paid Post\n---\nSecret content.")

	site := buildFullSite(t, b, &PreFetchedData{
		Contents:   contents,
		TierLevels: map[string]uint{"pro": 2},
	})

	dynR := NewDynamicRenderer(b, DefaultDynamicRendererConfig())

	// Subscriber with tier level 3 ≥ required 2 → full content.
	result, err := dynR.Render(DynamicRenderRequest{
		Content:       contents[0],
		Site:          site,
		UserTierLevel: 3,
		AllContents:   contents,
	})
	if err != nil {
		t.Fatalf("Render subscriber: %v", err)
	}
	if result.Blurred {
		t.Error("sufficient-tier subscriber should see full (non-blurred) content")
	}
	if !strings.Contains(result.HTML, "Paid Post") {
		t.Errorf("HTML missing title in full version")
	}
}

func TestDynamicRenderer_Cache(t *testing.T) {
	b, contentDir, _ := buildDynamicFixture(t)

	ts := time.Now()
	contents := []ContentRecord{
		{ID: 1, Slug: "cached-post", Title: "Cached Post", Type: "article",
			Visibility: "public", PublishedAt: &ts, BlockFilePath: "cached-post.md"},
	}
	writeContentFileDeep(t, contentDir, "cached-post",
		"---\ntitle: Cached Post\n---\nBody.")

	site := buildFullSite(t, b, &PreFetchedData{Contents: contents})

	cfg := DynamicRendererConfig{CacheTTL: 10 * time.Minute, MaxCacheEntries: 100}
	dynR := NewDynamicRenderer(b, cfg)

	req := DynamicRenderRequest{Content: contents[0], Site: site, UserTierLevel: 0, AllContents: contents}

	r1, err := dynR.Render(req)
	if err != nil {
		t.Fatalf("first render: %v", err)
	}
	if r1.Cached {
		t.Error("first render should not be cached")
	}
	if dynR.CacheSize() != 1 {
		t.Errorf("cache size after first render: got %d, want 1", dynR.CacheSize())
	}

	r2, err := dynR.Render(req)
	if err != nil {
		t.Fatalf("second render: %v", err)
	}
	if !r2.Cached {
		t.Error("second render should be a cache hit")
	}
	if r2.HTML != r1.HTML {
		t.Error("cached HTML differs from original")
	}
}

func TestDynamicRenderer_InvalidateContent(t *testing.T) {
	b, contentDir, _ := buildDynamicFixture(t)

	ts := time.Now()
	contents := []ContentRecord{
		{ID: 42, Slug: "evict-me", Title: "Evict Me", Type: "article",
			Visibility: "public", PublishedAt: &ts, BlockFilePath: "evict-me.md"},
	}
	writeContentFileDeep(t, contentDir, "evict-me", "---\ntitle: Evict Me\n---\nBody.")

	site := buildFullSite(t, b, &PreFetchedData{Contents: contents})

	cfg := DynamicRendererConfig{CacheTTL: 10 * time.Minute, MaxCacheEntries: 100}
	dynR := NewDynamicRenderer(b, cfg)

	req := DynamicRenderRequest{Content: contents[0], Site: site, UserTierLevel: 0, AllContents: contents}

	if _, err := dynR.Render(req); err != nil {
		t.Fatalf("render: %v", err)
	}
	if dynR.CacheSize() != 1 {
		t.Fatalf("expected 1 cache entry, got %d", dynR.CacheSize())
	}

	dynR.InvalidateContent(42)
	if dynR.CacheSize() != 0 {
		t.Errorf("expected 0 entries after InvalidateContent, got %d", dynR.CacheSize())
	}
}

func TestDynamicRenderer_NoCaching(t *testing.T) {
	b, contentDir, _ := buildDynamicFixture(t)

	ts := time.Now()
	contents := []ContentRecord{
		{ID: 1, Slug: "no-cache", Title: "No Cache", Type: "article",
			Visibility: "public", PublishedAt: &ts, BlockFilePath: "no-cache.md"},
	}
	writeContentFileDeep(t, contentDir, "no-cache", "---\ntitle: No Cache\n---\nBody.")

	site := buildFullSite(t, b, &PreFetchedData{Contents: contents})

	cfg := DynamicRendererConfig{CacheTTL: 0} // disabled
	dynR := NewDynamicRenderer(b, cfg)

	req := DynamicRenderRequest{Content: contents[0], Site: site, UserTierLevel: 0, AllContents: contents}

	r1, _ := dynR.Render(req)
	r2, _ := dynR.Render(req)

	if r1.Cached || r2.Cached {
		t.Error("caching disabled: neither result should be marked Cached")
	}
	if dynR.CacheSize() != 0 {
		t.Errorf("caching disabled: expected empty cache, got %d", dynR.CacheSize())
	}
}

// ---------------------------------------------------------------------------
// 5. Draft filtering — front matter draft:true + Status != "published"
// ---------------------------------------------------------------------------

// TestDraftFrontMatter_SkippedFromSinglePage verifies that a content record
// whose markdown file has "draft: true" in its front matter is NOT rendered
// to disk, even though the DB record has status = "published".
func TestDraftFrontMatter_SkippedFromSinglePage(t *testing.T) {
	themeDir := t.TempDir()
	contentDir := t.TempDir()
	outDir := t.TempDir()

	layoutDir := filepath.Join(themeDir, "layouts", "_default")
	os.MkdirAll(layoutDir, 0o755)
	os.WriteFile(filepath.Join(layoutDir, "single.html"),
		[]byte(`<html><body>{{ .Title }}</body></html>`), 0o644)
	os.WriteFile(filepath.Join(layoutDir, "list.html"),
		[]byte(`{{ range .Pages }}<p>{{ .Title }}</p>{{ end }}`), 0o644)
	os.WriteFile(filepath.Join(themeDir, "theme.yaml"),
		[]byte("name: draft-test\n"), 0o644)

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
	// "published" record — but front matter says draft: true
	draftRec := ContentRecord{
		ID: 1, Slug: "my-draft", Title: "My Draft Post", Type: "article",
		Status: "published", PublishedAt: &ts, BlockFilePath: "my-draft.md",
	}
	// Normal published record — should be rendered
	pubRec := ContentRecord{
		ID: 2, Slug: "real-post", Title: "Real Post", Type: "article",
		Status: "published", PublishedAt: &ts, BlockFilePath: "real-post.md",
	}

	// Write files: draft page has draft: true in front matter
	writeContentFileDeep(t, contentDir, "my-draft",
		"---\ntitle: My Draft Post\ndraft: true\n---\nDraft body.")
	writeContentFileDeep(t, contentDir, "real-post",
		"---\ntitle: Real Post\n---\nPublished body.")

	buildFullSite(t, b, &PreFetchedData{Contents: []ContentRecord{draftRec, pubRec}})

	// real-post must be rendered
	if _, err := os.Stat(filepath.Join(outDir, "real-post", "index.html")); err != nil {
		t.Errorf("real-post/index.html should exist: %v", err)
	}
	// my-draft must NOT be rendered
	if _, err := os.Stat(filepath.Join(outDir, "my-draft", "index.html")); err == nil {
		t.Error("my-draft/index.html must not exist when front matter draft=true")
	}
}

// TestDraftStatus_ExcludedFromList verifies the defensive status check in
// toPageSummaries: content with Status != "published" must not appear in the
// rendered list page, even when it somehow slips into the contents slice.
func TestDraftStatus_ExcludedFromList(t *testing.T) {
	themeDir := t.TempDir()
	contentDir := t.TempDir()
	outDir := t.TempDir()

	layoutDir := filepath.Join(themeDir, "layouts", "_default")
	os.MkdirAll(layoutDir, 0o755)
	os.WriteFile(filepath.Join(layoutDir, "single.html"),
		[]byte(`{{ .Title }}`), 0o644)
	os.WriteFile(filepath.Join(layoutDir, "list.html"),
		[]byte(`{{ range .Pages }}<item>{{ .Title }}</item>{{ end }}`), 0o644)
	os.WriteFile(filepath.Join(themeDir, "theme.yaml"),
		[]byte("name: status-test\n"), 0o644)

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
		{ID: 1, Slug: "live-post", Title: "Live Post", Type: "article",
			Status: "published", PublishedAt: &ts, BlockFilePath: "live-post.md"},
		// draft record that should not appear in list
		{ID: 2, Slug: "draft-post", Title: "Draft Post", Type: "article",
			Status: "draft", PublishedAt: &ts, BlockFilePath: "draft-post.md"},
		// scheduled record — also not published yet
		{ID: 3, Slug: "sched-post", Title: "Scheduled Post", Type: "article",
			Status: "scheduled", PublishedAt: &ts, BlockFilePath: "sched-post.md"},
	}
	for _, c := range contents {
		writeContentFileDeep(t, contentDir, c.Slug,
			"---\ntitle: "+c.Title+"\n---\nBody.")
	}

	buildFullSite(t, b, &PreFetchedData{Contents: contents})

	html := readOutput(t, outDir, "index.html")

	if !strings.Contains(html, "<item>Live Post</item>") {
		t.Error("Live Post should appear in list")
	}
	if strings.Contains(html, "Draft Post") {
		t.Error("Draft Post must not appear in list (Status=draft)")
	}
	if strings.Contains(html, "Scheduled Post") {
		t.Error("Scheduled Post must not appear in list (Status=scheduled)")
	}
}

