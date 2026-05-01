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
	ID   uint
	Name string
	Slug string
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
	if err := writeHugoConfig(wd, tc); err != nil {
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

	return nil
}

// ---------------------------------------------------------------------------
// Hugo config.yaml
// ---------------------------------------------------------------------------

func writeHugoConfig(wd string, tc *render.TenantBuildConfig) error {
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
		"author": map[string]interface{}{
			"name":        siteAuthorName,
			"description": safeStr(tc, func(t *render.TenantBuildConfig) string { return t.Description }),
		},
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
	// defaultContentLanguage / disableKinds: []
	//   Still omitted — both cause nil pointer panics in older Hugo.

	// baseURL: use the tenant's resolved SiteURL when available, else "/".
	baseURL := safeStr(tc, func(t *render.TenantBuildConfig) string { return t.SiteURL })
	if baseURL == "" {
		baseURL = "/"
	}

	cfg := map[string]interface{}{
		"baseURL": baseURL,
		"title":   title,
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
	// Hugo leaf bundle: content/<slug>/index.md
	contentDir := filepath.Join(wd, "content", filepath.FromSlash(slug))
	if err := os.MkdirAll(contentDir, 0o755); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}

	// Build front matter.
	fm := map[string]interface{}{
		"title": c.Title,
		"slug":  slug,
		"type":  c.Type,
		"draft": c.Status != "published",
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
	// author must be an object, not a string.
	// Hugo themes access it as $author.name / $author.avatar.
	// Passing a plain string causes "can't evaluate field name in type string".
	if c.AuthorName != "" {
		authorObj := map[string]interface{}{"name": c.AuthorName}
		if c.AuthorAvatar != "" {
			authorObj["avatar"] = c.AuthorAvatar
		}
		fm["author"] = authorObj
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

	// Body — read the markdown body from the block file on disk.
	body := resolveBlockContent(c, contentBase)

	return writeFrontMatter(filepath.Join(contentDir, "index.md"), fm, body)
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
