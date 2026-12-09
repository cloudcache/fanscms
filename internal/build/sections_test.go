package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cms/internal/render"
	"cms/internal/template"
)

func TestGenerateSectionIndexes_PostsAndTaxonomy(t *testing.T) {
	wd := t.TempDir()
	written, err := GenerateSectionIndexes(SectionAutoOptions{
		WorkDir: wd,
		Contents: []render.ContentRecord{
			{Slug: "a", Type: "post"},
			{Slug: "b", Type: "post"},
			{Slug: "c", Type: "article"},   // article normalises to "posts"
			{Slug: "about", Type: "page"},   // page → no section index
		},
		Categories: []CategoryMeta{{Slug: "tech", Name: "Tech"}},
		Tags:       []TagMeta{{Slug: "go", Name: "Go"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Should have written: posts/_index (both post and article types),
	// categories/_index, tags/_index, categories/tech/_index, tags/go/_index
	wantSubstrings := []string{
		"content/posts/_index.md",
		"content/categories/_index.md",
		"content/tags/_index.md",
		"content/categories/tech/_index.md",
		"content/tags/go/_index.md",
	}
	for _, want := range wantSubstrings {
		path := filepath.Join(wd, filepath.FromSlash(want))
		if _, err := os.Stat(path); err != nil {
			t.Errorf("expected %s to exist: %v", want, err)
		}
		found := false
		for _, w := range written {
			if strings.Contains(filepath.ToSlash(w), want) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected %s in written list, got %v", want, written)
		}
	}

	// "articles" should NOT exist — article type maps to "posts"
	articlesPath := filepath.Join(wd, "content/articles/_index.md")
	if _, err := os.Stat(articlesPath); err == nil {
		t.Error("content/articles/_index.md should NOT exist — article normalises to posts")
	}

	// Verify content of one index
	body, _ := os.ReadFile(filepath.Join(wd, "content/categories/tech/_index.md"))
	if !strings.Contains(string(body), "title: Tech") {
		t.Errorf("category term index should have category name as title, got: %s", body)
	}
	if !strings.Contains(string(body), "type: category") {
		t.Errorf("category term index should have type=category, got: %s", body)
	}
}

func TestGenerateSectionIndexes_DoesNotOverwriteExisting(t *testing.T) {
	wd := t.TempDir()
	existing := filepath.Join(wd, "content/posts/_index.md")
	if err := os.MkdirAll(filepath.Dir(existing), 0o755); err != nil {
		t.Fatal(err)
	}
	originalBody := "---\ntitle: Custom posts title\n---\n\nManually authored\n"
	if err := os.WriteFile(existing, []byte(originalBody), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := GenerateSectionIndexes(SectionAutoOptions{
		WorkDir:  wd,
		Contents: []render.ContentRecord{{Slug: "x", Type: "post"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	body, _ := os.ReadFile(existing)
	if string(body) != originalBody {
		t.Errorf("existing _index.md was overwritten:\n got: %s\nwant: %s", body, originalBody)
	}
}

func TestResolveContentSection(t *testing.T) {
	cases := []struct {
		name       string
		record     render.ContentRecord
		wantSection string
	}{
		{
			name:        "post type no category → posts",
			record:      render.ContentRecord{Type: "post"},
			wantSection: "posts",
		},
		{
			name:        "article type no category → posts",
			record:      render.ContentRecord{Type: "article"},
			wantSection: "posts",
		},
		{
			name:        "page type → empty (root)",
			record:      render.ContentRecord{Type: "page"},
			wantSection: "",
		},
		{
			name:        "empty type → empty",
			record:      render.ContentRecord{Type: ""},
			wantSection: "",
		},
		{
			name: "has category → uses category slug",
			record: render.ContentRecord{
				Type: "post",
				Categories: []template.CategoryContext{
					{Slug: "tech"},
				},
			},
			wantSection: "tech",
		},
		{
			name: "has category blog → blog",
			record: render.ContentRecord{
				Type: "article",
				Categories: []template.CategoryContext{
					{Slug: "blog"},
					{Slug: "tech"},
				},
			},
			wantSection: "blog", // primary (first) category wins
		},
		{
			name: "page with category → uses category",
			record: render.ContentRecord{
				Type: "page",
				Categories: []template.CategoryContext{
					{Slug: "docs"},
				},
			},
			wantSection: "docs",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := resolveContentSection(tc.record)
			if got != tc.wantSection {
				t.Errorf("resolveContentSection() = %q, want %q", got, tc.wantSection)
			}
		})
	}
}
