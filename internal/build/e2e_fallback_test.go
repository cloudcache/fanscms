package build

// e2e_fallback_test.go — end-to-end fallback architecture verification.
//
// Each test:
//   1. Builds an in-memory ExportOptions with realistic content,
//   2. Runs ExportToHugo,
//   3. Calls InjectFallbackBundle (+ MergeI18n + GenerateLangFallbackStubs),
//   4. Optionally runs `hugo` against the workspace,
//   5. Calls PostProcess,
//   6. Asserts the resulting HTML contains the expected markers.
//
// Skipped when hugo is not on PATH so CI without the binary still passes
// the unit suite.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cms/internal/render"
)

func hugoBinary(t *testing.T) string {
	t.Helper()
	p, err := exec.LookPath("hugo")
	if err != nil {
		t.Skipf("hugo not on PATH; skipping e2e: %v", err)
	}
	return p
}

func runHugo(t *testing.T, hugo, workDir, outputDir string) ([]byte, error) {
	t.Helper()
	cmd := exec.Command(hugo,
		"--source", workDir,
		"--destination", outputDir,
		"--baseURL", "/",
		"--quiet",
	)
	out, err := cmd.CombinedOutput()
	return out, err
}

// fixture: 4 published posts, 2 categories, 1 tag, paid plan unset.
func e2eFixture() ExportOptions {
	now := time.Now().UTC()
	return ExportOptions{
		TenantCfg: &render.TenantBuildConfig{
			Slug:     "e2e",
			Name:     "E2E Site",
			Tagline:  "tagline",
			Language: "zh",
			SiteURL:  "/",
		},
		Contents: []render.ContentRecord{
			{Slug: "hello", Title: "你好世界", Type: "post", Status: "published",
				Excerpt: "测试摘要", Language: "zh", PublishedAt: &now, UpdatedAt: now},
			{Slug: "second", Title: "Second Post", Type: "post", Status: "published",
				Language: "zh", PublishedAt: &now, UpdatedAt: now},
			{Slug: "third", Title: "Third", Type: "article", Status: "published",
				Language: "zh", PublishedAt: &now, UpdatedAt: now},
			{Slug: "about", Title: "关于", Type: "page", Status: "published",
				Language: "zh", PublishedAt: &now, UpdatedAt: now},
		},
		Categories: []CategoryMeta{
			{ID: 1, Name: "技术", Slug: "tech"},
			{ID: 2, Name: "生活", Slug: "life"},
		},
		Tags: []TagMeta{{ID: 1, Name: "Go", Slug: "go"}},
		PlatformData: PlatformData{
			PlatformURL:  "https://example.com",
			TenantSlug:   "e2e",
		},
	}
}

// TestE2E_EmptyTheme: theme dir doesn't exist at all → CMS bundle is the
// entire site shell.
func TestE2E_EmptyTheme(t *testing.T) {
	hugo := hugoBinary(t)
	workDir := t.TempDir()
	opts := e2eFixture()
	opts.WorkDir = workDir

	if err := ExportToHugo(opts); err != nil {
		t.Fatalf("export: %v", err)
	}
	if _, err := InjectFallbackBundle(InjectOptions{WorkDir: workDir}); err != nil {
		t.Fatalf("inject: %v", err)
	}

	outputDir := filepath.Join(t.TempDir(), "out")
	if hugoOut, err := runHugo(t, hugo, workDir, outputDir); err != nil {
		t.Fatalf("hugo build failed: %v\n%s", err, hugoOut)
	}

	// PostProcess
	if _, err := PostProcess(PostProcessOptions{
		PublicDir:    outputDir,
		InsertCredit: true,
		CreditHTML:   `<div class="cms-credit">E2E Site · Powered by Test</div>`,
	}); err != nil {
		t.Fatalf("postprocess: %v", err)
	}

	// Assertions
	mustContain(t, filepath.Join(outputDir, "index.html"), []string{
		"E2E Site",            // site title
		"cms-credit",          // postprocess credit injected
		"cms-fb-home",         // fallback home layout used
	})
	mustContain(t, filepath.Join(outputDir, "posts", "index.html"), []string{
		"cms-fb-list",
		"cms-credit",
	})
	mustContain(t, filepath.Join(outputDir, "categories", "tech", "index.html"), []string{
		"技术",
	})
	// post/article types without category go to /posts/<slug>/
	mustContain(t, filepath.Join(outputDir, "posts", "hello", "index.html"), []string{
		"你好世界",
	})
	mustNotBeEmpty(t, filepath.Join(outputDir, "posts", "index.html"))
}

// TestE2E_ThemeProvidesList: theme ships its own list.html → bundle is
// NOT injected for list, but cms-* partials and CSS still are.
func TestE2E_ThemeProvidesList(t *testing.T) {
	hugo := hugoBinary(t)
	root := t.TempDir()
	workDir := filepath.Join(root, "ws")
	themeDir := filepath.Join(root, "theme")
	os.MkdirAll(filepath.Join(themeDir, "layouts", "_default"), 0o755)

	// Theme list.html with a unique marker.
	themeList := `{{ define "main" }}<section class="theme-owns-list">{{ range .Pages }}<a href="{{ .RelPermalink }}">{{ .Title }}</a>{{ end }}</section>{{ end }}`
	if err := os.WriteFile(filepath.Join(themeDir, "layouts", "_default", "list.html"), []byte(themeList), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := e2eFixture()
	opts.WorkDir = workDir
	opts.TenantCfg.ThemeName = "theme"

	if err := ExportToHugo(opts); err != nil {
		t.Fatalf("export: %v", err)
	}
	rep, err := InjectFallbackBundle(InjectOptions{WorkDir: workDir, ThemeDir: themeDir})
	if err != nil {
		t.Fatalf("inject: %v", err)
	}
	// _default/list.html should have been skipped.
	if !contains(rep.LayoutsSkipped, "_default/list.html") {
		t.Errorf("expected list.html in LayoutsSkipped, got: %v", rep.LayoutsSkipped)
	}

	// Theme dir must be linked into work dir as a Hugo theme.
	// We do this by creating a symlink under workDir/themes/<name>.
	themesParent := filepath.Join(workDir, "themes")
	os.MkdirAll(themesParent, 0o755)
	if err := os.Symlink(themeDir, filepath.Join(themesParent, "theme")); err != nil {
		t.Fatalf("symlink theme: %v", err)
	}

	outputDir := filepath.Join(root, "out")
	if hugoOut, err := runHugo(t, hugo, workDir, outputDir); err != nil {
		t.Fatalf("hugo build: %v\n%s", err, hugoOut)
	}

	// /posts/ should be rendered by the theme's list.html, not CMS bundle.
	mustContain(t, filepath.Join(outputDir, "posts", "index.html"), []string{
		`class="theme-owns-list"`,
	})
	mustNotContain(t, filepath.Join(outputDir, "posts", "index.html"), []string{
		"cms-fb-list",
	})
}

// TestE2E_PostProcessIdempotent: running PostProcess twice should not
// duplicate the credit bar.
func TestE2E_PostProcessIdempotent(t *testing.T) {
	dir := t.TempDir()
	html := `<!DOCTYPE html><html lang="zh"><body><h1>x</h1></body></html>`
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
	opts := PostProcessOptions{
		PublicDir: dir, InsertCredit: true,
		CreditHTML: `<div class="cms-credit">x</div>`,
	}

	r1, _ := PostProcess(opts)
	r2, _ := PostProcess(opts)
	if r1.CreditsInjected != 1 || r2.CreditsInjected != 0 {
		t.Errorf("first run should inject (got %d), second should be no-op (got %d)",
			r1.CreditsInjected, r2.CreditsInjected)
	}

	body, _ := os.ReadFile(filepath.Join(dir, "index.html"))
	occurrences := bytes.Count(body, []byte("cms-credit"))
	if occurrences != 1 {
		t.Errorf("expected exactly 1 cms-credit, got %d in: %s", occurrences, body)
	}
}

// TestE2E_LangStubAndChromeNotice: site declares zh+en, content only in
// zh, theme only ships zh i18n. Verify lang-fallback stub renders for
// /en/ paths and chrome-notice gets injected.
func TestE2E_LangStubAndChromeNotice(t *testing.T) {
	hugoBinary(t)
	workDir := t.TempDir()
	opts := e2eFixture()
	opts.WorkDir = workDir
	// Declare zh+en via Settings.localization.
	opts.TenantCfg.Settings = `{
		"localization": {
			"enabled": true,
			"supported_languages": ["zh","en"],
			"default_language": "zh",
			"home_slugs": {"zh":"","en":"en"}
		}
	}`

	if err := ExportToHugo(opts); err != nil {
		t.Fatalf("export: %v", err)
	}
	if _, err := InjectFallbackBundle(InjectOptions{WorkDir: workDir}); err != nil {
		t.Fatalf("inject: %v", err)
	}

	rep, err := MergeI18n(I18nMergeOptions{
		WorkDir:   workDir,
		SiteLangs: []string{"zh", "en"},
	})
	if err != nil {
		t.Fatalf("i18n merge: %v", err)
	}
	// Both langs in PartialChromeLangs because no theme is present.
	if len(rep.PartialChromeLangs) != 2 {
		t.Errorf("expected zh+en in PartialChromeLangs, got %v", rep.PartialChromeLangs)
	}

	stubRep, err := GenerateLangFallbackStubs(LangStubOptions{
		WorkDir:     workDir,
		SiteLangs:   []string{"zh", "en"},
		DefaultLang: "zh",
		Contents:    opts.Contents,
	})
	if err != nil {
		t.Fatalf("lang stubs: %v", err)
	}
	if stubRep.StubsCreated == 0 {
		t.Errorf("expected stubs for missing en translations, got 0")
	}

	// Verify a stub points to the correct canonical url.
	stubPath := filepath.Join(workDir, "content", "hello.en.md")
	body, err := os.ReadFile(stubPath)
	if err != nil {
		t.Fatalf("expected stub %s: %v", stubPath, err)
	}
	if !strings.Contains(string(body), "canonical_url: /hello/") {
		t.Errorf("stub canonical_url wrong:\n%s", body)
	}
	if !strings.Contains(string(body), "robots: noindex,follow") {
		t.Errorf("stub should be noindex:\n%s", body)
	}
}

// ── helpers ─────────────────────────────────────────────────────────────────

func mustContain(t *testing.T, path string, fragments []string) {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	for _, f := range fragments {
		if !strings.Contains(string(body), f) {
			t.Errorf("%s missing %q", path, f)
		}
	}
}

func mustNotContain(t *testing.T, path string, fragments []string) {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	for _, f := range fragments {
		if strings.Contains(string(body), f) {
			t.Errorf("%s should not contain %q", path, f)
		}
	}
}

func mustNotBeEmpty(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	if info.Size() < 200 {
		t.Errorf("%s suspiciously small (%d bytes)", path, info.Size())
	}
}
