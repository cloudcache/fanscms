package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPatchThemeCompat_IsServer(t *testing.T) {
	workDir := t.TempDir()
	themeName := "test-theme"
	layoutsDir := filepath.Join(workDir, "themes", themeName, "layouts", "partials")
	if err := os.MkdirAll(layoutsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Write a template that uses .Site.IsServer
	tmpl := `{{ if .Site.IsServer }}
<script src="/livereload.js"></script>
{{ end }}
<link rel="stylesheet" href="/css/main.css" />`
	if err := os.WriteFile(filepath.Join(layoutsDir, "head.html"), []byte(tmpl), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := PatchThemeCompat(PatchThemeCompatOptions{
		WorkDir:   workDir,
		ThemeName: themeName,
	})
	if err != nil {
		t.Fatalf("PatchThemeCompat: %v", err)
	}

	if report.FilesScanned != 1 {
		t.Errorf("FilesScanned = %d, want 1", report.FilesScanned)
	}
	if report.FilesPatched != 1 {
		t.Errorf("FilesPatched = %d, want 1", report.FilesPatched)
	}
	if len(report.PatchesApplied) != 1 {
		t.Errorf("PatchesApplied = %d, want 1", len(report.PatchesApplied))
	}
	if report.PatchesApplied[0].PatchID != "site-isserver" {
		t.Errorf("PatchID = %q, want site-isserver", report.PatchesApplied[0].PatchID)
	}

	// Verify the file was actually patched
	patched, _ := os.ReadFile(filepath.Join(layoutsDir, "head.html"))
	content := string(patched)
	if strings.Contains(content, ".Site.IsServer") {
		t.Error("patched file still contains .Site.IsServer")
	}
	if !strings.Contains(content, "false") {
		t.Error("patched file does not contain 'false' replacement")
	}
}

func TestPatchThemeCompat_HugoGenerator(t *testing.T) {
	workDir := t.TempDir()
	themeName := "gen-theme"
	layoutsDir := filepath.Join(workDir, "themes", themeName, "layouts", "partials")
	if err := os.MkdirAll(layoutsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	tmpl := `{{ .Hugo.Generator }}
{{ .Hugo.Version }}
{{ .Hugo.Environment }}`
	if err := os.WriteFile(filepath.Join(layoutsDir, "head.html"), []byte(tmpl), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := PatchThemeCompat(PatchThemeCompatOptions{
		WorkDir:   workDir,
		ThemeName: themeName,
	})
	if err != nil {
		t.Fatalf("PatchThemeCompat: %v", err)
	}

	if len(report.PatchesApplied) != 3 {
		t.Errorf("PatchesApplied = %d, want 3", len(report.PatchesApplied))
	}

	patched, _ := os.ReadFile(filepath.Join(layoutsDir, "head.html"))
	content := string(patched)
	if strings.Contains(content, ".Hugo.Generator") {
		t.Error("still contains .Hugo.Generator")
	}
	if !strings.Contains(content, "hugo.Generator") {
		t.Error("missing hugo.Generator replacement")
	}
	if !strings.Contains(content, "hugo.Version") {
		t.Error("missing hugo.Version replacement")
	}
	if !strings.Contains(content, "hugo.Environment") {
		t.Error("missing hugo.Environment replacement")
	}
}

func TestPatchThemeCompat_TermAndAuthorObject(t *testing.T) {
	workDir := t.TempDir()
	themeName := "legacy-theme"
	layoutsDir := filepath.Join(workDir, "themes", themeName, "layouts", "_default")
	if err := os.MkdirAll(layoutsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	tmpl := `{{ .Term }}
{{ .Params.author.name }}
{{ .Params.author.avatar }}
{{ if contains .Slug "-zh" }}zh{{ end }}
{{ $author := .Params.author }}{{ $author.name }}`
	if err := os.WriteFile(filepath.Join(layoutsDir, "list.html"), []byte(tmpl), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := PatchThemeCompat(PatchThemeCompatOptions{
		WorkDir:   workDir,
		ThemeName: themeName,
	})
	if err != nil {
		t.Fatalf("PatchThemeCompat: %v", err)
	}

	if len(report.PatchesApplied) != 5 {
		t.Fatalf("PatchesApplied = %d, want 5", len(report.PatchesApplied))
	}
	patched, _ := os.ReadFile(filepath.Join(layoutsDir, "list.html"))
	content := string(patched)
	for _, old := range []string{".Term", ".Params.author.name", ".Params.author.avatar", "contains .Slug", "$author.name"} {
		if strings.Contains(content, old) {
			t.Fatalf("patched file still contains %s:\n%s", old, content)
		}
	}
	for _, want := range []string{".Title", ".Params.author", ".Params.author_avatar", "in .Slug", "$author"} {
		if !strings.Contains(content, want) {
			t.Fatalf("patched file missing %s:\n%s", want, content)
		}
	}
}

func TestPatchThemeCompat_RepairsEmptyAuthorNameAssignment(t *testing.T) {
	workDir := t.TempDir()
	themeName := "pang"
	layoutsDir := filepath.Join(workDir, "themes", themeName, "layouts", "partials", "utils")
	if err := os.MkdirAll(layoutsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	tmpl := `{{- if or .Params.author .Site.Params.author }}
  {{- $author := (.Params.author | default .Site.Params.author)}}
  {{- $author_name :=  }}
  {{- $author_name }}
{{- end -}}`
	if err := os.WriteFile(filepath.Join(layoutsDir, "author.html"), []byte(tmpl), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := PatchThemeCompat(PatchThemeCompatOptions{
		WorkDir:   workDir,
		ThemeName: themeName,
	})
	if err != nil {
		t.Fatalf("PatchThemeCompat: %v", err)
	}
	if len(report.PatchesApplied) != 1 {
		t.Fatalf("PatchesApplied = %d, want 1", len(report.PatchesApplied))
	}
	if report.PatchesApplied[0].PatchID != "var-author-name-empty" {
		t.Fatalf("PatchID = %q, want var-author-name-empty", report.PatchesApplied[0].PatchID)
	}

	patched, _ := os.ReadFile(filepath.Join(layoutsDir, "author.html"))
	content := string(patched)
	if strings.Contains(content, "$author_name :=  }}") || !strings.Contains(content, "$author_name := $author") {
		t.Fatalf("author assignment was not repaired:\n%s", content)
	}
}

func TestPatchThemeCompat_TaxonomyAndPagerCurrent(t *testing.T) {
	workDir := t.TempDir()
	themeName := "pager-theme"
	layoutsDir := filepath.Join(workDir, "themes", themeName, "layouts", "partials")
	if err := os.MkdirAll(layoutsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	listDir := filepath.Join(workDir, "themes", themeName, "layouts", "_default")
	if err := os.MkdirAll(listDir, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(listDir, "list.html"), []byte(`{{ if .Taxonomy }}{{ .Taxonomy }}{{ end }}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layoutsDir, "pagination.html"), []byte(`{{ range .Pagers }}{{ if .IsCurrent }}{{ .Number }}{{ end }}{{ end }}`), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := PatchThemeCompat(PatchThemeCompatOptions{
		WorkDir:   workDir,
		ThemeName: themeName,
	})
	if err != nil {
		t.Fatalf("PatchThemeCompat: %v", err)
	}
	if len(report.PatchesApplied) != 3 {
		t.Fatalf("PatchesApplied = %d, want 3: %+v", len(report.PatchesApplied), report.PatchesApplied)
	}

	listPatched, _ := os.ReadFile(filepath.Join(listDir, "list.html"))
	if strings.Contains(string(listPatched), ".Taxonomy") || !strings.Contains(string(listPatched), ".Data.Singular") {
		t.Fatalf("unexpected list patch:\n%s", listPatched)
	}
	pagerPatched, _ := os.ReadFile(filepath.Join(layoutsDir, "pagination.html"))
	if strings.Contains(string(pagerPatched), ".IsCurrent") ||
		strings.Contains(string(pagerPatched), ".Number") ||
		!strings.Contains(string(pagerPatched), `eq .PageNumber $.PageNumber`) {
		t.Fatalf("unexpected pager patch:\n%s", pagerPatched)
	}
}

func TestPatchThemeCompat_PagerNumberAndGetPageRootPath(t *testing.T) {
	workDir := t.TempDir()
	themeName := "mixed-theme"
	layoutsDir := filepath.Join(workDir, "themes", themeName, "layouts", "partials")
	if err := os.MkdirAll(layoutsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	tmpl := `{{ range .Pagers }}{{ .Number }}{{ end }}
{{ $faq := site.GetPage "page" "bgp" }}`
	if err := os.WriteFile(filepath.Join(layoutsDir, "legacy.html"), []byte(tmpl), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := PatchThemeCompat(PatchThemeCompatOptions{
		WorkDir:   workDir,
		ThemeName: themeName,
	})
	if err != nil {
		t.Fatalf("PatchThemeCompat: %v", err)
	}
	if len(report.PatchesApplied) != 2 {
		t.Fatalf("PatchesApplied = %d, want 2", len(report.PatchesApplied))
	}

	patched, _ := os.ReadFile(filepath.Join(layoutsDir, "legacy.html"))
	content := string(patched)
	for _, old := range []string{".Number", `site.GetPage "page" "bgp"`} {
		if strings.Contains(content, old) {
			t.Fatalf("patched file still contains %s:\n%s", old, content)
		}
	}
	for _, want := range []string{".PageNumber", `site.GetPage "/bgp"`} {
		if !strings.Contains(content, want) {
			t.Fatalf("patched file missing %s:\n%s", want, content)
		}
	}
}

func TestPatchThemeCompat_PangDisablesRootIndex(t *testing.T) {
	workDir := t.TempDir()
	layoutsDir := filepath.Join(workDir, "themes", "pang", "layouts")
	if err := os.MkdirAll(layoutsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layoutsDir, "index.html"), []byte(`{{ define "main" }}pang home{{ end }}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layoutsDir, "list.html"), []byte(`{{ define "main" }}list{{ end }}`), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := PatchThemeCompat(PatchThemeCompatOptions{
		WorkDir:   workDir,
		ThemeName: "pang",
	})
	if err != nil {
		t.Fatalf("PatchThemeCompat: %v", err)
	}
	if len(report.PatchesApplied) != 1 {
		t.Fatalf("PatchesApplied = %d, want 1", len(report.PatchesApplied))
	}
	if report.PatchesApplied[0].PatchID != "pang-disable-root-index" {
		t.Fatalf("PatchID = %q, want pang-disable-root-index", report.PatchesApplied[0].PatchID)
	}
	if _, err := os.Stat(filepath.Join(layoutsDir, "index.html")); !os.IsNotExist(err) {
		t.Fatalf("pang index.html should be disabled, stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(layoutsDir, "index.html.cms-disabled")); err != nil {
		t.Fatalf("disabled pang index missing: %v", err)
	}
}

func TestPatchThemeCompat_DoesNotDisableOtherThemeRootIndex(t *testing.T) {
	workDir := t.TempDir()
	layoutsDir := filepath.Join(workDir, "themes", "other", "layouts")
	if err := os.MkdirAll(layoutsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layoutsDir, "index.html"), []byte(`{{ define "main" }}theme home{{ end }}`), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := PatchThemeCompat(PatchThemeCompatOptions{
		WorkDir:   workDir,
		ThemeName: "other",
	})
	if err != nil {
		t.Fatalf("PatchThemeCompat: %v", err)
	}
	if len(report.PatchesApplied) != 0 {
		t.Fatalf("PatchesApplied = %d, want 0", len(report.PatchesApplied))
	}
	if _, err := os.Stat(filepath.Join(layoutsDir, "index.html")); err != nil {
		t.Fatalf("other theme index should remain: %v", err)
	}
}

func TestPatchThemeCompat_PlatformDocsFixture(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	sourceTheme := filepath.Join(repoRoot, "themes", "platform-docs")
	if info, err := os.Stat(sourceTheme); err != nil || !info.IsDir() {
		t.Skip("platform-docs fixture theme not present")
	}

	workDir := t.TempDir()
	targetTheme := filepath.Join(workDir, "themes", "platform-docs")
	if err := copyDir(sourceTheme, targetTheme); err != nil {
		t.Fatalf("copy platform-docs fixture: %v", err)
	}

	report, err := PatchThemeCompat(PatchThemeCompatOptions{
		WorkDir:   workDir,
		ThemeName: "platform-docs",
	})
	if err != nil {
		t.Fatalf("PatchThemeCompat: %v", err)
	}
	if len(report.PatchesApplied) == 0 {
		t.Fatalf("expected platform-docs compatibility patches")
	}

	for _, rel := range []string{
		"layouts/_default/list.html",
		"layouts/partials/pagination.html",
	} {
		body, err := os.ReadFile(filepath.Join(targetTheme, rel))
		if err != nil {
			t.Fatalf("read patched %s: %v", rel, err)
		}
		text := string(body)
		if strings.Contains(text, ".Taxonomy") || strings.Contains(text, ".IsCurrent") || strings.Contains(text, ".Number") {
			t.Fatalf("platform-docs fixture still has legacy fields in %s:\n%s", rel, text)
		}
	}
}

func TestPatchThemeCompatForBuildErrorAppliesGetPageAmbiguityRule(t *testing.T) {
	workDir := t.TempDir()
	themeName := "pang"
	layoutsDir := filepath.Join(workDir, "themes", themeName, "layouts", "status")
	if err := os.MkdirAll(layoutsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	tmpl := `{{ $faq := site.GetPage "page" "bgp" }}`
	if err := os.WriteFile(filepath.Join(layoutsDir, "network.html"), []byte(tmpl), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := PatchThemeCompatForBuildError(PatchThemeCompatOptions{
		WorkDir:   workDir,
		ThemeName: themeName,
	}, `error calling GetPage: page reference "bgp" is ambiguous`)
	if err != nil {
		t.Fatalf("PatchThemeCompatForBuildError: %v", err)
	}
	if len(report.PatchesApplied) != 1 {
		t.Fatalf("PatchesApplied = %d, want 1", len(report.PatchesApplied))
	}
	if report.PatchesApplied[0].PatchID != "site-getpage-page-root-path" {
		t.Fatalf("PatchID = %q, want site-getpage-page-root-path", report.PatchesApplied[0].PatchID)
	}

	patched, _ := os.ReadFile(filepath.Join(layoutsDir, "network.html"))
	content := string(patched)
	if strings.Contains(content, `site.GetPage "page" "bgp"`) || !strings.Contains(content, `site.GetPage "/bgp"`) {
		t.Fatalf("GetPage lookup was not repaired:\n%s", content)
	}
}

func TestPatchThemeCompatForBuildErrorRepairsEmptyAuthorNameAssignment(t *testing.T) {
	workDir := t.TempDir()
	themeName := "pang"
	layoutsDir := filepath.Join(workDir, "themes", themeName, "layouts", "partials", "utils")
	if err := os.MkdirAll(layoutsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	tmpl := `{{- $author := (.Params.author | default .Site.Params.author)}}
{{- $author_name :=  }}`
	if err := os.WriteFile(filepath.Join(layoutsDir, "author.html"), []byte(tmpl), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := PatchThemeCompatForBuildError(PatchThemeCompatOptions{
		WorkDir:   workDir,
		ThemeName: themeName,
	}, `template: _partials/utils/author.html:3: missing value for command`)
	if err != nil {
		t.Fatalf("PatchThemeCompatForBuildError: %v", err)
	}
	if len(report.PatchesApplied) != 1 {
		t.Fatalf("PatchesApplied = %d, want 1", len(report.PatchesApplied))
	}
	if report.PatchesApplied[0].PatchID != "var-author-name-empty" {
		t.Fatalf("PatchID = %q, want var-author-name-empty", report.PatchesApplied[0].PatchID)
	}

	patched, _ := os.ReadFile(filepath.Join(layoutsDir, "author.html"))
	content := string(patched)
	if strings.Contains(content, "$author_name :=  }}") || !strings.Contains(content, "$author_name := $author") {
		t.Fatalf("author assignment was not repaired:\n%s", content)
	}
}

func TestPatchThemeCompatForBuildErrorAppliesTriggeredRule(t *testing.T) {
	workDir := t.TempDir()
	themeName := "retry-theme"
	layoutsDir := filepath.Join(workDir, "themes", themeName, "layouts", "_default")
	if err := os.MkdirAll(layoutsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	tmpl := `{{ if contains .Slug "-zh" }}zh{{ end }}`
	if err := os.WriteFile(filepath.Join(layoutsDir, "list.xml"), []byte(tmpl), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := PatchThemeCompatForBuildError(PatchThemeCompatOptions{
		WorkDir:   workDir,
		ThemeName: themeName,
	}, `Error: parse failed: template: layouts/_default/list.xml:1: function "contains" not defined`)
	if err != nil {
		t.Fatalf("PatchThemeCompatForBuildError: %v", err)
	}
	if len(report.PatchesApplied) != 1 {
		t.Fatalf("PatchesApplied = %d, want 1", len(report.PatchesApplied))
	}
	if report.PatchesApplied[0].PatchID != "func-contains-in" {
		t.Fatalf("PatchID = %q, want func-contains-in", report.PatchesApplied[0].PatchID)
	}

	patched, _ := os.ReadFile(filepath.Join(layoutsDir, "list.xml"))
	content := string(patched)
	if strings.Contains(content, "contains .Slug") || !strings.Contains(content, "in .Slug") {
		t.Fatalf("unexpected patched content:\n%s", content)
	}
}

func TestPatchThemeCompatForBuildErrorNoMatch(t *testing.T) {
	report, err := PatchThemeCompatForBuildError(PatchThemeCompatOptions{
		WorkDir:   t.TempDir(),
		ThemeName: "theme",
	}, "Error: unrelated")
	if err != nil {
		t.Fatal(err)
	}
	if len(report.PatchesApplied) != 0 || report.FilesScanned != 0 {
		t.Fatalf("expected empty report, got %+v", report)
	}
}

func TestPatchThemeCompat_NoTheme(t *testing.T) {
	report, err := PatchThemeCompat(PatchThemeCompatOptions{
		WorkDir:   t.TempDir(),
		ThemeName: "",
	})
	if err != nil {
		t.Fatal(err)
	}
	if report.FilesScanned != 0 {
		t.Errorf("FilesScanned = %d, want 0", report.FilesScanned)
	}
}

func TestPatchThemeCompat_CleanTemplate(t *testing.T) {
	workDir := t.TempDir()
	themeName := "clean-theme"
	layoutsDir := filepath.Join(workDir, "themes", themeName, "layouts")
	if err := os.MkdirAll(layoutsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// A template with no compatibility issues
	tmpl := `<!DOCTYPE html>
<html>
<head><title>{{ .Title }}</title></head>
<body>{{ block "main" . }}{{ end }}</body>
</html>`
	if err := os.WriteFile(filepath.Join(layoutsDir, "baseof.html"), []byte(tmpl), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := PatchThemeCompat(PatchThemeCompatOptions{
		WorkDir:   workDir,
		ThemeName: themeName,
	})
	if err != nil {
		t.Fatal(err)
	}

	if report.FilesScanned != 1 {
		t.Errorf("FilesScanned = %d, want 1", report.FilesScanned)
	}
	if report.FilesPatched != 0 {
		t.Errorf("FilesPatched = %d, want 0", report.FilesPatched)
	}
}

func TestPatchThemeCompat_Symlink(t *testing.T) {
	// Create the "real" theme directory outside the workspace
	realTheme := t.TempDir()
	layoutsDir := filepath.Join(realTheme, "layouts")
	if err := os.MkdirAll(layoutsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	tmpl := `{{ if .Site.IsServer }}dev{{ end }}`
	if err := os.WriteFile(filepath.Join(layoutsDir, "baseof.html"), []byte(tmpl), 0o644); err != nil {
		t.Fatal(err)
	}

	// Create workspace with symlink to the real theme
	workDir := t.TempDir()
	themesDir := filepath.Join(workDir, "themes")
	if err := os.MkdirAll(themesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realTheme, filepath.Join(themesDir, "sym-theme")); err != nil {
		t.Skip("symlinks not supported")
	}

	report, err := PatchThemeCompat(PatchThemeCompatOptions{
		WorkDir:   workDir,
		ThemeName: "sym-theme",
	})
	if err != nil {
		t.Fatalf("PatchThemeCompat: %v", err)
	}

	if report.FilesPatched != 1 {
		t.Errorf("FilesPatched = %d, want 1", report.FilesPatched)
	}

	// Verify the original theme was NOT modified
	original, _ := os.ReadFile(filepath.Join(realTheme, "layouts", "baseof.html"))
	if !strings.Contains(string(original), ".Site.IsServer") {
		t.Error("original theme was modified — should remain untouched")
	}

	// Verify the workspace copy was patched
	patched, _ := os.ReadFile(filepath.Join(workDir, "themes", "sym-theme", "layouts", "baseof.html"))
	if strings.Contains(string(patched), ".Site.IsServer") {
		t.Error("workspace copy still contains .Site.IsServer")
	}
}
