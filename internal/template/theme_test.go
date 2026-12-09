package template

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// ---------------------------------------------------------------------------
// Theme descriptor loading — YAML / TOML / YML
// ---------------------------------------------------------------------------

func TestLoadThemeDescriptor_YAML(t *testing.T) {
	dir := t.TempDir()
	data := `
name: Test Theme
version: "1.0.0"
description: A test theme
author: Alice
license: MIT
licenselink: https://github.com/alice/theme/blob/main/LICENSE
homepage: https://alice.example.com
min_version: "0.85.0"
tags:
  - blog
  - minimal
features:
  - blog
params:
  color: blue
taxonomies:
  series: series
menus:
  main:
    - name: Home
      url: /
      weight: 1
    - name: About
      url: /about/
      weight: 2
`
	if err := os.WriteFile(filepath.Join(dir, "theme.yaml"), []byte(data), 0644); err != nil {
		t.Fatal(err)
	}

	tc, err := loadThemeDescriptor(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if tc.Name != "Test Theme" {
		t.Errorf("Name = %q, want %q", tc.Name, "Test Theme")
	}
	if tc.Version != "1.0.0" {
		t.Errorf("Version = %q, want %q", tc.Version, "1.0.0")
	}
	if tc.Author != "Alice" {
		t.Errorf("Author = %q, want %q", tc.Author, "Alice")
	}
	if tc.LicenseLink != "https://github.com/alice/theme/blob/main/LICENSE" {
		t.Errorf("LicenseLink = %q", tc.LicenseLink)
	}
	if tc.Homepage != "https://alice.example.com" {
		t.Errorf("Homepage = %q", tc.Homepage)
	}
	if tc.MinVersion != "0.85.0" {
		t.Errorf("MinVersion = %q", tc.MinVersion)
	}
	if !reflect.DeepEqual(tc.Tags, []string{"blog", "minimal"}) {
		t.Errorf("Tags = %v", tc.Tags)
	}
	if !reflect.DeepEqual(tc.Features, []string{"blog"}) {
		t.Errorf("Features = %v", tc.Features)
	}
	if tc.Taxonomies["series"] != "series" {
		t.Errorf("Taxonomies = %v", tc.Taxonomies)
	}
	if len(tc.Menus["main"]) != 2 {
		t.Fatalf("Menus[main] len = %d, want 2", len(tc.Menus["main"]))
	}
	if tc.Menus["main"][0].Name != "Home" || tc.Menus["main"][0].URL != "/" {
		t.Errorf("Menus[main][0] = %+v", tc.Menus["main"][0])
	}
}

func TestLoadThemeDescriptor_TOML_StringAuthor(t *testing.T) {
	dir := t.TempDir()
	data := `
name = "TOML Theme"
version = "2.0.0"
description = "Hugo-style TOML descriptor"
author = "Bob"
license = "Apache-2.0"
licenselink = "https://github.com/bob/theme/blob/main/LICENSE"
homepage = "https://bob.example.com"
min_version = "0.90.0"
tags = ["portfolio", "clean"]
features = ["portfolio"]

[params]
  accent = "red"

[taxonomies]
  series = "series"
`
	if err := os.WriteFile(filepath.Join(dir, "theme.toml"), []byte(data), 0644); err != nil {
		t.Fatal(err)
	}

	tc, err := loadThemeDescriptor(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if tc.Name != "TOML Theme" {
		t.Errorf("Name = %q", tc.Name)
	}
	if tc.Author != "Bob" {
		t.Errorf("Author = %q, want %q", tc.Author, "Bob")
	}
	if tc.LicenseLink != "https://github.com/bob/theme/blob/main/LICENSE" {
		t.Errorf("LicenseLink = %q", tc.LicenseLink)
	}
	if tc.Homepage != "https://bob.example.com" {
		t.Errorf("Homepage = %q", tc.Homepage)
	}
	if tc.MinVersion != "0.90.0" {
		t.Errorf("MinVersion = %q", tc.MinVersion)
	}
	if !reflect.DeepEqual(tc.Tags, []string{"portfolio", "clean"}) {
		t.Errorf("Tags = %v", tc.Tags)
	}
	if tc.Params["accent"] != "red" {
		t.Errorf("Params[accent] = %v", tc.Params["accent"])
	}
	if tc.Taxonomies["series"] != "series" {
		t.Errorf("Taxonomies = %v", tc.Taxonomies)
	}
}

func TestLoadThemeDescriptor_TOML_TableAuthor(t *testing.T) {
	// Hugo community themes use [author] as a table, not a string.
	dir := t.TempDir()
	data := `
name = "Ananke"
license = "MIT"
licenselink = "https://github.com/budparr/gohugo-theme-ananke/blob/master/LICENSE.md"
description = "The last theme you'll ever need."
homepage = "https://github.com/budparr/gohugo-theme-ananke"
tags = ["blog", "company"]
features = ["blog"]
min_version = "0.41.0"

[author]
  name = "Bud Parr"
  homepage = "https://github.com/budparr"
`
	if err := os.WriteFile(filepath.Join(dir, "theme.toml"), []byte(data), 0644); err != nil {
		t.Fatal(err)
	}

	tc, err := loadThemeDescriptor(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if tc.Name != "Ananke" {
		t.Errorf("Name = %q", tc.Name)
	}
	// Author should be extracted from [author].name
	if tc.Author != "Bud Parr" {
		t.Errorf("Author = %q, want %q", tc.Author, "Bud Parr")
	}
	if tc.LicenseLink != "https://github.com/budparr/gohugo-theme-ananke/blob/master/LICENSE.md" {
		t.Errorf("LicenseLink = %q", tc.LicenseLink)
	}
	if tc.MinVersion != "0.41.0" {
		t.Errorf("MinVersion = %q", tc.MinVersion)
	}
	if !reflect.DeepEqual(tc.Tags, []string{"blog", "company"}) {
		t.Errorf("Tags = %v", tc.Tags)
	}
}

func TestLoadThemeDescriptor_TOML_Menus(t *testing.T) {
	// Hugo themes use [[menu.main]] array-of-tables for navigation.
	dir := t.TempDir()
	data := `
name = "Menu Theme"

[[menus.main]]
  name = "Home"
  url = "/"
  weight = 1

[[menus.main]]
  name = "Blog"
  url = "/blog/"
  weight = 2

[[menus.footer]]
  name = "Privacy"
  url = "/privacy/"
  weight = 1
`
	if err := os.WriteFile(filepath.Join(dir, "theme.toml"), []byte(data), 0644); err != nil {
		t.Fatal(err)
	}

	tc, err := loadThemeDescriptor(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(tc.Menus["main"]) != 2 {
		t.Fatalf("Menus[main] len = %d, want 2", len(tc.Menus["main"]))
	}
	if tc.Menus["main"][0].Name != "Home" || tc.Menus["main"][0].URL != "/" {
		t.Errorf("Menus[main][0] = %+v", tc.Menus["main"][0])
	}
	if tc.Menus["main"][1].Name != "Blog" {
		t.Errorf("Menus[main][1] = %+v", tc.Menus["main"][1])
	}
	if len(tc.Menus["footer"]) != 1 {
		t.Fatalf("Menus[footer] len = %d, want 1", len(tc.Menus["footer"]))
	}
	if tc.Menus["footer"][0].Name != "Privacy" {
		t.Errorf("Menus[footer][0] = %+v", tc.Menus["footer"][0])
	}
}

func TestLoadThemeDescriptor_YML(t *testing.T) {
	// .yml extension should also be supported
	dir := t.TempDir()
	data := "name: YML Theme\nauthor: Carol\n"
	if err := os.WriteFile(filepath.Join(dir, "theme.yml"), []byte(data), 0644); err != nil {
		t.Fatal(err)
	}

	tc, err := loadThemeDescriptor(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tc.Name != "YML Theme" {
		t.Errorf("Name = %q", tc.Name)
	}
	if tc.Author != "Carol" {
		t.Errorf("Author = %q", tc.Author)
	}
}

func TestLoadThemeDescriptor_Priority_TOML_over_YAML(t *testing.T) {
	// When both theme.toml and theme.yaml exist, TOML takes priority.
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "theme.toml"), []byte(`name = "TOML Wins"`), 0644)
	os.WriteFile(filepath.Join(dir, "theme.yaml"), []byte("name: YAML Loses\n"), 0644)

	tc, err := loadThemeDescriptor(dir)
	if err != nil {
		t.Fatal(err)
	}
	if tc.Name != "TOML Wins" {
		t.Errorf("Name = %q, want \"TOML Wins\"", tc.Name)
	}
}

func TestLoadThemeDescriptor_NoDescriptor(t *testing.T) {
	dir := t.TempDir()
	_, err := loadThemeDescriptor(dir)
	if err == nil {
		t.Error("expected error for empty directory, got nil")
	}
}

func TestThemeManager_GetActiveTheme_TOML(t *testing.T) {
	root := t.TempDir()
	themeDir := filepath.Join(root, "mytheme")
	os.MkdirAll(filepath.Join(themeDir, "layouts"), 0755)

	tomlData := `
name = "My TOML Theme"
description = "Test"
min_version = "0.85.0"

[author]
  name = "Dave"
`
	os.WriteFile(filepath.Join(themeDir, "theme.toml"), []byte(tomlData), 0644)

	mgr := NewThemeManager(root, "mytheme")
	cfg, err := mgr.GetActiveTheme()
	if err != nil {
		t.Fatalf("GetActiveTheme: %v", err)
	}
	if cfg.Name != "My TOML Theme" {
		t.Errorf("Name = %q", cfg.Name)
	}
	if cfg.Author != "Dave" {
		t.Errorf("Author = %q, want Dave", cfg.Author)
	}
	if cfg.DirName != "mytheme" {
		t.Errorf("DirName = %q, want mytheme", cfg.DirName)
	}
}

func TestThemeManager_ListThemes_MixedFormats(t *testing.T) {
	root := t.TempDir()

	// Theme A: TOML descriptor
	dirA := filepath.Join(root, "theme-a")
	os.MkdirAll(dirA, 0755)
	os.WriteFile(filepath.Join(dirA, "theme.toml"), []byte(`name = "Theme A"`), 0644)

	// Theme B: YAML descriptor
	dirB := filepath.Join(root, "theme-b")
	os.MkdirAll(dirB, 0755)
	os.WriteFile(filepath.Join(dirB, "theme.yaml"), []byte("name: Theme B\n"), 0644)

	// Theme C: no descriptor — should be skipped
	dirC := filepath.Join(root, "theme-c")
	os.MkdirAll(dirC, 0755)

	mgr := NewThemeManager(root, "theme-a")
	themes, err := mgr.ListThemes()
	if err != nil {
		t.Fatalf("ListThemes: %v", err)
	}
	if len(themes) != 2 {
		t.Fatalf("len(themes) = %d, want 2", len(themes))
	}

	names := make(map[string]bool)
	for _, th := range themes {
		names[th.Name] = true
	}
	if !names["Theme A"] || !names["Theme B"] {
		t.Errorf("themes = %v", themes)
	}
}

func TestThemeManager_ListThemes_IncludesDescriptorlessHugoTheme(t *testing.T) {
	root := t.TempDir()

	dirA := filepath.Join(root, "legacy-hugo")
	os.MkdirAll(filepath.Join(dirA, "layouts", "_default"), 0755)
	os.WriteFile(filepath.Join(dirA, "layouts", "_default", "single.html"), []byte(`{{ .Title }}`), 0644)

	dirB := filepath.Join(root, "not-a-theme")
	os.MkdirAll(dirB, 0755)

	mgr := NewThemeManager(root, "legacy-hugo")
	themes, err := mgr.ListThemes()
	if err != nil {
		t.Fatalf("ListThemes: %v", err)
	}
	if len(themes) != 1 {
		t.Fatalf("len(themes) = %d, want 1: %+v", len(themes), themes)
	}
	if themes[0].DirName != "legacy-hugo" || themes[0].Name != "legacy-hugo" {
		t.Fatalf("unexpected theme: %+v", themes[0])
	}
	if DetectThemeEngine(dirA) != "hugo" {
		t.Fatalf("descriptorless layouts theme should be detected as hugo")
	}
}

func TestThemeManager_SetActiveTheme_TOML(t *testing.T) {
	root := t.TempDir()
	dirA := filepath.Join(root, "a")
	os.MkdirAll(dirA, 0755)
	os.WriteFile(filepath.Join(dirA, "theme.toml"), []byte(`name = "A"`), 0644)

	mgr := NewThemeManager(root, "a")
	if err := mgr.SetActiveTheme("a"); err != nil {
		t.Errorf("SetActiveTheme: %v", err)
	}
	if err := mgr.SetActiveTheme("nonexistent"); err == nil {
		t.Error("expected error for nonexistent theme")
	}
}

func TestThemeManager_SetActiveTheme_DescriptorlessHugoTheme(t *testing.T) {
	root := t.TempDir()
	dirA := filepath.Join(root, "legacy-hugo")
	os.MkdirAll(filepath.Join(dirA, "layouts"), 0755)

	mgr := NewThemeManager(root, "legacy-hugo")
	if err := mgr.SetActiveTheme("legacy-hugo"); err != nil {
		t.Fatalf("SetActiveTheme: %v", err)
	}
	cfg, err := mgr.GetActiveTheme()
	if err != nil {
		t.Fatalf("GetActiveTheme: %v", err)
	}
	if cfg.Name != "legacy-hugo" || cfg.DirName != "legacy-hugo" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}
