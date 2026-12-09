package render

// Integration tests: spin up a minimal SSGBuilder with a real theme directory
// and a pre-fetched payload (no DB) — simulating the production code path.
// These tests catch regressions in:
//   - template function signatures (truncate, formatDate, dateISO, add, seq…)
//   - GoEngine LoadTheme + per-render clone (baseof, partials, defines)
//   - PreFetchedData fast path (no DB queries at all)
//   - Hugo context fields (Permalink, Kind, IsHome…)
//   - Paid content dual-output (blur vs full)

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cms/internal/template"
)

// ── Helpers ─────────────────────────────────────────────────────────────────

func writeThemeFile(t *testing.T, base, rel, content string) {
	t.Helper()
	p := filepath.Join(base, rel)
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("writeThemeFile %s: %v", rel, err)
	}
}

func writeContentFile(t *testing.T, dir, slug, body string) string {
	t.Helper()
	_ = os.MkdirAll(dir, 0o755)
	p := filepath.Join(dir, slug+".md")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatalf("writeContentFile %s: %v", slug, err)
	}
	return p
}

// newTestBuilder creates an SSGBuilder wired to a temp theme dir and temp output
// dir. No DB is needed because PreFetchedData is set.
func newTestBuilder(t *testing.T, themeDir, outputDir, contentDir string) *SSGBuilder {
	t.Helper()
	cfg := &SSGConfig{
		ThemesDir:   filepath.Dir(themeDir),
		ActiveTheme: filepath.Base(themeDir),
		OutputDir:   outputDir,
		BaseURL:     "https://example.com",
		ContentDir:  contentDir,
		PerPage:     10,
	}
	b := NewSSGBuilder(nil, cfg) // db=nil — all data comes from PreFetchedData
	return b
}

// buildSite calls initEngine + buildSiteContext + renders pages.
// It does NOT call b.Build() (which needs a valid DB for the SQL path),
// instead it exercises the path the executor takes after mqPayloadToPreFetched.
func buildSite(t *testing.T, b *SSGBuilder, contents []ContentRecord, preFetched *PreFetchedData) {
	t.Helper()

	b.preFetched = preFetched

	eng, err := b.initEngine()
	if err != nil {
		t.Fatalf("initEngine: %v", err)
	}
	b.engine = eng

	site, err := b.buildSiteContext()
	if err != nil {
		t.Fatalf("buildSiteContext: %v", err)
	}

	_ = os.MkdirAll(b.outputDir, 0o755)

	if _, err := b.buildSinglePages(site, contents); err != nil {
		t.Fatalf("buildSinglePages: %v", err)
	}
	if err := b.buildListPages(site, contents); err != nil {
		t.Fatalf("buildListPages: %v", err)
	}
}

// ── Minimal theme fixtures ───────────────────────────────────────────────────

// buildMinimalTheme writes a theme that exercises every template function
// our real themes use: truncate, formatDate, dateISO, add, contains, lower, etc.
func buildMinimalTheme(t *testing.T, themeDir string) {
	t.Helper()

	// partials/head.html
	writeThemeFile(t, themeDir, "layouts/partials/head.html",
		`<meta charset="utf-8"><title>{{ .Site.Title }}</title>`)

	// partials/header.html
	writeThemeFile(t, themeDir, "layouts/partials/header.html",
		`<header><a href="/">{{ .Site.Title }}</a></header>`)

	// partials/footer.html
	writeThemeFile(t, themeDir, "layouts/partials/footer.html",
		`<footer>{{ .Site.Tagline }}</footer>`)

	// partials/pagination.html
	writeThemeFile(t, themeDir, "layouts/partials/pagination.html", `
{{- $p := . -}}
{{ if $p.HasPrev }}<a href="{{ $p.PrevURL }}">prev</a>{{ end }}
{{ if $p.HasNext }}<a href="{{ $p.NextURL }}">next</a>{{ end }}`)

	// _default/single.html — uses most template functions
	writeThemeFile(t, themeDir, "layouts/_default/single.html", `<!DOCTYPE html>
<html lang="{{ .Site.Language }}">
<head>{{ template "partials/head.html" . }}</head>
<body>
{{ template "partials/header.html" . }}
<main>
  <article>
    <h1>{{ .Title }}</h1>
    <p>Kind: {{ .Kind }} | IsPage: {{ .IsPage }}</p>
    <p>Permalink: {{ .Permalink }}</p>
    <time datetime="{{ dateISO .PublishedAt }}">{{ formatDate .PublishedAt "2006-01-02" }}</time>
    <p class="excerpt">{{ truncate .Excerpt 120 }}</p>
    {{ if .Tags }}<ul>{{ range .Tags }}<li>{{ lower .Name }}</li>{{ end }}</ul>{{ end }}
    <div class="content">{{ .Content }}</div>
    {{ if .PrevPost }}<a href="/{{ .PrevPost.Slug }}/">prev</a>{{ end }}
    {{ if .NextPost }}<a href="/{{ .NextPost.Slug }}/">next</a>{{ end }}
  </article>
</main>
{{ template "partials/footer.html" . }}
</body>
</html>`)

	// _default/list.html — uses range, add, seq
	writeThemeFile(t, themeDir, "layouts/_default/list.html", `<!DOCTYPE html>
<html lang="{{ .Site.Language }}">
<head>{{ template "partials/head.html" . }}</head>
<body>
{{ template "partials/header.html" . }}
<main>
  <h1>Kind: {{ .Kind }} | IsHome: {{ .IsHome }}</h1>
  <p>Permalink: {{ .Permalink }}</p>
  {{ range .Pages }}
  <article>
    <h2><a href="{{ .Slug }}/">{{ .Title }}</a></h2>
    <time datetime="{{ dateISO .PublishedAt }}">{{ formatDate .PublishedAt "Jan 2, 2006" }}</time>
    <p>{{ truncate .Excerpt 200 }}</p>
  </article>
  {{ end }}
  {{ template "partials/pagination.html" .Paginator }}
</main>
{{ template "partials/footer.html" . }}
</body>
</html>`)
}

// buildBaseofTheme writes a theme that uses Hugo's baseof.html inheritance.
func buildBaseofTheme(t *testing.T, themeDir string) {
	t.Helper()

	writeThemeFile(t, themeDir, "layouts/_default/baseof.html", `<!DOCTYPE html>
<html>
<head><title>{{ .Title }} — {{ .Site.Title }}</title></head>
<body class="baseof">
{{- block "main" . -}}{{- end -}}
</body>
</html>`)

	writeThemeFile(t, themeDir, "layouts/_default/single.html", `{{ define "main" }}
<article>
  <h1>{{ .Title }}</h1>
  <p>{{ .Permalink }}</p>
  <div>{{ .Content }}</div>
</article>
{{ end }}`)

	writeThemeFile(t, themeDir, "layouts/_default/list.html", `{{ define "main" }}
<section>
  <h1>{{ .Title }}</h1>
  {{ range .Pages }}<a href="{{ .RelPermalink }}">{{ .Title }}</a>{{ end }}
</section>
{{ end }}`)
}

// ── Tests ────────────────────────────────────────────────────────────────────

// TestSSGIntegration_TemplateFunctions verifies every template function used by
// our real themes renders without error and produces correct output.
func TestSSGIntegration_TemplateFunctions(t *testing.T) {
	themeDir := t.TempDir()
	outputDir := t.TempDir()
	contentDir := t.TempDir()

	buildMinimalTheme(t, themeDir)

	pub := time.Date(2024, 6, 15, 0, 0, 0, 0, time.UTC)
	mdPath := writeContentFile(t, contentDir, "hello-world", "# Hello\n\nThis is **content**.\n")

	contents := []ContentRecord{
		{
			ID:            1,
			Title:         "Hello World",
			Slug:          "hello-world",
			Type:          "article",
			Excerpt:       "A short excerpt about something interesting that we truncate to fit in the card.",
			AuthorName:    "Alice",
			Status:        "published",
			Visibility:    "public",
			Language:      "zh",
			PublishedAt:   &pub,
			UpdatedAt:     pub,
			BlockFilePath: mdPath,
			Tags:          []template.TagContext{{ID: 1, Name: "Go", Slug: "go"}},
		},
	}

	pf := &PreFetchedData{
		Contents: contents,
		Tags:     []template.TagContext{{ID: 1, Name: "Go", Slug: "go", Count: 1}},
	}

	b := newTestBuilder(t, themeDir, outputDir, contentDir)
	buildSite(t, b, contents, pf)

	// Check single page output
	singleHTML, err := os.ReadFile(filepath.Join(outputDir, "hello-world", "index.html"))
	if err != nil {
		t.Fatalf("single page not written: %v", err)
	}
	html := string(singleHTML)

	checks := []struct {
		desc string
		want string
	}{
		{"title", "Hello World"},
		{"kind=page", "Kind: page"},
		{"IsPage=true", "IsPage: true"},
		{"permalink", "https://example.com/hello-world/"},
		{"dateISO", `datetime="2024-06-15`},
		{"formatDate", "2024-06-15"},
		{"truncate keeps excerpt", "A short excerpt"},
		{"tag lower", "<li>go</li>"},
		{"content rendered", "This is"},
		{"header partial", "<header>"},
		{"footer partial", "<footer>"},
	}

	for _, c := range checks {
		if !strings.Contains(html, c.want) {
			t.Errorf("[%s] expected %q in single output:\n%s", c.desc, c.want, html[:min(len(html), 2000)])
		}
	}

	// Check list/index page output
	indexHTML, err := os.ReadFile(filepath.Join(outputDir, "index.html"))
	if err != nil {
		t.Fatalf("index.html not written: %v", err)
	}
	listHTML := string(indexHTML)

	listChecks := []struct {
		desc string
		want string
	}{
		{"Kind=home", "Kind: home"},
		{"IsHome=true", "IsHome: true"},
		{"list permalink", "Permalink: https://example.com/"},
		{"page title link", "Hello World"},
	}
	for _, c := range listChecks {
		if !strings.Contains(listHTML, c.want) {
			t.Errorf("[%s] expected %q in list output:\n%s", c.desc, c.want, listHTML[:min(len(listHTML), 2000)])
		}
	}
}

// TestSSGIntegration_HugoBaseof verifies that baseof.html inheritance works
// correctly: both single and list templates define "main" and the output
// wraps them in baseof's outer shell.
func TestSSGIntegration_HugoBaseof(t *testing.T) {
	themeDir := t.TempDir()
	outputDir := t.TempDir()
	contentDir := t.TempDir()

	buildBaseofTheme(t, themeDir)

	pub := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	mdPath := writeContentFile(t, contentDir, "my-post", "Body text.\n")

	contents := []ContentRecord{
		{
			ID:            1,
			Title:         "My Post",
			Slug:          "my-post",
			Type:          "article",
			Status:        "published",
			Visibility:    "public",
			PublishedAt:   &pub,
			UpdatedAt:     pub,
			BlockFilePath: mdPath,
		},
	}

	pf := &PreFetchedData{Contents: contents}

	b := newTestBuilder(t, themeDir, outputDir, contentDir)
	buildSite(t, b, contents, pf)

	// Single page must have baseof outer shell + article inner
	singleHTML, err := os.ReadFile(filepath.Join(outputDir, "my-post", "index.html"))
	if err != nil {
		t.Fatalf("single page not written: %v", err)
	}
	html := string(singleHTML)
	if !strings.Contains(html, `class="baseof"`) {
		t.Errorf("baseof outer shell missing in single page:\n%s", html)
	}
	if !strings.Contains(html, "<h1>My Post</h1>") {
		t.Errorf("inner content missing in single page:\n%s", html)
	}
	// baseof title uses .Title from single.html context
	if !strings.Contains(html, "My Post") {
		t.Errorf("title missing:\n%s", html)
	}

	// List page (index.html) must also use baseof
	indexHTML, err := os.ReadFile(filepath.Join(outputDir, "index.html"))
	if err != nil {
		t.Fatalf("index.html not written: %v", err)
	}
	listHTML := string(indexHTML)
	if !strings.Contains(listHTML, `class="baseof"`) {
		t.Errorf("baseof outer shell missing in list page:\n%s", listHTML)
	}
	if !strings.Contains(listHTML, "my-post") {
		t.Errorf("page link missing in list page:\n%s", listHTML)
	}
}

// TestSSGIntegration_NoDBQueries verifies that when PreFetchedData is set,
// no nil-pointer panics occur from the db=nil path (i.e., all DB queries
// are skipped via the pre-fetched fast path).
func TestSSGIntegration_NoDBQueries(t *testing.T) {
	themeDir := t.TempDir()
	outputDir := t.TempDir()
	contentDir := t.TempDir()

	buildMinimalTheme(t, themeDir)

	pub := time.Now()
	mdPath := writeContentFile(t, contentDir, "post-a", "# Post A\n")

	pf := &PreFetchedData{
		Contents: []ContentRecord{
			{
				ID:            10,
				Title:         "Post A",
				Slug:          "post-a",
				Type:          "article",
				Status:        "published",
				Visibility:    "public",
				PublishedAt:   &pub,
				UpdatedAt:     pub,
				BlockFilePath: mdPath,
			},
		},
		Categories: []template.CategoryContext{{ID: 1, Name: "Tech", Slug: "tech", Count: 1}},
		Tags:       []template.TagContext{{ID: 1, Name: "Go", Slug: "go", Count: 1}},
		TierLevels: map[string]uint{"basic": 1, "premium": 2},
	}

	// db = nil — if any code path touches b.db, this will panic
	b := newTestBuilder(t, themeDir, outputDir, contentDir)
	// Must NOT panic
	buildSite(t, b, pf.Contents, pf)

	if _, err := os.Stat(filepath.Join(outputDir, "post-a", "index.html")); err != nil {
		t.Errorf("expected single page output: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outputDir, "index.html")); err != nil {
		t.Errorf("expected index.html output: %v", err)
	}
}

// TestSSGIntegration_TruncateSignature explicitly guards against the (string,int)
// vs (int,string) regression — templates call {{ truncate .Excerpt 120 }}.
func TestSSGIntegration_TruncateSignature(t *testing.T) {
	themeDir := t.TempDir()
	outputDir := t.TempDir()
	contentDir := t.TempDir()

	// Minimal theme that uses truncate with (string, int) order
	writeThemeFile(t, themeDir, "layouts/_default/single.html",
		`<p>{{ truncate .Excerpt 10 }}</p>`)
	writeThemeFile(t, themeDir, "layouts/_default/list.html",
		`{{ range .Pages }}<p>{{ truncate .Excerpt 10 }}</p>{{ end }}`)

	pub := time.Now()
	mdPath := writeContentFile(t, contentDir, "slug-a", "content")

	longExcerpt := "This is a very long excerpt that must be truncated to ten chars"
	contents := []ContentRecord{{
		ID: 1, Title: "A", Slug: "slug-a", Type: "article",
		Excerpt: longExcerpt, Status: "published", Visibility: "public",
		PublishedAt: &pub, UpdatedAt: pub, BlockFilePath: mdPath,
	}}
	pf := &PreFetchedData{Contents: contents}

	b := newTestBuilder(t, themeDir, outputDir, contentDir)
	buildSite(t, b, contents, pf)

	data, err := os.ReadFile(filepath.Join(outputDir, "slug-a", "index.html"))
	if err != nil {
		t.Fatalf("single not written: %v", err)
	}
	html := string(data)
	// truncated to 10 runes → "This is a ..." (7 chars + "...")
	if strings.Contains(html, "very long") {
		t.Errorf("truncate did not truncate: %s", html)
	}
	if !strings.Contains(html, "This") {
		t.Errorf("truncate produced wrong output: %s", html)
	}
}

// TestSSGIntegration_PaidContent verifies that protected content gets both a
// full version (protected/full/) and a blurred version (protected/blur/),
// while public content only goes to public/.
func TestSSGIntegration_PaidContent(t *testing.T) {
	themeDir := t.TempDir()
	outputDir := t.TempDir()
	contentDir := t.TempDir()

	buildMinimalTheme(t, themeDir)

	pub := time.Now()

	// Public content: no visibility restriction
	pubMD := writeContentFile(t, contentDir, "free-post",
		"# Free\n\nThis is free content.\n")

	// Protected content: page-level visibility = subscribers_only
	protectedMD := writeContentFile(t, contentDir, "premium-post",
		"# Premium\n\n<!-- paid -->\nThis is paid content.\n<!-- /paid -->\n")

	contents := []ContentRecord{
		{
			ID:            1,
			Title:         "Free Post",
			Slug:          "free-post",
			Type:          "article",
			Excerpt:       "Free excerpt",
			Status:        "published",
			Visibility:    "public",
			PublishedAt:   &pub,
			UpdatedAt:     pub,
			BlockFilePath: pubMD,
		},
		{
			ID:            2,
			Title:         "Premium Post",
			Slug:          "premium-post",
			Type:          "article",
			Excerpt:       "Premium excerpt",
			Status:        "published",
			Visibility:    "subscribers_only", // page-level protection
			PublishedAt:   &pub,
			UpdatedAt:     pub,
			BlockFilePath: protectedMD,
		},
	}
	pf := &PreFetchedData{Contents: contents}

	b := newTestBuilder(t, themeDir, outputDir, contentDir)
	// tenantID enables the dual-output protected path.
	// manifestBuilder is nil → legacy flat-path mode for public content.
	b.tenantID = 99
	b.tenantSlug = "alice"
	buildSite(t, b, contents, pf)

	// Public content without manifest → legacy flat path: outputDir/{slug}/index.html
	pubPath := filepath.Join(outputDir, "free-post", "index.html")
	if _, err := os.Stat(pubPath); err != nil {
		t.Errorf("public content (legacy flat path) missing: %v", err)
	}

	// Protected content → protected/full/ AND protected/blur/
	// These paths are always written regardless of manifestBuilder.
	fullPath := filepath.Join(outputDir, "protected", "full", "premium-post", "index.html")
	blurPath := filepath.Join(outputDir, "protected", "blur", "premium-post", "index.html")
	if _, err := os.Stat(fullPath); err != nil {
		t.Errorf("protected content full version missing: %v", err)
	}
	if _, err := os.Stat(blurPath); err != nil {
		t.Errorf("protected content blur version missing: %v", err)
	}

	// Blur version: paid content is visually blurred via CSS, NOT text-removed.
	// The blur package wraps paid sections in class="cms-blurred" with a paygate overlay.
	// We verify the gate/paywall overlay is present (not that the text is absent).
	blurData, _ := os.ReadFile(blurPath)
	blurHTML := string(blurData)
	if !strings.Contains(blurHTML, "cms-blurred") {
		t.Errorf("blur version missing css-blur wrapper:\n%s", blurHTML)
	}
	if !strings.Contains(blurHTML, "cms-paid-gate") {
		t.Errorf("blur version missing paygate CTA overlay:\n%s", blurHTML)
	}

	// Full version must contain the page title and the paid text (no gate).
	fullData, _ := os.ReadFile(fullPath)
	fullHTML := string(fullData)
	if !strings.Contains(fullHTML, "Premium Post") {
		t.Errorf("full version missing page title:\n%s", fullHTML)
	}
	if strings.Contains(fullHTML, "cms-paid-gate") {
		t.Errorf("full version should not have paygate overlay:\n%s", fullHTML)
	}
}

// TestSSGIntegration_PreFetchedTierLevels verifies that tier level lookups use
// the pre-fetched map (not the DB) when preFetched.TierLevels is set.
func TestSSGIntegration_PreFetchedTierLevels(t *testing.T) {
	themeDir := t.TempDir()
	outputDir := t.TempDir()
	contentDir := t.TempDir()

	buildMinimalTheme(t, themeDir)

	pub := time.Now()
	mdPath := writeContentFile(t, contentDir, "tier-post",
		"<!-- paid tier=premium -->\nPaid block.\n<!-- /paid -->\n")

	contents := []ContentRecord{{
		ID:            1,
		Title:         "Tier Post",
		Slug:          "tier-post",
		Type:          "article",
		Status:        "published",
		Visibility:    "public",
		PublishedAt:   &pub,
		UpdatedAt:     pub,
		BlockFilePath: mdPath,
	}}

	pf := &PreFetchedData{
		Contents:   contents,
		TierLevels: map[string]uint{"premium": 2, "basic": 1},
	}

	b := newTestBuilder(t, themeDir, outputDir, contentDir)
	b.tenantID = 1 // enable tier lookup path
	// db is nil — tier lookup MUST use pf.TierLevels, not DB
	buildSite(t, b, contents, pf)

	// Content with paid block → dual output
	fullPath := filepath.Join(outputDir, "protected", "full", "tier-post", "index.html")
	if _, err := os.Stat(fullPath); err != nil {
		t.Errorf("tier-gated content full version missing: %v\n(tier lookup should use PreFetchedData)", err)
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// TestSSGIntegration_BranchBundleSkipped verifies that Hugo-style branch
// bundles (_index.md / index.md used as section/home metadata) are never
// rendered as standalone pages and never appear in list summaries.
func TestSSGIntegration_BranchBundleSkipped(t *testing.T) {
	themeDir := t.TempDir()
	outputDir := t.TempDir()
	contentDir := t.TempDir()

	buildMinimalTheme(t, themeDir)

	pub := time.Now()
	realMD := writeContentFile(t, contentDir, "real-post", "# Real Post\nContent here.\n")
	// Branch bundles: these must NOT produce files under outputDir.
	rootBundleMD := writeContentFile(t, contentDir, "_index", "# Home\nSite intro.\n")
	sectionBundleMD := writeContentFile(t, contentDir, "blog_index", "# Blog Section\n")

	contents := []ContentRecord{
		{
			ID: 1, Title: "Real Post", Slug: "real-post", Type: "article",
			Status: "published", Visibility: "public",
			PublishedAt: &pub, UpdatedAt: pub, BlockFilePath: realMD,
		},
		// Root _index.md — slug="_index"
		{
			ID: 2, Title: "Home Bundle", Slug: "_index", Type: "page",
			Status: "published", Visibility: "public",
			PublishedAt: &pub, UpdatedAt: pub, BlockFilePath: rootBundleMD,
		},
		// Section _index.md — type="section"
		{
			ID: 3, Title: "Blog Bundle", Slug: "blog/_index", Type: "section",
			Status: "published", Visibility: "public",
			PublishedAt: &pub, UpdatedAt: pub, BlockFilePath: sectionBundleMD,
		},
		// Explicit "home" type
		{
			ID: 4, Title: "Home v2 Bundle", Slug: "index", Type: "home",
			Status: "published", Visibility: "public",
			PublishedAt: &pub, UpdatedAt: pub, BlockFilePath: rootBundleMD,
		},
	}

	pf := &PreFetchedData{Contents: contents}
	b := newTestBuilder(t, themeDir, outputDir, contentDir)
	buildSite(t, b, contents, pf)

	// The real article must be rendered.
	if _, err := os.Stat(filepath.Join(outputDir, "real-post", "index.html")); err != nil {
		t.Errorf("real-post/index.html not written: %v", err)
	}

	// Branch bundles must NOT produce standalone pages.
	for _, badSlug := range []string{"_index", "index"} {
		p := filepath.Join(outputDir, badSlug, "index.html")
		if _, err := os.Stat(p); err == nil {
			t.Errorf("branch bundle %q was incorrectly rendered as a standalone page", badSlug)
		}
	}

	// Branch bundles must NOT appear in list summaries.
	indexHTML, err := os.ReadFile(filepath.Join(outputDir, "index.html"))
	if err != nil {
		t.Fatalf("index.html not written: %v", err)
	}
	html := string(indexHTML)
	if !strings.Contains(html, "real-post") {
		t.Errorf("real post missing from list page:\n%s", html)
	}
	// Branch bundle slugs/titles must not appear as article links.
	for _, bundleTitle := range []string{"Home Bundle", "Blog Bundle", "Home v2 Bundle"} {
		if strings.Contains(html, bundleTitle) {
			t.Errorf("branch bundle %q leaked into list page as a post:\n%s", bundleTitle, html)
		}
	}
}
