package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cms/internal/render"
)

func TestGenerateLangFallbackStubs_SingleLangNoOp(t *testing.T) {
	rep, err := GenerateLangFallbackStubs(LangStubOptions{
		WorkDir:     t.TempDir(),
		SiteLangs:   []string{"zh"},
		DefaultLang: "zh",
		Contents: []render.ContentRecord{
			{Slug: "hello", Language: "zh"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.StubsCreated != 0 {
		t.Errorf("single-lang sites should produce no stubs, got %d", rep.StubsCreated)
	}
}

func TestGenerateLangFallbackStubs_CreatesMissingTranslation(t *testing.T) {
	wd := t.TempDir()
	rep, err := GenerateLangFallbackStubs(LangStubOptions{
		WorkDir:     wd,
		SiteLangs:   []string{"zh", "en"},
		DefaultLang: "zh",
		Contents: []render.ContentRecord{
			{Slug: "hello", Title: "你好", Language: "zh"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.StubsCreated != 1 {
		t.Fatalf("want 1 stub, got %d", rep.StubsCreated)
	}
	if rep.PerLang["en"] != 1 {
		t.Errorf("en stubs should be 1, got %d", rep.PerLang["en"])
	}
	stubPath := filepath.Join(wd, "content", "hello.en.md")
	body, err := os.ReadFile(stubPath)
	if err != nil {
		t.Fatalf("expected stub file: %v", err)
	}
	got := string(body)
	for _, want := range []string{
		"layout: lang-fallback",
		"reason: translation_missing",
		"canonical_lang: zh",
		"canonical_url: /hello/",
		"robots: noindex,follow",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("stub missing %q in body:\n%s", want, got)
		}
	}
}

func TestGenerateLangFallbackStubs_RespectsExistingFile(t *testing.T) {
	wd := t.TempDir()
	existing := filepath.Join(wd, "content", "hello.en.md")
	if err := os.MkdirAll(filepath.Dir(existing), 0o755); err != nil {
		t.Fatal(err)
	}
	original := "---\ntitle: Real translation\n---\n\nReal body\n"
	if err := os.WriteFile(existing, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := GenerateLangFallbackStubs(LangStubOptions{
		WorkDir:   wd,
		SiteLangs: []string{"zh", "en"},
		DefaultLang: "zh",
		Contents: []render.ContentRecord{
			{Slug: "hello", Language: "zh"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(existing)
	if string(got) != original {
		t.Errorf("existing file should not be overwritten, got: %s", got)
	}
}

func TestGenerateLangFallbackStubs_NoStubsWhenAllLangsCovered(t *testing.T) {
	rep, _ := GenerateLangFallbackStubs(LangStubOptions{
		WorkDir:     t.TempDir(),
		SiteLangs:   []string{"zh", "en"},
		DefaultLang: "zh",
		Contents: []render.ContentRecord{
			{Slug: "hello", Language: "zh"},
			{Slug: "hello", Language: "en"},
		},
	})
	if rep.StubsCreated != 0 {
		t.Errorf("both langs covered → no stubs, got %d", rep.StubsCreated)
	}
}

func TestStripLangSuffix(t *testing.T) {
	cases := []struct{ in, want string }{
		{"about", "about"},
		{"about.zh", "about"},
		{"about.en", "about"},
		{"posts/hello.en", "posts/hello"},
		{"about.zh-CN", "about"},
		{"about.unknownext", "about.unknownext"},
		{"about.UPPER", "about.UPPER"},
		{"x", "x"},
	}
	for _, c := range cases {
		if got := stripLangSuffix(c.in); got != c.want {
			t.Errorf("stripLangSuffix(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
