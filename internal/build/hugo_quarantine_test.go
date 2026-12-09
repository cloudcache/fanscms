package build

import (
	"os"
	"path/filepath"
	"testing"
)

func setupQuarantineDir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, rel := range []string{"content/posts/bad.md", "content/posts/good.md", "themes/demo/layouts/x.md"} {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	return root
}

func TestQuarantineFailedContent_RemovesOffendingContent(t *testing.T) {
	root := setupQuarantineDir(t)
	out := `ERROR 2026/01/01 failed to render pages: render of "page" failed: ` +
		`content/posts/bad.md:12:3: execute of template failed`

	rel := quarantineFailedContent(root, out)
	if rel != "posts/bad.md" {
		t.Fatalf("quarantined = %q, want posts/bad.md", rel)
	}
	if _, err := os.Stat(filepath.Join(root, "content", "posts", "bad.md")); !os.IsNotExist(err) {
		t.Fatal("bad.md should have been removed")
	}
	if _, err := os.Stat(filepath.Join(root, "content", "posts", "good.md")); err != nil {
		t.Fatal("good.md must not be removed")
	}
	if _, err := os.Stat(filepath.Join(root, "themes", "demo", "layouts", "x.md")); err != nil {
		t.Fatal("theme files must never be removed")
	}
}

func TestQuarantineFailedContent_PrefersErrorLine(t *testing.T) {
	root := setupQuarantineDir(t)
	out := "WARN deprecated content/posts/good.md\n" +
		"ERROR failed to render content/posts/bad.md:1:1: bad shortcode"
	rel := quarantineFailedContent(root, out)
	if rel != "posts/bad.md" {
		t.Fatalf("quarantined = %q, want posts/bad.md", rel)
	}
	if _, err := os.Stat(filepath.Join(root, "content", "posts", "good.md")); err != nil {
		t.Fatal("WARN-referenced good.md must not be removed")
	}
}

func TestQuarantineFailedContent_NoContentPath(t *testing.T) {
	root := setupQuarantineDir(t)
	if rel := quarantineFailedContent(root, "ERROR: template not found"); rel != "" {
		t.Fatalf("quarantined = %q, want empty", rel)
	}
	if _, err := os.Stat(filepath.Join(root, "content", "posts", "bad.md")); err != nil {
		t.Fatal("nothing should be removed when no content path is present")
	}
}

func TestQuarantineFailedContent_IgnoresThemePath(t *testing.T) {
	root := setupQuarantineDir(t)
	out := "ERROR failed: themes/demo/layouts/x.md:3:1: bad template"
	if rel := quarantineFailedContent(root, out); rel != "" {
		t.Fatalf("quarantined = %q, want empty (theme path)", rel)
	}
	if _, err := os.Stat(filepath.Join(root, "themes", "demo", "layouts", "x.md")); err != nil {
		t.Fatal("theme file must not be removed")
	}
}
