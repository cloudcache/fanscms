package build

import (
	"os"
	"path/filepath"
	"testing"

	"cms/pkg/build/fallback"
)

// helper: recreate workdir + theme dir layout for tests
func setupInjectTest(t *testing.T) (workDir, themeDir string) {
	t.Helper()
	root := t.TempDir()
	workDir = filepath.Join(root, "ws")
	themeDir = filepath.Join(root, "theme")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(themeDir, "layouts"), 0o755); err != nil {
		t.Fatal(err)
	}
	return
}

func writeThemeLayout(t *testing.T, themeDir, rel, body string) {
	t.Helper()
	full := filepath.Join(themeDir, "layouts", rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func contains(slice []string, v string) bool {
	for _, s := range slice {
		if s == v {
			return true
		}
	}
	return false
}

// ─────────────────────────────────────────────────────────────────────────────

func TestInjectFallbackBundle_EmptyTheme(t *testing.T) {
	workDir, themeDir := setupInjectTest(t)
	rep, err := InjectFallbackBundle(InjectOptions{WorkDir: workDir, ThemeDir: themeDir})
	if err != nil {
		t.Fatalf("InjectFallbackBundle: %v", err)
	}

	// Every layout in the bundle should have been injected since theme is empty.
	if got, want := len(rep.LayoutsInjected), len(fallback.LayoutFiles); got != want {
		t.Fatalf("LayoutsInjected = %d, want %d (got: %v)", got, want, rep.LayoutsInjected)
	}
	if len(rep.LayoutsSkipped) != 0 {
		t.Fatalf("LayoutsSkipped = %v, want empty", rep.LayoutsSkipped)
	}

	// Verify a few critical files actually exist on disk.
	for _, rel := range []string{
		"layouts/_default/baseof.html",
		"layouts/_default/list.html",
		"layouts/index.html",
		"layouts/partials/cms-head.html",
		"layouts/partials/cms-footer-credit.html",
		"layouts/shortcodes/video.html",
		"layouts/shortcodes/gallery.html",
		"static/css/cms-shell.css",
	} {
		if _, err := os.Stat(filepath.Join(workDir, rel)); err != nil {
			t.Errorf("expected %s to exist: %v", rel, err)
		}
	}
}

func TestInjectFallbackBundle_ShortcodeFallbackRespectsTheme(t *testing.T) {
	workDir, themeDir := setupInjectTest(t)
	writeThemeLayout(t, themeDir, "shortcodes/video.html", "<!-- theme video -->")

	if _, err := InjectFallbackBundle(InjectOptions{WorkDir: workDir, ThemeDir: themeDir}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(workDir, "layouts", "shortcodes", "gallery.html")); err != nil {
		t.Fatalf("expected gallery fallback shortcode to exist: %v", err)
	}
	if _, err := os.Stat(filepath.Join(workDir, "layouts", "shortcodes", "video.html")); !os.IsNotExist(err) {
		t.Fatalf("expected video fallback shortcode to be skipped when theme provides it, err=%v", err)
	}
}

func TestInjectFallbackBundle_ThemeProvidesList(t *testing.T) {
	workDir, themeDir := setupInjectTest(t)
	writeThemeLayout(t, themeDir, "_default/list.html", "<!-- theme list -->")

	rep, err := InjectFallbackBundle(InjectOptions{WorkDir: workDir, ThemeDir: themeDir})
	if err != nil {
		t.Fatal(err)
	}

	if !contains(rep.LayoutsSkipped, "_default/list.html") {
		t.Fatalf("expected _default/list.html in LayoutsSkipped, got %v", rep.LayoutsSkipped)
	}
	if contains(rep.LayoutsInjected, "_default/list.html") {
		t.Fatalf("_default/list.html should not have been injected")
	}
	// File should NOT exist in workDir/layouts (we don't write it; theme owns it).
	if _, err := os.Stat(filepath.Join(workDir, "layouts", "_default", "list.html")); !os.IsNotExist(err) {
		t.Fatalf("expected layouts/_default/list.html absent from workDir, err=%v", err)
	}
}

func TestInjectFallbackBundle_ThemeAlternativeNaming(t *testing.T) {
	// Theme uses _default/section.html instead of list.html — should still
	// satisfy the "list" kind.
	workDir, themeDir := setupInjectTest(t)
	writeThemeLayout(t, themeDir, "_default/section.html", "<!-- theme section -->")

	rep, err := InjectFallbackBundle(InjectOptions{WorkDir: workDir, ThemeDir: themeDir})
	if err != nil {
		t.Fatal(err)
	}
	if !contains(rep.LayoutsSkipped, "_default/list.html") {
		t.Fatalf("section.html should have caused list.html to be skipped, got skipped=%v", rep.LayoutsSkipped)
	}
}

func TestInjectFallbackBundle_PartialsAlwaysInjected(t *testing.T) {
	// Even when theme has its own partials, the cms-* ones must still be
	// written (no name conflict possible).
	workDir, themeDir := setupInjectTest(t)
	writeThemeLayout(t, themeDir, "partials/header.html", "<!-- theme header -->")
	writeThemeLayout(t, themeDir, "partials/footer.html", "<!-- theme footer -->")
	writeThemeLayout(t, themeDir, "partials/head.html", "<!-- theme head -->")

	rep, err := InjectFallbackBundle(InjectOptions{WorkDir: workDir, ThemeDir: themeDir})
	if err != nil {
		t.Fatal(err)
	}
	if rep.PartialsCopied != len(fallback.PartialFiles) {
		t.Fatalf("PartialsCopied = %d, want %d", rep.PartialsCopied, len(fallback.PartialFiles))
	}
	for _, p := range fallback.PartialFiles {
		path := filepath.Join(workDir, "layouts", "partials", p)
		if _, err := os.Stat(path); err != nil {
			t.Errorf("expected partials/%s to exist: %v", p, err)
		}
	}
}

func TestInjectFallbackBundle_StaticAlwaysInjected(t *testing.T) {
	workDir, themeDir := setupInjectTest(t)

	rep, err := InjectFallbackBundle(InjectOptions{WorkDir: workDir, ThemeDir: themeDir})
	if err != nil {
		t.Fatal(err)
	}
	if rep.StaticCopied < 1 {
		t.Fatalf("StaticCopied = %d, want >= 1", rep.StaticCopied)
	}
	cssPath := filepath.Join(workDir, "static", "css", "cms-shell.css")
	body, err := os.ReadFile(cssPath)
	if err != nil {
		t.Fatalf("expected cms-shell.css to be written: %v", err)
	}
	if len(body) < 1000 {
		t.Errorf("cms-shell.css unexpectedly small (%d bytes)", len(body))
	}
}

func TestThemeProvidesLayout(t *testing.T) {
	cases := []struct {
		name    string
		layouts map[string]bool
		kind    fallback.LayoutKind
		want    bool
	}{
		{"empty", map[string]bool{}, fallback.LayoutKindList, false},
		{"list direct", map[string]bool{"_default/list.html": true}, fallback.LayoutKindList, true},
		{"list via section", map[string]bool{"_default/section.html": true}, fallback.LayoutKindList, true},
		{"single via posts", map[string]bool{"posts/single.html": true}, fallback.LayoutKindSingle, true},
		{"home via index", map[string]bool{"index.html": true}, fallback.LayoutKindHome, true},
		{"baseof", map[string]bool{"_default/baseof.html": true}, fallback.LayoutKindBaseof, true},
		{"lang_fallback never claimed by theme", map[string]bool{"anything": true}, fallback.LayoutKindLangFallback, false},
		{"404", map[string]bool{"404.html": true}, fallback.LayoutKind404, true},
	}
	for _, tc := range cases {
		if got := themeProvidesLayout(tc.layouts, tc.kind); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestScanThemeLayouts_MissingDir(t *testing.T) {
	got := scanThemeLayouts("/nonexistent/path/xyz")
	if len(got) != 0 {
		t.Errorf("expected empty map for nonexistent dir, got %v", got)
	}
	got = scanThemeLayouts("")
	if len(got) != 0 {
		t.Errorf("expected empty map for empty dir, got %v", got)
	}
}
