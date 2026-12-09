package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cms/internal/render"
	"cms/internal/template"
)

func TestExportToHugoWritesConfigDefaultFiles(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	now := time.Now().UTC()
	opts := ExportOptions{
		WorkDir: workDir,
		TenantCfg: &render.TenantBuildConfig{
			Slug:        "config-check",
			Name:        "Config Check",
			Language:    "zh",
			ThemeName:   "PaperMod",
			SiteURL:     "https://config.example.com",
			ThemeParams: `{"social":{"github":"demo"},"features":{"toc":true}}`,
			CustomCSS:   "body{color:#111;}",
			Settings:    `{"localization":{"enabled":true,"supported_languages":["zh","en"],"default_language":"zh"}}`,
			PerPage:     12,
		},
		Contents: []render.ContentRecord{
			{
				Slug:        "hello",
				Title:       "Hello",
				Type:        "post",
				Status:      "published",
				Language:    "zh",
				PublishedAt: &now,
				UpdatedAt:   now,
			},
			{
				Slug:        "categorized",
				Title:       "Categorized",
				Type:        "post",
				Status:      "published",
				Language:    "zh",
				PublishedAt: &now,
				UpdatedAt:   now,
				Categories: []template.CategoryContext{
					{Slug: "tech", Name: "Tech"},
				},
			},
		},
		Categories: []CategoryMeta{{ID: 1, Name: "Posts", Slug: "posts", ShowInMenu: true}},
		PlatformData: PlatformData{
			PlatformURL: "https://app.example.com",
			TenantSlug:  "config-check",
		},
	}

	if err := ExportToHugo(opts); err != nil {
		t.Fatalf("ExportToHugo: %v", err)
	}

	configDir := filepath.Join(workDir, "config", "_default")
	for _, name := range []string{
		"hugo.yaml", "languages.yaml", "menus.yaml", "params.yaml",
		"permalinks.yaml", "taxonomies.yaml", "outputs.yaml", "module.yaml",
	} {
		if _, err := os.Stat(filepath.Join(configDir, name)); err != nil {
			t.Fatalf("%s missing: %v", name, err)
		}
	}

	assertContains := func(path string, parts ...string) {
		t.Helper()
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		text := string(body)
		for _, part := range parts {
			if !strings.Contains(text, part) {
				t.Fatalf("%s missing %q\n%s", path, part, text)
			}
		}
	}
	assertNotContains := func(path string, parts ...string) {
		t.Helper()
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		text := string(body)
		for _, part := range parts {
			if strings.Contains(text, part) {
				t.Fatalf("%s should not contain %q\n%s", path, part, text)
			}
		}
	}

	assertContains(filepath.Join(configDir, "hugo.yaml"),
		"baseURL: https://config.example.com",
		"theme: active",
		"pagerSize: 12",
	)
	assertContains(filepath.Join(configDir, "languages.yaml"),
		"zh:",
		"en:",
		"main:",
	)
	assertNotContains(filepath.Join(configDir, "languages.yaml"),
		"languages:",
	)
	assertNotContains(filepath.Join(configDir, "menus.yaml"),
		"menus:",
	)
	assertContains(filepath.Join(configDir, "outputs.yaml"),
		"home:",
		"page:",
	)
	assertNotContains(filepath.Join(configDir, "outputs.yaml"),
		"outputs:",
	)
	assertContains(filepath.Join(configDir, "params.yaml"),
		"runtime_enabled: true",
		"gate_style: runtime_default",
		"customCSS: /css/custom.css",
		"mainSections:",
		"- posts",
		"- tech",
	)
	assertNotContains(filepath.Join(configDir, "params.yaml"),
		"params:",
	)
	assertContains(filepath.Join(configDir, "module.yaml"),
		"path: active",
	)
	assertNotContains(filepath.Join(configDir, "module.yaml"),
		"module:",
	)
}

func TestExportToHugoLetsThemeParamsOverrideMainSections(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	opts := ExportOptions{
		WorkDir: workDir,
		TenantCfg: &render.TenantBuildConfig{
			Slug:        "manual-main-sections",
			Name:        "Manual Main Sections",
			Language:    "zh",
			ThemeName:   "PaperMod",
			ThemeParams: `{"mainSections":["essays"]}`,
		},
		Contents: []render.ContentRecord{
			{
				Slug:   "categorized",
				Title:  "Categorized",
				Type:   "post",
				Status: "published",
				Categories: []template.CategoryContext{
					{Slug: "tech", Name: "Tech"},
				},
			},
		},
	}

	if err := ExportToHugo(opts); err != nil {
		t.Fatalf("ExportToHugo: %v", err)
	}
	body, err := os.ReadFile(filepath.Join(workDir, "config", "_default", "params.yaml"))
	if err != nil {
		t.Fatalf("read params.yaml: %v", err)
	}
	text := string(body)
	if !strings.Contains(text, "- essays") {
		t.Fatalf("manual mainSections not preserved:\n%s", text)
	}
	if strings.Contains(text, "- tech") {
		t.Fatalf("derived mainSections should not override manual theme params:\n%s", text)
	}
}

func TestExportToHugoUsesLocalizedDefaultLanguageInRootConfig(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	opts := ExportOptions{
		WorkDir: workDir,
		TenantCfg: &render.TenantBuildConfig{
			Slug:      "localized-root",
			Name:      "Localized Root",
			Language:  "zh",
			ThemeName: "PaperMod",
			Settings:  `{"localization":{"enabled":true,"supported_languages":["zh-cn"],"default_language":"zh-cn"}}`,
		},
		PlatformData: PlatformData{TenantSlug: "localized-root"},
	}

	if err := ExportToHugo(opts); err != nil {
		t.Fatalf("ExportToHugo: %v", err)
	}

	assertContains := func(path string, parts ...string) {
		t.Helper()
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		text := string(body)
		for _, part := range parts {
			if !strings.Contains(text, part) {
				t.Fatalf("%s missing %q\n%s", path, part, text)
			}
		}
	}

	assertContains(filepath.Join(workDir, "config.yaml"),
		"defaultContentLanguage: zh-cn",
		"languageCode: zh-cn",
		"locale: zh-cn",
		"languages:",
		"zh-cn:",
	)
	assertContains(filepath.Join(workDir, "config", "_default", "languages.yaml"),
		"zh-cn:",
	)
}
