package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMergeI18n_FallbackOnlyWhenThemeMissing(t *testing.T) {
	wd := t.TempDir()
	rep, err := MergeI18n(I18nMergeOptions{
		WorkDir:   wd,
		ThemeDir:  "", // no theme
		SiteLangs: []string{"zh", "en"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.LangsMerged) != 2 {
		t.Fatalf("expected 2 langs merged, got %v", rep.LangsMerged)
	}
	// Both langs go in PartialChromeLangs because no theme provides them.
	if len(rep.PartialChromeLangs) != 2 {
		t.Errorf("expected zh+en in PartialChromeLangs, got %v", rep.PartialChromeLangs)
	}
	// Output files exist.
	for _, lang := range []string{"zh", "en"} {
		path := filepath.Join(wd, "i18n", lang+".toml")
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("expected %s.toml: %v", lang, err)
		}
		if !strings.Contains(string(body), "[home]") {
			t.Errorf("%s dict missing [home]: %s", lang, body)
		}
	}
}

func TestMergeI18n_ThemeStringsWin(t *testing.T) {
	wd := t.TempDir()
	themeDir := t.TempDir()

	// Theme provides only en and overrides "home".
	themeI18n := filepath.Join(themeDir, "i18n")
	if err := os.MkdirAll(themeI18n, 0o755); err != nil {
		t.Fatal(err)
	}
	themeContent := `[home]
other = "Theme Home"

[my_custom_key]
other = "My Custom"
`
	if err := os.WriteFile(filepath.Join(themeI18n, "en.toml"), []byte(themeContent), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := MergeI18n(I18nMergeOptions{
		WorkDir: wd, ThemeDir: themeDir, SiteLangs: []string{"zh", "en"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// en should NOT be in partial chrome (theme provides it).
	hasEn := false
	for _, l := range rep.PartialChromeLangs {
		if l == "en" {
			hasEn = true
			break
		}
	}
	if hasEn {
		t.Errorf("en should not be in PartialChromeLangs (theme provides en.toml)")
	}

	body, _ := os.ReadFile(filepath.Join(wd, "i18n", "en.toml"))
	if !strings.Contains(string(body), `other = "Theme Home"`) {
		t.Errorf("theme should have won for [home] key, got: %s", body)
	}
	if !strings.Contains(string(body), "[my_custom_key]") {
		t.Errorf("custom theme key should be present, got: %s", body)
	}
	// CMS fallback keys still present (e.g. read_more from en.toml).
	if !strings.Contains(string(body), "[read_more]") {
		t.Errorf("CMS fallback keys should be merged in, got: %s", body)
	}
}

func TestParseSimpleTOML(t *testing.T) {
	src := `# comment
[home]
other = "Home"

[posts]
other = 'Posts'
nested_key = "with \"quotes\""
`
	out, err := parseSimpleTOML(src)
	if err != nil {
		t.Fatal(err)
	}
	if out["home"]["other"] != "Home" {
		t.Errorf("home.other = %q", out["home"]["other"])
	}
	if out["posts"]["other"] != "Posts" {
		t.Errorf("posts.other = %q", out["posts"]["other"])
	}
	if !strings.Contains(out["posts"]["nested_key"], `quotes`) {
		t.Errorf("nested_key escape failed: %q", out["posts"]["nested_key"])
	}
}

func TestQuoteTOMLString_Escaping(t *testing.T) {
	if got := quoteTOMLString(`hello "world"`); got != `"hello \"world\""` {
		t.Errorf("quote escape failed: %q", got)
	}
	if got := quoteTOMLString(`back\slash`); got != `"back\\slash"` {
		t.Errorf("backslash escape failed: %q", got)
	}
}

func TestI18nLookup_RoundTrip(t *testing.T) {
	wd := t.TempDir()
	_, err := MergeI18n(I18nMergeOptions{
		WorkDir: wd, SiteLangs: []string{"zh"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := I18nLookup(wd, "zh", "home"); got != "首页" {
		t.Errorf("zh.home = %q, want 首页", got)
	}
	if got := I18nLookup(wd, "zh", "nonexistent_key"); got != "" {
		t.Errorf("missing key should return empty string, got %q", got)
	}
}
