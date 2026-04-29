package template

// go_engine_softctx.go — "soft context" for Hugo theme compatibility
//
// Root problem
// ────────────
// Go's html/template returns a hard error when a template accesses a struct
// field that doesn't exist (e.g. {{ .Keywords }} on *ListContext).  Hugo
// community themes use dozens of page-level fields we haven't all implemented,
// so we see a never-ending stream of "can't evaluate field X" build failures.
//
// The fix
// ───────
// Go's html/template returns nil (not an error) when a template accesses a
// key that is absent from a map[string]interface{}.  By converting our typed
// contexts to "soft maps" before passing them to ExecuteTemplate, ALL unknown
// field accesses silently return nil/empty instead of crashing the build.
//
// Our real field values are still present (copied by reflection), and the
// methods that templates call (Paginate, GetPage, Scratch, …) are registered
// as function values in the map so they remain callable.
//
// SiteContext is similarly converted so {{ .Site.AnyUnknownField }} is safe.

import (
	gotemplate "html/template"
	"reflect"
)

// ---------------------------------------------------------------------------
// Public entry point
// ---------------------------------------------------------------------------

// ToSoftMap converts a *PageContext or *ListContext (or any supported context
// value) into a map[string]interface{} so that Hugo themes can access
// arbitrary fields without triggering a "can't evaluate field" hard error.
//
// Lookup order inside a rendered template:
//  1. Real struct fields copied by reflection → their actual values
//  2. Hugo-standard stubs inserted explicitly  → typed zero values
//  3. Anything else                            → nil  (map miss, no error)
func ToSoftMap(ctx interface{}) interface{} {
	switch v := ctx.(type) {
	case *PageContext:
		if v == nil {
			return ctx
		}
		return pageToSoftMap(v)
	case *ListContext:
		if v == nil {
			return ctx
		}
		return listToSoftMap(v)
	default:
		return ctx
	}
}

// ---------------------------------------------------------------------------
// SiteContext → soft map
// ---------------------------------------------------------------------------

func siteToSoftMap(s *SiteContext) map[string]interface{} {
	if s == nil {
		return map[string]interface{}{}
	}
	m := reflectFields(s)

	// Methods that templates call as {{ .Site.GetPage … }}
	m["GetPage"] = func(args ...string) *PageSummary { return s.GetPage(args...) }

	// Hugo stubs for site-level fields themes might access
	hugoSiteStubs(m, s)

	return m
}

// ---------------------------------------------------------------------------
// PageContext → soft map
// ---------------------------------------------------------------------------

func pageToSoftMap(p *PageContext) map[string]interface{} {
	m := reflectFields(p)

	// Nested soft maps
	m["Site"] = siteToSoftMap(p.Site)

	// Ensure Scratch is always available
	if p.Scratch == nil {
		p.Scratch = newScratchPad()
	}
	m["Scratch"] = p.Scratch
	m["Store"] = p.Scratch // Hugo alias

	// Hugo stubs for page fields themes access
	hugoPageStubs(m, p)

	return m
}

// ---------------------------------------------------------------------------
// ListContext → soft map
// ---------------------------------------------------------------------------

func listToSoftMap(l *ListContext) map[string]interface{} {
	m := reflectFields(l)

	// Nested soft maps
	m["Site"] = siteToSoftMap(l.Site)

	// Ensure Scratch is always available
	if l.Scratch == nil {
		l.Scratch = newScratchPad()
	}
	m["Scratch"] = l.Scratch
	m["Store"] = l.Scratch

	// Paginate method — Hugo themes call {{ $p := .Paginate .Pages 10 }}
	m["Paginate"] = func(args ...interface{}) Paginator { return l.Paginate(args...) }

	// Hugo stubs for list/section fields
	hugoListStubs(m, l)

	return m
}

// ---------------------------------------------------------------------------
// Hugo stubs — zero values for fields community themes commonly access
// ---------------------------------------------------------------------------

func hugoPageStubs(m map[string]interface{}, p *PageContext) {
	set := func(k string, v interface{}) {
		if _, exists := m[k]; !exists {
			m[k] = v
		}
	}

	// Language/locale
	set("Keywords", []string(nil))
	set("Lang", "")
	set("Language", nil)
	set("IsTranslated", false)
	set("Translations", nil)
	set("AllTranslations", nil)
	set("TranslationKey", "")

	// Content metrics
	set("PlainWords", []string(nil))
	set("ReadingTime", 0)
	set("FuzzyWordCount", 0)

	// Navigation / hierarchy
	set("Layout", "")
	set("Path", "")
	set("Dir", "")
	set("Ext", "")
	set("RelPath", "")
	set("BundleType", "")
	set("IsNode", false)
	set("IsAncestor", func(other interface{}) bool { return false })
	set("IsDescendant", func(other interface{}) bool { return false })
	set("InSection", func(section interface{}) bool { return false })
	set("HasInSection", func(section interface{}) bool { return false })
	set("Eq", func(other interface{}) bool { return false })

	// Refs
	set("Ref", func(args ...string) (string, error) { return "", nil })
	set("RelRef", func(args ...string) (string, error) { return "", nil })

	// Resources & media
	set("Resources", nil)
	set("FeaturedImage", nil)
	set("Images", nil)
	set("Videos", nil)
	set("GitInfo", nil)

	// Output
	set("OutputFormats", nil)
	set("AlternativeOutputFormats", nil)
	set("Sitemap", nil)
	set("MediaType", nil)

	// Taxonomy helpers
	set("GetTerms", func(taxonomy string) []TaxonomyTerm { return nil })

	// Render helper (some themes call {{ .Render "image" }} for page resources)
	set("Render", func(name string) (gotemplate.HTML, error) { return "", nil })

	// Shortcode check
	set("HasShortcode", func(name string) bool { return false })

	// Misc
	set("Weight", 0)
	set("PagesInSection", p.Sections)
}

func hugoListStubs(m map[string]interface{}, l *ListContext) {
	set := func(k string, v interface{}) {
		if _, exists := m[k]; !exists {
			m[k] = v
		}
	}

	// Same stubs as page — partials like head.html are shared
	set("Keywords", []string(nil))
	set("Lang", "")
	set("Language", nil)
	set("IsTranslated", false)
	set("Translations", nil)
	set("AllTranslations", nil)
	set("TranslationKey", "")
	set("PlainWords", []string(nil))
	set("ReadingTime", 0)
	set("FuzzyWordCount", 0)
	set("Layout", "")
	set("Path", "")
	set("Dir", "")
	set("Ext", "")
	set("BundleType", "")
	set("IsNode", true)  // list pages are "nodes" in Hugo terminology
	set("IsAncestor", func(other interface{}) bool { return false })
	set("IsDescendant", func(other interface{}) bool { return false })
	set("InSection", func(section interface{}) bool { return false })
	set("Eq", func(other interface{}) bool { return false })
	set("Ref", func(args ...string) (string, error) { return "", nil })
	set("RelRef", func(args ...string) (string, error) { return "", nil })
	set("Resources", nil)
	set("FeaturedImage", nil)
	set("Images", nil)
	set("OutputFormats", nil)
	set("AlternativeOutputFormats", nil)
	set("Sitemap", nil)
	set("GetTerms", func(taxonomy string) []TaxonomyTerm { return nil })
	set("Render", func(name string) (gotemplate.HTML, error) { return "", nil })
	set("HasShortcode", func(name string) bool { return false })
	set("Weight", 0)
	set("GitInfo", nil)
	set("Content", gotemplate.HTML(""))
	set("Plain", "")
	set("TableOfContents", gotemplate.HTML(""))
	set("Truncated", false)
	set("Draft", false)
	set("WordCount", 0)
	set("ReadingTime", 0)
	set("UniqueID", l.Slug)
	set("File", PageFileInfo{})
	set("Type", l.Type)
	set("Next", (*PageSummary)(nil))
	set("Prev", (*PageSummary)(nil))
	set("NextInSection", (*PageSummary)(nil))
	set("PrevInSection", (*PageSummary)(nil))
}

func hugoSiteStubs(m map[string]interface{}, s *SiteContext) {
	set := func(k string, v interface{}) {
		if _, exists := m[k]; !exists {
			m[k] = v
		}
	}

	set("DisqusShortname", "")
	set("GoogleAnalytics", "")
	set("BuildFuture", false)
	set("BuildExpired", false)
	set("BuildDrafts", false)
	set("LastChange", s.BuildTime)
	set("Config", nil)
	set("Hugo", hugoMetaFuncs{})
	set("Taxonomies", s.Taxonomies)
	// Language sub-fields accessible as .Site.Language.Lang etc. are on
	// SiteLanguage struct and handled by reflection.
}

// ---------------------------------------------------------------------------
// Reflection helper
// ---------------------------------------------------------------------------

// reflectFields copies all exported fields from a struct (or pointer to struct)
// into a new map[string]interface{}.  Nested struct values are copied as-is
// (not recursively converted), so method calls on nested structs still work.
func reflectFields(v interface{}) map[string]interface{} {
	m := make(map[string]interface{})
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Ptr || rv.Kind() == reflect.Interface {
		if rv.IsNil() {
			return m
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return m
	}
	rt := rv.Type()
	for i := 0; i < rt.NumField(); i++ {
		f := rt.Field(i)
		if !f.IsExported() {
			continue
		}
		m[f.Name] = rv.Field(i).Interface()
	}
	return m
}
