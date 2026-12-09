package template

// Package D tests — resource pipeline stubs
//
// Covers:
//   - resourceMediaTypeFor: extension → MIME type
//   - makeResourceStub: path → ResourceStub with correct fields
//   - makeResourceStub: loads content from theme static/ when file exists
//   - funcFingerprint: SRI hash + URL cache-bust when content is present
//   - funcFingerprint: no-op when content is empty
//   - funcFingerprint: pipe-last argument order
//   - funcToCSS: .scss/.sass → .css extension rewrite
//   - funcMinify: pass-through
//   - resources.Get: returns stub with correct fields
//   - resources.GetMatch: returns stub
//   - resources.FromString: content available, fingerprint works
//   - resources.Concat: combines content
//   - js.Build: returns stub
//   - Template integration: {{ $r := resources.Get … | toCSS | fingerprint }}

import (
	"fmt"
	gotemplate "html/template"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ── Unit: resourceMediaTypeFor ───────────────────────────────────────────────

func TestResourceMediaTypeFor(t *testing.T) {
	cases := []struct {
		name     string
		wantType string
		wantMain string
		wantSub  string
	}{
		{"css/main.css", "text/css", "text", "css"},
		{"css/main.scss", "text/css", "text", "css"},
		{"js/app.js", "application/javascript", "application", "javascript"},
		{"js/app.ts", "application/javascript", "application", "javascript"},
		{"img/logo.svg", "image/svg+xml", "image", "svg+xml"},
		{"img/photo.jpg", "image/jpeg", "image", "jpeg"},
		{"fonts/font.woff2", "font/woff2", "font", "woff2"},
		{"data/feed.json", "application/json", "application", "json"},
		{"file.unknown", "application/octet-stream", "application", "octet-stream"},
	}
	for _, tc := range cases {
		mt := resourceMediaTypeFor(tc.name)
		if mt.Type != tc.wantType {
			t.Errorf("%s: Type = %q, want %q", tc.name, mt.Type, tc.wantType)
		}
		if mt.MainType != tc.wantMain {
			t.Errorf("%s: MainType = %q, want %q", tc.name, mt.MainType, tc.wantMain)
		}
		if mt.SubType != tc.wantSub {
			t.Errorf("%s: SubType = %q, want %q", tc.name, mt.SubType, tc.wantSub)
		}
	}
}

// ── Unit: makeResourceStub ───────────────────────────────────────────────────

func TestMakeResourceStub_Fields(t *testing.T) {
	eng := NewGoEngine()
	eng.SetBaseURL("https://example.com")

	stub := eng.makeResourceStub("css/main.css")

	if stub.Name != "css/main.css" {
		t.Errorf("Name = %q", stub.Name)
	}
	if stub.RelPermalink != "/css/main.css" {
		t.Errorf("RelPermalink = %q", stub.RelPermalink)
	}
	if stub.Permalink != "https://example.com/css/main.css" {
		t.Errorf("Permalink = %q", stub.Permalink)
	}
	if stub.MediaType.Type != "text/css" {
		t.Errorf("MediaType.Type = %q", stub.MediaType.Type)
	}
	if stub.Title != "main.css" {
		t.Errorf("Title = %q", stub.Title)
	}
}

func TestMakeResourceStub_LoadsFileFromStatic(t *testing.T) {
	eng := NewGoEngine()
	themeDir := t.TempDir()
	eng.themePath = themeDir

	// Write a real CSS file into the theme static dir.
	cssContent := "body { color: red; }"
	p := filepath.Join(themeDir, "static", "css", "main.css")
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	_ = os.WriteFile(p, []byte(cssContent), 0o644)

	stub := eng.makeResourceStub("css/main.css")
	// CSS content should be wrapped in gotemplate.CSS for safe rendering in <style>
	switch c := stub.Content.(type) {
	case gotemplate.CSS:
		if string(c) != cssContent {
			t.Errorf("CSS content = %q, want %q", c, cssContent)
		}
	default:
		t.Errorf("CSS resource Content should be gotemplate.CSS, got %T", stub.Content)
	}
	if len(stub.rawContent) == 0 {
		t.Error("rawContent should be populated")
	}
}

func TestMakeResourceStub_NoFileGraceful(t *testing.T) {
	eng := NewGoEngine()
	// theme path not set → no file loading, no panic
	stub := eng.makeResourceStub("css/missing.css")
	if stub.RelPermalink != "/css/missing.css" {
		t.Errorf("RelPermalink = %q", stub.RelPermalink)
	}
	if stub.Data.Integrity != "" {
		t.Error("Integrity should be empty when file not found")
	}
}

// ── Unit: funcFingerprint ────────────────────────────────────────────────────

func TestFuncFingerprint_WithContent(t *testing.T) {
	eng := NewGoEngine()
	stub := eng.makeResourceStub("css/main.css")
	stub.rawContent = []byte("body { color: red; }")

	result, err := funcFingerprint(stub)
	if err != nil {
		t.Fatal(err)
	}
	if result.Data.Integrity == "" {
		t.Error("Integrity should be set when rawContent is present")
	}
	if !strings.HasPrefix(result.Data.Integrity, "sha256-") {
		t.Errorf("Integrity prefix = %q, want sha256-", result.Data.Integrity)
	}
	// URL should include a cache-bust fragment
	if !strings.Contains(result.RelPermalink, ".") {
		t.Errorf("RelPermalink should contain a hash fragment: %q", result.RelPermalink)
	}
	if !strings.HasSuffix(result.RelPermalink, ".css") {
		t.Errorf("RelPermalink should keep .css extension: %q", result.RelPermalink)
	}
}

func TestFuncFingerprint_NoContent(t *testing.T) {
	eng := NewGoEngine()
	stub := eng.makeResourceStub("css/missing.css")
	// rawContent is empty

	result, err := funcFingerprint(stub)
	if err != nil {
		t.Fatal(err)
	}
	if result.Data.Integrity != "" {
		t.Errorf("Integrity should be empty without content, got %q", result.Data.Integrity)
	}
	if result.RelPermalink != "/css/missing.css" {
		t.Errorf("RelPermalink should not change without content: %q", result.RelPermalink)
	}
}

func TestFuncFingerprint_PipeLastArgOrder(t *testing.T) {
	// Simulate {{ $r | fingerprint "sha256" }} → fingerprint("sha256", $r)
	eng := NewGoEngine()
	stub := eng.makeResourceStub("app.js")
	stub.rawContent = []byte("console.log('hi')")

	result, err := funcFingerprint("sha256", stub)
	if err != nil {
		t.Fatal(err)
	}
	if result.Data.Integrity == "" {
		t.Error("should compute integrity even when algo string appears before stub")
	}
}

func TestFuncFingerprint_NoResourceArg(t *testing.T) {
	// Graceful: no ResourceStub in args → return empty stub, no panic
	result, err := funcFingerprint("sha256")
	if err != nil {
		t.Fatal(err)
	}
	if result.RelPermalink != "" {
		t.Errorf("empty stub expected, got %+v", result)
	}
}

// ── Unit: funcToCSS ──────────────────────────────────────────────────────────

func TestFuncToCSS_RewritesScssExtension(t *testing.T) {
	eng := NewGoEngine()
	stub := eng.makeResourceStub("css/main.scss")
	stub.Permalink = "https://example.com/css/main.scss"

	result, err := funcToCSS(stub)
	if err != nil {
		t.Fatal(err)
	}
	if result.RelPermalink != "/css/main.css" {
		t.Errorf("RelPermalink = %q, want /css/main.css", result.RelPermalink)
	}
	if result.Permalink != "https://example.com/css/main.css" {
		t.Errorf("Permalink = %q", result.Permalink)
	}
	if result.MediaType.Type != "text/css" {
		t.Errorf("MediaType.Type = %q", result.MediaType.Type)
	}
}

func TestFuncToCSS_PassthroughForCSS(t *testing.T) {
	eng := NewGoEngine()
	stub := eng.makeResourceStub("css/already.css")

	result, err := funcToCSS(stub)
	if err != nil {
		t.Fatal(err)
	}
	if result.RelPermalink != stub.RelPermalink {
		t.Errorf("RelPermalink changed for .css file: %q", result.RelPermalink)
	}
}

// ── Unit: funcMinify ─────────────────────────────────────────────────────────

func TestFuncMinify_Passthrough(t *testing.T) {
	eng := NewGoEngine()
	stub := eng.makeResourceStub("app.js")
	stub.rawContent = []byte("original content")

	result, err := funcMinify(stub)
	if err != nil {
		t.Fatal(err)
	}
	if result.RelPermalink != stub.RelPermalink {
		t.Error("minify should not change RelPermalink")
	}
	if string(result.rawContent) != "original content" {
		t.Error("minify should not modify content")
	}
}

// ── Unit: resourcesFuncs namespace ──────────────────────────────────────────

func TestResourcesFuncs_Get(t *testing.T) {
	eng := NewGoEngine()
	ns := &resourcesFuncs{engine: eng}

	stub, err := ns.Get("css/main.css")
	if err != nil {
		t.Fatal(err)
	}
	if stub.RelPermalink != "/css/main.css" {
		t.Errorf("RelPermalink = %q", stub.RelPermalink)
	}
}

func TestResourcesFuncs_FromString(t *testing.T) {
	eng := NewGoEngine()
	ns := &resourcesFuncs{engine: eng}

	stub, err := ns.FromString("inline.css", "body{color:red}")
	if err != nil {
		t.Fatal(err)
	}
	// CSS content should be gotemplate.CSS so it renders safely in <style> tags.
	css, ok := stub.Content.(gotemplate.CSS)
	if !ok {
		t.Fatalf("CSS FromString Content should be gotemplate.CSS, got %T", stub.Content)
	}
	if string(css) != "body{color:red}" {
		t.Errorf("Content = %q", css)
	}
	// Fingerprint should work since rawContent is set
	fp, _ := funcFingerprint(stub)
	if fp.Data.Integrity == "" {
		t.Error("fingerprint should work on FromString resource")
	}
}

func TestResourcesFuncs_Concat(t *testing.T) {
	eng := NewGoEngine()
	ns := &resourcesFuncs{engine: eng}

	r1, _ := ns.FromString("part1.css", "body{")
	r2, _ := ns.FromString("part2.css", "color:red}")
	combined, err := ns.Concat("combined.css", r1, r2)
	if err != nil {
		t.Fatal(err)
	}
	concatStr := fmt.Sprint(combined.Content)
	if !strings.Contains(concatStr, "body{") {
		t.Errorf("concat content missing part1: %q", combined.Content)
	}
	if !strings.Contains(concatStr, "color:red}") {
		t.Errorf("concat content missing part2: %q", combined.Content)
	}
}

func TestJsFuncs_Build(t *testing.T) {
	eng := NewGoEngine()
	ns := &jsFuncs{engine: eng}

	stub, err := ns.Build("js/app.ts")
	if err != nil {
		t.Fatal(err)
	}
	if stub.RelPermalink != "/js/app.ts" {
		t.Errorf("RelPermalink = %q", stub.RelPermalink)
	}
	if stub.MediaType.Type != "application/javascript" {
		t.Errorf("MediaType.Type = %q", stub.MediaType.Type)
	}
}

// ── Integration: template rendering ─────────────────────────────────────────

func TestResourcesInTemplate_BasicChain(t *testing.T) {
	// Simulates a common Hugo theme pattern:
	//   {{ $css := resources.Get "css/main.css" | fingerprint }}
	//   <link href="{{ $css.RelPermalink }}" integrity="{{ $css.Data.Integrity }}">
	themeDir := t.TempDir()

	// Write real CSS so fingerprint has content to hash.
	cssPath := filepath.Join(themeDir, "static", "css", "main.css")
	_ = os.MkdirAll(filepath.Dir(cssPath), 0o755)
	_ = os.WriteFile(cssPath, []byte("body{margin:0}"), 0o644)

	writeTestThemeFile(t, themeDir, "layouts/_default/single.html",
		`{{- $css := resources.Get "css/main.css" | fingerprint -}}`+
			`{{ $css.RelPermalink }}|{{ $css.Data.Integrity }}|{{ $css.MediaType.Type }}`)

	eng := NewGoEngine()
	eng.SetBaseURL("https://example.com")
	if err := eng.LoadTheme(themeDir); err != nil {
		t.Fatalf("LoadTheme: %v", err)
	}

	out, err := eng.Render("_default/single.html", map[string]interface{}{})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}

	parts := strings.SplitN(strings.TrimSpace(out), "|", 3)
	if len(parts) != 3 {
		t.Fatalf("unexpected output: %q", out)
	}
	relPermalink, integrity, mediaType := parts[0], parts[1], parts[2]

	if !strings.HasSuffix(relPermalink, ".css") {
		t.Errorf("RelPermalink should end in .css: %q", relPermalink)
	}
	if !strings.HasPrefix(integrity, "sha256-") {
		t.Errorf("Integrity should start with sha256-: %q", integrity)
	}
	if mediaType != "text/css" {
		t.Errorf("MediaType.Type = %q, want text/css", mediaType)
	}
}

func TestResourcesInTemplate_ScssChain(t *testing.T) {
	// Simulates: {{ $css := resources.Get "css/main.scss" | toCSS | fingerprint }}
	themeDir := t.TempDir()

	writeTestThemeFile(t, themeDir, "layouts/_default/single.html",
		`{{- $css := resources.Get "css/main.scss" | toCSS | fingerprint -}}`+
			`{{ $css.RelPermalink }}|{{ $css.MediaType.Type }}`)

	eng := NewGoEngine()
	if err := eng.LoadTheme(themeDir); err != nil {
		t.Fatalf("LoadTheme: %v", err)
	}

	out, err := eng.Render("_default/single.html", map[string]interface{}{})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}

	parts := strings.SplitN(strings.TrimSpace(out), "|", 2)
	if len(parts) != 2 {
		t.Fatalf("unexpected output: %q", out)
	}
	if !strings.HasSuffix(parts[0], ".css") {
		t.Errorf("toCSS should rewrite .scss to .css: %q", parts[0])
	}
	if parts[1] != "text/css" {
		t.Errorf("MediaType.Type = %q", parts[1])
	}
}

func TestResourcesInTemplate_JsBuild(t *testing.T) {
	themeDir := t.TempDir()
	writeTestThemeFile(t, themeDir, "layouts/_default/single.html",
		`{{- $js := js.Build "js/app.ts" -}}{{ $js.RelPermalink }}`)

	eng := NewGoEngine()
	if err := eng.LoadTheme(themeDir); err != nil {
		t.Fatalf("LoadTheme: %v", err)
	}

	out, err := eng.Render("_default/single.html", map[string]interface{}{})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if strings.TrimSpace(out) != "/js/app.ts" {
		t.Errorf("unexpected output: %q", out)
	}
}

func TestResourcesInTemplate_GetMatchPassthrough(t *testing.T) {
	themeDir := t.TempDir()
	writeTestThemeFile(t, themeDir, "layouts/_default/single.html",
		`{{- $r := resources.GetMatch "css/*.css" -}}{{ $r.RelPermalink }}`)

	eng := NewGoEngine()
	if err := eng.LoadTheme(themeDir); err != nil {
		t.Fatalf("LoadTheme: %v", err)
	}

	_, err := eng.Render("_default/single.html", map[string]interface{}{})
	if err != nil {
		t.Errorf("GetMatch should not error: %v", err)
	}
}

func TestResourcesInTemplate_FromString(t *testing.T) {
	themeDir := t.TempDir()
	writeTestThemeFile(t, themeDir, "layouts/_default/single.html",
		`{{- $r := resources.FromString "inline.css" "body{color:red}" | fingerprint -}}`+
			`{{ $r.Data.Integrity }}`)

	eng := NewGoEngine()
	if err := eng.LoadTheme(themeDir); err != nil {
		t.Fatalf("LoadTheme: %v", err)
	}

	out, err := eng.Render("_default/single.html", map[string]interface{}{})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !strings.Contains(out, "sha256-") {
		t.Errorf("integrity not set for FromString: %q", out)
	}
}

func TestResourcesInTemplate_NoFile_NoPanic(t *testing.T) {
	// Regression: resources.Get for a missing file must not panic.
	themeDir := t.TempDir()
	writeTestThemeFile(t, themeDir, "layouts/_default/single.html",
		`{{- $r := resources.Get "css/missing.css" | fingerprint -}}`+
			`{{ $r.RelPermalink }}`)

	eng := NewGoEngine()
	if err := eng.LoadTheme(themeDir); err != nil {
		t.Fatalf("LoadTheme: %v", err)
	}

	out, err := eng.Render("_default/single.html", map[string]interface{}{})
	if err != nil {
		t.Fatalf("should not error on missing file: %v", err)
	}
	if !strings.Contains(out, "/css/missing.css") {
		t.Errorf("RelPermalink should fall back to path: %q", out)
	}
}

func TestResourcesInTemplate_Minify(t *testing.T) {
	themeDir := t.TempDir()
	writeTestThemeFile(t, themeDir, "layouts/_default/single.html",
		`{{- $r := resources.Get "app.js" | minify -}}{{ $r.RelPermalink }}`)

	eng := NewGoEngine()
	if err := eng.LoadTheme(themeDir); err != nil {
		t.Fatalf("LoadTheme: %v", err)
	}
	out, err := eng.Render("_default/single.html", map[string]interface{}{})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if strings.TrimSpace(out) != "/app.js" {
		t.Errorf("minify passthrough: %q", out)
	}
}

// ── Helper ───────────────────────────────────────────────────────────────────

// writeTestThemeFile writes a file under themeDir (creating parent dirs).
// Named differently from the one in go_engine_funcs_test.go to avoid conflict.
func writeTestThemeFile(t *testing.T, base, rel, content string) {
	t.Helper()
	p := filepath.Join(base, filepath.FromSlash(rel))
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("writeTestThemeFile %s: %v", rel, err)
	}
}
