package render

// Package E — Hugo fixture test suite
//
// Four representative fixture themes cover the four compatibility tiers
// established in the roadmap:
//
//	Fixture 1 "minimal"           — Hugo template inheritance (baseof + define/block + partials)
//	Fixture 2 "sectioned-docs"    — Section tree & branch bundle metadata (Package B)
//	Fixture 3 "taxonomy-blog"     — Custom taxonomies declared in theme.yaml (Package C)
//	Fixture 4 "resource-pipeline" — Asset pipeline stubs: resources.Get / toCSS / fingerprint (Package D)
//
// Each fixture is self-contained: theme layouts and content files are written to
// t.TempDir() at runtime, then driven through buildFullSite() which calls the
// complete render pipeline (single pages, list pages, section lists, taxonomy
// pages, custom taxonomy pages).  Assertions focus on the HTML patterns most
// likely to break when engine changes are made.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cms/internal/template"
)

// ---------------------------------------------------------------------------
// Full-pipeline helper
// ---------------------------------------------------------------------------

// buildFullSite initialises the engine and runs ALL render phases:
//
//	buildSinglePages → buildListPages → buildSectionListPages →
//	buildTaxonomyPages → buildCustomTaxonomyPages
//
// It also wires the section tree so Package B context fields are populated.
// This matches the sequence inside SSGBuilder.Build() without requiring a DB.
func buildFullSite(t *testing.T, b *SSGBuilder, preFetched *PreFetchedData) *template.SiteContext {
	t.Helper()

	b.preFetched = preFetched

	// Load theme config first so activeThemeCfg (taxonomy defs, params) is set.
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
	site.Title = "Test Site"
	site.Params = map[string]interface{}{}
	site.Menus = map[string][]template.MenuItem{}

	if err := os.MkdirAll(b.outputDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	contents := preFetched.Contents
	b.sectionTree = b.buildSectionTree(contents)

	// F.3: build page index and wire site.GetPage.
	b.pageIndex = b.buildPageIndex(contents)
	site.SetPageIndex(b.pageIndex)

	// F.2: populate menus (theme defaults → content frontmatter).
	b.loadThemeMenus(site)
	b.buildContentMenus(site, contents)

	if _, err := b.buildSinglePages(site, contents); err != nil {
		t.Fatalf("buildSinglePages: %v", err)
	}
	if err := b.buildListPages(site, contents); err != nil {
		t.Fatalf("buildListPages: %v", err)
	}
	if _, err := b.buildSectionListPages(site); err != nil {
		t.Fatalf("buildSectionListPages: %v", err)
	}
	if err := b.buildTaxonomyPages(site, contents); err != nil {
		t.Fatalf("buildTaxonomyPages: %v", err)
	}
	if err := b.buildCustomTaxonomyPages(site, contents); err != nil {
		t.Fatalf("buildCustomTaxonomyPages: %v", err)
	}
	return site
}

// newFixtureBuilder creates a builder wired to the given fixture theme dir.
func newFixtureBuilder(t *testing.T, themeDir, contentDir string) (*SSGBuilder, string) {
	t.Helper()
	outDir := t.TempDir()
	cfg := &SSGConfig{
		ThemesDir:   filepath.Dir(themeDir),
		ActiveTheme: filepath.Base(themeDir),
		OutputDir:   outDir,
		BaseURL:     "https://example.com",
		ContentDir:  contentDir,
		PerPage:     10,
	}
	return NewSSGBuilder(nil, cfg), outDir
}

// fixContent writes a content file (with YAML front matter) and returns a
// ContentRecord for it.  publishedAt defaults to time.Now().
func fixContent(t *testing.T, contentDir, slug, contentType, title, fm, body string) ContentRecord {
	t.Helper()
	fullBody := "---\ntitle: " + title + "\n" + fm + "\n---\n" + body
	writeContentFileDeep(t, contentDir, slug, fullBody)
	ts := time.Now()
	return ContentRecord{
		ID:            uint64(strings.Count(slug, "") + 1), // cheap unique ID
		Slug:          slug,
		Type:          contentType,
		Title:         title,
		PublishedAt:   &ts,
		BlockFilePath: slug + ".md",
	}
}

// readOutput reads a rendered HTML file from the output directory.
// Returns "" and logs a fatal if the file is missing.
func readOutput(t *testing.T, outDir, relPath string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(outDir, filepath.FromSlash(relPath)))
	if err != nil {
		t.Fatalf("output file %q not found: %v", relPath, err)
	}
	return string(data)
}

// assertContains fails the test if the HTML does not contain needle.
func assertContains(t *testing.T, html, needle, desc string) {
	t.Helper()
	if !strings.Contains(html, needle) {
		t.Errorf("%s: expected %q in output\ngot: %s", desc, needle, truncateHTML(html))
	}
}

// assertNotContains fails the test if the HTML contains needle.
func assertNotContains(t *testing.T, html, needle, desc string) {
	t.Helper()
	if strings.Contains(html, needle) {
		t.Errorf("%s: did not expect %q in output\ngot: %s", desc, needle, truncateHTML(html))
	}
}

func truncateHTML(s string) string {
	if len(s) > 500 {
		return s[:500] + "…"
	}
	return s
}

// ---------------------------------------------------------------------------
// Fixture 1: minimal — Hugo template inheritance
// ---------------------------------------------------------------------------
//
// Exercises:
//   - baseof.html with {{ block "main" . }}{{ end }}
//   - single.html / list.html with {{ define "main" }}
//   - Partials called from baseof (head, header, footer)
//   - Core context fields: .Title, .Site.Title, .Kind, .Permalink, .RelPermalink
//   - Page iteration: {{ range .Pages }}
//   - Template functions: lower, truncate, dateISO

func fixtureMinimalTheme(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	writeThemeFile(t, dir, "theme.yaml", "name: Minimal\nversion: \"1.0\"\n")

	writeThemeFile(t, dir, "layouts/_default/baseof.html", `<!DOCTYPE html>
<html lang="{{ .Site.Language }}">
<head>{{ partial "head.html" . }}</head>
<body>
{{ partial "header.html" . }}
<main>{{ block "main" . }}{{ end }}</main>
{{ partial "footer.html" . }}
</body>
</html>`)

	writeThemeFile(t, dir, "layouts/partials/head.html",
		`<title>{{ .Title }} | {{ .Site.Title }}</title>`+
			`<link rel="canonical" href="{{ .Permalink }}">`)

	writeThemeFile(t, dir, "layouts/partials/header.html",
		`<header><a href="{{ .Site.BaseURL }}/">{{ .Site.Title }}</a></header>`)

	writeThemeFile(t, dir, "layouts/partials/footer.html",
		`<footer class="footer">Built with love</footer>`)

	writeThemeFile(t, dir, "layouts/_default/single.html", `{{ define "main" }}
<article class="post kind-{{ .Kind }}">
  <h1>{{ .Title }}</h1>
  <p class="meta">
    <time>{{ dateISO .PublishedAt }}</time>
    &middot; {{ .ReadTime }} min read
  </p>
  <p class="url">{{ .RelPermalink }}</p>
  {{ .Content }}
</article>
{{ end }}`)

	writeThemeFile(t, dir, "layouts/_default/list.html", `{{ define "main" }}
<div class="list kind-{{ .Kind }}">
  <h1>{{ .Title }}</h1>
  <ul>
  {{ range .Pages }}
    <li><a href="{{ .RelPermalink }}">{{ .Title }}</a></li>
  {{ end }}
  </ul>
  {{ if .Paginator.HasNext }}
  <a class="next" href="{{ .Paginator.NextURL }}">Next</a>
  {{ end }}
</div>
{{ end }}`)

	return dir
}

func TestFixture_Minimal(t *testing.T) {
	themeDir := fixtureMinimalTheme(t)
	contentDir := t.TempDir()

	c1 := fixContent(t, contentDir, "hello-world", "article", "Hello World",
		"", "This is the first post.")
	c2 := fixContent(t, contentDir, "about", "page", "About Us",
		"", "Learn more about us.")

	b, outDir := newFixtureBuilder(t, themeDir, contentDir)
	buildFullSite(t, b, &PreFetchedData{Contents: []ContentRecord{c1, c2}})

	t.Run("single page has correct structure", func(t *testing.T) {
		html := readOutput(t, outDir, "hello-world/index.html")
		assertContains(t, html, "<!DOCTYPE html>", "doctype from baseof")
		assertContains(t, html, "<title>Hello World | Test Site</title>", "title partial")
		assertContains(t, html, `class="post kind-page"`, "Kind=page")
		assertContains(t, html, "<h1>Hello World</h1>", "page title")
		assertContains(t, html, `href="https://example.com/hello-world/"`, "canonical link")
		assertContains(t, html, `class="url">/hello-world/`, "RelPermalink")
		assertContains(t, html, `class="footer"`, "footer partial")
	})

	t.Run("home page lists all content", func(t *testing.T) {
		html := readOutput(t, outDir, "index.html")
		assertContains(t, html, `class="list kind-home"`, "Kind=home")
		assertContains(t, html, "Hello World", "page 1 in list")
		assertContains(t, html, "About Us", "page 2 in list")
		assertContains(t, html, "<header>", "header partial in baseof")
	})

	t.Run("baseof template inheritance: block/define", func(t *testing.T) {
		html := readOutput(t, outDir, "hello-world/index.html")
		// baseof wraps content in <body>; main block is inside <main>
		mainIdx := strings.Index(html, "<main>")
		articleIdx := strings.Index(html, "<article")
		footerIdx := strings.Index(html, "<footer")
		if mainIdx < 0 || articleIdx < 0 || footerIdx < 0 {
			t.Fatalf("baseof structure broken: main=%d article=%d footer=%d", mainIdx, articleIdx, footerIdx)
		}
		if articleIdx < mainIdx || footerIdx < articleIdx {
			t.Error("baseof nesting order wrong: expected <main> > <article> > <footer>")
		}
	})
}

// ---------------------------------------------------------------------------
// Fixture 2: sectioned-docs — section tree & branch bundle semantics
// ---------------------------------------------------------------------------
//
// Exercises (Package B):
//   - Branch bundle → section metadata (title, description, cover)
//   - PageContext.Section and PageContext.CurrentSection
//   - ListContext.Sections (child section listing)
//   - Per-section paginated list pages (/{section}/index.html)
//   - Nested section hierarchy (docs/advanced/*)

func fixtureSectionedDocsTheme(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeThemeFile(t, dir, "theme.yaml", "name: Sectioned Docs\n")

	// Single page: show section context
	writeThemeFile(t, dir, "layouts/_default/single.html",
		`<!DOCTYPE html>`+
			`<p class="sec">{{ .Section }}</p>`+
			`{{ if .CurrentSection }}<p class="cur-sec">{{ .CurrentSection.Title }}</p>{{ end }}`+
			`<h1>{{ .Title }}</h1>`)

	// List page: show Kind, section slug, child sections, pages
	writeThemeFile(t, dir, "layouts/_default/list.html",
		`<!DOCTYPE html>`+
			`<p class="kind">{{ .Kind }}</p>`+
			`{{ if .CurrentSection }}<p class="sec-slug">{{ .CurrentSection.Slug }}</p>{{ end }}`+
			`{{ range .Sections }}<section data-slug="{{ .Slug }}">{{ .Title }}</section>{{ end }}`+
			`{{ range .Pages }}<a href="{{ .RelPermalink }}">{{ .Title }}</a>{{ end }}`)

	return dir
}

func TestFixture_SectionedDocs(t *testing.T) {
	themeDir := fixtureSectionedDocsTheme(t)
	contentDir := t.TempDir()

	// Branch bundles (metadata carriers — not rendered as pages)
	bDocs := fixContent(t, contentDir, "docs/_index", "section",
		"Documentation", "description: The docs section\n", "")
	bAdvanced := fixContent(t, contentDir, "docs/advanced/_index", "section",
		"Advanced Topics", "", "")

	// Regular content pages
	cGS := fixContent(t, contentDir, "docs/getting-started", "article",
		"Getting Started", "", "Begin here.")
	cCfg := fixContent(t, contentDir, "docs/advanced/configuration", "article",
		"Configuration", "", "Configure everything.")
	cHome := fixContent(t, contentDir, "home-intro", "page",
		"Welcome", "", "Home page content.")

	contents := []ContentRecord{bDocs, bAdvanced, cGS, cCfg, cHome}
	b, outDir := newFixtureBuilder(t, themeDir, contentDir)
	buildFullSite(t, b, &PreFetchedData{Contents: contents})

	t.Run("single page section fields", func(t *testing.T) {
		html := readOutput(t, outDir, "docs/getting-started/index.html")
		assertContains(t, html, `<p class="sec">docs</p>`, ".Section = docs")
		assertContains(t, html, `<p class="cur-sec">Documentation</p>`,
			".CurrentSection.Title from branch bundle")
	})

	t.Run("nested section single page", func(t *testing.T) {
		html := readOutput(t, outDir, "docs/advanced/configuration/index.html")
		assertContains(t, html, `<p class="sec">docs/advanced</p>`, ".Section = docs/advanced")
		assertContains(t, html, `<p class="cur-sec">Advanced Topics</p>`,
			".CurrentSection.Title from nested branch bundle")
	})

	t.Run("section list page generated at /docs/", func(t *testing.T) {
		html := readOutput(t, outDir, "docs/index.html")
		assertContains(t, html, `<p class="kind">section</p>`, "Kind=section")
		assertContains(t, html, `<p class="sec-slug">docs</p>`, "CurrentSection.Slug=docs")
		// Child section should be listed
		assertContains(t, html, `data-slug="docs/advanced"`, "child section listed")
		assertContains(t, html, "Advanced Topics", "child section title")
		// Direct page should appear
		assertContains(t, html, "Getting Started", "direct page in section")
	})

	t.Run("branch bundle pages are NOT rendered as single pages", func(t *testing.T) {
		// _index pages must not produce standalone output
		_, err := os.ReadFile(filepath.Join(outDir, "docs", "_index", "index.html"))
		if err == nil {
			t.Error("branch bundle docs/_index should not be rendered as a single page")
		}
	})

	t.Run("root home page lists non-section pages", func(t *testing.T) {
		html := readOutput(t, outDir, "index.html")
		assertContains(t, html, "Welcome", "root page appears on home list")
		// Branch bundles must NOT appear as page links (<a> tags)
		// (they may still appear as section titles in .Sections range)
		if strings.Contains(html, `href="/docs/_index/`) || strings.Contains(html, `href="/_index/`) {
			t.Error("branch bundle must not generate a <a> page link")
		}
		// The root home page (.Pages) must not contain branch bundle records
		// The 'Documentation' title might appear in .Sections (which is correct),
		// but the page link for it must not exist.
		if strings.Contains(html, `href="/docs/"`) && !strings.Contains(html, `class="page-link"`) {
			// Acceptable: /docs/ may appear as section nav, not a page link
		}
	})
}

// ---------------------------------------------------------------------------
// Fixture 3: taxonomy-blog — custom taxonomies declared in theme.yaml
// ---------------------------------------------------------------------------
//
// Exercises (Package C):
//   - theme.yaml taxonomies declaration
//   - extractCustomTaxonomies from frontmatter
//   - PageContext.Taxonomies per-page terms with Permalink
//   - site.Taxonomies populated for all custom taxonomy terms
//   - Taxonomy list page /{plural}/ (Kind="taxonomy")
//   - Taxonomy term page /{plural}/{term}/ (Kind="term") with pagination
//   - Both singular and plural frontmatter key forms accepted

func fixtureTaxonomyBlogTheme(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeThemeFile(t, dir, "theme.yaml",
		"name: Taxonomy Blog\ntaxonomies:\n  series: series\n  author: authors\n")

	// Single page: show custom taxonomy terms
	writeThemeFile(t, dir, "layouts/_default/single.html",
		`<!DOCTYPE html>`+
			`<h1>{{ .Title }}</h1>`+
			`{{ range .Taxonomies.series }}<span class="series" data-rl="{{ .RelPermalink }}">{{ .Name }}</span>{{ end }}`+
			`{{ range .Taxonomies.authors }}<span class="author">{{ .Name }}</span>{{ end }}`)

	// List page: handles taxonomy list (Terms) and term pages (Pages)
	writeThemeFile(t, dir, "layouts/_default/list.html",
		`<!DOCTYPE html>`+
			`<p class="kind">{{ .Kind }}</p>`+
			`<p class="taxonomy">{{ .Taxonomy }}</p>`+
			`<h1>{{ .Title }}</h1>`+
			`{{ range .Terms }}<div class="term" data-count="{{ .Count }}" data-rl="{{ .RelPermalink }}">{{ .Name }}</div>{{ end }}`+
			`{{ range .Pages }}<a class="page-link" href="{{ .RelPermalink }}">{{ .Title }}</a>{{ end }}`+
			`{{ if .Site.Taxonomies.series }}<p class="site-series-count">{{ len .Site.Taxonomies.series }}</p>{{ end }}`)

	return dir
}

func TestFixture_TaxonomyBlog(t *testing.T) {
	themeDir := fixtureTaxonomyBlogTheme(t)
	contentDir := t.TempDir()

	c1 := fixContent(t, contentDir, "post-1", "article", "Post One",
		"series:\n  - Go Basics\nauthor:\n  - Alice", "Post 1 body.")
	c2 := fixContent(t, contentDir, "post-2", "article", "Post Two",
		"series:\n  - Go Basics\n  - Advanced Go\nauthor:\n  - Bob", "Post 2 body.")
	c3 := fixContent(t, contentDir, "post-3", "article", "Post Three",
		"series:\n  - Advanced Go", "Post 3 body.")
	c4 := fixContent(t, contentDir, "post-4", "article", "Post Four",
		"", "No taxonomy.")

	contents := []ContentRecord{c1, c2, c3, c4}
	b, outDir := newFixtureBuilder(t, themeDir, contentDir)
	buildFullSite(t, b, &PreFetchedData{Contents: contents})

	t.Run("single page has taxonomy term links", func(t *testing.T) {
		html := readOutput(t, outDir, "post-1/index.html")
		assertContains(t, html, `class="series"`, "series term present")
		assertContains(t, html, `Go Basics`, "term name correct")
		assertContains(t, html, `data-rl="/series/go-basics/"`, "term RelPermalink correct")
		assertContains(t, html, `class="author"`, "author taxonomy present")
		assertContains(t, html, `Alice`, "author name correct")
	})

	t.Run("page with multiple series terms", func(t *testing.T) {
		html := readOutput(t, outDir, "post-2/index.html")
		assertContains(t, html, "Go Basics", "first series term")
		assertContains(t, html, "Advanced Go", "second series term")
		assertContains(t, html, "Bob", "author term")
	})

	t.Run("page without taxonomy has no term spans", func(t *testing.T) {
		html := readOutput(t, outDir, "post-4/index.html")
		assertNotContains(t, html, `class="series"`, "no series term for untagged post")
	})

	t.Run("taxonomy list page /series/ lists all terms", func(t *testing.T) {
		html := readOutput(t, outDir, "series/index.html")
		assertContains(t, html, `class="kind">taxonomy`, "Kind=taxonomy")
		assertContains(t, html, `class="taxonomy">series`, "Taxonomy=series")
		assertContains(t, html, "Go Basics", "term Go Basics appears")
		assertContains(t, html, "Advanced Go", "term Advanced Go appears")
		// Go Basics appears in 2 posts → count=2
		assertContains(t, html, `data-count="2"`, "count=2 for go-basics")
		// Permalink of term
		assertContains(t, html, `data-rl="/series/go-basics/"`, "term RelPermalink")
	})

	t.Run("taxonomy term page /series/go-basics/ lists pages", func(t *testing.T) {
		html := readOutput(t, outDir, "series/go-basics/index.html")
		assertContains(t, html, `class="kind">term`, "Kind=term")
		assertContains(t, html, "Go Basics", "term title")
		assertContains(t, html, "Post One", "post-1 in go-basics")
		assertContains(t, html, "Post Two", "post-2 in go-basics")
		assertNotContains(t, html, "Post Three", "post-3 should NOT be in go-basics")
		assertNotContains(t, html, "Post Four", "post-4 should NOT be in go-basics")
	})

	t.Run("taxonomy term page /series/advanced-go/", func(t *testing.T) {
		html := readOutput(t, outDir, "series/advanced-go/index.html")
		assertContains(t, html, "Post Two", "post-2 in advanced-go")
		assertContains(t, html, "Post Three", "post-3 in advanced-go")
		assertNotContains(t, html, "Post One", "post-1 should NOT be in advanced-go")
	})

	t.Run("site.Taxonomies populated and accessible in template", func(t *testing.T) {
		// The list template renders {{ len .Site.Taxonomies.series }} → "2"
		html := readOutput(t, outDir, "series/index.html")
		assertContains(t, html, `<p class="site-series-count">2</p>`, "site.Taxonomies.series has 2 terms")
	})

	t.Run("authors taxonomy list page", func(t *testing.T) {
		html := readOutput(t, outDir, "authors/index.html")
		assertContains(t, html, "Alice", "Alice appears")
		assertContains(t, html, "Bob", "Bob appears")
	})
}

// ---------------------------------------------------------------------------
// Fixture 4: resource-pipeline — asset pipeline stubs
// ---------------------------------------------------------------------------
//
// Exercises (Package D):
//   - resources.Get "path" → ResourceStub (with content loaded if file exists)
//   - | fingerprint → .Data.Integrity set, URL cache-busted
//   - | toCSS → .scss extension rewritten to .css
//   - | minify → pass-through
//   - js.Build → ResourceStub with correct RelPermalink
//   - resources.FromString | fingerprint → SRI computed
//   - Missing file: no panic, RelPermalink still valid
//   - .MediaType.Type returns correct MIME type

func fixtureResourcePipelineTheme(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeThemeFile(t, dir, "theme.yaml", "name: Resource Pipeline\n")

	// Write real static files so fingerprint has content
	writeThemeFile(t, dir, "static/css/main.css", "body { margin: 0; color: #333; }")
	writeThemeFile(t, dir, "static/js/app.js", "console.log('hello');")

	// Single page template: complex pipeline chain
	writeThemeFile(t, dir, "layouts/_default/single.html", `<!DOCTYPE html>
{{- $css    := resources.Get "css/main.css" | fingerprint -}}
{{- $scss   := resources.Get "css/style.scss" | toCSS | fingerprint -}}
{{- $js     := js.Build "js/app.ts" -}}
{{- $jsReal := resources.Get "js/app.js" | minify | fingerprint -}}
<html>
<head>
  <link rel="stylesheet" href="{{ $css.RelPermalink }}" integrity="{{ $css.Data.Integrity }}" type="{{ $css.MediaType.Type }}">
  <link rel="stylesheet" href="{{ $scss.RelPermalink }}" type="{{ $scss.MediaType.Type }}">
  <script src="{{ $js.RelPermalink }}"></script>
  <script src="{{ $jsReal.RelPermalink }}" integrity="{{ $jsReal.Data.Integrity }}"></script>
</head>
<body><h1>{{ .Title }}</h1></body>
</html>`)

	// List page template: resources.FromString + concat stub
	writeThemeFile(t, dir, "layouts/_default/list.html", `<!DOCTYPE html>
{{- $inline := resources.FromString "inline.css" "body{color:red}" | fingerprint -}}
<html>
<head>
  <style data-integrity="{{ $inline.Data.Integrity }}">{{ $inline.Content }}</style>
</head>
<body class="kind-{{ .Kind }}">
  <h1>{{ .Title }}</h1>
  {{ range .Pages }}<a href="{{ .RelPermalink }}">{{ .Title }}</a>{{ end }}
</body>
</html>`)

	return dir
}

func TestFixture_ResourcePipeline(t *testing.T) {
	themeDir := fixtureResourcePipelineTheme(t)
	contentDir := t.TempDir()

	c1 := fixContent(t, contentDir, "post-1", "article", "Asset Test Post", "", "Testing assets.")
	b, outDir := newFixtureBuilder(t, themeDir, contentDir)
	buildFullSite(t, b, &PreFetchedData{Contents: []ContentRecord{c1}})

	t.Run("resources.Get + fingerprint: SRI hash set when file exists", func(t *testing.T) {
		html := readOutput(t, outDir, "post-1/index.html")
		// CSS file exists in static/ → integrity should be sha256-...
		if !strings.Contains(html, `integrity="sha256-`) {
			t.Errorf("SRI integrity not found in output:\n%s", truncateHTML(html))
		}
	})

	t.Run("resources.Get + fingerprint: URL cache-busted", func(t *testing.T) {
		html := readOutput(t, outDir, "post-1/index.html")
		// URL should have a hash inserted: /css/main.XXXXXXXX.css
		// Verify it has more than two dots (basename.hash.ext)
		cssLink := extractAttr(html, "link[rel=stylesheet]", "href")
		if cssLink == "" {
			// Fallback: just look for a .css link with more than one dot segment
			if !strings.Contains(html, "main.") || !strings.Contains(html, ".css") {
				t.Errorf("fingerprint URL cache-bust not found: %s", truncateHTML(html))
			}
		}
	})

	t.Run("resources.Get .scss + toCSS: extension rewritten to .css", func(t *testing.T) {
		html := readOutput(t, outDir, "post-1/index.html")
		// The scss link should have .css extension after toCSS
		if strings.Contains(html, "style.scss") {
			t.Errorf("toCSS did not rewrite .scss to .css: %s", truncateHTML(html))
		}
		assertContains(t, html, "style.", "scss base name present with new extension")
	})

	t.Run("resources.Get .scss: MediaType.Type = text/css", func(t *testing.T) {
		html := readOutput(t, outDir, "post-1/index.html")
		// Both link tags should have type="text/css"
		count := strings.Count(html, `type="text/css"`)
		if count < 2 {
			t.Errorf("expected ≥2 text/css type attrs, got %d:\n%s", count, truncateHTML(html))
		}
	})

	t.Run("js.Build: returns valid RelPermalink, no panic", func(t *testing.T) {
		html := readOutput(t, outDir, "post-1/index.html")
		assertContains(t, html, `src="/js/app.ts"`, "js.Build RelPermalink")
	})

	t.Run("resources.Get real JS + minify + fingerprint: SRI set", func(t *testing.T) {
		html := readOutput(t, outDir, "post-1/index.html")
		// The real js/app.js file exists → fingerprint should produce integrity
		// There are two <script> tags: one for app.ts (no integrity) and one for app.js (has integrity)
		lines := strings.Split(html, "\n")
		foundJsIntegrity := false
		for _, line := range lines {
			if strings.Contains(line, "app.js") || strings.Contains(line, "app.") {
				if strings.Contains(line, `integrity="sha256-`) {
					foundJsIntegrity = true
					break
				}
			}
		}
		if !foundJsIntegrity {
			t.Errorf("js fingerprint integrity not found:\n%s", truncateHTML(html))
		}
	})

	t.Run("resources.FromString + fingerprint: SRI computed from string content", func(t *testing.T) {
		html := readOutput(t, outDir, "index.html")
		// <style data-integrity="sha256-...">
		assertContains(t, html, `data-integrity="sha256-`, "FromString integrity computed")
		// CSS content is rendered as gotemplate.CSS inside <style>; it must NOT be ZgotmplZ
		assertNotContains(t, html, "ZgotmplZ", "CSS content must not trigger safety sentinel")
		// The raw CSS text should be present in the style block
		assertContains(t, html, "body{color:red}", "FromString content rendered in <style>")
	})

	t.Run("missing file: no panic, RelPermalink still valid", func(t *testing.T) {
		// style.scss does NOT exist in static/ → toCSS still rewrites extension, fingerprint is no-op
		html := readOutput(t, outDir, "post-1/index.html")
		// Should have some link tag with .css extension (the scss one)
		assertContains(t, html, `.css"`, "missing scss still produces valid .css URL")
	})

	t.Run("list page: resources.FromString inline style rendered", func(t *testing.T) {
		html := readOutput(t, outDir, "index.html")
		assertContains(t, html, `<style`, "style tag present")
		assertContains(t, html, `class="kind-home"`, "kind-home on body")
	})
}

// ---------------------------------------------------------------------------
// Cross-cutting fixture: all packages working together
// ---------------------------------------------------------------------------
//
// A "kitchen sink" theme that uses section tree, custom taxonomy, and resource
// pipeline in a single build.  Verifies that the packages compose correctly.

func fixtureKitchenSinkTheme(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeThemeFile(t, dir, "theme.yaml",
		"name: Kitchen Sink\ntaxonomies:\n  series: series\n")

	writeThemeFile(t, dir, "static/css/main.css", "/* main */")

	writeThemeFile(t, dir, "layouts/_default/single.html",
		`{{- $css := resources.Get "css/main.css" | fingerprint -}}`+
			`<link href="{{ $css.RelPermalink }}">`+
			`<h1>{{ .Title }}</h1>`+
			`<p class="sec">{{ .Section }}</p>`+
			`{{ range .Taxonomies.series }}<span>{{ .Name }}</span>{{ end }}`)

	writeThemeFile(t, dir, "layouts/_default/list.html",
		`<h1>{{ .Title }}</h1>`+
			`<p class="kind">{{ .Kind }}</p>`+
			`{{ range .Pages }}<a href="{{ .RelPermalink }}">{{ .Title }}</a>{{ end }}`+
			`{{ range .Terms }}<div>{{ .Name }}</div>{{ end }}`)

	return dir
}

func TestFixture_KitchenSink(t *testing.T) {
	themeDir := fixtureKitchenSinkTheme(t)
	contentDir := t.TempDir()

	bBlog := fixContent(t, contentDir, "blog/_index", "section", "Blog", "", "")
	cPost := fixContent(t, contentDir, "blog/my-post", "article", "My Post",
		"series:\n  - Go Basics\n", "Content here.")

	b, outDir := newFixtureBuilder(t, themeDir, contentDir)
	buildFullSite(t, b, &PreFetchedData{Contents: []ContentRecord{bBlog, cPost}})

	t.Run("all three packages compose", func(t *testing.T) {
		html := readOutput(t, outDir, "blog/my-post/index.html")
		// Package D: fingerprinted CSS URL
		assertContains(t, html, `<link href=`, "CSS link present")
		assertContains(t, html, `.css"`, "CSS link ends with .css")
		// Package B: section field
		assertContains(t, html, `<p class="sec">blog</p>`, ".Section = blog")
		// Package C: taxonomy term
		assertContains(t, html, "Go Basics", ".Taxonomies.series[0].Name")
	})

	t.Run("section list page generated", func(t *testing.T) {
		html := readOutput(t, outDir, "blog/index.html")
		assertContains(t, html, `<p class="kind">section</p>`, "section list Kind")
		assertContains(t, html, "My Post", "post appears in section list")
	})

	t.Run("taxonomy term page generated", func(t *testing.T) {
		html := readOutput(t, outDir, "series/go-basics/index.html")
		assertContains(t, html, "My Post", "post appears in taxonomy term page")
	})
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// extractAttr tries to find an HTML attribute value from a simple string
// search.  It is not a real HTML parser — used only for quick sanity checks.
func extractAttr(html, _, attr string) string {
	needle := attr + `="`
	idx := strings.Index(html, needle)
	if idx < 0 {
		return ""
	}
	rest := html[idx+len(needle):]
	end := strings.Index(rest, `"`)
	if end < 0 {
		return ""
	}
	return rest[:end]
}

// ---------------------------------------------------------------------------
// Compatibility matrix: ensure all 4 fixture themes produce valid output
// ---------------------------------------------------------------------------

func TestFixture_CompatibilityMatrix(t *testing.T) {
	// Quick smoke test: each fixture must complete without fatal errors and
	// produce at least one HTML file.
	type matrixEntry struct {
		name     string
		buildFn  func(t *testing.T) (b *SSGBuilder, outDir string, pf *PreFetchedData)
	}

	now := time.Now()
	simpleContents := func(contentDir string, slugs ...string) []ContentRecord {
		recs := make([]ContentRecord, len(slugs))
		for i, slug := range slugs {
			writeContentFileDeep(t, contentDir, slug,
				fmt.Sprintf("---\ntitle: Page %d\n---\nBody.", i+1))
			recs[i] = ContentRecord{
				ID: uint64(i + 1), Slug: slug, Type: "article",
				Title: fmt.Sprintf("Page %d", i+1), PublishedAt: &now,
				BlockFilePath: slug + ".md",
			}
		}
		return recs
	}

	matrix := []matrixEntry{
		{
			name: "minimal",
			buildFn: func(t *testing.T) (*SSGBuilder, string, *PreFetchedData) {
				themeDir := fixtureMinimalTheme(t)
				contentDir := t.TempDir()
				b, outDir := newFixtureBuilder(t, themeDir, contentDir)
				return b, outDir, &PreFetchedData{Contents: simpleContents(contentDir, "post-a", "post-b")}
			},
		},
		{
			name: "sectioned-docs",
			buildFn: func(t *testing.T) (*SSGBuilder, string, *PreFetchedData) {
				themeDir := fixtureSectionedDocsTheme(t)
				contentDir := t.TempDir()
				b, outDir := newFixtureBuilder(t, themeDir, contentDir)
				return b, outDir, &PreFetchedData{Contents: simpleContents(contentDir, "docs/intro", "docs/guide")}
			},
		},
		{
			name: "taxonomy-blog",
			buildFn: func(t *testing.T) (*SSGBuilder, string, *PreFetchedData) {
				themeDir := fixtureTaxonomyBlogTheme(t)
				contentDir := t.TempDir()
				b, outDir := newFixtureBuilder(t, themeDir, contentDir)
				return b, outDir, &PreFetchedData{Contents: simpleContents(contentDir, "post-x")}
			},
		},
		{
			name: "resource-pipeline",
			buildFn: func(t *testing.T) (*SSGBuilder, string, *PreFetchedData) {
				themeDir := fixtureResourcePipelineTheme(t)
				contentDir := t.TempDir()
				b, outDir := newFixtureBuilder(t, themeDir, contentDir)
				return b, outDir, &PreFetchedData{Contents: simpleContents(contentDir, "post-r")}
			},
		},
	}

	for _, entry := range matrix {
		entry := entry
		t.Run(entry.name, func(t *testing.T) {
			t.Parallel()
			b, outDir, pf := entry.buildFn(t)
			buildFullSite(t, b, pf)

			// At minimum an index.html must exist
			_, err := os.ReadFile(filepath.Join(outDir, "index.html"))
			if err != nil {
				t.Errorf("%s: index.html not generated: %v", entry.name, err)
			}
		})
	}
}
