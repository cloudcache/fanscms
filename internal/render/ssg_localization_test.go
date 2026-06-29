package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cms/internal/template"
)

func TestResolveHomeEntry_FromLocalizationSettings(t *testing.T) {
	b := &SSGBuilder{
		tenantCfg: &TenantBuildConfig{
			Settings: `{
				"localization": {
					"enabled": true,
					"supported_languages": ["zh", "en"],
					"default_language": "zh",
					"auto_detect": true,
					"home_slugs": {
						"zh": "home-zh",
						"en": "home-en"
					}
				}
			}`,
		},
	}

	contents := []ContentRecord{
		{Slug: "home-zh"},
		{Slug: "home-en"},
	}
	homeMap, defaultLang, autoDetect, err := b.resolveHomeEntry(&template.SiteContext{Language: template.SiteLanguage{Lang: "zh-CN"}}, contents)
	if err != nil {
		t.Fatalf("resolveHomeEntry: %v", err)
	}
	if defaultLang != "zh" {
		t.Fatalf("expected default zh, got %s", defaultLang)
	}
	if !autoDetect {
		t.Fatalf("expected autoDetect=true")
	}
	if homeMap["zh"] != "/home-zh/" || homeMap["en"] != "/home-en/" {
		t.Fatalf("unexpected map: %#v", homeMap)
	}
}

func TestResolveHomeEntry_MissingLocalizationSlugShouldFail(t *testing.T) {
	b := &SSGBuilder{
		tenantCfg: &TenantBuildConfig{
			Settings: `{
				"localization": {
					"enabled": true,
					"supported_languages": ["zh", "en"],
					"default_language": "zh",
					"auto_detect": true,
					"home_slugs": {
						"zh": "home-zh",
						"en": "missing-page"
					}
				}
			}`,
		},
	}

	contents := []ContentRecord{
		{Slug: "home-zh"},
		{Slug: "home-en"},
	}
	_, _, _, err := b.resolveHomeEntry(&template.SiteContext{Language: template.SiteLanguage{Lang: "zh"}}, contents)
	if err == nil {
		t.Fatalf("expected error")
	}
	if !strings.Contains(err.Error(), "missing page") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestWriteHomeEntryRedirect_ShouldContainPriorityStrategy(t *testing.T) {
	outDir := t.TempDir()
	b := &SSGBuilder{
		outputDir: outDir,
		tenantCfg: &TenantBuildConfig{
			Settings: `{
				"localization": {
					"enabled": true,
					"supported_languages": ["zh", "en"],
					"default_language": "zh",
					"auto_detect": true,
					"home_slugs": {
						"zh": "home-zh",
						"en": "home-en"
					}
				}
			}`,
		},
	}

	contents := []ContentRecord{
		{Slug: "home-zh"},
		{Slug: "home-en"},
	}
	if err := b.writeHomeEntryRedirect(&template.SiteContext{Title: "Test Site", Language: template.SiteLanguage{Lang: "zh"}}, contents); err != nil {
		t.Fatalf("writeHomeEntryRedirect: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(outDir, "index.html"))
	if err != nil {
		t.Fatalf("read index: %v", err)
	}
	html := string(data)
	for _, mustContain := range []string{
		"URLSearchParams",
		"site_lang",
		"navigator.languages",
		"localStorage",
		"defaultLang",
	} {
		if !strings.Contains(html, mustContain) {
			t.Fatalf("expected redirect html contains %q", mustContain)
		}
	}
}
