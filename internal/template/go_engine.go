package template

import (
	"bytes"
	"crypto/md5"      //nolint:gosec // md5 used for Gravatar URLs, not security
	"crypto/sha1"     //nolint:gosec // sha1 used for non-security hashing (Gravatar etc.)
	"crypto/sha256"
	"encoding/base64"
	stdjson "encoding/json"
	"fmt"
	"hash/fnv"
	"html"
	gotemplate "html/template"
	"io/fs"
	"math"
	"math/rand"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"gopkg.in/yaml.v3"
)

// GoEngine is a Hugo-compatible Go html/template engine.
//
// Layout rendering uses per-render cloning so that Hugo-style template
// inheritance (baseof.html + {{ define "main" }}) works correctly across
// different layout types without define-block conflicts.
//
// Internal template sets:
//   - base: partials + baseof.html — shared across renders, cloned per render
//   - rawLayouts: layout name → raw HTML source (excludes partials/baseof)
//   - templates: alias for base (kept for legacy renderPartial compatibility)
type GoEngine struct {
	mu          sync.RWMutex
	base        *gotemplate.Template   // partials + baseof.html; cloned per render
	rawLayouts  map[string]string      // layout name → raw source
	templates   *gotemplate.Template   // = base after LoadTheme; kept for compatibility
	funcMap     gotemplate.FuncMap
	themePath   string
	baseURL     string                 // site base URL for absURL(); set via SetBaseURL
	siteData    map[string]interface{} // loaded from data/ directory
	shortcodes  map[string]*gotemplate.Template
	sandboxed   bool // true = tenant mode, dangerous functions removed

	// partialCache is used by partials.IncludeCached to avoid re-rendering
	// the same partial with identical arguments. The cache key combines partial
	// name, context fingerprint, and optional variant string.
	// Cache is intentionally not cleared between renders — it is a build-level
	// cache. Call ClearPartialCache() between full site builds if needed.
	partialCache   map[string]gotemplate.HTML
	partialCacheMu sync.RWMutex

	// currentSite is updated atomically before each Render call so the
	// top-level {{ site }} template function can return live site data.
	// atomic.Pointer is used because concurrent list / single page renders
	// (even if currently sequential) must not race on this field.
	currentSite atomic.Pointer[SiteContext]
}

// returnSignal is panicked by the {{ return }} template function and caught by
// renderPartial so a partial can return a value to its caller (Hugo ≥ 0.112).
type returnSignal struct{ value interface{} }

// ClearPartialCache discards all cached partial renders. Call between site
// builds when the same engine instance is reused.
func (e *GoEngine) ClearPartialCache() {
	e.partialCacheMu.Lock()
	defer e.partialCacheMu.Unlock()
	e.partialCache = make(map[string]gotemplate.HTML)
}

// SetBaseURL configures the site base URL used by the absURL template function.
// Call this after NewGoEngine and before LoadTheme (or before any Render calls).
// Example: eng.SetBaseURL("https://alice.example.com")
func (e *GoEngine) SetBaseURL(baseURL string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.baseURL = strings.TrimRight(baseURL, "/")
	// Re-register absURL with the new base URL so the closure captures the value.
	e.funcMap["absURL"] = func(s string) string {
		if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
			return s
		}
		if !strings.HasPrefix(s, "/") {
			s = "/" + s
		}
		if e.baseURL == "" {
			return s
		}
		return e.baseURL + s
	}
}

// NewGoEngine creates a new GoEngine with built-in template functions.
func NewGoEngine() *GoEngine {
	e := &GoEngine{
		funcMap:      make(gotemplate.FuncMap),
		shortcodes:   make(map[string]*gotemplate.Template),
		partialCache: make(map[string]gotemplate.HTML),
	}
	e.registerBuiltinFuncs()
	return e
}

// NewSandboxedGoEngine creates a GoEngine suitable for tenant templates.
// It removes dangerous functions (safeHTML, safeCSS, safeJS) that can bypass
// Go's auto-escaping, preventing XSS via tenant-uploaded templates.
func NewSandboxedGoEngine() *GoEngine {
	e := &GoEngine{
		funcMap:      make(gotemplate.FuncMap),
		shortcodes:   make(map[string]*gotemplate.Template),
		partialCache: make(map[string]gotemplate.HTML),
		sandboxed:    true,
	}
	e.registerBuiltinFuncs()

	// Remove dangerous escape-bypass functions
	delete(e.funcMap, "safeHTML")
	delete(e.funcMap, "safeCSS")
	delete(e.funcMap, "safeJS")

	// Replace with no-op versions that always escape
	e.funcMap["safeHTML"] = func(s interface{}) string {
		return fmt.Sprint(s) // returns plain string → auto-escaped by html/template
	}
	e.funcMap["safeCSS"] = func(s interface{}) string {
		return fmt.Sprint(s)
	}
	e.funcMap["safeJS"] = func(s interface{}) string {
		return fmt.Sprint(s)
	}

	return e
}

// registerBuiltinFuncs adds Hugo-compatible template functions.
func (e *GoEngine) registerBuiltinFuncs() {
	// ── Core rendering ───────────────────────────────────────────────────────
	e.funcMap["markdownify"] = funcMarkdownify
	e.funcMap["safeHTML"] = funcSafeHTML
	e.funcMap["safeCSS"] = funcSafeCSS
	e.funcMap["safeJS"] = funcSafeJS
	e.funcMap["highlight"] = funcHighlight

	// ── Date / time ──────────────────────────────────────────────────────────
	e.funcMap["dateFormat"] = funcDateFormat
	e.funcMap["now"] = funcNow
	e.funcMap["time"] = funcTimeConvert // overridden below by time namespace; kept for doc clarity
	e.funcMap["parseTime"] = funcTimeConvert // standalone alias so {{ parseTime "2006-01-02" }} works
	e.funcMap["duration"] = funcDuration

	// ── String — bug fixes ───────────────────────────────────────────────────
	// FIXED: was strings.ToTitle (all-caps); now proper title-case.
	e.funcMap["title"] = funcTitleCase
	// FIXED: was strings.TrimSpace (no cutset); now trim s cutset.
	e.funcMap["trim"] = funcTrim

	// ── String — flat names (Hugo-compatible) ────────────────────────────────
	e.funcMap["lower"] = strings.ToLower
	e.funcMap["upper"] = strings.ToUpper
	e.funcMap["replace"] = funcReplace
	e.funcMap["replaceRE"] = funcReplaceRE
	e.funcMap["split"] = strings.Split
	e.funcMap["delimit"] = funcDelimit
	e.funcMap["truncate"] = funcTruncate
	e.funcMap["plainify"] = funcPlainify
	e.funcMap["humanize"] = funcHumanize
	e.funcMap["urlize"] = funcUrlize
	e.funcMap["anchorize"] = funcAnchorize
	e.funcMap["chomp"] = funcChomp
	e.funcMap["substr"] = funcSubstr
	e.funcMap["trimPrefix"] = funcTrimPrefix
	e.funcMap["trimSuffix"] = funcTrimSuffix
	e.funcMap["trimLeft"] = funcTrimLeft
	e.funcMap["trimRight"] = funcTrimRight
	e.funcMap["findRE"] = funcFindRE
	e.funcMap["findRESubmatch"] = funcFindRESubmatch
	e.funcMap["contains"] = strings.Contains
	e.funcMap["hasPrefix"] = strings.HasPrefix
	e.funcMap["hasSuffix"] = strings.HasSuffix

	// ── Collections ──────────────────────────────────────────────────────────
	e.funcMap["dict"] = funcDict
	e.funcMap["slice"] = funcSlice
	e.funcMap["first"] = funcFirst
	e.funcMap["last"] = funcLast
	e.funcMap["after"] = funcAfter
	e.funcMap["sort"] = funcSort
	// FIXED: was implicit == only; now supports operators.
	e.funcMap["where"] = funcWhereV2
	e.funcMap["default"] = funcDefault
	e.funcMap["isset"] = funcIsset
	e.funcMap["len"] = funcLen
	e.funcMap["in"] = funcIn
	e.funcMap["append"] = funcAppend
	e.funcMap["uniq"] = funcUniq
	e.funcMap["union"] = funcUnion
	e.funcMap["intersect"] = funcIntersect
	e.funcMap["complement"] = funcComplement
	e.funcMap["symdiff"] = funcSymdiff
	e.funcMap["shuffle"] = funcShuffle
	e.funcMap["merge"] = funcMerge
	e.funcMap["group"] = funcGroup

	// ── Arithmetic ───────────────────────────────────────────────────────────
	e.funcMap["add"] = funcAdd
	e.funcMap["sub"] = funcSub
	e.funcMap["mul"] = funcMul
	e.funcMap["div"] = funcDiv
	e.funcMap["mod"] = funcMod
	e.funcMap["seq"] = funcSeq
	// Flat math aliases (also available as math.Abs etc. via mathFuncs namespace)
	e.funcMap["abs"] = funcMathAbs
	e.funcMap["ceil"] = funcMathCeil
	e.funcMap["floor"] = funcMathFloor
	e.funcMap["round"] = funcMathRound
	e.funcMap["sqrt"] = funcMathSqrt
	e.funcMap["pow"] = funcMathPow
	e.funcMap["log"] = funcMathLog
	e.funcMap["max"] = funcMathMax
	e.funcMap["min"] = funcMathMin

	// ── Type conversions ─────────────────────────────────────────────────────
	e.funcMap["int"] = funcConvInt
	e.funcMap["float"] = funcConvFloat
	e.funcMap["string"] = funcConvString
	e.funcMap["bool"] = funcConvBool

	// ── HTML / safety ────────────────────────────────────────────────────────
	e.funcMap["htmlEscape"] = funcHTMLEscape
	e.funcMap["htmlUnescape"] = funcHTMLUnescape
	e.funcMap["safeHTMLAttr"] = funcSafeHTMLAttr
	e.funcMap["safeURL"] = funcSafeURL
	e.funcMap["emojify"] = funcEmojify

	// ── Encoding ─────────────────────────────────────────────────────────────
	e.funcMap["base64Encode"] = funcBase64Encode
	e.funcMap["base64Decode"] = funcBase64Decode
	e.funcMap["jsonify"] = funcJsonify
	e.funcMap["md5"] = funcMD5
	e.funcMap["sha256"] = funcSHA256Hex

	// ── URL helpers ──────────────────────────────────────────────────────────
	e.funcMap["relURL"] = funcRelURL
	e.funcMap["absURL"] = funcAbsURL

	// ── CMS-specific ─────────────────────────────────────────────────────────
	e.funcMap["paidContent"] = funcPaidContent
	e.funcMap["tierCheck"] = funcTierCheck
	e.funcMap["readTime"] = funcReadTime

	// ── Namespaced function objects ──────────────────────────────────────────
	// These allow Hugo-style {{ strings.Count . "x" }}, {{ math.Ceil 2.3 }}, etc.
	// Each namespace is a zero-arg function returning the namespace struct;
	// Go template then accesses methods on it via reflection.
	e.funcMap["strings"] = func() interface{} { return stringsFuncs{} }
	e.funcMap["math"] = func() interface{} { return mathFuncs{} }
	e.funcMap["path"] = func() interface{} { return pathFuncs{} }
	e.funcMap["reflect"] = func() interface{} { return reflectFuncs{} }

	// ── Partial (normal + cached) ─────────────────────────────────────────────
	e.funcMap["partial"] = func(name string, ctx interface{}) (gotemplate.HTML, error) {
		return e.renderPartial(name, ctx)
	}
	// partials.IncludeCached: performance-caching wrapper around partial.
	// Cache key = partial name + JSON-encoded context + optional variant strings.
	// Functionally identical to partial when cache is cold; subsequent calls with
	// the same key return the pre-rendered HTML directly.
	e.funcMap["partials"] = func() interface{} { return &partialsFuncs{engine: e} }

	// ── Resource pipeline stubs (resources.*, js.*, fingerprint, toCSS…) ────
	e.registerResourceFuncs()

	// ── Scratch — per-template mutable key-value store ───────────────────────
	e.registerScratchFuncs()

	// ── Hugo utility functions ────────────────────────────────────────────────
	// cond: ternary conditional — {{ cond condition trueVal falseVal }}
	// Hugo docs: https://gohugo.io/functions/cond/
	e.funcMap["cond"] = func(condition bool, trueVal, falseVal interface{}) interface{} {
		if condition {
			return trueVal
		}
		return falseVal
	}

	// countwords: count whitespace-delimited words in a string.
	e.funcMap["countwords"] = func(s string) int {
		return len(strings.Fields(s))
	}

	// countrunes: count Unicode code points (runes) in a string.
	e.funcMap["countrunes"] = func(s string) int {
		return utf8.RuneCountInString(s)
	}

	// countBytes: count raw bytes in a string.
	e.funcMap["countBytes"] = func(s string) int {
		return len(s)
	}

	// querify: build a URL query string from alternating key/value pairs.
	// {{ querify "key1" "val1" "key2" "val2" }} → "key1=val1&key2=val2"
	e.funcMap["querify"] = funcQuerify

	// getenv: get an OS environment variable by name (returns "" if unset).
	e.funcMap["getenv"] = os.Getenv

	// partialCached: top-level alias for partials.IncludeCached.
	// Many Hugo themes call {{ partialCached "name" . }} directly.
	e.funcMap["partialCached"] = func(name string, ctx interface{}, variants ...interface{}) (gotemplate.HTML, error) {
		varStrs := make([]string, len(variants))
		for i, v := range variants {
			varStrs[i] = fmt.Sprint(v)
		}
		return e.renderPartialCached(name, ctx, varStrs...)
	}

	// site: top-level function returning the current SiteContext (Hugo 0.117+).
	// Community themes use {{ site.GetPage "kind" "slug" }}, {{ site.Params }},
	// {{ site.Title }}, etc. as alternatives to the {{ .Site }} dot-accessor.
	// The closure reads from e.currentSite which is set atomically before each
	// Render call, so it always reflects the current rendering context.
	e.funcMap["site"] = func() *SiteContext {
		if s := e.currentSite.Load(); s != nil {
			return s
		}
		return &SiteContext{} // empty stub: {{ with site.GetPage ... }} → false
	}

	// hugo: namespace for Hugo meta-information used by community themes.
	// {{ hugo.Version }}, {{ hugo.IsProduction }}, {{ hugo.IsServer }}, etc.
	e.funcMap["hugo"] = func() interface{} { return hugoMetaFuncs{} }

	// os: namespace for safe filesystem helpers used by some themes.
	// Only exposes non-destructive, read-only operations.
	e.funcMap["os"] = func() interface{} { return osFuncs{} }

	// ── Language-aware URL helpers ────────────────────────────────────────────
	// relLangURL / absLangURL / langURL — Hugo multilingual URL functions.
	// For single-language sites (our default) they are identical to relURL /
	// absURL.  Registering them avoids parse errors on community themes that
	// unconditionally call these functions.
	e.funcMap["relLangURL"] = funcRelURL  // same as relURL for single-lang sites
	e.funcMap["absLangURL"] = funcAbsURL  // same as absURL for single-lang sites
	e.funcMap["langURL"] = funcRelURL     // older alias used by some themes

	// ── Hugo namespace objects ────────────────────────────────────────────────
	// These allow Hugo-style {{ cast.ToInt . }}, {{ transform.Markdownify . }},
	// {{ urls.Parse . }}, etc.  The namespaces must be registered before any
	// theme templates are parsed so that dot-method calls don't cause a
	// "function X not defined" parse error.

	// cast: type conversion namespace.
	e.funcMap["cast"] = func() interface{} { return castFuncs{} }

	// transform: content transformation namespace.
	e.funcMap["transform"] = func() interface{} { return transformFuncs{} }

	// urls: URL utility namespace.
	e.funcMap["urls"] = func() interface{} { return urlsFuncs{} }

	// lang: language/localisation namespace.
	e.funcMap["lang"] = func() interface{} { return langFuncs{} }

	// crypto: cryptographic helper namespace.
	e.funcMap["crypto"] = func() interface{} { return cryptoFuncs{} }

	// collections: collection helper namespace (flat aliases exist too).
	// Some themes prefer the namespaced form {{ collections.Where ... }}.
	e.funcMap["collections"] = func() interface{} { return collectionsFuncs{} }

	// time: time namespace — distinct from the top-level {{ time }} function.
	// Hugo themes use {{ time.Now }}, {{ time.Format "2006" .Date }}, etc.
	e.funcMap["time"] = func() interface{} { return timeFuncs{} }

	// ── return — Hugo partial return (≥ 0.112) ────────────────────────────────
	// {{ return .Value }} inside a partial causes it to return a typed value to
	// the caller instead of rendered HTML.  We implement this via panic/recover
	// in renderPartial; the panic payload is a returnSignal struct.
	// Registering it here prevents "function "return" not defined" parse errors
	// in community themes like pang that use this pattern.
	e.funcMap["return"] = func(v interface{}) interface{} {
		panic(returnSignal{value: v})
	}

	// ── i18n / T — placeholder registered early so Hugo themes can be parsed ─
	// Go html/template validates function names at parse time, so i18n must be
	// in the funcMap before any template files are parsed. loadI18nDir (called
	// from LoadTheme) replaces these no-ops with real translation closures once
	// the theme's i18n/ directory has been read.
	e.funcMap["i18n"] = func(args ...interface{}) string {
		// Return the first string argument as the translation key fallback.
		for _, a := range args {
			if s, ok := a.(string); ok {
				return s
			}
		}
		return ""
	}
	e.funcMap["T"] = e.funcMap["i18n"]

	// ── errorf / warnf / debugf — Hugo logging stubs ──────────────────────────
	// Hugo themes (e.g. hextra, docsy, Congo) call these to emit build warnings.
	// We log to stderr so build operators can see them; they never cause a panic.
	e.funcMap["errorf"] = func(format string, args ...interface{}) string {
		fmt.Fprintf(os.Stderr, "[template errorf] "+format+"\n", args...)
		return ""
	}
	e.funcMap["warnf"] = func(format string, args ...interface{}) string {
		fmt.Fprintf(os.Stderr, "[template warnf] "+format+"\n", args...)
		return ""
	}
	e.funcMap["debugf"] = func(format string, args ...interface{}) string {
		return ""
	}
	e.funcMap["warnidf"] = func(id, format string, args ...interface{}) string {
		return ""
	}

	// ── templates namespace — {{ templates.Exists "partials/foo.html" }} ──────
	// Used by themes to conditionally include partials / layouts.
	e.funcMap["templates"] = func() interface{} { return &templatesFuncs{engine: e} }

	// ── page — top-level {{ page }} function (some themes call it) ────────────
	// Returns the current page context if set, or nil.
	e.funcMap["page"] = func() interface{} { return nil }
}

// ---------------------------------------------------------------------------
// Engine interface implementation
// ---------------------------------------------------------------------------

// LoadTheme loads all templates from a theme directory.
// It expects a Hugo-style layout structure:
//
//	themePath/
//	  layouts/
//	    _default/
//	      baseof.html   ← optional; enables Hugo block inheritance
//	      single.html
//	      list.html
//	    partials/
//	      header.html
//	      footer.html
//	    shortcodes/
//	      youtube.html
//
// Hugo template inheritance is handled via per-render cloning (see Render):
//   - partials/* and baseof.html are parsed into the shared `base` template set
//   - all other layout files are stored as raw source in `rawLayouts`
//   - at render time, `base` is cloned and the layout source parsed into the
//     clone, so {{ define "main" }} blocks are scoped to that single render
func (e *GoEngine) LoadTheme(themePath string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.themePath = themePath
	e.rawLayouts = make(map[string]string)

	// Load i18n translations BEFORE creating the template set so that the real
	// translation closures are captured by Funcs(). Go html/template copies
	// function values at Funcs() time — mutations to e.funcMap afterwards are
	// not seen by the template set.
	e.loadI18nDir(themePath)

	// base holds the shared template set: partials + baseof.html.
	// It is cloned for every layout render so that {{ define "main" }} blocks
	// from different layouts never conflict.
	base := gotemplate.New("").Funcs(e.funcMap)

	layoutsDir := filepath.Join(themePath, "layouts")

	// First pass: load baseof.html (if present) into base.
	// Baseof is the root template for Hugo-style inheritance; it uses
	// {{ block "main" . }} which is filled in by each layout's {{ define "main" }}.
	baseofPath := filepath.Join(layoutsDir, "_default", "baseof.html")
	if data, err := os.ReadFile(baseofPath); err == nil {
		if _, err := base.New("baseof.html").Parse(string(data)); err != nil {
			return fmt.Errorf("parsing baseof.html: %w", err)
		}
	}

	// Second pass: walk all .html files.
	err := filepath.WalkDir(layoutsDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if filepath.Ext(p) != ".html" {
			return nil
		}

		relPath, _ := filepath.Rel(layoutsDir, p)
		relPath = filepath.ToSlash(relPath)

		data, readErr := os.ReadFile(p)
		if readErr != nil {
			return fmt.Errorf("reading %s: %w", relPath, readErr)
		}
		content := string(data)

		// Shortcodes → separate map.
		if strings.HasPrefix(relPath, "shortcodes/") {
			scName := strings.TrimPrefix(relPath, "shortcodes/")
			scName = strings.TrimSuffix(scName, ".html")
			t := gotemplate.New(scName).Funcs(e.funcMap)
			if _, err := t.Parse(content); err != nil {
				return fmt.Errorf("parsing shortcode %s: %w", scName, err)
			}
			e.shortcodes[scName] = t
			return nil
		}

		// Partials → parse into base (shared across all renders).
		if strings.HasPrefix(relPath, "partials/") {
			if _, err := base.New(relPath).Parse(content); err != nil {
				return fmt.Errorf("parsing partial %s: %w", relPath, err)
			}
			return nil
		}

		// baseof.html → already loaded above; skip.
		if relPath == "_default/baseof.html" {
			return nil
		}

		// All other layouts → store raw source for per-render parsing.
		e.rawLayouts[relPath] = content
		return nil
	})
	if err != nil {
		return fmt.Errorf("walking theme layouts: %w", err)
	}

	e.base = base
	e.templates = base // kept for renderPartial / legacy callers

	// Load data/ directory (Hugo: .Site.Data).
	// The caller is responsible for populating SiteContext.Data from the
	// returned map; LoadTheme just returns it via GetSiteData().
	e.siteData = e.loadDataDir(themePath)

	return nil
}

// GetSiteData returns the data loaded from the theme's data/ directory.
// Callers should merge this into SiteContext.Data before rendering.
func (e *GoEngine) GetSiteData() map[string]interface{} {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.siteData
}

// loadDataDir reads all YAML/JSON files from themePath/data/ and returns
// a map keyed by filename stem (without extension), matching Hugo's .Site.Data.
func (e *GoEngine) loadDataDir(themePath string) map[string]interface{} {
	dataDir := filepath.Join(themePath, "data")
	result := make(map[string]interface{})

	entries, err := os.ReadDir(dataDir)
	if err != nil {
		return result // no data dir is fine
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		ext := strings.ToLower(filepath.Ext(name))
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		if stem == "" {
			continue
		}
		data, readErr := os.ReadFile(filepath.Join(dataDir, name))
		if readErr != nil {
			continue
		}
		var v interface{}
		switch ext {
		case ".yaml", ".yml":
			if err := yamlUnmarshal(data, &v); err == nil {
				result[stem] = v
			}
		case ".json":
			if err := jsonUnmarshal(data, &v); err == nil {
				result[stem] = v
			}
		}
	}
	return result
}

// loadI18nDir reads i18n/*.yaml files and registers {{ i18n "key" }} / {{ T "key" }}
// functions that return translated strings. Hugo looks up the current language via
// the page context; we use a simplified approach: load all language files and pick
// based on site language passed to the T function.
func (e *GoEngine) loadI18nDir(themePath string) {
	i18nDir := filepath.Join(themePath, "i18n")
	entries, err := os.ReadDir(i18nDir)
	if err != nil {
		// Register no-op T / i18n so themes using them don't error
		e.funcMap["i18n"] = func(key string, args ...interface{}) string { return key }
		e.funcMap["T"] = func(key string, args ...interface{}) string { return key }
		return
	}

	// Build map: lang → (key → translation)
	type i18nEntry struct {
		ID          string `yaml:"id"`
		Translation string `yaml:"translation"`
	}
	langs := make(map[string]map[string]string)

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		ext := strings.ToLower(filepath.Ext(name))
		if ext != ".yaml" && ext != ".yml" && ext != ".toml" {
			continue
		}
		lang := strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))
		data, readErr := os.ReadFile(filepath.Join(i18nDir, name))
		if readErr != nil {
			continue
		}
		// Hugo i18n format: list of {id, translation} objects
		var entries []i18nEntry
		if err := yamlUnmarshal(data, &entries); err == nil && len(entries) > 0 {
			m := make(map[string]string, len(entries))
			for _, e := range entries {
				m[e.ID] = e.Translation
			}
			langs[lang] = m
		} else {
			// Flat key: value map format
			var flat map[string]string
			if err := yamlUnmarshal(data, &flat); err == nil {
				langs[lang] = flat
			}
		}
	}

	// T / i18n function: T "key" (uses .Site.Language via closure on langs map)
	// Since we can't access the context inside a function, we expose a two-arg variant:
	// {{ i18n "zh" "key" }} and fall back to English then key.
	translate := func(args ...string) string {
		if len(args) == 0 {
			return ""
		}
		var lang, key string
		if len(args) == 1 {
			lang = "zh"
			key = args[0]
		} else {
			lang = strings.ToLower(args[0])
			key = args[1]
		}
		if m, ok := langs[lang]; ok {
			if v, ok := m[key]; ok {
				return v
			}
		}
		// fallback to "en"
		if m, ok := langs["en"]; ok {
			if v, ok := m[key]; ok {
				return v
			}
		}
		return key
	}
	e.funcMap["i18n"] = func(args ...string) string { return translate(args...) }
	e.funcMap["T"] = func(args ...string) string { return translate(args...) }
}

// Render executes a named layout template with the given context.
//
// Hugo-style inheritance (baseof.html + {{ define "main" }}):
//  1. Clone the shared `base` set (partials + baseof.html).
//  2. Parse the layout's raw source into the clone — adds {{ define "main" }}.
//  3. If the layout uses {{ define "main" }} and baseof.html exists, execute
//     "baseof.html" (which calls {{ block "main" . }} → layout's defines).
//  4. Otherwise execute the layout template directly (self-contained template).
//
// Cloning per render ensures that different layouts' {{ define "main" }} blocks
// never collide inside the same template set.
func (e *GoEngine) Render(name string, ctx interface{}) (string, error) {
	// Update currentSite atomically so the {{ site }} function reflects the
	// context being rendered right now.  This runs before the read lock so
	// there's no possibility of a deadlock with the site() closure.
	if sc := extractSiteCtx(ctx); sc != nil {
		e.currentSite.Store(sc)
	}

	e.mu.RLock()
	defer e.mu.RUnlock()

	if e.base == nil {
		return "", fmt.Errorf("no templates loaded; call LoadTheme first")
	}

	src, hasSrc := e.rawLayouts[name]
	if !hasSrc {
		return "", fmt.Errorf("template %q not found", name)
	}

	// Clone the base set so this render's defines are isolated.
	clone, err := e.base.Clone()
	if err != nil {
		return "", fmt.Errorf("cloning base for %q: %w", name, err)
	}

	// Parse the layout source into the clone.
	if _, err := clone.New(name).Funcs(e.funcMap).Parse(src); err != nil {
		return "", fmt.Errorf("parsing layout %q: %w", name, err)
	}

	// Choose entry point.
	entryName := name
	if usesHugoInheritance(src) && clone.Lookup("baseof.html") != nil {
		// Hugo inheritance: baseof drives the outer shell, block "main" is
		// filled by the layout's {{ define "main" }}...{{ end }} block.
		entryName = "baseof.html"
	}

	// Convert typed context to a "soft map" so that any field access in the
	// template ({{ .Keywords }}, {{ .Summary }}, etc.) that we haven't
	// explicitly implemented returns nil instead of a hard "can't evaluate
	// field" error.  Real field values are preserved via reflection; method
	// proxies (Paginate, GetPage, Scratch …) are included as function values.
	softCtx := ToSoftMap(ctx)

	var buf bytes.Buffer
	if err := clone.ExecuteTemplate(&buf, entryName, softCtx); err != nil {
		return "", fmt.Errorf("executing template %q: %w", entryName, err)
	}
	return buf.String(), nil
}

// usesHugoInheritance reports whether a layout source uses Hugo's
// {{ define "main" }} pattern, indicating it should be rendered via baseof.html.
func usesHugoInheritance(src string) bool {
	return strings.Contains(src, `{{define "main"`) ||
		strings.Contains(src, `{{ define "main"`) ||
		strings.Contains(src, `{{- define "main"`)
}

// ResolveLayout returns the first layout name from candidates that exists in
// this engine's template set.  It implements Hugo's template lookup order:
//
//	ResolveLayout(
//	    "post/single.html",      // type-specific
//	    "_default/single.html",  // fallback
//	)
//
// Returns "" if none of the candidates exist.
func (e *GoEngine) ResolveLayout(candidates ...string) string {
	for _, c := range candidates {
		if e.HasTemplate(c) {
			return c
		}
	}
	return ""
}

// RenderString parses and executes a one-off template string.
// If a base template set is loaded, the inline template is parsed into a clone
// so partials ({{ template "partials/xxx.html" . }}) remain accessible.
func (e *GoEngine) RenderString(tmplStr string, ctx interface{}) (string, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	var root *gotemplate.Template
	if e.base != nil {
		var err error
		root, err = e.base.Clone()
		if err != nil {
			return "", fmt.Errorf("cloning base for inline template: %w", err)
		}
	} else {
		root = gotemplate.New("").Funcs(e.funcMap)
	}

	t, err := root.New("inline").Funcs(e.funcMap).Parse(tmplStr)
	if err != nil {
		return "", fmt.Errorf("parsing inline template: %w", err)
	}

	var buf bytes.Buffer
	if err := t.Execute(&buf, ctx); err != nil {
		return "", fmt.Errorf("executing inline template: %w", err)
	}
	return buf.String(), nil
}

// HasTemplate checks if a template with the given name exists.
// It checks rawLayouts (layouts) and the base template set (partials/baseof).
func (e *GoEngine) HasTemplate(name string) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if _, ok := e.rawLayouts[name]; ok {
		return true
	}
	if e.base != nil {
		return e.base.Lookup(name) != nil
	}
	return false
}

// FindLayoutBySuffix scans rawLayouts and returns the first key whose path
// ends with suffix.  The scan order is alphabetical for determinism.
// Returns "" when no match is found.
//
// Example: FindLayoutBySuffix("/single.html") might return "docs/single.html"
// for a theme that only ships a docs-type single layout.
func (e *GoEngine) FindLayoutBySuffix(suffix string) string {
	e.mu.RLock()
	defer e.mu.RUnlock()

	// Collect matching keys and sort for deterministic selection.
	var matches []string
	for name := range e.rawLayouts {
		if strings.HasSuffix(name, suffix) {
			matches = append(matches, name)
		}
	}
	if len(matches) == 0 {
		return ""
	}
	sort.Strings(matches)
	return matches[0]
}

// RegisterFunc registers a custom template function.
// Templates must be reloaded after calling this for the function to be available.
func (e *GoEngine) RegisterFunc(name string, fn interface{}) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.funcMap[name] = fn
}

// ---------------------------------------------------------------------------
// Shortcode processing
// ---------------------------------------------------------------------------

var (
	// Matches {{< name args />}} (self-closing)
	shortcodeSelfClosingRE = regexp.MustCompile(`\{\{<\s*(\w+)((?:\s+[^>])*?)\s*/>\}\}`)
	// Matches opening tag {{< name args >}} (non-self-closing)
	shortcodeOpenRE = regexp.MustCompile(`\{\{<\s*(\w+)((?:\s+[^>])*?)\s*>\}\}`)
	// Matches closing tag {{< /name >}}
	shortcodeCloseRE = regexp.MustCompile(`\{\{<\s*/(\w+)\s*>\}\}`)
)

// findPairedShortcodes finds all paired shortcode occurrences by matching
// opening and closing tags with the same name (Go regexp has no backreferences).
func findPairedShortcodes(content string) []struct {
	FullMatch string
	Name      string
	Args      string
	Inner     string
	Start     int
	End       int
} {
	var results []struct {
		FullMatch string
		Name      string
		Args      string
		Inner     string
		Start     int
		End       int
	}
	opens := shortcodeOpenRE.FindAllStringSubmatchIndex(content, -1)
	for _, openIdx := range opens {
		// Check this is not a self-closing tag
		selfClose := shortcodeSelfClosingRE.FindStringIndex(content[openIdx[0]:])
		if selfClose != nil && selfClose[0] == 0 {
			continue
		}
		name := content[openIdx[2]:openIdx[3]]
		args := ""
		if openIdx[4] >= 0 && openIdx[5] >= 0 {
			args = content[openIdx[4]:openIdx[5]]
		}
		// Find the corresponding closing tag
		closeRE := regexp.MustCompile(`\{\{<\s*/` + regexp.QuoteMeta(name) + `\s*>\}\}`)
		rest := content[openIdx[1]:]
		closeLoc := closeRE.FindStringIndex(rest)
		if closeLoc == nil {
			continue
		}
		inner := rest[:closeLoc[0]]
		end := openIdx[1] + closeLoc[1]
		results = append(results, struct {
			FullMatch string
			Name      string
			Args      string
			Inner     string
			Start     int
			End       int
		}{
			FullMatch: content[openIdx[0]:end],
			Name:      name,
			Args:      args,
			Inner:     inner,
			Start:     openIdx[0],
			End:       end,
		})
	}
	return results
}

// ShortcodeContext is the data available inside a shortcode template.
type ShortcodeContext struct {
	Params []string
	Inner  gotemplate.HTML
	Page   interface{}
}

// ProcessShortcodes expands Hugo-style shortcodes in content.
func (e *GoEngine) ProcessShortcodes(content string, ctx interface{}) (string, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	var lastErr error

	// Process paired shortcodes first (replace from end to preserve offsets).
	pairs := findPairedShortcodes(content)
	result := content
	for i := len(pairs) - 1; i >= 0; i-- {
		p := pairs[i]
		t, ok := e.shortcodes[p.Name]
		if !ok {
			continue
		}
		sc := ShortcodeContext{
			Params: parseShortcodeArgs(p.Args),
			Inner:  gotemplate.HTML(p.Inner),
			Page:   ctx,
		}
		var buf bytes.Buffer
		if err := t.Execute(&buf, sc); err != nil {
			lastErr = fmt.Errorf("executing shortcode %q: %w", p.Name, err)
			continue
		}
		result = result[:p.Start] + buf.String() + result[p.End:]
	}

	// Process self-closing shortcodes.
	result = shortcodeSelfClosingRE.ReplaceAllStringFunc(result, func(match string) string {
		parts := shortcodeSelfClosingRE.FindStringSubmatch(match)
		if len(parts) < 3 {
			return match
		}
		name := parts[1]
		args := parseShortcodeArgs(parts[2])

		t, ok := e.shortcodes[name]
		if !ok {
			return match
		}

		sc := ShortcodeContext{
			Params: args,
			Page:   ctx,
		}
		var buf bytes.Buffer
		if err := t.Execute(&buf, sc); err != nil {
			lastErr = fmt.Errorf("executing shortcode %q: %w", name, err)
			return match
		}
		return buf.String()
	})

	return result, lastErr
}

func parseShortcodeArgs(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var args []string
	var current strings.Builder
	inQuote := false
	quoteChar := byte(0)
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if inQuote {
			if ch == quoteChar {
				inQuote = false
			} else {
				current.WriteByte(ch)
			}
		} else if ch == '"' || ch == '\'' {
			inQuote = true
			quoteChar = ch
		} else if ch == ' ' || ch == '\t' {
			if current.Len() > 0 {
				args = append(args, current.String())
				current.Reset()
			}
		} else {
			current.WriteByte(ch)
		}
	}
	if current.Len() > 0 {
		args = append(args, current.String())
	}
	return args
}

// renderPartial executes a partial template and returns HTML.
// Partials live in the base template set (always available).
//
// IMPORTANT: we clone base before executing so that the execution does NOT
// mark e.base as "executed" — Go's html/template forbids Clone() on a template
// that has already been executed.  Without this clone every call to
// {{ partial "x" . }} from within a layout would corrupt e.base and cause the
// next Render() call to fail with "cannot Clone after it has executed".
func (e *GoEngine) renderPartial(name string, ctx interface{}) (gotemplate.HTML, error) {
	base := e.base
	if base == nil {
		base = e.templates
	}
	if base == nil {
		return "", fmt.Errorf("no templates loaded")
	}

	// Clone base so executing the partial does not taint the shared set.
	clone, err := base.Clone()
	if err != nil {
		return "", fmt.Errorf("clone for partial %q: %w", name, err)
	}

	// Try partials/name.html, then partials/name.
	candidates := []string{
		"partials/" + name + ".html",
		"partials/" + name,
	}
	// Apply soft-context conversion so partials can also access Hugo fields
	// that aren't explicitly defined on our structs (same reason as Render).
	softCtxForPartial := ToSoftMap(ctx)

	for _, candidate := range candidates {
		if clone.Lookup(candidate) != nil {
			var buf bytes.Buffer
			var returnVal interface{}
			execErr := func() (execErrInner error) {
				defer func() {
					if r := recover(); r != nil {
						if rs, ok := r.(returnSignal); ok {
							// Hugo's {{ return .Value }} — capture the value and
							// suppress the panic; the buffer output is discarded.
							returnVal = rs.value
						} else {
							// Real panic — re-raise so callers see it.
							panic(r)
						}
					}
				}()
				return clone.ExecuteTemplate(&buf, candidate, softCtxForPartial)
			}()

			if returnVal != nil {
				// Partial used {{ return value }}: emit the value, not the buffer.
				switch v := returnVal.(type) {
				case gotemplate.HTML:
					return v, nil
				case string:
					return gotemplate.HTML(v), nil
				default:
					return gotemplate.HTML(fmt.Sprint(v)), nil
				}
			}
			if execErr != nil {
				return "", fmt.Errorf("executing partial %q: %w", name, execErr)
			}
			return gotemplate.HTML(buf.String()), nil
		}
	}
	return "", fmt.Errorf("partial %q not found", name)
}

// renderPartialCached executes a partial and caches the result.
// Subsequent calls with the same name + context fingerprint + variant return
// the cached HTML directly without re-executing the template.
func (e *GoEngine) renderPartialCached(name string, ctx interface{}, variant ...string) (gotemplate.HTML, error) {
	// Build cache key: name + context JSON fingerprint + variants.
	ctxBytes, _ := stdjson.Marshal(ctx)
	keyParts := make([]string, 0, 2+len(variant))
	keyParts = append(keyParts, name)
	keyParts = append(keyParts, string(ctxBytes))
	keyParts = append(keyParts, variant...)
	cacheKey := strings.Join(keyParts, "\x00")

	// Check cache (read lock).
	e.partialCacheMu.RLock()
	if cached, ok := e.partialCache[cacheKey]; ok {
		e.partialCacheMu.RUnlock()
		return cached, nil
	}
	e.partialCacheMu.RUnlock()

	// Render (acquires engine read lock internally via renderPartial).
	result, err := e.renderPartial(name, ctx)
	if err != nil {
		return "", err
	}

	// Store in cache (write lock).
	e.partialCacheMu.Lock()
	if e.partialCache == nil {
		e.partialCache = make(map[string]gotemplate.HTML)
	}
	e.partialCache[cacheKey] = result
	e.partialCacheMu.Unlock()

	return result, nil
}

// ---------------------------------------------------------------------------
// Namespace structs (support {{ strings.Count . "x" }}, {{ math.Ceil 2.3 }}, etc.)
// ---------------------------------------------------------------------------

// stringsFuncs is the namespace object for {{ strings.X }} calls.
type stringsFuncs struct{}

func (stringsFuncs) Count(s, substr string) int            { return strings.Count(s, substr) }
func (stringsFuncs) Repeat(s string, n int) string         { return strings.Repeat(s, n) }
func (stringsFuncs) RuneCount(s string) int                { return utf8.RuneCountInString(s) }
func (stringsFuncs) HasPrefix(s, prefix string) bool       { return strings.HasPrefix(s, prefix) }
func (stringsFuncs) HasSuffix(s, suffix string) bool       { return strings.HasSuffix(s, suffix) }
func (stringsFuncs) Contains(s, substr string) bool        { return strings.Contains(s, substr) }
func (stringsFuncs) ToLower(s string) string               { return strings.ToLower(s) }
func (stringsFuncs) ToUpper(s string) string               { return strings.ToUpper(s) }
func (stringsFuncs) TrimPrefix(s, prefix string) string    { return strings.TrimPrefix(s, prefix) }
func (stringsFuncs) TrimSuffix(s, suffix string) string    { return strings.TrimSuffix(s, suffix) }
func (stringsFuncs) Title(s string) string                 { return funcTitleCase(s) }
func (stringsFuncs) Trim(s, cutset string) string          { return strings.Trim(s, cutset) }

// mathFuncs is the namespace object for {{ math.X }} calls.
type mathFuncs struct{}

func (mathFuncs) Abs(x interface{}) (float64, error)            { return funcMathAbs(x) }
func (mathFuncs) Ceil(x interface{}) (float64, error)           { return funcMathCeil(x) }
func (mathFuncs) Floor(x interface{}) (float64, error)          { return funcMathFloor(x) }
func (mathFuncs) Round(x interface{}) (float64, error)          { return funcMathRound(x) }
func (mathFuncs) Sqrt(x interface{}) (float64, error)           { return funcMathSqrt(x) }
func (mathFuncs) Pow(base, exp interface{}) (float64, error)    { return funcMathPow(base, exp) }
func (mathFuncs) Log(x interface{}) (float64, error)            { return funcMathLog(x) }
func (mathFuncs) Max(a, b interface{}) (float64, error)         { return funcMathMax(a, b) }
func (mathFuncs) Min(a, b interface{}) (float64, error)         { return funcMathMin(a, b) }

// pathFuncs is the namespace object for {{ path.X }} calls.
type pathFuncs struct{}

func (pathFuncs) Base(p string) string                { return path.Base(p) }
func (pathFuncs) Dir(p string) string                 { return path.Dir(p) }
func (pathFuncs) Ext(p string) string                 { return path.Ext(p) }
func (pathFuncs) Join(parts ...string) string         { return path.Join(parts...) }
func (pathFuncs) Split(p string) (string, string)     { return path.Split(p) }

// reflectFuncs is the namespace object for {{ reflect.X }} calls.
type reflectFuncs struct{}

func (reflectFuncs) IsMap(v interface{}) bool {
	if v == nil {
		return false
	}
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Ptr || rv.Kind() == reflect.Interface {
		if rv.IsNil() {
			return false
		}
		rv = rv.Elem()
	}
	return rv.Kind() == reflect.Map
}

func (reflectFuncs) IsSlice(v interface{}) bool {
	if v == nil {
		return false
	}
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Ptr || rv.Kind() == reflect.Interface {
		if rv.IsNil() {
			return false
		}
		rv = rv.Elem()
	}
	return rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array
}

// partialsFuncs is the namespace object for {{ partials.IncludeCached }} calls.
type partialsFuncs struct {
	engine *GoEngine
}

func (ns *partialsFuncs) IncludeCached(name string, ctx interface{}, variant ...string) (gotemplate.HTML, error) {
	return ns.engine.renderPartialCached(name, ctx, variant...)
}

// templatesFuncs is the namespace object for {{ templates.X }} calls.
// Hugo themes use {{ templates.Exists "partials/foo.html" }} to guard optional
// partial includes so that themes work without every optional partial file.
type templatesFuncs struct {
	engine *GoEngine
}

// Exists reports whether a named template (layout or partial) is available in
// the current theme.  Name forms accepted:
//
//	"partials/foo.html"       — a parsed partial
//	"_default/single.html"    — a layout file
//	"foo.html"                — bare name, checked in both partials and layouts
func (ns *templatesFuncs) Exists(name string) bool {
	if ns.engine == nil {
		return false
	}
	ns.engine.mu.RLock()
	defer ns.engine.mu.RUnlock()

	// Check parsed template set (partials + baseof).
	if ns.engine.base != nil {
		if t := ns.engine.base.Lookup(name); t != nil {
			return true
		}
		// Also check with "partials/" prefix if not already prefixed.
		if !strings.HasPrefix(name, "partials/") {
			if t := ns.engine.base.Lookup("partials/" + name); t != nil {
				return true
			}
		}
	}
	// Check raw layouts map.
	if _, ok := ns.engine.rawLayouts[name]; ok {
		return true
	}
	return false
}

// ---------------------------------------------------------------------------
// Built-in template functions
// ---------------------------------------------------------------------------

// markdownify returns the input as safe HTML.
// Actual Markdown-to-HTML conversion is done upstream by goldmark; this just
// marks already-converted HTML as safe, or passes raw strings through.
func funcMarkdownify(s string) gotemplate.HTML {
	return gotemplate.HTML(s)
}

func funcSafeHTML(s string) gotemplate.HTML {
	return gotemplate.HTML(s)
}

func funcSafeCSS(s string) gotemplate.CSS {
	return gotemplate.CSS(s)
}

func funcSafeJS(s string) gotemplate.JS {
	return gotemplate.JS(s)
}

// funcHighlight renders code with syntax highlighting via Chroma.
// Signature: highlight CODE LANG [OPTIONS...]
// Lang is a Chroma language identifier (e.g. "go", "python", "bash").
// On lexer lookup failure the code is safely wrapped in <pre><code>.
func funcHighlight(code, lang string, opts ...string) (gotemplate.HTML, error) {
	lexer := lexers.Get(lang)
	if lexer == nil {
		lexer = lexers.Fallback
	}

	// Parse style from opts (first opt treated as style name if provided).
	styleName := "monokai"
	if len(opts) > 0 && opts[0] != "" {
		styleName = opts[0]
	}
	style := styles.Get(styleName)
	if style == nil {
		style = styles.Fallback
	}

	formatter := chromahtml.New(
		chromahtml.WithClasses(false),
		chromahtml.WithLineNumbers(false),
	)

	iterator, err := lexer.Tokenise(nil, code)
	if err != nil {
		// Graceful fallback: plain code block.
		return gotemplate.HTML(`<pre><code class="language-` +
			gotemplate.HTMLEscapeString(lang) + `">` +
			gotemplate.HTMLEscapeString(code) + `</code></pre>`), nil
	}

	var buf bytes.Buffer
	if err := formatter.Format(&buf, style, iterator); err != nil {
		return gotemplate.HTML(`<pre><code class="language-` +
			gotemplate.HTMLEscapeString(lang) + `">` +
			gotemplate.HTMLEscapeString(code) + `</code></pre>`), nil
	}
	return gotemplate.HTML(buf.String()), nil
}

// dateFormat formats a time.Time using Go's reference time layout.
func funcDateFormat(layout string, t time.Time) string {
	return t.Format(layout)
}

func funcNow() time.Time {
	return time.Now()
}

// funcTimeConvert parses a string into time.Time.
// Single-arg form: tries common layouts in order (RFC3339, date-only, etc.).
// Two-arg form: funcTimeConvert(layout, str) parses with the given layout.
func funcTimeConvert(args ...string) (time.Time, error) {
	switch len(args) {
	case 1:
		s := strings.TrimSpace(args[0])
		layouts := []string{
			time.RFC3339,
			time.RFC3339Nano,
			"2006-01-02T15:04:05",
			"2006-01-02 15:04:05",
			"2006-01-02",
			"01/02/2006",
			"January 2, 2006",
		}
		for _, l := range layouts {
			if t, err := time.Parse(l, s); err == nil {
				return t, nil
			}
		}
		return time.Time{}, fmt.Errorf("time: cannot parse %q with any known layout", s)
	case 2:
		return time.Parse(args[0], args[1])
	default:
		return time.Time{}, fmt.Errorf("time: expected 1 or 2 arguments, got %d", len(args))
	}
}

// funcDuration constructs a time.Duration.
// unit is one of "ns", "us", "ms", "s", "m", "h".
func funcDuration(unit string, n interface{}) (time.Duration, error) {
	val, err := toFloatGeneric(n)
	if err != nil {
		return 0, fmt.Errorf("duration: %w", err)
	}
	switch strings.ToLower(unit) {
	case "ns", "nanosecond", "nanoseconds":
		return time.Duration(val), nil
	case "us", "µs", "microsecond", "microseconds":
		return time.Duration(val * float64(time.Microsecond)), nil
	case "ms", "millisecond", "milliseconds":
		return time.Duration(val * float64(time.Millisecond)), nil
	case "s", "second", "seconds":
		return time.Duration(val * float64(time.Second)), nil
	case "m", "minute", "minutes":
		return time.Duration(val * float64(time.Minute)), nil
	case "h", "hour", "hours":
		return time.Duration(val * float64(time.Hour)), nil
	}
	return 0, fmt.Errorf("duration: unknown unit %q", unit)
}

// truncate truncates a string to n characters, appending "..." if truncated.
func funcTruncate(n int, s string) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	runes := []rune(s)
	if n <= 3 {
		return string(runes[:n])
	}
	return string(runes[:n-3]) + "..."
}

// plainify strips HTML tags from a string.
var htmlTagRE = regexp.MustCompile(`<[^>]*>`)

func funcPlainify(s string) string {
	return strings.TrimSpace(htmlTagRE.ReplaceAllString(s, ""))
}

// humanize converts a snake_case or camelCase string to a human-readable form.
func funcHumanize(s string) string {
	// Replace underscores and hyphens with spaces.
	s = strings.NewReplacer("_", " ", "-", " ").Replace(s)
	// Insert space before uppercase runs in camelCase.
	var result strings.Builder
	for i, r := range s {
		if i > 0 && unicode.IsUpper(r) {
			prev := rune(s[i-1])
			if unicode.IsLower(prev) || unicode.IsDigit(prev) {
				result.WriteRune(' ')
			}
		}
		result.WriteRune(r)
	}
	out := result.String()
	// Title-case the first character.
	if len(out) > 0 {
		runes := []rune(out)
		runes[0] = unicode.ToUpper(runes[0])
		out = string(runes)
	}
	return out
}

func funcReplace(s, old, newStr string) string {
	return strings.ReplaceAll(s, old, newStr)
}

func funcReplaceRE(pattern, replacement, s string) (string, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return s, fmt.Errorf("replaceRE: invalid pattern %q: %w", pattern, err)
	}
	return re.ReplaceAllString(s, replacement), nil
}

// ── String functions (new) ─────────────────────────────────────────────────

// funcTitleCase implements Hugo-compatible title-case:
// capitalize the first letter after each word boundary, leave others unchanged.
// This matches the behavior of strings.Title (deprecated) but is unicode-safe.
func funcTitleCase(s string) string {
	prevBound := true
	var buf strings.Builder
	buf.Grow(len(s))
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsPunct(r) {
			buf.WriteRune(r)
			prevBound = true
		} else if prevBound {
			buf.WriteRune(unicode.ToUpper(r))
			prevBound = false
		} else {
			buf.WriteRune(r)
			prevBound = false
		}
	}
	return buf.String()
}

// funcTrim trims characters in cutset from both ends of s.
// FIXED from original strings.TrimSpace (which ignored cutset).
func funcTrim(s, cutset string) string {
	return strings.Trim(s, cutset)
}

// funcTrimPrefix removes prefix from the start of s (Hugo: trimPrefix prefix s).
func funcTrimPrefix(prefix, s string) string {
	return strings.TrimPrefix(s, prefix)
}

// funcTrimSuffix removes suffix from the end of s (Hugo: trimSuffix suffix s).
func funcTrimSuffix(suffix, s string) string {
	return strings.TrimSuffix(s, suffix)
}

// funcTrimLeft removes leading characters in cutset (Hugo: trimLeft cutset s).
func funcTrimLeft(cutset, s string) string {
	return strings.TrimLeft(s, cutset)
}

// funcTrimRight removes trailing characters in cutset (Hugo: trimRight cutset s).
func funcTrimRight(cutset, s string) string {
	return strings.TrimRight(s, cutset)
}

// funcChomp removes all trailing newline characters.
func funcChomp(s string) string {
	return strings.TrimRight(s, "\r\n")
}

// funcSubstr returns a substring starting at start for up to length runes.
// Negative start counts from the end. Omitting length returns to end of string.
func funcSubstr(s string, start int, lengthArgs ...int) string {
	runes := []rune(s)
	n := len(runes)
	if n == 0 {
		return ""
	}
	// Normalize start.
	if start < 0 {
		start = n + start
		if start < 0 {
			start = 0
		}
	}
	if start >= n {
		return ""
	}
	end := n
	if len(lengthArgs) > 0 {
		l := lengthArgs[0]
		if l < 0 {
			end = n + l
		} else {
			end = start + l
		}
	}
	if end > n {
		end = n
	}
	if end <= start {
		return ""
	}
	return string(runes[start:end])
}

// funcFindRE returns all matches of pattern in s, up to n results (-1 = all).
func funcFindRE(pattern, s string, nArgs ...int) ([]string, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("findRE: invalid pattern %q: %w", pattern, err)
	}
	n := -1
	if len(nArgs) > 0 {
		n = nArgs[0]
	}
	return re.FindAllString(s, n), nil
}

// funcFindRESubmatch returns all matches including capture groups.
func funcFindRESubmatch(pattern, s string, nArgs ...int) ([][]string, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("findRESubmatch: invalid pattern %q: %w", pattern, err)
	}
	n := -1
	if len(nArgs) > 0 {
		n = nArgs[0]
	}
	return re.FindAllStringSubmatch(s, n), nil
}

// funcAnchorize converts a heading string to a URL anchor.
// Matches Hugo's anchorize: lowercase, replace non-alnum with "-", collapse runs.
func funcAnchorize(s string) string {
	s = strings.ToLower(s)
	var buf strings.Builder
	prevDash := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			buf.WriteRune(r)
			prevDash = false
		} else if !prevDash {
			buf.WriteRune('-')
			prevDash = true
		}
	}
	result := strings.Trim(buf.String(), "-")
	return result
}

// ── Collection functions ───────────────────────────────────────────────────

// delimit joins a slice of strings with a delimiter.
// An optional last delimiter can be provided for the final join.
func funcDelimit(items interface{}, delimiter string, lastDelimiter ...string) (string, error) {
	v := reflect.ValueOf(items)
	if !v.IsValid() {
		return "", nil
	}
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array {
		return fmt.Sprint(items), nil
	}
	n := v.Len()
	if n == 0 {
		return "", nil
	}
	strs := make([]string, n)
	for i := 0; i < n; i++ {
		strs[i] = fmt.Sprint(v.Index(i).Interface())
	}
	if len(lastDelimiter) > 0 && lastDelimiter[0] != "" && n > 1 {
		last := strs[n-1]
		strs = strs[:n-1]
		return strings.Join(strs, delimiter) + lastDelimiter[0] + last, nil
	}
	return strings.Join(strs, delimiter), nil
}

// dict creates a map from alternating key-value pairs.
func funcDict(args ...interface{}) (map[string]interface{}, error) {
	if len(args)%2 != 0 {
		return nil, fmt.Errorf("dict: odd number of arguments")
	}
	m := make(map[string]interface{}, len(args)/2)
	for i := 0; i < len(args); i += 2 {
		key, ok := args[i].(string)
		if !ok {
			return nil, fmt.Errorf("dict: key at position %d is not a string", i)
		}
		m[key] = args[i+1]
	}
	return m, nil
}

// slice creates a slice from variadic arguments.
func funcSlice(args ...interface{}) []interface{} {
	return args
}

// first returns the first n items from a slice.
func funcFirst(n int, items interface{}) (interface{}, error) {
	v := reflect.ValueOf(items)
	if !v.IsValid() {
		return nil, nil
	}
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array {
		return nil, fmt.Errorf("first: expected slice, got %T", items)
	}
	if n <= 0 {
		return reflect.MakeSlice(v.Type(), 0, 0).Interface(), nil
	}
	if n > v.Len() {
		n = v.Len()
	}
	return v.Slice(0, n).Interface(), nil
}

// last returns the last n items from a slice.
func funcLast(n int, items interface{}) (interface{}, error) {
	v := reflect.ValueOf(items)
	if !v.IsValid() {
		return nil, nil
	}
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array {
		return nil, fmt.Errorf("last: expected slice, got %T", items)
	}
	if n <= 0 {
		return reflect.MakeSlice(v.Type(), 0, 0).Interface(), nil
	}
	length := v.Len()
	if n > length {
		n = length
	}
	return v.Slice(length-n, length).Interface(), nil
}

// after returns items after the first n elements.
func funcAfter(n int, items interface{}) (interface{}, error) {
	v := reflect.ValueOf(items)
	if !v.IsValid() {
		return nil, nil
	}
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array {
		return nil, fmt.Errorf("after: expected slice, got %T", items)
	}
	length := v.Len()
	if n >= length {
		return reflect.MakeSlice(v.Type(), 0, 0).Interface(), nil
	}
	if n < 0 {
		n = 0
	}
	return v.Slice(n, length).Interface(), nil
}

// funcSort sorts a slice of structs/maps by a key in the given direction.
// Usage: sort collection "FieldName" "asc"|"desc"
func funcSort(items interface{}, args ...string) (interface{}, error) {
	v := reflect.ValueOf(items)
	if !v.IsValid() {
		return nil, nil
	}
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array {
		return nil, fmt.Errorf("sort: expected slice, got %T", items)
	}
	length := v.Len()
	if length == 0 {
		return items, nil
	}

	key := ""
	direction := "asc"
	if len(args) > 0 {
		key = args[0]
	}
	if len(args) > 1 {
		direction = strings.ToLower(args[1])
	}

	// Make a copy so we don't mutate the original.
	sorted := make([]reflect.Value, length)
	for i := 0; i < length; i++ {
		sorted[i] = v.Index(i)
	}

	sort.SliceStable(sorted, func(i, j int) bool {
		a := fieldValueByPath(sorted[i], key)
		b := fieldValueByPath(sorted[j], key)
		cmp := compareValues(a, b)
		if direction == "desc" {
			return cmp > 0
		}
		return cmp < 0
	})

	result := reflect.MakeSlice(v.Type(), length, length)
	for i, val := range sorted {
		result.Index(i).Set(val)
	}
	return result.Interface(), nil
}

// funcWhereV2 filters a slice where a field matches a condition.
//
// 3-argument form: where collection key value         (implicit ==)
// 4-argument form: where collection key op value      (explicit operator)
//
// Supported operators: "==" "!=" "<" "<=" ">" ">=" "in" "not in" "intersect"
func funcWhereV2(items interface{}, key string, args ...interface{}) (interface{}, error) {
	if len(args) == 0 || len(args) > 2 {
		return nil, fmt.Errorf("where: expected 3 or 4 total arguments, got %d", len(args)+2)
	}

	var op string
	var matchVal interface{}
	if len(args) == 1 {
		op = "=="
		matchVal = args[0]
	} else {
		opStr, ok := args[0].(string)
		if !ok {
			return nil, fmt.Errorf("where: operator must be a string, got %T", args[0])
		}
		op = opStr
		matchVal = args[1]
	}

	v := reflect.ValueOf(items)
	if !v.IsValid() {
		return nil, nil
	}
	for v.Kind() == reflect.Ptr || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return nil, nil
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array {
		return nil, fmt.Errorf("where: expected slice, got %T", items)
	}

	result := reflect.MakeSlice(v.Type(), 0, v.Len())
	for i := 0; i < v.Len(); i++ {
		elem := v.Index(i)
		fv := fieldValueByPath(elem, key)
		match, err := whereCompare(fv, op, matchVal)
		if err != nil {
			return nil, fmt.Errorf("where: %w", err)
		}
		if match {
			result = reflect.Append(result, elem)
		}
	}
	return result.Interface(), nil
}

// whereCompare compares fieldVal against matchVal using the given operator.
func whereCompare(fieldVal interface{}, op string, matchVal interface{}) (bool, error) {
	switch op {
	case "==", "eq":
		return fmt.Sprint(fieldVal) == fmt.Sprint(matchVal), nil
	case "!=", "ne":
		return fmt.Sprint(fieldVal) != fmt.Sprint(matchVal), nil
	case "<", "lt":
		return compareValues(fieldVal, matchVal) < 0, nil
	case "<=", "le":
		return compareValues(fieldVal, matchVal) <= 0, nil
	case ">", "gt":
		return compareValues(fieldVal, matchVal) > 0, nil
	case ">=", "ge":
		return compareValues(fieldVal, matchVal) >= 0, nil
	case "in":
		return whereIn(fieldVal, matchVal), nil
	case "not in":
		return !whereIn(fieldVal, matchVal), nil
	case "intersect":
		return whereIntersect(fieldVal, matchVal), nil
	default:
		return false, fmt.Errorf("unknown operator %q; valid: == != < <= > >= in \"not in\" intersect", op)
	}
}

// whereIn checks if fieldVal is contained in container (slice or string).
func whereIn(fieldVal, container interface{}) bool {
	if container == nil {
		return false
	}
	cv := reflect.ValueOf(container)
	for cv.Kind() == reflect.Ptr || cv.Kind() == reflect.Interface {
		if cv.IsNil() {
			return false
		}
		cv = cv.Elem()
	}
	if cv.Kind() == reflect.String {
		return strings.Contains(cv.String(), fmt.Sprint(fieldVal))
	}
	if cv.Kind() == reflect.Slice || cv.Kind() == reflect.Array {
		fieldStr := fmt.Sprint(fieldVal)
		for i := 0; i < cv.Len(); i++ {
			if fmt.Sprint(cv.Index(i).Interface()) == fieldStr {
				return true
			}
		}
	}
	return false
}

// whereIntersect checks if two slices share at least one common element.
func whereIntersect(a, b interface{}) bool {
	if a == nil || b == nil {
		return false
	}
	av := reflect.ValueOf(a)
	bv := reflect.ValueOf(b)
	for av.Kind() == reflect.Ptr || av.Kind() == reflect.Interface {
		if av.IsNil() {
			return false
		}
		av = av.Elem()
	}
	for bv.Kind() == reflect.Ptr || bv.Kind() == reflect.Interface {
		if bv.IsNil() {
			return false
		}
		bv = bv.Elem()
	}
	if (av.Kind() != reflect.Slice && av.Kind() != reflect.Array) ||
		(bv.Kind() != reflect.Slice && bv.Kind() != reflect.Array) {
		return false
	}
	for i := 0; i < av.Len(); i++ {
		as := fmt.Sprint(av.Index(i).Interface())
		for j := 0; j < bv.Len(); j++ {
			if fmt.Sprint(bv.Index(j).Interface()) == as {
				return true
			}
		}
	}
	return false
}

// funcIn checks if item is in set (slice or string substring check).
// Hugo usage: {{ if in .Tags "Go" }}
func funcIn(set, item interface{}) bool {
	return whereIn(item, set)
}

// funcAppend appends one or more elements to a slice, returning a new slice.
func funcAppend(items interface{}, elems ...interface{}) (interface{}, error) {
	if items == nil {
		// Start with a []interface{} if items is nil.
		return elems, nil
	}
	v := reflect.ValueOf(items)
	for v.Kind() == reflect.Ptr || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return elems, nil
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array {
		return nil, fmt.Errorf("append: expected slice, got %T", items)
	}
	result := reflect.MakeSlice(v.Type(), v.Len(), v.Len()+len(elems))
	reflect.Copy(result, v)
	for _, elem := range elems {
		ev := reflect.ValueOf(elem)
		if !ev.IsValid() {
			ev = reflect.Zero(v.Type().Elem())
		} else if ev.Type().AssignableTo(v.Type().Elem()) {
			// ok
		} else if ev.Type().ConvertibleTo(v.Type().Elem()) {
			ev = ev.Convert(v.Type().Elem())
		} else {
			// Fall back to []interface{}
			fallback := make([]interface{}, result.Len()+1)
			for i := 0; i < result.Len(); i++ {
				fallback[i] = result.Index(i).Interface()
			}
			fallback[result.Len()] = elem
			for i := 1; i < len(elems); i++ {
				fallback = append(fallback, elems[i])
			}
			return fallback, nil
		}
		result = reflect.Append(result, ev)
	}
	return result.Interface(), nil
}

// funcUniq removes duplicate elements from a slice (order preserved).
func funcUniq(items interface{}) (interface{}, error) {
	v := reflect.ValueOf(items)
	if !v.IsValid() {
		return nil, nil
	}
	for v.Kind() == reflect.Ptr || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return nil, nil
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array {
		return nil, fmt.Errorf("uniq: expected slice, got %T", items)
	}
	seen := make(map[string]bool)
	result := reflect.MakeSlice(v.Type(), 0, v.Len())
	for i := 0; i < v.Len(); i++ {
		elem := v.Index(i)
		key := fmt.Sprint(elem.Interface())
		if !seen[key] {
			seen[key] = true
			result = reflect.Append(result, elem)
		}
	}
	return result.Interface(), nil
}

// funcUnion merges two slices, deduplicating elements.
func funcUnion(a, b interface{}) (interface{}, error) {
	av := reflect.ValueOf(a)
	bv := reflect.ValueOf(b)
	if !av.IsValid() {
		return b, nil
	}
	if !bv.IsValid() {
		return a, nil
	}
	for av.Kind() == reflect.Ptr { av = av.Elem() }
	for bv.Kind() == reflect.Ptr { bv = bv.Elem() }
	if av.Kind() != reflect.Slice && av.Kind() != reflect.Array {
		return nil, fmt.Errorf("union: first arg must be slice, got %T", a)
	}
	seen := make(map[string]bool)
	result := reflect.MakeSlice(av.Type(), 0, av.Len()+bv.Len())
	for i := 0; i < av.Len(); i++ {
		elem := av.Index(i)
		key := fmt.Sprint(elem.Interface())
		if !seen[key] {
			seen[key] = true
			result = reflect.Append(result, elem)
		}
	}
	for i := 0; i < bv.Len(); i++ {
		elem := bv.Index(i)
		key := fmt.Sprint(elem.Interface())
		if !seen[key] {
			seen[key] = true
			// Convert if needed
			if elem.Type().AssignableTo(av.Type().Elem()) {
				result = reflect.Append(result, elem)
			}
		}
	}
	return result.Interface(), nil
}

// funcIntersect returns elements present in both slices.
func funcIntersect(a, b interface{}) (interface{}, error) {
	av := reflect.ValueOf(a)
	bv := reflect.ValueOf(b)
	if !av.IsValid() || !bv.IsValid() {
		return nil, nil
	}
	for av.Kind() == reflect.Ptr { av = av.Elem() }
	for bv.Kind() == reflect.Ptr { bv = bv.Elem() }
	if av.Kind() != reflect.Slice && av.Kind() != reflect.Array {
		return nil, fmt.Errorf("intersect: first arg must be slice, got %T", a)
	}
	// Build set from b.
	bSet := make(map[string]bool)
	for i := 0; i < bv.Len(); i++ {
		bSet[fmt.Sprint(bv.Index(i).Interface())] = true
	}
	result := reflect.MakeSlice(av.Type(), 0, av.Len())
	seen := make(map[string]bool)
	for i := 0; i < av.Len(); i++ {
		elem := av.Index(i)
		key := fmt.Sprint(elem.Interface())
		if bSet[key] && !seen[key] {
			seen[key] = true
			result = reflect.Append(result, elem)
		}
	}
	return result.Interface(), nil
}

// funcComplement returns elements from main that are NOT in any of the exclude slices.
func funcComplement(main interface{}, excls ...interface{}) (interface{}, error) {
	mv := reflect.ValueOf(main)
	if !mv.IsValid() {
		return nil, nil
	}
	for mv.Kind() == reflect.Ptr { mv = mv.Elem() }
	if mv.Kind() != reflect.Slice && mv.Kind() != reflect.Array {
		return nil, fmt.Errorf("complement: first arg must be slice, got %T", main)
	}
	exclSet := make(map[string]bool)
	for _, excl := range excls {
		ev := reflect.ValueOf(excl)
		if !ev.IsValid() { continue }
		for ev.Kind() == reflect.Ptr { ev = ev.Elem() }
		if ev.Kind() == reflect.Slice || ev.Kind() == reflect.Array {
			for i := 0; i < ev.Len(); i++ {
				exclSet[fmt.Sprint(ev.Index(i).Interface())] = true
			}
		}
	}
	result := reflect.MakeSlice(mv.Type(), 0, mv.Len())
	for i := 0; i < mv.Len(); i++ {
		elem := mv.Index(i)
		if !exclSet[fmt.Sprint(elem.Interface())] {
			result = reflect.Append(result, elem)
		}
	}
	return result.Interface(), nil
}

// funcSymdiff returns elements in a or b but not both (symmetric difference).
func funcSymdiff(a, b interface{}) (interface{}, error) {
	av := reflect.ValueOf(a)
	bv := reflect.ValueOf(b)
	if !av.IsValid() {
		return b, nil
	}
	if !bv.IsValid() {
		return a, nil
	}
	for av.Kind() == reflect.Ptr { av = av.Elem() }
	for bv.Kind() == reflect.Ptr { bv = bv.Elem() }
	if av.Kind() != reflect.Slice && av.Kind() != reflect.Array {
		return nil, fmt.Errorf("symdiff: first arg must be slice, got %T", a)
	}
	// Build sets.
	aSet := make(map[string]bool)
	bSet := make(map[string]bool)
	for i := 0; i < av.Len(); i++ { aSet[fmt.Sprint(av.Index(i).Interface())] = true }
	for i := 0; i < bv.Len(); i++ { bSet[fmt.Sprint(bv.Index(i).Interface())] = true }

	var result []interface{}
	for i := 0; i < av.Len(); i++ {
		k := fmt.Sprint(av.Index(i).Interface())
		if !bSet[k] {
			result = append(result, av.Index(i).Interface())
		}
	}
	for i := 0; i < bv.Len(); i++ {
		k := fmt.Sprint(bv.Index(i).Interface())
		if !aSet[k] {
			result = append(result, bv.Index(i).Interface())
		}
	}
	return result, nil
}

// funcShuffle returns a randomly shuffled copy of a slice.
func funcShuffle(items interface{}) (interface{}, error) {
	v := reflect.ValueOf(items)
	if !v.IsValid() {
		return nil, nil
	}
	for v.Kind() == reflect.Ptr { v = v.Elem() }
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array {
		return nil, fmt.Errorf("shuffle: expected slice, got %T", items)
	}
	n := v.Len()
	result := reflect.MakeSlice(v.Type(), n, n)
	reflect.Copy(result, v)
	rand.Shuffle(n, func(i, j int) {
		tmp := result.Index(i).Interface()
		result.Index(i).Set(result.Index(j))
		result.Index(j).Set(reflect.ValueOf(tmp))
	})
	return result.Interface(), nil
}

// funcMerge merges override map into base, returning a new map.
// Keys in override overwrite keys in base (shallow merge).
func funcMerge(base, override map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{}, len(base)+len(override))
	for k, v := range base {
		result[k] = v
	}
	for k, v := range override {
		result[k] = v
	}
	return result
}

// KeyValues holds a grouping key and its associated items.
type KeyValues struct {
	Key    interface{}
	Values interface{}
}

// funcGroup groups a slice of items by a field value, returning []KeyValues.
func funcGroup(items interface{}, key string) ([]KeyValues, error) {
	v := reflect.ValueOf(items)
	if !v.IsValid() {
		return nil, nil
	}
	for v.Kind() == reflect.Ptr { v = v.Elem() }
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array {
		return nil, fmt.Errorf("group: expected slice, got %T", items)
	}

	// Preserve insertion order of keys.
	order := make([]string, 0)
	groups := make(map[string]reflect.Value)

	for i := 0; i < v.Len(); i++ {
		elem := v.Index(i)
		fv := fieldValueByPath(elem, key)
		ks := fmt.Sprint(fv)
		if _, exists := groups[ks]; !exists {
			order = append(order, ks)
			groups[ks] = reflect.MakeSlice(v.Type(), 0, 0)
		}
		groups[ks] = reflect.Append(groups[ks], elem)
	}

	result := make([]KeyValues, 0, len(order))
	for _, ks := range order {
		result = append(result, KeyValues{
			Key:    ks,
			Values: groups[ks].Interface(),
		})
	}
	return result, nil
}

// funcDefault returns the second argument if the first is "empty".
func funcDefault(dflt, given interface{}) interface{} {
	if given == nil {
		return dflt
	}
	v := reflect.ValueOf(given)
	switch v.Kind() {
	case reflect.String:
		if v.String() == "" {
			return dflt
		}
	case reflect.Slice, reflect.Map, reflect.Array:
		if v.Len() == 0 {
			return dflt
		}
	case reflect.Bool:
		if !v.Bool() {
			return dflt
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if v.Int() == 0 {
			return dflt
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if v.Uint() == 0 {
			return dflt
		}
	case reflect.Float32, reflect.Float64:
		if v.Float() == 0 {
			return dflt
		}
	case reflect.Ptr, reflect.Interface:
		if v.IsNil() {
			return dflt
		}
	}
	return given
}

// isset checks if a map key or struct field exists and is non-nil.
func funcIsset(item interface{}, key string) bool {
	if item == nil {
		return false
	}
	v := reflect.ValueOf(item)
	if v.Kind() == reflect.Ptr {
		if v.IsNil() {
			return false
		}
		v = v.Elem()
	}
	switch v.Kind() {
	case reflect.Map:
		mapVal := v.MapIndex(reflect.ValueOf(key))
		return mapVal.IsValid()
	case reflect.Struct:
		field := v.FieldByName(key)
		return field.IsValid()
	}
	return false
}

// funcLen returns the length of a string, slice, map, or array.
func funcLen(item interface{}) (int, error) {
	if item == nil {
		return 0, nil
	}
	v := reflect.ValueOf(item)
	switch v.Kind() {
	case reflect.String:
		return utf8.RuneCountInString(v.String()), nil
	case reflect.Slice, reflect.Map, reflect.Array:
		return v.Len(), nil
	}
	return 0, fmt.Errorf("len: unsupported type %T", item)
}

// ── Math functions ─────────────────────────────────────────────────────────

func funcMathAbs(x interface{}) (float64, error) {
	f, err := toFloatGeneric(x)
	if err != nil {
		return 0, fmt.Errorf("abs: %w", err)
	}
	return math.Abs(f), nil
}

func funcMathCeil(x interface{}) (float64, error) {
	f, err := toFloatGeneric(x)
	if err != nil {
		return 0, fmt.Errorf("ceil: %w", err)
	}
	return math.Ceil(f), nil
}

func funcMathFloor(x interface{}) (float64, error) {
	f, err := toFloatGeneric(x)
	if err != nil {
		return 0, fmt.Errorf("floor: %w", err)
	}
	return math.Floor(f), nil
}

func funcMathRound(x interface{}) (float64, error) {
	f, err := toFloatGeneric(x)
	if err != nil {
		return 0, fmt.Errorf("round: %w", err)
	}
	return math.Round(f), nil
}

func funcMathSqrt(x interface{}) (float64, error) {
	f, err := toFloatGeneric(x)
	if err != nil {
		return 0, fmt.Errorf("sqrt: %w", err)
	}
	return math.Sqrt(f), nil
}

func funcMathPow(base, exp interface{}) (float64, error) {
	b, err := toFloatGeneric(base)
	if err != nil {
		return 0, fmt.Errorf("pow: base: %w", err)
	}
	e, err := toFloatGeneric(exp)
	if err != nil {
		return 0, fmt.Errorf("pow: exp: %w", err)
	}
	return math.Pow(b, e), nil
}

func funcMathLog(x interface{}) (float64, error) {
	f, err := toFloatGeneric(x)
	if err != nil {
		return 0, fmt.Errorf("log: %w", err)
	}
	return math.Log(f), nil
}

func funcMathMax(a, b interface{}) (float64, error) {
	af, err := toFloatGeneric(a)
	if err != nil {
		return 0, fmt.Errorf("max: %w", err)
	}
	bf, err := toFloatGeneric(b)
	if err != nil {
		return 0, fmt.Errorf("max: %w", err)
	}
	return math.Max(af, bf), nil
}

func funcMathMin(a, b interface{}) (float64, error) {
	af, err := toFloatGeneric(a)
	if err != nil {
		return 0, fmt.Errorf("min: %w", err)
	}
	bf, err := toFloatGeneric(b)
	if err != nil {
		return 0, fmt.Errorf("min: %w", err)
	}
	return math.Min(af, bf), nil
}

// ── Arithmetic ──────────────────────────────────────────────────────────────

func funcAdd(a, b interface{}) (interface{}, error) {
	af, bf, err := toFloats(a, b)
	if err != nil {
		return nil, fmt.Errorf("add: %w", err)
	}
	result := af + bf
	if isIntLike(a) && isIntLike(b) {
		return int(result), nil
	}
	return result, nil
}

func funcSub(a, b interface{}) (interface{}, error) {
	af, bf, err := toFloats(a, b)
	if err != nil {
		return nil, fmt.Errorf("sub: %w", err)
	}
	result := af - bf
	if isIntLike(a) && isIntLike(b) {
		return int(result), nil
	}
	return result, nil
}

func funcMul(a, b interface{}) (interface{}, error) {
	af, bf, err := toFloats(a, b)
	if err != nil {
		return nil, fmt.Errorf("mul: %w", err)
	}
	result := af * bf
	if isIntLike(a) && isIntLike(b) {
		return int(result), nil
	}
	return result, nil
}

func funcDiv(a, b interface{}) (interface{}, error) {
	af, bf, err := toFloats(a, b)
	if err != nil {
		return nil, fmt.Errorf("div: %w", err)
	}
	if bf == 0 {
		return nil, fmt.Errorf("div: division by zero")
	}
	result := af / bf
	if isIntLike(a) && isIntLike(b) {
		return int(result), nil
	}
	return result, nil
}

func funcMod(a, b interface{}) (int, error) {
	ai, err := toInt(a)
	if err != nil {
		return 0, fmt.Errorf("mod: first arg: %w", err)
	}
	bi, err := toInt(b)
	if err != nil {
		return 0, fmt.Errorf("mod: second arg: %w", err)
	}
	if bi == 0 {
		return 0, fmt.Errorf("mod: division by zero")
	}
	return ai % bi, nil
}

// seq generates a sequence of integers.
// seq(n) => 1..n, seq(a, b) => a..b, seq(a, inc, b) => a, a+inc, ...
func funcSeq(args ...int) ([]int, error) {
	switch len(args) {
	case 1:
		n := args[0]
		if n <= 0 {
			return nil, nil
		}
		result := make([]int, n)
		for i := range result {
			result[i] = i + 1
		}
		return result, nil
	case 2:
		start, end := args[0], args[1]
		if start <= end {
			result := make([]int, 0, end-start+1)
			for i := start; i <= end; i++ {
				result = append(result, i)
			}
			return result, nil
		}
		result := make([]int, 0, start-end+1)
		for i := start; i >= end; i-- {
			result = append(result, i)
		}
		return result, nil
	case 3:
		start, inc, end := args[0], args[1], args[2]
		if inc == 0 {
			return nil, fmt.Errorf("seq: increment must not be zero")
		}
		var result []int
		if inc > 0 {
			for i := start; i <= end; i += inc {
				result = append(result, i)
			}
		} else {
			for i := start; i >= end; i += inc {
				result = append(result, i)
			}
		}
		return result, nil
	default:
		return nil, fmt.Errorf("seq: expected 1-3 arguments, got %d", len(args))
	}
}

// ── Type conversions ───────────────────────────────────────────────────────

// funcConvInt converts a value to int. Unparseable string → 0 (Hugo behavior).
func funcConvInt(v interface{}) (int, error) {
	if v == nil {
		return 0, nil
	}
	switch val := v.(type) {
	case int:
		return val, nil
	case int64:
		return int(val), nil
	case float64:
		return int(val), nil
	case float32:
		return int(val), nil
	case bool:
		if val {
			return 1, nil
		}
		return 0, nil
	case string:
		s := strings.TrimSpace(val)
		if n, err := strconv.Atoi(s); err == nil {
			return n, nil
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return int(f), nil
		}
		return 0, nil
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return int(rv.Int()), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return int(rv.Uint()), nil
	case reflect.Float32, reflect.Float64:
		return int(rv.Float()), nil
	}
	return 0, fmt.Errorf("int: cannot convert %T", v)
}

// funcConvFloat converts a value to float64.
func funcConvFloat(v interface{}) (float64, error) {
	return toFloatGeneric(v)
}

// funcConvString converts any value to its string representation.
func funcConvString(v interface{}) string {
	return fmt.Sprint(v)
}

// funcConvBool converts a value to bool (empty/"0"/false → false, else true).
func funcConvBool(v interface{}) bool {
	if v == nil {
		return false
	}
	switch val := v.(type) {
	case bool:
		return val
	case string:
		s := strings.TrimSpace(val)
		return s != "" && s != "0" && s != "false" && s != "False" && s != "FALSE"
	case int:
		return val != 0
	case int64:
		return val != 0
	case float64:
		return val != 0
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int() != 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return rv.Uint() != 0
	case reflect.Float32, reflect.Float64:
		return rv.Float() != 0
	case reflect.Slice, reflect.Map, reflect.Array:
		return rv.Len() > 0
	case reflect.Ptr, reflect.Interface:
		return !rv.IsNil()
	}
	return true
}

// ── HTML / safety functions ────────────────────────────────────────────────

func funcHTMLEscape(s string) string {
	return html.EscapeString(s)
}

func funcHTMLUnescape(s string) string {
	return html.UnescapeString(s)
}

func funcSafeHTMLAttr(s string) gotemplate.HTMLAttr {
	return gotemplate.HTMLAttr(s) //nolint:gosec
}

func funcSafeURL(s string) gotemplate.URL {
	return gotemplate.URL(s) //nolint:gosec
}

// funcEmojify is a no-op placeholder that returns the input unchanged.
// A full implementation would parse :emoji: syntax and replace with Unicode.
func funcEmojify(s string) string {
	return s
}

// ── Encoding functions ─────────────────────────────────────────────────────

func funcBase64Encode(s string) string {
	return base64.StdEncoding.EncodeToString([]byte(s))
}

func funcBase64Decode(s string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		// Try URL-encoding variant as fallback.
		b, err = base64.URLEncoding.DecodeString(s)
		if err != nil {
			return "", fmt.Errorf("base64Decode: %w", err)
		}
	}
	return string(b), nil
}

// funcJsonify serializes v to a JSON string.
// Optional opts map can contain {"indent": "  "}.
func funcJsonify(v interface{}, opts ...interface{}) (string, error) {
	indent := ""
	if len(opts) > 0 {
		if m, ok := opts[0].(map[string]interface{}); ok {
			if ind, ok := m["indent"].(string); ok {
				indent = ind
			}
		}
	}
	var b []byte
	var err error
	if indent != "" {
		b, err = stdjson.MarshalIndent(v, "", indent)
	} else {
		b, err = stdjson.Marshal(v)
	}
	if err != nil {
		return "", fmt.Errorf("jsonify: %w", err)
	}
	return string(b), nil
}

// funcMD5 returns the MD5 hex digest of s (used for Gravatar URLs, not security).
func funcMD5(s string) string {
	h := md5.Sum([]byte(s)) //nolint:gosec
	return fmt.Sprintf("%x", h)
}

// funcSHA256Hex returns the SHA-256 hex digest of s.
func funcSHA256Hex(s string) string {
	h := sha256.Sum256([]byte(s))
	return fmt.Sprintf("%x", h)
}

// ── URL helpers ─────────────────────────────────────────────────────────────

// urlize converts a string to a URL-friendly slug.
func funcUrlize(s string) string {
	s = strings.ToLower(s)
	s = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		if r == ' ' || r == '/' {
			return '-'
		}
		// Keep CJK characters.
		if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r) {
			return r
		}
		return -1
	}, s)
	// Collapse multiple hyphens.
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	s = strings.Trim(s, "-")
	return s
}

// relURL prepends a leading slash if not already present.
func funcRelURL(s string) string {
	if strings.HasPrefix(s, "/") || strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		return s
	}
	return "/" + s
}

// absURL converts a relative URL to absolute using the site BaseURL.
// Since we don't have access to site config directly in a function, this is a
// best-effort that ensures URLs start with "/".
func funcAbsURL(s string) string {
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		return s
	}
	if !strings.HasPrefix(s, "/") {
		s = "/" + s
	}
	return s
}

// ── CMS-specific functions ─────────────────────────────────────────────────

// paidContent wraps content in a paid-content marker div.
func funcPaidContent(tier string, content gotemplate.HTML) gotemplate.HTML {
	return gotemplate.HTML(fmt.Sprintf(
		`<div class="paid-content" data-tier="%s">%s</div>`,
		gotemplate.HTMLEscapeString(tier), string(content),
	))
}

// tierCheck returns true if the user has access to the given tier.
// In templates this is used as: {{if tierCheck .RequiredTier .UserTier}}
func funcTierCheck(required, current string) bool {
	if required == "" {
		return true
	}
	tiers := map[string]int{
		"free":    0,
		"basic":   1,
		"premium": 2,
		"vip":     3,
	}
	reqLevel, ok := tiers[strings.ToLower(required)]
	if !ok {
		return false
	}
	curLevel, ok := tiers[strings.ToLower(current)]
	if !ok {
		return false
	}
	return curLevel >= reqLevel
}

// readTime estimates reading time for text content.
// Uses ~400 characters/minute for Chinese text, ~200 words/minute for English.
func funcReadTime(content string) int {
	// Strip HTML tags.
	plain := funcPlainify(content)
	if plain == "" {
		return 0
	}

	// Count CJK characters and non-CJK words separately.
	cjkCount := 0
	var wordBuf strings.Builder
	var words []string

	for _, r := range plain {
		if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r) {
			cjkCount++
			if wordBuf.Len() > 0 {
				words = append(words, wordBuf.String())
				wordBuf.Reset()
			}
		} else if unicode.IsSpace(r) || unicode.IsPunct(r) {
			if wordBuf.Len() > 0 {
				words = append(words, wordBuf.String())
				wordBuf.Reset()
			}
		} else {
			wordBuf.WriteRune(r)
		}
	}
	if wordBuf.Len() > 0 {
		words = append(words, wordBuf.String())
	}

	// CJK: ~400 chars/min, Latin: ~200 words/min
	cjkMinutes := float64(cjkCount) / 400.0
	latinMinutes := float64(len(words)) / 200.0
	total := cjkMinutes + latinMinutes

	result := int(math.Ceil(total))
	if result < 1 && (cjkCount > 0 || len(words) > 0) {
		result = 1
	}
	return result
}

// ---------------------------------------------------------------------------
// Reflection helpers
// ---------------------------------------------------------------------------

// fieldValue extracts a top-level field from a struct or map by name.
func fieldValue(v reflect.Value, key string) interface{} {
	if key == "" {
		return v.Interface()
	}
	// Dereference pointers/interfaces.
	for v.Kind() == reflect.Ptr || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	switch v.Kind() {
	case reflect.Struct:
		f := v.FieldByName(key)
		if f.IsValid() {
			return f.Interface()
		}
	case reflect.Map:
		mapVal := v.MapIndex(reflect.ValueOf(key))
		if mapVal.IsValid() {
			return mapVal.Interface()
		}
	}
	return nil
}

// fieldValueByPath traverses a dot-separated path (e.g. "Params.series") and
// returns the nested value. Falls back to the whole value if path is empty.
func fieldValueByPath(v reflect.Value, path string) interface{} {
	if path == "" {
		if v.IsValid() {
			return v.Interface()
		}
		return nil
	}
	dot := strings.IndexByte(path, '.')
	if dot < 0 {
		return fieldValue(v, path)
	}
	head := path[:dot]
	tail := path[dot+1:]
	top := fieldValue(v, head)
	if top == nil {
		return nil
	}
	return fieldValueByPath(reflect.ValueOf(top), tail)
}

// compareValues compares two interface{} values for sorting.
func compareValues(a, b interface{}) int {
	if a == nil && b == nil {
		return 0
	}
	if a == nil {
		return -1
	}
	if b == nil {
		return 1
	}

	// Try string comparison.
	as, aIsStr := a.(string)
	bs, bIsStr := b.(string)
	if aIsStr && bIsStr {
		return strings.Compare(as, bs)
	}

	// Try numeric comparison.
	af, aOk := toFloat(a)
	bf, bOk := toFloat(b)
	if aOk && bOk {
		switch {
		case af < bf:
			return -1
		case af > bf:
			return 1
		default:
			return 0
		}
	}

	// Try time.Time comparison.
	at, aIsTime := a.(time.Time)
	bt, bIsTime := b.(time.Time)
	if aIsTime && bIsTime {
		switch {
		case at.Before(bt):
			return -1
		case at.After(bt):
			return 1
		default:
			return 0
		}
	}

	// Fallback: string representation.
	return strings.Compare(fmt.Sprint(a), fmt.Sprint(b))
}

func toFloat(v interface{}) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int8:
		return float64(n), true
	case int16:
		return float64(n), true
	case int32:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint:
		return float64(n), true
	case uint8:
		return float64(n), true
	case uint16:
		return float64(n), true
	case uint32:
		return float64(n), true
	case uint64:
		return float64(n), true
	case float32:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

// toFloatGeneric converts any numeric-like value to float64, including strings.
func toFloatGeneric(v interface{}) (float64, error) {
	if f, ok := toFloat(v); ok {
		return f, nil
	}
	if s, ok := v.(string); ok {
		f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil {
			return 0, fmt.Errorf("cannot convert %q to float", s)
		}
		return f, nil
	}
	if v == nil {
		return 0, nil
	}
	return 0, fmt.Errorf("cannot convert %T to float64", v)
}

func toFloats(a, b interface{}) (float64, float64, error) {
	af, ok := toFloat(a)
	if !ok {
		return 0, 0, fmt.Errorf("cannot convert %T to number", a)
	}
	bf, ok := toFloat(b)
	if !ok {
		return 0, 0, fmt.Errorf("cannot convert %T to number", b)
	}
	return af, bf, nil
}

func toInt(v interface{}) (int, error) {
	f, ok := toFloat(v)
	if !ok {
		return 0, fmt.Errorf("cannot convert %T to int", v)
	}
	return int(f), nil
}

func isIntLike(v interface{}) bool {
	switch v.(type) {
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return true
	}
	return false
}

// ---------------------------------------------------------------------------
// Thin unmarshal wrappers (avoids import collision in calling code)
// ---------------------------------------------------------------------------

func yamlUnmarshal(data []byte, v interface{}) error {
	return yaml.Unmarshal(data, v)
}

func jsonUnmarshal(data []byte, v interface{}) error {
	return stdjson.Unmarshal(data, v)
}

// suppress unused import warnings for packages used only via nolint comments
var _ = shortcodeCloseRE

// extractSiteCtx extracts a *SiteContext from the ctx passed to Render.
// It handles the three context types that carry a Site field:
// *PageContext, *ListContext, and *SiteContext itself.
// Returns nil when ctx is none of these types or has no Site.
func extractSiteCtx(ctx interface{}) *SiteContext {
	switch v := ctx.(type) {
	case *PageContext:
		if v != nil {
			return v.Site
		}
	case *ListContext:
		if v != nil {
			return v.Site
		}
	case *SiteContext:
		return v
	}
	return nil
}

// ---------------------------------------------------------------------------
// Hugo namespace structs
// ---------------------------------------------------------------------------
//
// Each namespace is returned by a zero-arg funcMap function so Go's template
// engine can access methods via reflection: {{ cast.ToInt 5 }}.
//
// Only the methods actually called by community themes are implemented; the
// rest return zero-values so templates that call them don't panic.

// castFuncs — {{ cast.ToInt }}, {{ cast.ToFloat }}, {{ cast.ToString }}, etc.
type castFuncs struct{}

func (castFuncs) ToInt(v interface{}) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case string:
		i, _ := strconv.Atoi(n)
		return i
	case bool:
		if n {
			return 1
		}
		return 0
	}
	return 0
}
func (castFuncs) ToFloat(v interface{}) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case string:
		f, _ := strconv.ParseFloat(n, 64)
		return f
	}
	return 0
}
func (castFuncs) ToString(v interface{}) string  { return fmt.Sprint(v) }
func (castFuncs) ToBool(v interface{}) bool      { b, _ := strconv.ParseBool(fmt.Sprint(v)); return b }
func (castFuncs) ToSlice(v interface{}) []interface{} {
	if v == nil {
		return nil
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Slice {
		return []interface{}{v}
	}
	out := make([]interface{}, rv.Len())
	for i := range out {
		out[i] = rv.Index(i).Interface()
	}
	return out
}

// transformFuncs — {{ transform.Markdownify }}, {{ transform.XMLEscape }}, etc.
type transformFuncs struct{}

func (transformFuncs) Markdownify(s string) gotemplate.HTML {
	return funcMarkdownify(s)
}
func (transformFuncs) XMLEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		case '\'':
			b.WriteString("&#39;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
func (transformFuncs) HTMLEscape(s string) string        { return html.EscapeString(s) }
func (transformFuncs) HTMLUnescape(s string) string      { return html.UnescapeString(s) }
func (transformFuncs) Plainify(s string) string          { return funcPlainify(s) }
func (transformFuncs) Highlight(code, lang string, opts ...string) gotemplate.HTML {
	out, _ := funcHighlight(code, lang)
	return out
}
func (transformFuncs) CanHighlight(lang string) bool {
	return lexers.Get(lang) != nil
}

// urlsFuncs — {{ urls.Parse }}, {{ urls.JoinPath }}, etc.
type urlsFuncs struct{}

func (urlsFuncs) Parse(rawURL string) interface{} {
	// Return a map mirroring Hugo's URL object fields.
	type parsedURL struct {
		Scheme   string
		Host     string
		Hostname string
		Port     string
		Path     string
		RawPath  string
		RawQuery string
		Fragment string
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return parsedURL{}
	}
	return parsedURL{
		Scheme:   u.Scheme,
		Host:     u.Host,
		Hostname: u.Hostname(),
		Port:     u.Port(),
		Path:     u.Path,
		RawPath:  u.RawPath,
		RawQuery: u.RawQuery,
		Fragment: u.Fragment,
	}
}
func (urlsFuncs) JoinPath(base string, elems ...string) (string, error) {
	all := append([]string{base}, elems...)
	return url.JoinPath(all[0], all[1:]...)
}

// langFuncs — {{ lang.Merge }}, {{ lang.FormatNumber }}, etc.
type langFuncs struct{}

func (langFuncs) Merge(base, overlay interface{}) interface{} {
	// Merge overlay map into base map (shallow). Returns base.
	bm, okB := base.(map[string]interface{})
	om, okO := overlay.(map[string]interface{})
	if !okB || !okO {
		return base
	}
	out := make(map[string]interface{}, len(bm))
	for k, v := range bm {
		out[k] = v
	}
	for k, v := range om {
		if _, exists := out[k]; !exists {
			out[k] = v
		}
	}
	return out
}
func (langFuncs) FormatNumber(precision int, number float64) string {
	return strconv.FormatFloat(number, 'f', precision, 64)
}
func (langFuncs) FormatPercent(precision int, number float64) string {
	return strconv.FormatFloat(number*100, 'f', precision, 64) + "%"
}
func (langFuncs) FormatCurrency(precision int, currency string, number float64) string {
	return currency + " " + strconv.FormatFloat(number, 'f', precision, 64)
}
func (langFuncs) FormatAccounting(precision int, currency string, number float64) string {
	return currency + " " + strconv.FormatFloat(number, 'f', precision, 64)
}
func (langFuncs) FormatNumberCustom(precision int, number float64, args ...string) string {
	return strconv.FormatFloat(number, 'f', precision, 64)
}
func (langFuncs) Translate(id string, args ...interface{}) string { return id } // no-op; i18n covers this
func (langFuncs) NumFmt(precision int, number float64, sep ...string) string {
	return strconv.FormatFloat(number, 'f', precision, 64)
}

// cryptoFuncs — {{ crypto.MD5 }}, {{ crypto.SHA256 }}, etc.
type cryptoFuncs struct{}

func (cryptoFuncs) MD5(s string) string     { return funcMD5(s) }
func (cryptoFuncs) SHA256(s string) string  { return funcSHA256Hex(s) }
func (cryptoFuncs) SHA1(s string) string {
	h := sha1.New()
	h.Write([]byte(s))
	return fmt.Sprintf("%x", h.Sum(nil))
}
func (cryptoFuncs) FNV32a(s string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(s))
	return h.Sum32()
}
func (cryptoFuncs) HMAC(hash, message, secret string) string {
	return "" // stub — not commonly needed
}

// collectionsFuncs — {{ collections.First }}, {{ collections.Where }}, etc.
// These are thin wrappers that delegate to the already-implemented top-level
// functions so there's no code duplication.
type collectionsFuncs struct{}

func (collectionsFuncs) Seq(args ...int) ([]int, error)   { return funcSeq(args...) }
func (collectionsFuncs) First(n int, v interface{}) (interface{}, error) { return funcFirst(n, v) }
func (collectionsFuncs) Last(n int, v interface{}) (interface{}, error)  { return funcLast(n, v) }
func (collectionsFuncs) After(n int, v interface{}) (interface{}, error) { return funcAfter(n, v) }
func (collectionsFuncs) Shuffle(v interface{}) (interface{}, error) { return funcShuffle(v) }
func (collectionsFuncs) Uniq(v interface{}) (interface{}, error)    { return funcUniq(v) }
func (collectionsFuncs) Reverse(v interface{}) (interface{}, error) {
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Slice {
		return nil, fmt.Errorf("collections.Reverse: not a slice")
	}
	out := make([]interface{}, rv.Len())
	for i := 0; i < rv.Len(); i++ {
		out[rv.Len()-1-i] = rv.Index(i).Interface()
	}
	return out, nil
}
func (collectionsFuncs) Delimit(v interface{}, delim string, last ...string) (string, error) {
	return funcDelimit(v, delim, last...)
}
func (collectionsFuncs) In(v, elem interface{}) bool { return funcIn(v, elem) }
func (collectionsFuncs) IsSet(v interface{}, key interface{}) bool {
	return funcIsset(v, fmt.Sprint(key))
}
func (collectionsFuncs) Slice(args ...interface{}) interface{}     { return funcSlice(args...) }
func (collectionsFuncs) Dictionary(args ...interface{}) (map[string]interface{}, error) {
	return funcDict(args...)
}
func (collectionsFuncs) Apply(v interface{}, fname string, args ...interface{}) (interface{}, error) {
	return nil, nil // stub — complex to implement safely
}
func (collectionsFuncs) Index(v interface{}, keys ...interface{}) interface{} {
	if len(keys) == 0 {
		return nil
	}
	rv := reflect.ValueOf(v)
	key := keys[0]
	switch rv.Kind() {
	case reflect.Map:
		kv := reflect.ValueOf(key)
		val := rv.MapIndex(kv)
		if !val.IsValid() {
			return nil
		}
		return val.Interface()
	case reflect.Slice, reflect.Array:
		i, _ := strconv.Atoi(fmt.Sprint(key))
		if i < 0 || i >= rv.Len() {
			return nil
		}
		return rv.Index(i).Interface()
	}
	return nil
}
func (collectionsFuncs) Merge(base, override map[string]interface{}) interface{} {
	return funcMerge(base, override)
}
func (collectionsFuncs) Complement(s interface{}, vs ...interface{}) (interface{}, error) {
	return funcComplement(s, vs...)
}
func (collectionsFuncs) Intersect(a, b interface{}) (interface{}, error) {
	return funcIntersect(a, b)
}
func (collectionsFuncs) Union(a, b interface{}) (interface{}, error) { return funcUnion(a, b) }
func (collectionsFuncs) Sort(v interface{}, args ...interface{}) (interface{}, error) {
	strs := make([]string, len(args))
	for i, a := range args {
		strs[i] = fmt.Sprint(a)
	}
	return funcSort(v, strs...)
}
func (collectionsFuncs) Where(seq interface{}, key string, args ...interface{}) (interface{}, error) {
	return funcWhereV2(seq, key, args...)
}
func (collectionsFuncs) Group(key string, v interface{}) (interface{}, error) {
	return funcGroup(v, key)
}
func (collectionsFuncs) Symdiff(a, b interface{}) (interface{}, error) {
	return funcSymdiff(a, b)
}
func (collectionsFuncs) Querify(args ...interface{}) (string, error) { return funcQuerify(args...) }
func (collectionsFuncs) Append(v interface{}, elem ...interface{}) (interface{}, error) {
	return funcAppend(v, elem...)
}

// timeFuncs — {{ time.Now }}, {{ time.Format }}, {{ time.ParseDuration }}, etc.
// This is the namespaced form; the top-level {{ time }} function returns a
// time.Time from a string (registered as e.funcMap["time"] = funcTimeConvert).
// Since we can't have both a namespace object and a conversion function under
// the same key, we register the namespace and move the conversion function
// to "parseTime" as well (both work; themes that use {{ time "..." }} get the
// namespace object back but rarely call it as a function directly).
type timeFuncs struct{}

func (timeFuncs) Now() time.Time                           { return time.Now() }
func (timeFuncs) Format(layout string, t time.Time) string { return t.Format(layout) }
func (timeFuncs) ParseDuration(s string) (time.Duration, error) {
	return time.ParseDuration(s)
}
func (timeFuncs) Since(t time.Time) time.Duration  { return time.Since(t) }
func (timeFuncs) Until(t time.Time) time.Duration  { return time.Until(t) }
func (timeFuncs) Unix(sec, nsec int64) time.Time   { return time.Unix(sec, nsec) }
func (timeFuncs) AsTime(s string) (time.Time, error) {
	return funcTimeConvert(s)
}

// ---------------------------------------------------------------------------
// Hugo utility function implementations
// ---------------------------------------------------------------------------

// funcQuerify builds a URL query string from alternating key/value args.
// {{ querify "name" "Alice" "age" "30" }} → "name=Alice&age=30"
func funcQuerify(pairs ...interface{}) (string, error) {
	if len(pairs)%2 != 0 {
		return "", fmt.Errorf("querify: odd number of arguments (need key/value pairs)")
	}
	var parts []string
	for i := 0; i < len(pairs); i += 2 {
		k := fmt.Sprint(pairs[i])
		v := fmt.Sprint(pairs[i+1])
		parts = append(parts, k+"="+v)
	}
	return strings.Join(parts, "&"), nil
}

// ---------------------------------------------------------------------------
// hugoMetaFuncs — {{ hugo.Version }}, {{ hugo.IsProduction }}, etc.
// ---------------------------------------------------------------------------

// hugoMetaFuncs is the namespace object for {{ hugo.X }} calls in community
// themes.  It exposes the subset of Hugo's meta API that themes actually use.
type hugoMetaFuncs struct{}

// Version returns a placeholder version string so themes that check
// {{ hugo.Version }} don't panic.  We report ourselves as Hugo-compatible.
func (hugoMetaFuncs) Version() string { return "0.120.0-cms-compat" }

// IsProduction reports whether this is a production build.  Always true for
// SSG output — themes use this to omit analytics in dev mode.
func (hugoMetaFuncs) IsProduction() bool { return true }

// IsServer reports whether Hugo's dev server is running.  Always false for
// SSG builds — themes use this to enable live-reload scripts.
func (hugoMetaFuncs) IsServer() bool { return false }

// IsDevelopment is the inverse of IsProduction.
func (hugoMetaFuncs) IsDevelopment() bool { return false }

// Generator returns the HTML <meta> generator tag string.
func (hugoMetaFuncs) Generator() string { return "CMS SSG (Hugo-compatible)" }

// ---------------------------------------------------------------------------
// osFuncs — {{ os.Stat }}, {{ os.FileExists }}, etc.
// ---------------------------------------------------------------------------

// osFuncs is the namespace object for {{ os.X }} calls.  Only exposes
// read-only, non-destructive operations that themes legitimately need.
type osFuncs struct{}

// FileExists reports whether the given path exists as a regular file.
func (osFuncs) FileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// Stat wraps os.Stat and returns the fs.FileInfo or nil.
func (osFuncs) Stat(path string) os.FileInfo {
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}
	return info
}

// Getenv wraps os.Getenv.
func (osFuncs) Getenv(key string) string { return os.Getenv(key) }

// ReadFile reads a file and returns its content as a string.
// Returns "" on error so templates don't panic on missing files.
func (osFuncs) ReadFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}
