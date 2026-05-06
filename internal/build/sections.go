package build

// sections.go — Auto-generation of Hugo section and taxonomy term
// `_index.md` files (Layer 1, §4.1 / §4.2).
//
// Hugo refuses to render /posts/ or /categories/<term>/ list pages without
// a section index. Creators don't author these — CMS generates them from
// the content corpus. Theme overrides are honoured: if the theme already
// ships an `_index.md` archetype or the workspace already has one (rare),
// we leave it alone.

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"cms/internal/render"
)

// SectionAutoOptions configures section/_index generation.
type SectionAutoOptions struct {
	WorkDir    string
	Contents   []render.ContentRecord
	Categories []CategoryMeta
	Tags       []TagMeta
	// Labels per section/taxonomy slug → display title. Optional;
	// fallbacks come from menuLabel().
	Labels map[string]string
}

// GenerateSectionIndexes writes /content/<section>/_index.md, taxonomy
// /content/categories/_index.md + per-term /content/categories/<slug>/_index.md
// (and same for tags).
//
// Idempotent: skips files that already exist. Returns the list of paths
// written for diagnostics.
func GenerateSectionIndexes(opts SectionAutoOptions) ([]string, error) {
	written := []string{}

	// 1) Section indexes — derived from distinct content types.
	sections := map[string]bool{}
	for _, c := range opts.Contents {
		sec := sectionForContent(c)
		if sec != "" {
			sections[sec] = true
		}
	}
	for sec := range sections {
		path := filepath.Join(opts.WorkDir, "content", sec, "_index.md")
		if _, err := os.Stat(path); err == nil {
			continue // do not overwrite
		}
		fm := map[string]interface{}{
			"title": sectionTitle(sec, opts.Labels),
			"type":  "section",
		}
		if err := writeFrontMatter(path, fm, ""); err != nil {
			return written, fmt.Errorf("write section %s: %w", sec, err)
		}
		written = append(written, path)
	}

	// 2) Taxonomy root indexes.
	for _, tax := range []string{"categories", "tags"} {
		path := filepath.Join(opts.WorkDir, "content", tax, "_index.md")
		if _, err := os.Stat(path); err == nil {
			continue
		}
		fm := map[string]interface{}{
			"title": sectionTitle(tax, opts.Labels),
			"type":  tax,
		}
		if err := writeFrontMatter(path, fm, ""); err != nil {
			return written, fmt.Errorf("write taxonomy index %s: %w", tax, err)
		}
		written = append(written, path)
	}

	// 3) Per-term indexes.
	for _, cat := range opts.Categories {
		path := filepath.Join(opts.WorkDir, "content", "categories", cat.Slug, "_index.md")
		if _, err := os.Stat(path); err == nil {
			continue
		}
		fm := map[string]interface{}{
			"title": cat.Name,
			"type":  "category",
		}
		if err := writeFrontMatter(path, fm, ""); err != nil {
			return written, fmt.Errorf("write category %s: %w", cat.Slug, err)
		}
		written = append(written, path)
	}
	for _, tag := range opts.Tags {
		path := filepath.Join(opts.WorkDir, "content", "tags", tag.Slug, "_index.md")
		if _, err := os.Stat(path); err == nil {
			continue
		}
		fm := map[string]interface{}{
			"title": tag.Name,
			"type":  "tag",
		}
		if err := writeFrontMatter(path, fm, ""); err != nil {
			return written, fmt.Errorf("write tag %s: %w", tag.Slug, err)
		}
		written = append(written, path)
	}

	sort.Strings(written)
	return written, nil
}

// sectionForContent maps a content record to its section directory.
//
// Pluralisation: posts goes under "posts/", articles under "articles/".
// Pages don't get a section index — they're written directly under content/<slug>/.
func sectionForContent(c render.ContentRecord) string {
	t := strings.ToLower(strings.TrimSpace(c.Type))
	switch t {
	case "post", "posts":
		return "posts"
	case "article", "articles":
		return "articles"
	case "page", "pages":
		return ""
	default:
		// Unknown types default to their type name (pluralised heuristically).
		if t == "" {
			return ""
		}
		if !strings.HasSuffix(t, "s") {
			return t + "s"
		}
		return t
	}
}

func sectionTitle(slug string, labels map[string]string) string {
	if labels != nil {
		if v, ok := labels[slug]; ok && v != "" {
			return v
		}
	}
	// Reuse the menu builder's builtin label table for a sensible default.
	if v := menuLabel("zh", slug, nil); v != slug {
		return v
	}
	return strings.Title(slug)
}
