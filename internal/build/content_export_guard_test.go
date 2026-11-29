package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cms/internal/render"
)

// A single content record must never be able to overwrite the home page, shadow a
// section list, hijack taxonomy roots, or escape the content directory.
func TestExportContentRejectsStructuralAndUnsafePaths(t *testing.T) {
	cases := []struct {
		name    string
		logical string
		kind    string
	}{
		{"home leaf", "index.md", "leaf"},
		{"home branch as article", "_index.md", "leaf"},
		{"section shadow", "posts/index.md", "leaf"},
		{"taxonomy root", "categories/tech/index.md", "leaf"},
		{"tag root", "tags/go/index.md", "leaf"},
		{"escape dotdot", "posts/../../escape.md", "regular"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wd := t.TempDir()
			rec := render.ContentRecord{
				ID:          1,
				Title:       "Bad",
				Slug:        "bad",
				Type:        "post",
				Status:      "published",
				LogicalPath: tc.logical,
				BundleKind:  tc.kind,
			}
			if err := exportContent(wd, t.TempDir(), rec); err == nil {
				t.Fatalf("expected %q to be rejected", tc.logical)
			}
			if _, err := os.Stat(filepath.Join(wd, "escape.md")); !os.IsNotExist(err) {
				t.Fatalf("content escaped the content root for %q", tc.logical)
			}
		})
	}
}

// A genuine branch bundle (imported section metadata) is still allowed.
func TestExportContentAllowsBranchBundle(t *testing.T) {
	wd := t.TempDir()
	rec := render.ContentRecord{
		ID:          2,
		Title:       "Posts",
		Slug:        "posts",
		Type:        "section",
		Status:      "published",
		LogicalPath: "posts/_index.md",
		BundleKind:  "branch",
	}
	if err := exportContent(wd, t.TempDir(), rec); err != nil {
		t.Fatalf("branch bundle should export: %v", err)
	}
	if _, err := os.Stat(filepath.Join(wd, "content", "posts", "_index.md")); err != nil {
		t.Fatalf("branch index missing: %v", err)
	}
}

// Two records resolving to the same target must not fail the build; the duplicate
// is skipped and the first one wins.
func TestExportToHugoSkipsDuplicateTargets(t *testing.T) {
	wd := t.TempDir()
	mk := func(id uint64, title string) render.ContentRecord {
		return render.ContentRecord{
			ID:          id,
			Title:       title,
			Slug:        "dup",
			Type:        "post",
			Status:      "published",
			LogicalPath: "posts/dup.md",
			BundleKind:  "regular",
		}
	}
	if err := ExportToHugo(ExportOptions{
		WorkDir:  wd,
		Contents: []render.ContentRecord{mk(1, "First"), mk(2, "Second")},
	}); err != nil {
		t.Fatalf("ExportToHugo should not fail on a duplicate target: %v", err)
	}
	body, err := os.ReadFile(filepath.Join(wd, "content", "posts", "dup.md"))
	if err != nil {
		t.Fatalf("read target: %v", err)
	}
	if !strings.Contains(string(body), "First") {
		t.Fatalf("expected first record to win, got:\n%s", body)
	}
}

// posts/foo.md (regular) and posts/foo/index.md (leaf) occupy the same URL; Hugo
// rejects duplicate targets, so the exporter must keep only the first.
func TestExportToHugoSkipsDuplicateURLs(t *testing.T) {
	wd := t.TempDir()
	first := render.ContentRecord{
		ID: 1, Title: "First", Slug: "foo", Type: "post", Status: "published",
		LogicalPath: "posts/foo.md", BundleKind: "regular",
	}
	second := render.ContentRecord{
		ID: 2, Title: "Second", Slug: "foo", Type: "post", Status: "published",
		LogicalPath: "posts/foo/index.md", BundleKind: "leaf",
	}
	if err := ExportToHugo(ExportOptions{
		WorkDir:  wd,
		Contents: []render.ContentRecord{first, second},
	}); err != nil {
		t.Fatalf("ExportToHugo: %v", err)
	}
	if _, err := os.Stat(filepath.Join(wd, "content", "posts", "foo.md")); err != nil {
		t.Fatalf("first target missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(wd, "content", "posts", "foo", "index.md")); !os.IsNotExist(err) {
		t.Fatalf("duplicate URL target should have been skipped, stat err=%v", err)
	}
}

// An article whose legacy root alias equals a section URL must not emit that
// alias (Hugo would reject the duplicate target and fail the whole build).
func TestExportToHugoDropsAliasCollidingWithSection(t *testing.T) {
	wd := t.TempDir()
	cats := []CategoryMeta{{Slug: "tech", Name: "Tech"}}
	records := []render.ContentRecord{
		{ID: 1, Title: "Alpha", Slug: "alpha", Type: "post", Status: "published", LogicalPath: "tech/alpha.md", BundleKind: "regular"},
		{ID: 2, Title: "Tech", Slug: "tech", Type: "post", Status: "published"},
	}
	if err := ExportToHugo(ExportOptions{WorkDir: wd, Contents: records, Categories: cats}); err != nil {
		t.Fatalf("ExportToHugo: %v", err)
	}
	body, err := os.ReadFile(filepath.Join(wd, "content", "posts", "tech", "index.md"))
	if err != nil {
		t.Fatalf("read article: %v", err)
	}
	if strings.Contains(string(body), "aliases:") {
		t.Fatalf("alias colliding with /tech/ section should be dropped:\n%s", body)
	}
}
