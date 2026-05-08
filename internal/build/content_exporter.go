package build

// content_exporter.go — DB content → Hugo-compatible file structure
//
// The ContentExporter transforms the CMS database content into the file layout
// that Hugo (or any other SSG plugin) expects:
//
//   <workdir>/
//     config.yaml          ← Hugo site configuration
//     content/             ← markdown files with YAML front matter
//       _index.md          ← homepage metadata
//       <slug>/
//         index.md         ← article (leaf bundle)
//       <section>/
//         _index.md        ← section metadata
//         <slug>/
//           index.md
//     data/
//       platform.json      ← PlatformURL, LoginURL, SubscribeURL, CookieDomain …
//       site.json          ← site metadata mirror
//       tiers.json         ← paid tier definitions
//     static/              ← pass-through assets
//
// Paid content
// ────────────
// Pages with restricted access get a special front-matter marker:
//
//   paid: true
//   access_policy: "subscribers_only"   (or tier_required / login_required)
//   required_tier: "pro"
//
// The Hugo theme can use these to render a "members only" teaser.
// The post-processor (in framework.go) scans the rendered HTML for the
// <!-- paid-content-start --> / <!-- paid-content-end --> HTML comments that
// themes emit around gated blocks, and splits them into public (blur) and
// protected (full) versions.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"cms/internal/render"
	"gopkg.in/yaml.v3"
)

// resolveBlockContent reads the markdown body for a content record.
// It tries the given content base directories in order and returns the
// first readable file.  Returns "" (no error) when no block file is set.
func resolveBlockContent(c render.ContentRecord, contentBases ...string) string {
	if c.BlockFilePath == "" {
		return ""
	}
	candidates := []string{c.BlockFilePath}
	for _, base := range contentBases {
		if base != "" {
			candidates = append(candidates, filepath.Join(base, c.BlockFilePath))
		}
	}
	// well-known fallback paths (match SSGBuilder behaviour)
	candidates = append(candidates,
		filepath.Join("./content-files", c.BlockFilePath),
		filepath.Join("/app/content-files", c.BlockFilePath),
	)
	for _, p := range candidates {
		data, err := os.ReadFile(p)
		if err == nil {
			return string(data)
		}
	}
	return ""
}

// ExportOptions configures the export.
type ExportOptions struct {
	// WorkDir is the root directory to write files into.
	WorkDir string

	// ContentBase is the base directory where block files (markdown bodies) are
	// stored on disk.  Corresponds to SSGConfig.ContentDir / Executor.contentBase.
	// May be empty — the exporter falls back to well-known paths in that case.
	ContentBase string

	// TenantCfg is the tenant configuration loaded from the DB.
	TenantCfg *render.TenantBuildConfig

	// Contents is the list of published content records to export.
	Contents []render.ContentRecord

	// Categories / Tags for the site taxonomy.
	Categories []CategoryMeta
	Tags       []TagMeta

	// PlatformData holds runtime URLs injected via data/platform.json.
	PlatformData PlatformData

	// Tiers is the list of paid tier definitions for data/tiers.json.
	// Themes use {{ range .Site.Data.tiers }} to render upgrade CTAs.
	Tiers []TierMeta
}

// TierMeta holds the minimal tier data needed for the export.
type TierMeta struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	TierLevel   uint   `json:"tier_level"`
	Description string `json:"description,omitempty"`
	Price       string `json:"price,omitempty"` // display string, e.g. "¥29/mo"
}

// PlatformData holds platform-level URLs and config injected into every build.
// Hugo themes access these via {{ .Site.Data.platform.LoginURL }} etc.
type PlatformData struct {
	PlatformURL  string `json:"platform_url"`
	LoginURL     string `json:"login_url"`
	RegisterURL  string `json:"register_url"`
	SubscribeURL string `json:"subscribe_url"`
	CookieDomain string `json:"cookie_domain"`
	TenantSlug   string `json:"tenant_slug"`
}

// CategoryMeta holds the minimal category data needed for the export.
type CategoryMeta struct {
	ID           uint
	Name         string
	Slug         string
	ContentCount int  // number of published content items in this category
	ShowInMenu   bool // false = creator hid from auto-generated nav
}

// TagMeta holds the minimal tag data needed for the export.
type TagMeta struct {
	ID   uint
	Name string
	Slug string
}

// ExportToHugo writes the full Hugo-compatible content structure to opts.WorkDir.
func ExportToHugo(opts ExportOptions) error {
	wd := opts.WorkDir
	tc := opts.TenantCfg

	// Create directory tree.
	for _, dir := range []string{
		filepath.Join(wd, "content"),
		filepath.Join(wd, "data"),
		filepath.Join(wd, "static"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("mkdir %s: %w", dir, err)
		}
	}

	// 1. config.yaml
	if err := writeHugoConfig(wd, tc, opts.Categories); err != nil {
		return fmt.Errorf("write config.yaml: %w", err)
	}

	// 2. data/platform.json
	if err := writeJSON(filepath.Join(wd, "data", "platform.json"), opts.PlatformData); err != nil {
		return fmt.Errorf("write platform.json: %w", err)
	}

	// 3. data/site.json (site metadata mirror for themes that prefer .Site.Data.site.*)
	siteData := map[string]interface{}{
		"title":       safeStr(tc, func(t *render.TenantBuildConfig) string { return t.Name }),
		"description": safeStr(tc, func(t *render.TenantBuildConfig) string { return t.Description }),
		"tagline":     safeStr(tc, func(t *render.TenantBuildConfig) string { return t.Tagline }),
		"logo":        safeStr(tc, func(t *render.TenantBuildConfig) string { return t.LogoURL }),
		"favicon":     safeStr(tc, func(t *render.TenantBuildConfig) string { return t.FaviconURL }),
	}
	if err := writeJSON(filepath.Join(wd, "data", "site.json"), siteData); err != nil {
		return fmt.Errorf("write site.json: %w", err)
	}

	// 4. data/tiers.json — paid tier definitions for upgrade CTAs.
	// Written even when empty so themes can safely range over it without nil checks.
	tiersData := opts.Tiers
	if tiersData == nil {
		tiersData = []TierMeta{}
	}
	if err := writeJSON(filepath.Join(wd, "data", "tiers.json"), tiersData); err != nil {
		return fmt.Errorf("write tiers.json: %w", err)
	}

	// 5. content/_index.md (homepage)
	homeFM := map[string]interface{}{
		"title":       safeStr(tc, func(t *render.TenantBuildConfig) string { return t.Name }),
		"description": safeStr(tc, func(t *render.TenantBuildConfig) string { return t.Description }),
	}
	if err := writeFrontMatter(filepath.Join(wd, "content", "_index.md"), homeFM, ""); err != nil {
		return fmt.Errorf("write _index.md: %w", err)
	}

	// 6. content/<slug>/index.md — one leaf bundle per content record.
	for _, c := range opts.Contents {
		if err := exportContent(wd, opts.ContentBase, c); err != nil {
			// Non-fatal: log and continue.
			fmt.Printf("[exporter] warn: skip %q: %v\n", c.Slug, err)
		}
	}

	// 7. Auto-generated section / taxonomy term _index.md files.
	// Without these, Hugo refuses to render /posts/, /categories/<x>/ etc.
	// See docs/theme-fallback-architecture.md §4.1 / §4.2.
	if _, err := GenerateSectionIndexes(SectionAutoOptions{
		WorkDir:    wd,
		Contents:   opts.Contents,
		Categories: opts.Categories,
		Tags:       opts.Tags,
	}); err != nil {
		// Non-fatal — log and continue. Empty section/term pages are uglier
		// than a hard fail but still allow the rest of the site to ship.
		fmt.Printf("[exporter] warn: section index generation: %v\n", err)
	}

	return nil
}

// ---------------------------------------------------------------------------
// Hugo config.yaml
// ---------------------------------------------------------------------------

func writeHugoConfig(wd string, tc *render.TenantBuildConfig, categories []CategoryMeta) error {
	lang := safeStr(tc, func(t *render.TenantBuildConfig) string { return t.Language })
	if lang == "" {
		lang = "zh"
	}
	title := "My Site"
	theme := ""
	if tc != nil {
		if tc.Name != "" {
			title = tc.Name
		}
		if tc.ThemeName != "" {
			theme = tc.ThemeName
		}
	}

	// Base params — fixed platform fields every theme can rely on.
	//
	// author is an object so themes can access .Site.Params.author.name without
	// a "can't evaluate field X in type string" error.  The pang theme and others
	// read author.name / author.description on listing and single pages.
	// We use the tenant's display name as the site-level author; individual article
	// authors are written in per-page front matter (also as objects).
	siteAuthorName := safeStr(tc, func(t *render.TenantBuildConfig) string { return t.Name })
	if siteAuthorName == "" {
		siteAuthorName = safeStr(tc, func(t *render.TenantBuildConfig) string { return t.Slug })
	}
	params := map[string]interface{}{
		"description":  safeStr(tc, func(t *render.TenantBuildConfig) string { return t.Description }),
		"logo":         safeStr(tc, func(t *render.TenantBuildConfig) string { return t.LogoURL }),
		"favicon":      safeStr(tc, func(t *render.TenantBuildConfig) string { return t.FaviconURL }),
		"accent_color": safeStr(tc, func(t *render.TenantBuildConfig) string { return t.AccentColor }),
		// author as object — themes that use .Site.Params.author.name (pang, etc.)
		"author": map[string]interface{}{
			"name":        siteAuthorName,
			"description": safeStr(tc, func(t *render.TenantBuildConfig) string { return t.Description }),
		},
		// author_name as plain string — themes that do {{ .Site.Params.author_name }}
		"author_name": siteAuthorName,
	}

	// Merge per-tenant ThemeParams (JSON object) on top of base params.
	// Tenant-set values override the fixed defaults so theme designers can
	// expose any arbitrary param (e.g. "primaryColor", "footerText") in their
	// theme.toml and have them configurable from the Admin UI.
	if tc != nil && tc.ThemeParams != "" {
		var extra map[string]interface{}
		if err := json.Unmarshal([]byte(tc.ThemeParams), &extra); err == nil {
			for k, v := range extra {
				params[k] = v
			}
		}
		// Silently ignore malformed JSON — build continues with base params.
	}

	// CustomCSS: write to static/css/custom.css and expose the path as a param.
	if tc != nil && tc.CustomCSS != "" {
		cssDir := filepath.Join(wd, "static", "css")
		if err := os.MkdirAll(cssDir, 0o755); err == nil {
			_ = os.WriteFile(filepath.Join(cssDir, "custom.css"), []byte(tc.CustomCSS), 0o644)
			params["customCSS"] = "/css/custom.css"
		}
	}

	// config.yaml written to the Hugo workspace root.
	//
	// baseURL (required)
	//   Hugo 0.92.x requires a non-empty baseURL.  Without it, loadConfig.func3()
	//   calls hugofs.NewFrom(sourceFs, config) which internally calls url.Parse("")
	//   and then accesses fields on the result; older code paths dereference an
	//   unexpected nil and SIGSEGV at commandeer.go:426.
	//   We default to "/" (relative) when no absolute site URL is available;
	//   the --baseURL CLI flag overrides this at build time when a real URL exists.
	//
	// languageCode
	//   Safe to include as long as defaultContentLanguage is NOT set.
	//   Hugo uses languageCode for HTML lang= attribute and RSS; it does not trigger
	//   the multi-language subsystem on its own.
	//
	// taxonomies
	//   Required by themes that use .Site.Taxonomies (categories, tags pages).
	//   Hugo's built-in defaults are the same values; explicit declaration is
	//   harmless and ensures themes that rely on taxonomy pages get them built.
	//
	// theme: ""  (empty string)
	//   Still omitted — causes nil pointer panic in Hugo ≤0.90.
	//   Theme is passed via --theme CLI flag as primary source.
	//
	// defaultContentLanguage controls .Site.Language.Lang which themes use
	// for <html lang="…">. Without it Hugo defaults to "en" regardless of
	// languageCode. Safe on Hugo ≥ 0.92 (platform minimum is v0.148).
	//
	// disableKinds: []
	//   Still omitted — causes nil pointer panics in older Hugo.

	// baseURL: use the tenant's resolved SiteURL when available, else "/".
	baseURL := safeStr(tc, func(t *render.TenantBuildConfig) string { return t.SiteURL })
	if baseURL == "" {
		baseURL = "/"
	}

	cfg := map[string]interface{}{
		"baseURL": baseURL,
		"title":   title,
		// defaultContentLanguage drives .Site.Language.Lang → <html lang="…">.
		"defaultContentLanguage": lang,
		// languageCode was deprecated in Hugo v0.158 and removed in v0.160+.
		// locale is the replacement. We write both so the config works on
		// Hugo ≥ 0.92 (languageCode) and ≥ 0.158 (locale).
		"languageCode": lang,
		"locale":       lang,
		"params":       params,
		// Taxonomy URL configuration:
		// Using plural form for both key and value so Hugo generates
		// /categories/<term>/ and /tags/<term>/ URLs, which matches
		// all platform theme template links.
		"taxonomies": map[string]interface{}{
			"category": "categories",
			"tag":      "tags",
		},
		// Allow raw HTML in markdown so inline HTML (embeds, iframes, custom
		// divs) survives Goldmark rendering. Without this Hugo silently
		// strips all raw HTML from content files.
		"markup": map[string]interface{}{
			"goldmark": map[string]interface{}{
				"renderer": map[string]interface{}{
					"unsafe": true,
				},
			},
		},
	}
	if theme != "" {
		cfg["theme"] = theme
	}

	// languageCode is in the top-level cfg above.
	// Also expose it in params so themes can use {{ .Site.Params.lang }}
	// alongside the native {{ .Site.Language.Lang }}.
	if lang != "" {
		params["lang"] = lang
	}

	// ── Multi-language menus ──────────────────────────────────────────────
	// Resolve site languages from tc.Settings.localization. Single-language
	// sites collapse to a single-key map.
	siteLangs, defaultLang, langPrefix := resolveSiteLanguages(tc, lang)
	hasCategories := len(categories) > 0

	// Convert CategoryMeta to CategoryMenuEntry for menu builder.
	// Only include categories with ShowInMenu=true.
	var menuCats []CategoryMenuEntry
	for _, c := range categories {
		if c.ShowInMenu {
			menuCats = append(menuCats, CategoryMenuEntry{
				Name:         c.Name,
				Slug:         c.Slug,
				ContentCount: c.ContentCount,
			})
		}
	}

	menus, _, err := BuildAllMenus(
		safeStr(tc, func(t *render.TenantBuildConfig) string { return t.Settings }),
		MenuBuildOptions{
			SiteLangs:     siteLangs,
			DefaultLang:   defaultLang,
			LangPrefix:    langPrefix,
			HasCategories: hasCategories,
			Categories:    menuCats,
		},
	)
	if err != nil {
		// Auto-degrade: build proceeds with no menus rather than failing.
		menus = map[string]map[string][]MenuItem{}
		for _, l := range siteLangs {
			menus[l] = map[string][]MenuItem{}
		}
	}

	// Emit Hugo's native multi-language config block. Single-language sites
	// get one entry — Hugo treats it the same as a non-multilang config.
	if len(siteLangs) > 1 {
		langsBlock := map[string]interface{}{}
		for i, l := range siteLangs {
			entry := map[string]interface{}{
				"languageName": languageDisplayName(l),
				"weight":       i + 1,
			}
			if menusForLang := menus[l]; len(menusForLang) > 0 {
				entry["menus"] = menusToHugo(menusForLang)
			}
			langsBlock[l] = entry
		}
		cfg["languages"] = langsBlock
		cfg["defaultContentLanguage"] = defaultLang
	} else {
		// Single-language: emit menus at root level (Hugo accepts both forms).
		if perLang, ok := menus[siteLangs[0]]; ok && len(perLang) > 0 {
			cfg["menus"] = menusToHugo(perLang)
		}
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(wd, "config.yaml"), data, 0o644)
}

// ---------------------------------------------------------------------------
// Content export
// ---------------------------------------------------------------------------

func exportContent(wd string, contentBase string, c render.ContentRecord) error {
	// Sanitize slug: strip leading/trailing slashes, use as directory path.
	slug := strings.Trim(c.Slug, "/")
	if slug == "" || slug == "_index" || slug == "index" {
		return nil // skip branch bundles
	}

	// Determine the output path.
	// Hugo uses directory structure as section — category = section = directory.
	//
	// Resolution:
	//   1. Primary category slug → content/<category-slug>/<slug>/index.md
	//      This is the Hugo convention: directory = section = category.
	//   2. No category → content/<slug>/index.md (root level, typically pages)
	//
	// Examples:
	//   category="posts"   → content/posts/<slug>/index.md → /posts/<slug>/
	//   category="blog"    → content/blog/<slug>/index.md  → /blog/<slug>/
	//   no category (page) → content/<slug>/index.md       → /<slug>/
	section := resolveContentSection(c)
	var contentDir string
	if section != "" {
		contentDir = filepath.Join(wd, "content", section, filepath.FromSlash(slug))
	} else {
		contentDir = filepath.Join(wd, "content", filepath.FromSlash(slug))
	}
	if err := os.MkdirAll(contentDir, 0o755); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}

	// Build front matter.
	fm := map[string]interface{}{
		"title": c.Title,
		"slug":  slug,
		"draft": c.Status != "published",
	}

	// Layout — Hugo front matter passthrough so themes can pick the right
	// template (e.g. landing / docs / full-width). See docs §4.5.
	if c.Layout != "" {
		fm["layout"] = c.Layout
	}

	if c.PublishedAt != nil {
		fm["date"] = c.PublishedAt.Format(time.RFC3339)
		fm["publishDate"] = c.PublishedAt.Format(time.RFC3339)
	}
	if !c.UpdatedAt.IsZero() {
		fm["lastmod"] = c.UpdatedAt.Format(time.RFC3339)
	}
	if c.Excerpt != "" {
		fm["description"] = c.Excerpt
		fm["summary"] = c.Excerpt
	}
	if c.CoverImage != "" {
		fm["cover"] = map[string]interface{}{"image": c.CoverImage}
		fm["image"] = c.CoverImage
	}
	// author — set as plain string so themes that do {{ .Params.author }}
	// (PaperMod, etc.) get a readable name instead of "map[name:xxx]".
	// Also set authors (list of objects) for themes that need .name / .avatar.
	if c.AuthorName != "" {
		fm["author"] = c.AuthorName
		authorObj := map[string]interface{}{"name": c.AuthorName}
		if c.AuthorAvatar != "" {
			authorObj["avatar"] = c.AuthorAvatar
		}
		fm["authors"] = []map[string]interface{}{authorObj}
	}

	// Categories and tags.
	if len(c.Categories) > 0 {
		cats := make([]string, len(c.Categories))
		for i, cat := range c.Categories {
			cats[i] = cat.Name
		}
		fm["categories"] = cats
	}
	if len(c.Tags) > 0 {
		tags := make([]string, len(c.Tags))
		for i, t := range c.Tags {
			tags[i] = t.Name
		}
		fm["tags"] = tags
	}

	// Paid / access control markers.
	if c.Visibility != "" && c.Visibility != "public" {
		fm["paid"] = true
		fm["access_policy"] = c.Visibility
	}
	if c.RequiredTier != "" {
		fm["required_tier"] = c.RequiredTier
	}

	// Theme-specific front matter (MetaJSON) — merge AFTER all system keys
	// are placed so the reserved-key filter cannot accidentally promote a
	// caller-supplied "title" / "type" / "layout" over the canonical value.
	if c.MetaJSON != "" {
		var meta map[string]interface{}
		if err := json.Unmarshal([]byte(c.MetaJSON), &meta); err == nil {
			for k, v := range meta {
				if isReservedFrontMatterKey(k) {
					continue
				}
				fm[k] = v
			}
		}
		// Malformed JSON is silently ignored — build continues with base fm.
	}

	// Body — read the markdown body from the block file on disk.
	body := resolveBlockContent(c, contentBase)

	// Convert GoEngine-style paid markers to Hugo shortcodes so they
	// survive Goldmark rendering without requiring unsafe mode.
	body = convertPaidMarkers(body)

	return writeFrontMatter(filepath.Join(contentDir, "index.md"), fm, body)
}

// convertPaidMarkers replaces HTML comment paid markers with Hugo shortcodes.
//
//	<!-- paid -->  →  {{< paid >}}
//	<!-- /paid --> →  {{< /paid >}}
//
// Also handles the long form (<!-- paid-content-start/end -->).
// Hugo shortcodes survive Goldmark rendering without unsafe mode.
var (
	paidOpenRE  = regexp.MustCompile(`(?i)<!--\s*(?:paid-content-start|paid)\s*-->`)
	paidCloseRE = regexp.MustCompile(`(?i)<!--\s*(?:paid-content-end|/paid)\s*-->`)
)

func convertPaidMarkers(body string) string {
	// Replace HTML comment markers with custom elements that Goldmark passes
	// through to the final HTML when unsafe:true is set. No shortcode needed.
	// postProcessPaidContent then detects these elements and splits the page
	// into blurred (public/) and full (protected/full/) versions.
	body = paidOpenRE.ReplaceAllString(body, "\n<cms-paid-start></cms-paid-start>\n")
	body = paidCloseRE.ReplaceAllString(body, "\n<cms-paid-end></cms-paid-end>\n")
	return body
}

// isReservedFrontMatterKey returns true for keys the CMS controls and that
// MetaJSON / theme-supplied front matter must NOT override. Keeping this
// list tight: only fields whose semantics the build pipeline actively
// depends on are reserved.
//
// Synced with docs/theme-fallback-architecture.md §4.5.
func isReservedFrontMatterKey(k string) bool {
	switch k {
	case "title", "slug", "type", "draft",
		"date", "publishDate", "lastmod",
		"layout",
		"categories", "tags",
		"aliases", "url",
		"paid", "access_policy", "required_tier",
		"author":
		return true
	}
	return false
}

// ---------------------------------------------------------------------------
// File helpers
// ---------------------------------------------------------------------------

func writeFrontMatter(path string, fm map[string]interface{}, body string) error {
	data, err := yaml.Marshal(fm)
	if err != nil {
		return err
	}
	content := "---\n" + string(data) + "---\n"
	if body != "" {
		content += "\n" + body + "\n"
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

func writeJSON(path string, v interface{}) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func safeStr(tc *render.TenantBuildConfig, fn func(*render.TenantBuildConfig) string) string {
	if tc == nil {
		return ""
	}
	return fn(tc)
}

// ─────────────────────────────────────────────────────────────────────────────
// Multi-language helpers
// ─────────────────────────────────────────────────────────────────────────────

// resolveSiteLanguages parses tc.Settings.localization to determine the
// active language set, default language, and per-language URL prefix.
// Falls back to a single-language config based on tc.Language when
// localization is disabled or absent.
func resolveSiteLanguages(tc *render.TenantBuildConfig, primaryLang string) (
	siteLangs []string, defaultLang string, langPrefix func(string) string,
) {
	defaultLang = primaryLang
	if defaultLang == "" {
		defaultLang = "zh"
	}
	siteLangs = []string{defaultLang}
	homeSlugs := map[string]string{}

	if tc != nil && strings.TrimSpace(tc.Settings) != "" {
		var settings struct {
			Localization struct {
				Enabled            bool              `json:"enabled"`
				SupportedLanguages []string          `json:"supported_languages"`
				DefaultLanguage    string            `json:"default_language"`
				HomeSlugs          map[string]string `json:"home_slugs"`
			} `json:"localization"`
		}
		if err := json.Unmarshal([]byte(tc.Settings), &settings); err == nil {
			loc := settings.Localization
			if loc.Enabled && len(loc.SupportedLanguages) > 0 {
				seen := map[string]bool{}
				out := []string{}
				for _, l := range loc.SupportedLanguages {
					l = strings.ToLower(strings.TrimSpace(l))
					if l == "" || seen[l] {
						continue
					}
					seen[l] = true
					out = append(out, l)
				}
				if len(out) > 0 {
					siteLangs = out
				}
				if loc.DefaultLanguage != "" {
					defaultLang = strings.ToLower(strings.TrimSpace(loc.DefaultLanguage))
				}
				if loc.HomeSlugs != nil {
					for k, v := range loc.HomeSlugs {
						homeSlugs[strings.ToLower(strings.TrimSpace(k))] =
							strings.Trim(strings.TrimSpace(v), "/")
					}
				}
			}
		}
	}

	// Ensure defaultLang is in siteLangs.
	{
		found := false
		for _, l := range siteLangs {
			if l == defaultLang {
				found = true
				break
			}
		}
		if !found && len(siteLangs) > 0 {
			defaultLang = siteLangs[0]
		}
	}

	// Build a langPrefix resolver from homeSlugs.
	//
	// Strategy: default lang gets "" prefix (mounted at site root).
	// Other langs get "/<slug>" where slug comes from home_slugs[lang]
	// or, as fallback, the language code itself (e.g. /en).
	langPrefix = func(l string) string {
		if l == defaultLang {
			return ""
		}
		if slug, ok := homeSlugs[l]; ok && slug != "" {
			return "/" + slug
		}
		return "/" + l
	}
	return siteLangs, defaultLang, langPrefix
}

// menusToHugo converts our internal MenuItem slice into the shape Hugo
// expects under config.menus.<name>: list of maps with name/url/weight
// and optional params.
func menusToHugo(perLang map[string][]MenuItem) map[string]interface{} {
	out := map[string]interface{}{}
	for menuName, items := range perLang {
		hugoItems := make([]map[string]interface{}, 0, len(items))
		for _, it := range items {
			m := map[string]interface{}{
				"name": it.Name,
				"url":  it.URL,
			}
			if it.Weight != 0 {
				m["weight"] = it.Weight
			}
			if len(it.Params) > 0 {
				m["params"] = it.Params
			}
			hugoItems = append(hugoItems, m)
		}
		out[menuName] = hugoItems
	}
	return out
}

// languageDisplayName returns the native-name display string Hugo expects
// in [languages.<lang>.languageName]. Falls back to the language code.
func languageDisplayName(lang string) string {
	switch lang {
	case "zh", "zh-CN", "zh-Hans":
		return "中文"
	case "zh-TW", "zh-Hant":
		return "繁體中文"
	case "en":
		return "English"
	case "ja":
		return "日本語"
	case "ko":
		return "한국어"
	case "es":
		return "Español"
	case "fr":
		return "Français"
	case "de":
		return "Deutsch"
	case "ru":
		return "Русский"
	}
	return lang
}
