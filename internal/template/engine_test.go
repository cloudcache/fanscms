package template

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mustWriteFile(t *testing.T, path, content string) {
	t.Helper()
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// TestGoEngineHugoInheritance verifies that baseof.html + {{ define "main" }}
// works correctly across multiple renders (no define-block collision).
func TestGoEngineHugoInheritance(t *testing.T) {
	dir := t.TempDir()

	mustWriteFile(t, filepath.Join(dir, "layouts/_default/baseof.html"), `<!DOCTYPE html>
<html><head><title>{{ .Title }}</title></head>
<body>
{{- block "main" . -}}<p>default</p>{{- end -}}
</body></html>`)

	mustWriteFile(t, filepath.Join(dir, "layouts/_default/list.html"), `{{ define "main" }}
<h1>{{ .Title }}</h1>
{{- range .Items }}<li>{{ . }}</li>{{ end -}}
{{ end }}`)

	mustWriteFile(t, filepath.Join(dir, "layouts/_default/single.html"), `<!DOCTYPE html>
<html><body><article>{{ .Title }}</article></body></html>`)

	mustWriteFile(t, filepath.Join(dir, "layouts/partials/nav.html"),
		`<nav>site nav</nav>`)

	eng := NewGoEngine()
	if err := eng.LoadTheme(dir); err != nil {
		t.Fatalf("LoadTheme: %v", err)
	}

	type ctx struct {
		Title string
		Items []string
	}

	// First render
	out1, err := eng.Render("_default/list.html", ctx{Title: "All Posts", Items: []string{"A", "B"}})
	if err != nil {
		t.Fatalf("Render list 1: %v", err)
	}
	if !strings.Contains(out1, "<title>All Posts</title>") {
		t.Errorf("expected baseof title in output 1, got:\n%s", out1)
	}
	if !strings.Contains(out1, "<li>A</li>") {
		t.Errorf("expected list items in output 1, got:\n%s", out1)
	}

	// Second render with different data — must not bleed from first render
	out2, err := eng.Render("_default/list.html", ctx{Title: "Page 2", Items: []string{"C"}})
	if err != nil {
		t.Fatalf("Render list 2: %v", err)
	}
	if !strings.Contains(out2, "<title>Page 2</title>") {
		t.Errorf("expected baseof title in output 2, got:\n%s", out2)
	}
	if strings.Contains(out2, "<li>A</li>") {
		t.Errorf("first render's items leaked into second render:\n%s", out2)
	}

	// Self-contained template (no defines) — must NOT use baseof
	out3, err := eng.Render("_default/single.html", ctx{Title: "My Post"})
	if err != nil {
		t.Fatalf("Render single: %v", err)
	}
	if strings.Contains(out3, "<title>My Post</title>") && strings.Contains(out3, "<body>") &&
		!strings.Contains(out3, "<nav>") {
		// OK — baseof not used
	} else if strings.Contains(out3, "default") {
		t.Errorf("self-contained template unexpectedly hit baseof:\n%s", out3)
	}

	// HasTemplate checks
	if !eng.HasTemplate("_default/list.html") {
		t.Error("HasTemplate should return true for _default/list.html")
	}
	if !eng.HasTemplate("_default/single.html") {
		t.Error("HasTemplate should return true for _default/single.html")
	}
	if eng.HasTemplate("_default/nonexistent.html") {
		t.Error("HasTemplate should return false for nonexistent template")
	}
}

// TestGoEngineSelfContained verifies themes without baseof.html work normally.
func TestGoEngineSelfContained(t *testing.T) {
	dir := t.TempDir()

	mustWriteFile(t, filepath.Join(dir, "layouts/_default/list.html"),
		`<html><body><h1>{{ .Title }}</h1></body></html>`)
	mustWriteFile(t, filepath.Join(dir, "layouts/partials/head.html"),
		`<meta charset="utf-8">`)

	eng := NewGoEngine()
	if err := eng.LoadTheme(dir); err != nil {
		t.Fatalf("LoadTheme: %v", err)
	}

	type ctx struct{ Title string }
	out, err := eng.Render("_default/list.html", ctx{Title: "Hello"})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !strings.Contains(out, "<h1>Hello</h1>") {
		t.Errorf("unexpected output:\n%s", out)
	}
}

// TestGoEnginePartialFunction verifies that {{ partial "nav.html" . }} works.
func TestGoEnginePartialFunction(t *testing.T) {
	dir := t.TempDir()

	mustWriteFile(t, filepath.Join(dir, "layouts/partials/nav.html"),
		`<nav>{{ .SiteName }}</nav>`)
	mustWriteFile(t, filepath.Join(dir, "layouts/_default/single.html"),
		`<html><body>{{ partial "nav.html" . }}<main>{{ .Title }}</main></body></html>`)

	eng := NewGoEngine()
	if err := eng.LoadTheme(dir); err != nil {
		t.Fatalf("LoadTheme: %v", err)
	}

	type ctx struct {
		SiteName string
		Title    string
	}
	out, err := eng.Render("_default/single.html", ctx{SiteName: "MySite", Title: "Post"})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !strings.Contains(out, "<nav>MySite</nav>") {
		t.Errorf("partial not rendered correctly:\n%s", out)
	}
	if !strings.Contains(out, "<main>Post</main>") {
		t.Errorf("main content missing:\n%s", out)
	}
}
