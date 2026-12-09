package workspace

import (
	"strings"
	"testing"
)

func TestSanitizeOverlayRelativePath(t *testing.T) {
	cases := map[string]string{
		"posts/hello/index.md":    "posts/hello/index.md",
		"posts/../hello/index.md": "hello/index.md",
		"posts/../../etc/passwd":  "",
		"../secret":               "",
		"/abs/path":               "",
		"":                        "",
	}
	for in, want := range cases {
		if got := sanitizeOverlayRelativePath(in); got != want {
			t.Fatalf("sanitize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolveOverlayRelativePathRejectsTraversal(t *testing.T) {
	logical := "posts/../../etc/passwd"
	row := overlayContentRow{LogicalPath: &logical, Slug: "x"}
	if got := resolveOverlayRelativePath(row); strings.Contains(got, "..") {
		t.Fatalf("resolved path escaped: %q", got)
	}
	slug := "../../etc"
	row2 := overlayContentRow{Slug: slug}
	if got := resolveOverlayRelativePath(row2); strings.Contains(got, "..") {
		t.Fatalf("slug fallback escaped: %q", got)
	}
}
