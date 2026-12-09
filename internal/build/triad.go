package build

// triad.go — Layer 1 triad consistency check (home / list / menu).
//
// After fallback layouts are injected and menus are resolved, ensure the
// "discovery loop" — visitor lands on home, navigates via menu, reaches a
// list page, drills into a single — is unbroken.
//
// Severity policy:
//
//   - Auto-built menus that point to unrenderable URLs → ERROR. The CMS
//     generated these so any failure is our bug.
//
//   - Creator-set menus that point to unrenderable URLs → WARNING. Creators
//     legitimately reference future pages, external URLs, or third-party
//     anchors; we should not block their build.
//
// External URLs (containing "://" or starting with "//" / "mailto:" /
// "tel:") are skipped entirely.
//
// See docs/theme-fallback-architecture.md §4.3.7 / §5.4.

import (
	"fmt"
	"strings"
)

// Diagnostic is a single build-time observation. Stored in
// build_jobs.diagnostics_json and surfaced to the creator dashboard.
type Diagnostic struct {
	Severity string `json:"severity"` // "error" | "warning" | "info"
	Code     string `json:"code"`
	Message  string `json:"message"`
}

// TriadCheckOptions parameters for ValidateMenuTriad.
type TriadCheckOptions struct {
	// Menus is the resolved per-language menu set, as produced by
	// BuildAllMenus.
	Menus map[string]map[string][]MenuItem

	// Provenance records the source for each (lang, menu) combination —
	// used to decide error vs warning severity.
	Provenance map[string]map[string]menuSource

	// Layouts is the union of theme + injected fallback layouts (relative
	// paths under layouts/). Use scanThemeLayouts(workDir) ∪
	// scanThemeLayouts(themeDir) to populate.
	Layouts map[string]bool

	// LangPrefixes maps each language code to its URL prefix
	// (e.g. zh→"", en→"/en"). Used to strip prefix before classifying
	// the page kind.
	LangPrefixes map[string]string
}

// ValidateMenuTriad walks every menu item across every (menu, lang) and
// emits a diagnostic for each unrenderable URL.
func ValidateMenuTriad(opts TriadCheckOptions) []Diagnostic {
	var diags []Diagnostic

	for lang, menus := range opts.Menus {
		prefix := ""
		if opts.LangPrefixes != nil {
			prefix = opts.LangPrefixes[lang]
		}
		for menuName, items := range menus {
			source := menuSourceCreator
			if opts.Provenance != nil {
				if perMenu, ok := opts.Provenance[lang]; ok {
					if s, ok := perMenu[menuName]; ok {
						source = s
					}
				}
			}
			for _, item := range items {
				if isExternalURL(item.URL) {
					continue
				}
				kind := classifyURLKind(item.URL, prefix)
				if canRenderKind(opts.Layouts, kind) {
					continue
				}
				severity := "warning"
				if source == menuSourceAuto {
					severity = "error"
				}
				diags = append(diags, Diagnostic{
					Severity: severity,
					Code:     "menu_unreachable",
					Message: fmt.Sprintf(
						"[%s/%s] menu item %q (%s) cannot be rendered: no %s layout available",
						menuName, lang, item.Name, item.URL, kind,
					),
				})
			}
		}
	}
	return diags
}

// urlKind names the Hugo page kind a URL is expected to render.
type urlKind string

const (
	urlKindHome     urlKind = "home"
	urlKindSection  urlKind = "list"
	urlKindTaxonomy urlKind = "taxonomy"
	urlKindTerm     urlKind = "term"
	urlKindSingle   urlKind = "single"
)

// isExternalURL reports whether a URL points outside the site.
func isExternalURL(u string) bool {
	if strings.Contains(u, "://") {
		return true
	}
	if strings.HasPrefix(u, "//") {
		return true
	}
	if strings.HasPrefix(u, "mailto:") || strings.HasPrefix(u, "tel:") {
		return true
	}
	return false
}

// classifyURLKind is the heuristic that maps a URL path to the Hugo page
// kind it would resolve to. Strips the configured language prefix first
// so /en/posts/ classifies the same as /posts/.
//
// Heuristics:
//
//   "/"                     → home
//   "/categories/"          → taxonomy root
//   "/tags/"                → taxonomy root
//   "/categories/<term>/"   → term page
//   "/tags/<term>/"         → term page
//   "/<section>/"           → section (list) — treats it as list because
//                             that's what creators typically intend even
//                             when no section index exists yet.
//   "/<section>/<slug>/"    → single page
//   anything else           → single page (fallback)
func classifyURLKind(rawURL, langPrefix string) urlKind {
	path := rawURL
	// Strip query / fragment
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	if langPrefix != "" && strings.HasPrefix(path, langPrefix) {
		path = strings.TrimPrefix(path, langPrefix)
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if path == "" || path == "/" {
		return urlKindHome
	}

	// Taxonomy roots / terms
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) >= 1 {
		switch parts[0] {
		case "categories", "tags":
			if len(parts) == 1 {
				return urlKindTaxonomy
			}
			return urlKindTerm
		}
	}

	// Heuristic: 1 segment → section list; 2+ segments → single.
	if len(parts) == 1 {
		return urlKindSection
	}
	return urlKindSingle
}

// canRenderKind reports whether the workspace's layouts contain something
// Hugo will pick to render the given kind.
//
// Critically permissive: we accept any layout that Hugo's default lookup
// chain would land on, including the universal _default/list.html /
// _default/single.html fallbacks that the CMS bundle always provides
// (post-injection).
func canRenderKind(layouts map[string]bool, kind urlKind) bool {
	if len(layouts) == 0 {
		return false
	}
	switch kind {
	case urlKindHome:
		return layouts["index.html"] ||
			layouts["_default/home.html"] ||
			layouts["_default/list.html"] ||
			layouts["_default/baseof.html"] // CMS baseof + index.html
	case urlKindSection:
		return layouts["_default/list.html"] ||
			layouts["_default/section.html"]
	case urlKindTaxonomy:
		return layouts["_default/taxonomy.html"] ||
			layouts["_default/list.html"]
	case urlKindTerm:
		return layouts["_default/term.html"] ||
			layouts["_default/list.html"]
	case urlKindSingle:
		return layouts["_default/single.html"] ||
			layouts["page/single.html"] ||
			layouts["post/single.html"] ||
			layouts["posts/single.html"] ||
			layouts["article/single.html"] ||
			layouts["articles/single.html"]
	}
	return false
}

// MergeLayoutSets returns the union of multiple layout maps. Keys are the
// path strings produced by scanThemeLayouts.
func MergeLayoutSets(sets ...map[string]bool) map[string]bool {
	out := map[string]bool{}
	for _, s := range sets {
		for k, v := range s {
			if v {
				out[k] = true
			}
		}
	}
	return out
}
