package render

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	stdhtml "html"
	htmltemplate "html/template"
	"io"
	"io/fs"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"cms/internal/block"
	"cms/internal/template"
	"cms/pkg/blur"
	"cms/pkg/manifest"
	"cms/pkg/tenantfs"

	"github.com/google/uuid"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	gmhtml "github.com/yuin/goldmark/renderer/html"
	"gorm.io/gorm"
)

// ---------------------------------------------------------------------------
// Config & record types
// ---------------------------------------------------------------------------

// SSGConfig holds all configuration needed by the SSG builder.
type SSGConfig struct {
	EngineType  string // "go" (only Go html/template supported)
	ThemesDir   string
	ActiveTheme string
	OutputDir   string
	BaseURL     string
	PlatformURL  string // platform frontend URL, e.g. "https://app.example.com"
	CookieDomain string // cookie Domain attribute, e.g. ".example.com" or "" for custom domains
	ContentDir  string
	PerPage     int
	TenantID    uint64            // 0 = global build, >0 = per-tenant build
	TenantSlug  string            // e.g. "alice" → output to public/@alice/
	TenantFS    *tenantfs.Manager // per-tenant filesystem manager (nil = legacy mode)
	// TenantCfg is pre-loaded by the caller (Executor / BuildScheduler).
	// When set, SSGBuilder.Build() skips the DB query for tenant configuration.
	// When nil and TenantID > 0, Build() falls back to loading from DB.
	TenantCfg *TenantBuildConfig
	// PreFetched carries all content+taxonomy data pre-loaded by the server.
	// When set, Build() skips all DB queries for content metadata, categories,
	// tags, reactions and tier levels.  The builder only reads block files from
	// disk to get the actual Markdown content.
	PreFetched *PreFetchedData
}

// PreFetchedData holds all site data pre-loaded by the API server.
// Populated from mq.BuildPayload by the build executor before calling Build().
type PreFetchedData struct {
	Contents   []ContentRecord
	Categories []template.CategoryContext
	Tags       []template.TagContext
	// TierLevels maps tier slug → tier_level for paid-content gating.
	TierLevels map[string]uint
}

// TenantBuildConfig holds tenant-specific overrides loaded from the tenants table.
type TenantBuildConfig struct {
	TenantID    uint64
	Slug        string
	Name        string
	Tagline     string
	Description string
	LogoURL     string
	FaviconURL  string
	CoverURL    string
	AccentColor string
	Language    string
	PerPage     int
	ThemeMode   string
	ThemeEngine string
	ThemeName   string
	ThemeID     *uint64
	ThemeParams string // JSON: per-tenant theme parameter overrides
	CustomCSS   string
	Settings    string // JSON
}

// ContentRecord is the denormalised row fetched from the database for each
// published piece of content.
type ContentRecord struct {
	ID            uint64
	Title         string
	Slug          string
	Type          string
	Excerpt       string
	CoverImage    string
	AuthorID      uint64
	AuthorName    string
	AuthorAvatar  string
	Status        string
	Visibility    string
	RequiredTier  string
	Language      string
	Version       int
	PublishedAt   *time.Time
	UpdatedAt     time.Time
	BlockFilePath string
	Categories    []template.CategoryContext
	Tags          []template.TagContext
	Reactions     template.ReactionCounts
	CommentCount  int
}

// BuildResult summarises the outcome of a build run.
type BuildResult struct {
	BuildID    string        `json:"build_id"`
	PagesBuilt int           `json:"pages_built"`
	Duration   time.Duration `json:"duration"`
	OutputDir  string        `json:"output_dir"`
	Errors     []string      `json:"errors,omitempty"`
}

// ---------------------------------------------------------------------------
// SSGBuilder
// ---------------------------------------------------------------------------

// SSGBuilder drives the full static-site generation pipeline.
type SSGBuilder struct {
	db              *gorm.DB
	engine          template.Engine
	themeManager    *template.ThemeManager
	outputDir       string
	baseURL         string
	platformURL     string // platform frontend base URL for auth links
	cookieDomain    string // cookie Domain attr for cross-subdomain auth (e.g. ".example.com")
	contentDir      string
	perPage         int
	tenantID        uint64
	tenantSlug      string
	tenantCfg       *TenantBuildConfig    // nil for main site
	activeThemeCfg  *template.ThemeConfig // loaded in Build(), used for param defaults
	themeData       map[string]interface{} // loaded from theme data/ dir; → .Site.Data
	md              goldmark.Markdown
	tenantFS        *tenantfs.Manager
	manifestBuilder *manifest.Builder
	preFetched      *PreFetchedData // nil = query DB; non-nil = use pre-fetched data
}

// NewSSGBuilder creates a ready-to-use builder. Goldmark is configured with
// GFM tables, strikethrough, autolinks, task lists, footnotes and safe HTML.
func NewSSGBuilder(db *gorm.DB, cfg *SSGConfig) *SSGBuilder {
	if cfg.PerPage <= 0 {
		cfg.PerPage = 20
	}

	md := goldmark.New(
		goldmark.WithExtensions(
			extension.GFM,      // tables, strikethrough, autolinks, task lists
			extension.Footnote, // footnotes
		),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(),
		),
		goldmark.WithRendererOptions(
			gmhtml.WithUnsafe(), // allow raw HTML in markdown
		),
	)

	tm := template.NewThemeManager(cfg.ThemesDir, cfg.ActiveTheme)

	return &SSGBuilder{
		db:           db,
		themeManager: tm,
		outputDir:    cfg.OutputDir,
		baseURL:      strings.TrimRight(cfg.BaseURL, "/"),
		platformURL:  strings.TrimRight(cfg.PlatformURL, "/"),
		cookieDomain: cfg.CookieDomain,
		contentDir:   cfg.ContentDir,
		perPage:      cfg.PerPage,
		tenantID:     cfg.TenantID,
		tenantSlug:   cfg.TenantSlug,
		tenantCfg:    cfg.TenantCfg,   // pre-loaded by caller; nil = load in Build()
		preFetched:   cfg.PreFetched,  // nil = query DB for content/taxa/tiers
		md:           md,
		tenantFS:     cfg.TenantFS,
	}
}

// Build is the main entry point for a static build.
func (b *SSGBuilder) Build(req BuildRequest) (*BuildResult, error) {
	start := time.Now()
	buildID := uuid.New().String()

	// Use request-level tenant_id if set (overrides config-level)
	tenantID := b.tenantID
	if req.TenantID > 0 {
		tenantID = req.TenantID
	}

	result := &BuildResult{
		BuildID:   buildID,
		OutputDir: b.outputDir,
	}

	// 0. Resolve tenant config for a per-tenant build.
	//
	// Preferred path: caller (Executor / BuildScheduler) pre-loads config and
	// passes it via SSGConfig.TenantCfg — no DB query needed here.
	//
	// Fallback path: if TenantCfg was not provided (e.g. direct HTTP trigger
	// without pre-loading), load from DB now.
	if tenantID > 0 {
		if b.tenantCfg == nil {
			tcfg, err := LoadTenantBuildConfig(b.db, tenantID)
			if err != nil {
				return nil, fmt.Errorf("load tenant config: %w", err)
			}
			b.tenantCfg = tcfg
		}
		tcfg := b.tenantCfg
		b.tenantID = tenantID
		b.tenantSlug = tcfg.Slug

		// Adjust output dir and base URL to be tenant-scoped.
		// The caller sets outputDir to the build workspace root and baseURL to
		// the site's root URL (e.g. "https://example.com" or "").
		// SSGBuilder appends the tenant path so all generated URLs/paths are correct.
		b.outputDir = filepath.Join(b.outputDir, "@"+tcfg.Slug)
		b.baseURL = strings.TrimRight(b.baseURL, "/") + "/@" + tcfg.Slug

		// Override theme from tenant config
		themeName := tcfg.ThemeName
		if themeName == "" {
			themeName = "default"
		}
		// Use tenantFS to resolve theme dir: tenant's own copy if exists, else platform base
		if b.tenantFS != nil {
			themeDir := b.tenantFS.ThemeDir(tcfg.Slug, themeName)
			b.themeManager = template.NewThemeManager(filepath.Dir(themeDir), themeName)
		} else if themeName != "default" {
			b.themeManager = template.NewThemeManager(
				b.themeManager.GetThemesDir(),
				themeName,
			)
		}

		// Override per_page
		if tcfg.PerPage > 0 {
			b.perPage = tcfg.PerPage
		}
	}

	// 1. Load theme
	themeCfg, err := b.themeManager.GetActiveTheme()
	if err != nil {
		return nil, fmt.Errorf("load theme: %w", err)
	}

	// 2. Initialise template engine (Go html/template based)
	engine, err := b.initEngine()
	if err != nil {
		return nil, fmt.Errorf("init engine: %w", err)
	}
	b.engine = engine
	b.activeThemeCfg = themeCfg

	// 3. Build SiteContext
	site, err := b.buildSiteContext()
	if err != nil {
		return nil, fmt.Errorf("build site context: %w", err)
	}

	// 4. Query content records (filtered by tenant_id)
	var contents []ContentRecord
	if req.FullRebuild || len(req.ContentIDs) == 0 {
		contents, err = b.queryAllPublished()
	} else {
		contents, err = b.queryByIDs(req.ContentIDs)
	}
	if err != nil {
		return nil, fmt.Errorf("query contents: %w", err)
	}

	// Ensure output dir
	if err := os.MkdirAll(b.outputDir, 0o755); err != nil {
		return nil, fmt.Errorf("create output dir: %w", err)
	}

	// Initialise manifest builder for tenant builds
	if b.tenantID > 0 {
		themeName := ""
		if b.tenantCfg != nil {
			themeName = b.tenantCfg.ThemeName
		}
		b.manifestBuilder = manifest.NewBuilder(b.tenantID, b.tenantSlug, buildID, themeName)
	}

	// 5. Build pages
	pagesBuilt := 0

	if err := b.buildSinglePages(site, contents); err != nil {
		result.Errors = append(result.Errors, "single pages: "+err.Error())
	} else {
		pagesBuilt += len(contents)
	}

	if err := b.buildListPages(site, contents); err != nil {
		result.Errors = append(result.Errors, "list pages: "+err.Error())
	} else {
		totalPages := int(math.Ceil(float64(len(contents)) / float64(b.perPage)))
		if totalPages == 0 {
			totalPages = 1
		}
		pagesBuilt += totalPages
	}

	// If tenant content defines explicit home pages (home / home-zh / home-en),
	// make root "/" deterministic by writing a language-aware index redirect.
	if err := b.writeHomeEntryRedirect(site, contents); err != nil {
		result.Errors = append(result.Errors, "home entry redirect: "+err.Error())
	}

	if err := b.buildTaxonomyPages(site, contents); err != nil {
		result.Errors = append(result.Errors, "taxonomy pages: "+err.Error())
	}

	if err := b.buildStaticPages(site); err != nil {
		result.Errors = append(result.Errors, "static pages: "+err.Error())
	}

	if err := b.copyStaticAssets(b.themeManager.GetThemePath(), b.outputDir); err != nil {
		result.Errors = append(result.Errors, "copy static: "+err.Error())
	}

	summaries := b.toPageSummaries(contents)

	if err := b.generateSitemap(site, summaries); err != nil {
		result.Errors = append(result.Errors, "sitemap: "+err.Error())
	}

	if err := b.generateRSSFeed(site, summaries); err != nil {
		result.Errors = append(result.Errors, "rss: "+err.Error())
	}

	// Write manifest.json for tenant builds
	if b.manifestBuilder != nil {
		if err := b.manifestBuilder.Write(b.outputDir); err != nil {
			result.Errors = append(result.Errors, "manifest: "+err.Error())
		}
	}

	result.PagesBuilt = pagesBuilt
	result.Duration = time.Since(start)
	return result, nil
}

// ---------------------------------------------------------------------------
// Template engine initialisation
// ---------------------------------------------------------------------------

// initEngine creates a Hugo-compatible GoEngine, loads the active theme, and
// registers any extra functions required by our themes.
//
// Tenant builds (tenantID > 0 and != 1) use the sandboxed variant which
// replaces safeHTML/safeCSS/safeJS with auto-escaping versions, preventing
// XSS from malicious tenant-uploaded templates.
func (b *SSGBuilder) initEngine() (template.Engine, error) {
	var eng *template.GoEngine
	if b.tenantID > 0 && b.tenantID != 1 {
		eng = template.NewSandboxedGoEngine()
	} else {
		eng = template.NewGoEngine()
	}

	// Register extra functions used by our themes that are not in GoEngine's
	// built-in set (or where the signature differs from Hugo's).
	eng.RegisterFunc("formatDate", func(t time.Time, layout string) string {
		return t.Format(layout)
	})
	eng.RegisterFunc("dateISO", func(t time.Time) string {
		return t.Format(time.RFC3339)
	})
	eng.RegisterFunc("joinTags", func(tags []template.TagContext) string {
		names := make([]string, len(tags))
		for i, tg := range tags {
			names[i] = tg.Name
		}
		return strings.Join(names, ", ")
	})
	eng.RegisterFunc("markdownify", func(s string) htmltemplate.HTML {
		return htmltemplate.HTML(s)
	})

	// Our themes call {{ truncate .Excerpt 120 }} — (string, int) order.
	// Hugo's built-in funcTruncate uses (int, string) order.
	// Override here so both our themes and Hugo imports work via this engine.
	// Real Hugo themes would use {{ truncate 120 .Excerpt }}; if we import
	// such themes we'd need to update their templates or keep both.
	eng.RegisterFunc("truncate", func(s string, n int) string {
		runes := []rune(s)
		if len(runes) <= n {
			return s
		}
		if n <= 3 {
			return string(runes[:n])
		}
		return string(runes[:n-3]) + "..."
	})

	// Give the engine the site base URL so {{ absURL "css/main.css" }} produces
	// fully-qualified URLs (e.g. "https://alice.example.com/css/main.css").
	if b.baseURL != "" {
		eng.SetBaseURL(b.baseURL)
	}

	// Load the theme — this parses partials + baseof.html into the shared base
	// set and stores all other layout files as raw sources for per-render cloning.
	// It also loads data/ and i18n/ directories for .Site.Data and T/i18n functions.
	themePath := b.themeManager.GetThemePath()
	if err := eng.LoadTheme(themePath); err != nil {
		return nil, fmt.Errorf("load theme: %w", err)
	}

	// Expose theme data directory as .Site.Data (Hugo-compatible).
	// We stash it on the builder so buildSiteContext can include it.
	b.themeData = eng.GetSiteData()

	return eng, nil
}

// ---------------------------------------------------------------------------
// Site context
// ---------------------------------------------------------------------------

// LoadTenantBuildConfig fetches the full tenant build configuration from the
// database, joining tenants with tenant_theme_config.
//
// This is a package-level function so that callers (Executor, BuildScheduler)
// can pre-load the config and pass it via SSGConfig.TenantCfg, keeping
// SSGBuilder.Build() free of tenant-config DB queries.
func LoadTenantBuildConfig(db *gorm.DB, tenantID uint64) (*TenantBuildConfig, error) {
	var cfg TenantBuildConfig
	err := db.Raw(`
		SELECT
		    t.id          AS tenant_id,
		    t.slug,
		    t.name,
		    COALESCE(t.tagline,     '')     AS tagline,
		    COALESCE(t.description, '')     AS description,
		    COALESCE(t.logo_url,    '')     AS logo_url,
		    COALESCE(t.favicon_url, '')     AS favicon_url,
		    COALESCE(t.cover_url,   '')     AS cover_url,
		    t.accent_color,
		    t.language,
		    t.per_page,
		    COALESCE(tc.theme_mode,   'platform') AS theme_mode,
		    COALESCE(tc.theme_engine, 'go')        AS theme_engine,
		    COALESCE(tc.theme_name,   'default')   AS theme_name,
		    tc.theme_id,
		    COALESCE(tc.theme_params, '')          AS theme_params,
		    COALESCE(tc.custom_css,   '')          AS custom_css,
		    COALESCE(t.settings,      '{}')        AS settings
		FROM tenants t
		LEFT JOIN tenant_theme_config tc ON tc.tenant_id = t.id
		WHERE t.id = ? AND t.deleted_at IS NULL
	`, tenantID).Scan(&cfg).Error
	if err != nil {
		return nil, err
	}
	if cfg.TenantID == 0 {
		return nil, fmt.Errorf("tenant %d not found", tenantID)
	}
	return &cfg, nil
}

// mergeThemeParams merges theme.yaml default params with per-tenant DB overrides.
// Priority: tenant DB overrides > theme.yaml defaults.
func (b *SSGBuilder) mergeThemeParams() map[string]interface{} {
	merged := make(map[string]interface{})
	// Base layer: theme.yaml [params] section
	if b.activeThemeCfg != nil {
		for k, v := range b.activeThemeCfg.Params {
			merged[k] = v
		}
	}
	// Override layer: per-tenant JSON stored in tenant_theme_config.theme_params
	if b.tenantCfg != nil && b.tenantCfg.ThemeParams != "" && b.tenantCfg.ThemeParams != "{}" {
		var overrides map[string]interface{}
		if err := json.Unmarshal([]byte(b.tenantCfg.ThemeParams), &overrides); err == nil {
			for k, v := range overrides {
				merged[k] = v
			}
		} else {
			log.Printf("[ssg] warn: failed to parse tenant theme_params JSON: %v", err)
		}
	}
	return merged
}

func (b *SSGBuilder) buildSiteContext() (*template.SiteContext, error) {
	site := &template.SiteContext{
		BaseURL:   b.baseURL,
		BuildTime: time.Now(),
		Params:    b.mergeThemeParams(),
		Menus:     make(map[string][]template.MenuItem),
	}

	// Platform auth URLs — templates use these to build login/register/subscribe links.
	//
	// For tenant builds (subdomain or custom domain), the cms-router serves /login
	// and /register inline on the same domain, so we use relative paths. This means
	// the login form works on alice.example.com AND alice-blog.com without redirecting
	// visitors away to the platform.
	//
	// SubscribeURL still points to the platform (absolute) because membership/billing
	// lives there and cannot be served inline.
	if b.tenantSlug != "" {
		site.TenantSlug = b.tenantSlug
		site.LoginURL = "/login"
		site.RegisterURL = "/register"
		site.CookieDomain = b.cookieDomain // ".example.com" for subdomains, "" for custom domains
	}
	if b.platformURL != "" {
		site.PlatformURL = b.platformURL
		// For non-tenant (global) builds keep absolute URLs pointing to the platform.
		if b.tenantSlug == "" {
			site.LoginURL = b.platformURL + "/login"
			site.RegisterURL = b.platformURL + "/register"
		}
		if b.tenantSlug != "" {
			site.SubscribeURL = b.platformURL + "/u/" + b.tenantSlug + "/membership"
		}
	}

	// Per-tenant build: load from tenant record
	if b.tenantCfg != nil {
		tcfg := b.tenantCfg
		site.Title = tcfg.Name
		site.Tagline = tcfg.Tagline
		site.Description = tcfg.Description
		site.Logo = tcfg.LogoURL
		site.Favicon = tcfg.FaviconURL
		site.Cover = tcfg.CoverURL
		site.AccentColor = tcfg.AccentColor
		site.Language = tcfg.Language
		if site.Language == "" {
			site.Language = "zh"
		}

		// Parse navigation from tenant settings JSON
		b.loadTenantNavigation(site, tcfg.Settings)
	} else if b.db != nil {
		// Global build (no tenantCfg): load site metadata from site_configs table.
		// Skipped when db is nil (pre-fetched / test mode).
		type siteKV struct {
			Key   string `gorm:"column:config_key"`
			Value string `gorm:"column:config_value"`
		}
		var kvs []siteKV
		b.db.Raw("SELECT config_key, config_value FROM site_configs WHERE config_key IN ('site_title','site_description','language')").Scan(&kvs)
		for _, kv := range kvs {
			switch kv.Key {
			case "site_title":
				site.Title = kv.Value
			case "site_description":
				site.Description = kv.Value
			case "language":
				site.Language = kv.Value
			}
		}
		if site.Title == "" {
			site.Title = "My Site"
		}
		if site.Language == "" {
			site.Language = "en"
		}
	} else {
		// Pre-fetched / no-DB mode without tenantCfg: use safe defaults.
		if site.Title == "" {
			site.Title = "My Site"
		}
		if site.Language == "" {
			site.Language = "en"
		}
	}

	// Populate .Site.Data from theme data/ directory (Hugo-compatible).
	if len(b.themeData) > 0 {
		site.Data = b.themeData
	}

	// Load categories and tags — use pre-fetched data when available.
	if b.preFetched != nil {
		site.Categories = b.preFetched.Categories
		site.Tags = b.preFetched.Tags
	} else if b.db != nil {
		catQuery := `
			SELECT c.id, c.name, c.slug, c.parent_id,
			       COUNT(cc.content_id) AS count
			FROM categories c
			LEFT JOIN content_categories cc ON cc.category_id = c.id`
		if b.tenantID > 0 {
			b.db.Raw(catQuery+" WHERE c.tenant_id = ? GROUP BY c.id ORDER BY c.name", b.tenantID).
				Scan(&site.Categories)
		} else {
			b.db.Raw(catQuery + " GROUP BY c.id ORDER BY c.name").Scan(&site.Categories)
		}

		tagQuery := `
			SELECT t.id, t.name, t.slug,
			       COUNT(ct.content_id) AS count
			FROM tags t
			LEFT JOIN content_tags ct ON ct.tag_id = t.id`
		if b.tenantID > 0 {
			b.db.Raw(tagQuery+" WHERE t.tenant_id = ? GROUP BY t.id ORDER BY t.name", b.tenantID).
				Scan(&site.Tags)
		} else {
			b.db.Raw(tagQuery + " GROUP BY t.id ORDER BY t.name").Scan(&site.Tags)
		}
	}

	return site, nil
}

// resolveLayout returns the first layout name from candidates that exists in
// the given engine.  This implements Hugo's template lookup order cascade.
// Falls back to the last candidate if none exist (callers guarantee at least
// one candidate is always present in a valid theme).
func resolveLayout(eng template.Engine, candidates ...string) string {
	for _, c := range candidates {
		if eng.HasTemplate(c) {
			return c
		}
	}
	if len(candidates) > 0 {
		return candidates[len(candidates)-1] // fallback: last in list
	}
	return "_default/single.html"
}

// loadTenantNavigation parses the navigation array from tenant settings JSON.
func (b *SSGBuilder) loadTenantNavigation(site *template.SiteContext, settingsJSON string) {
	if settingsJSON == "" || settingsJSON == "{}" {
		return
	}
	var settings struct {
		Navigation []struct {
			Label string `json:"label"`
			URL   string `json:"url"`
		} `json:"navigation"`
	}
	if err := json.Unmarshal([]byte(settingsJSON), &settings); err != nil {
		log.Printf("[ssg] warn: failed to parse tenant settings: %v", err)
		return
	}
	main := make([]template.MenuItem, 0, len(settings.Navigation))
	for i, nav := range settings.Navigation {
		main = append(main, template.MenuItem{
			Name:   nav.Label,
			URL:    nav.URL,
			Weight: i + 1,
		})
	}
	if len(main) > 0 {
		site.Menus["main"] = main
	}
}

// ---------------------------------------------------------------------------
// Content queries
// ---------------------------------------------------------------------------

func (b *SSGBuilder) queryAllPublished() ([]ContentRecord, error) {
	// Fast path: use pre-fetched data when available (builder DB-independence).
	if b.preFetched != nil {
		return b.preFetched.Contents, nil
	}
	where := "c.status = 'published'"
	var args []interface{}
	if b.tenantID > 0 {
		where += " AND c.tenant_id = ?"
		args = append(args, b.tenantID)
	}
	return b.queryContents(where, args)
}

func (b *SSGBuilder) queryByIDs(ids []uint64) ([]ContentRecord, error) {
	// Fast path: filter pre-fetched contents by requested IDs.
	if b.preFetched != nil {
		idSet := make(map[uint64]struct{}, len(ids))
		for _, id := range ids {
			idSet[id] = struct{}{}
		}
		out := make([]ContentRecord, 0, len(ids))
		for _, c := range b.preFetched.Contents {
			if _, ok := idSet[c.ID]; ok {
				out = append(out, c)
			}
		}
		return out, nil
	}
	where := "c.id IN ?"
	args := []interface{}{ids}
	if b.tenantID > 0 {
		where += " AND c.tenant_id = ?"
		args = append(args, b.tenantID)
	}
	return b.queryContents(where, args)
}

func (b *SSGBuilder) queryContents(where string, args []interface{}) ([]ContentRecord, error) {
	type row struct {
		ID            uint64     `gorm:"column:id"`
		Title         string     `gorm:"column:title"`
		Slug          string     `gorm:"column:slug"`
		Type          string     `gorm:"column:type"`
		Excerpt       string     `gorm:"column:excerpt"`
		CoverImage    string     `gorm:"column:cover_image"`
		AuthorID      uint64     `gorm:"column:author_id"`
		AuthorName    string     `gorm:"column:author_name"`
		AuthorAvatar  string     `gorm:"column:avatar_url"`
		Status        string     `gorm:"column:status"`
		Visibility    string     `gorm:"column:visibility"`
		RequiredTier  string     `gorm:"column:required_tier"`
		Language      string     `gorm:"column:language"`
		Version       int        `gorm:"column:version"`
		PublishedAt   *time.Time `gorm:"column:published_at"`
		UpdatedAt     time.Time  `gorm:"column:updated_at"`
		BlockFilePath string     `gorm:"column:block_file_path"`
	}

	query := `
		SELECT c.id, c.title, c.slug, c.type, c.excerpt,
		       c.cover_image_url AS cover_image,
		       c.author_id, u.display_name AS author_name, u.avatar_url,
		       c.status, c.visibility,
		       COALESCE(
		         NULLIF(JSON_UNQUOTE(JSON_EXTRACT(c.access_policy, '$.required_tier')), 'null'),
		         NULLIF(JSON_UNQUOTE(JSON_EXTRACT(c.pricing_rule, '$.required_tier')), 'null'),
		         ''
		       ) AS required_tier,
		       c.language, c.version, c.published_at, c.updated_at, c.block_file_path
		FROM contents c
		LEFT JOIN users u ON u.id = c.author_id
		WHERE ` + where + `
		ORDER BY c.published_at DESC`

	var rows []row
	tx := b.db.Raw(query, args...)
	if err := tx.Scan(&rows).Error; err != nil {
		return nil, err
	}

	records := make([]ContentRecord, 0, len(rows))
	for _, r := range rows {
		cr := ContentRecord{
			ID:            r.ID,
			Title:         r.Title,
			Slug:          r.Slug,
			Type:          r.Type,
			Excerpt:       r.Excerpt,
			CoverImage:    r.CoverImage,
			AuthorID:      r.AuthorID,
			AuthorName:    r.AuthorName,
			AuthorAvatar:  r.AuthorAvatar,
			Status:        r.Status,
			Visibility:    r.Visibility,
			RequiredTier:  r.RequiredTier,
			Language:      r.Language,
			Version:       r.Version,
			PublishedAt:   r.PublishedAt,
			UpdatedAt:     r.UpdatedAt,
			BlockFilePath: r.BlockFilePath,
		}

		// Categories
		b.db.Raw(`
			SELECT cat.id, cat.name, cat.slug, cat.parent_id
			FROM categories cat
			JOIN content_categories cc ON cc.category_id = cat.id
			WHERE cc.content_id = ?`, r.ID).Scan(&cr.Categories)

		// Tags
		b.db.Raw(`
			SELECT t.id, t.name, t.slug
			FROM tags t
			JOIN content_tags ct ON ct.tag_id = t.id
			WHERE ct.content_id = ?`, r.ID).Scan(&cr.Tags)

		// Reactions
		b.db.Raw(`
			SELECT
				COALESCE(SUM(CASE WHEN type='like' THEN 1 ELSE 0 END),0) AS 'like',
				COALESCE(SUM(CASE WHEN type='dislike' THEN 1 ELSE 0 END),0) AS dislike
			FROM reactions WHERE content_id = ?`, r.ID).Scan(&cr.Reactions)

		// Comment count
		b.db.Raw(`SELECT COUNT(*) FROM comments WHERE content_id = ? AND status = 'approved'`, r.ID).Scan(&cr.CommentCount)

		records = append(records, cr)
	}
	return records, nil
}

// ---------------------------------------------------------------------------
// Single pages
// ---------------------------------------------------------------------------

func (b *SSGBuilder) buildSinglePages(site *template.SiteContext, contents []ContentRecord) error {
	for i, c := range contents {
		// Skip Hugo branch bundles (_index.md / index.md used as section metadata).
		// They are never rendered as standalone pages — only list/home contexts use
		// their metadata (title, cover, etc.) which the DB-level site config already
		// provides.
		if isBranchBundle(c) {
			log.Printf("[ssg] skip branch bundle %q (type=%s)", c.Slug, c.Type)
			continue
		}
		if err := b.buildOneSinglePage(site, contents, i, c); err != nil {
			// Log but continue — one page failure must not halt the build.
			log.Printf("[ssg] warn: failed to build page %q (tenant %d): %v", c.Slug, b.tenantID, err)
		}
	}
	return nil
}

// buildOneSinglePage renders a single content page. Isolated with defer/recover
// so a template panic in one page cannot crash the build loop.
//
// For protected content (page-level visibility or block-level <!-- paid --> tags),
// it outputs two versions under protected/full/ and protected/blur/.
// Public content goes under public/.
func (b *SSGBuilder) buildOneSinglePage(site *template.SiteContext, contents []ContentRecord, i int, c ContentRecord) (retErr error) {
	defer func() {
		if r := recover(); r != nil {
			retErr = fmt.Errorf("PANIC rendering %q: %v", c.Slug, r)
		}
	}()

	rawMD, err := b.readContentFile(c)
	if err != nil {
		return fmt.Errorf("read content file: %w", err)
	}

	// Parse Hugo-style front matter (YAML/TOML/JSON).
	// The params map is merged into ctx.Params so templates can access
	// custom fields via .Params.myField.  The stripped body is used for
	// markdown rendering so front matter doesn't appear in the HTML output.
	fmParams, mdBody := parseFrontMatter(rawMD)
	rawMD = mdBody // use body-only for rendering

	// Fall back to front-matter fields when the DB record is missing them.
	// This covers content imported from Hugo sites where the title/description
	// was only in the markdown front matter and the importer left DB columns empty.
	if c.Title == "" {
		if v, ok := fmParams["title"]; ok {
			if s, ok := v.(string); ok && s != "" {
				c.Title = s
			}
		}
	}
	if c.Excerpt == "" {
		for _, key := range []string{"description", "summary", "excerpt"} {
			if v, ok := fmParams[key]; ok {
				if s, ok := v.(string); ok && s != "" {
					c.Excerpt = s
					break
				}
			}
		}
	}
	if c.CoverImage == "" {
		for _, key := range []string{"cover", "cover_image", "image", "featured_image"} {
			if v, ok := fmParams[key]; ok {
				if s, ok := v.(string); ok && s != "" {
					c.CoverImage = s
					break
				}
			}
		}
	}

	// Process shortcodes — pass site so theme shortcodes can access login/subscribe URLs.
	processed, _ := b.processShortcodes(rawMD, site)

	// Parse access tags to detect block-level paid sections
	parsed := block.ParseAccessTags(processed)
	hasPaidBlocks := false
	hasPaidOnceBlocks := false
	var tierSlugs []string
	for _, sec := range parsed.Sections {
		if sec.Access.Type == "paid" || sec.Access.Type == "paid_once" {
			hasPaidBlocks = true
		}
		if sec.Access.Type == "paid_once" {
			hasPaidOnceBlocks = true
		}
		if sec.Access.Tier != "" {
			tierSlugs = append(tierSlugs, sec.Access.Tier)
		}
	}

	// Resolve max tier_level from tier slugs.
	// Use pre-fetched tier map when available, else query DB.
	var maxTierLevel uint
	if len(tierSlugs) > 0 && b.tenantID > 0 {
		if b.preFetched != nil && b.preFetched.TierLevels != nil {
			for _, slug := range tierSlugs {
				if lvl, ok := b.preFetched.TierLevels[slug]; ok && lvl > maxTierLevel {
					maxTierLevel = lvl
				}
			}
		} else {
			var maxLevel uint
			b.db.Raw(`
				SELECT COALESCE(MAX(tier_level), 0) FROM visitor_plans
				WHERE tenant_id = ? AND slug IN ? AND status = 'active'
			`, b.tenantID, tierSlugs).Scan(&maxLevel)
			maxTierLevel = maxLevel
		}
	}

	// Determine if this page needs dual (blur/full) versions
	needsDual := hasPaidBlocks || isPageProtected(c.Visibility)

	// Render full HTML: all sections, including paid ones
	fullHTML := b.renderSectionsToHTML(parsed.Sections, false)

	publishedAt := time.Time{}
	if c.PublishedAt != nil {
		publishedAt = *c.PublishedAt
	}

	relPermalink := "/" + strings.Trim(c.Slug, "/") + "/"
	permalink := strings.TrimRight(b.baseURL, "/") + relPermalink

	ctx := &template.PageContext{
		Site:       site,
		Title:      c.Title,
		Slug:       c.Slug,
		Content:    htmltemplate.HTML(fullHTML),
		RawContent: rawMD,
		Excerpt:    c.Excerpt,
		CoverImage: c.CoverImage,
		Author: template.AuthorContext{
			ID:          uint(c.AuthorID),
			DisplayName: c.AuthorName,
			AvatarURL:   c.AuthorAvatar,
		},
		Type:          c.Type,
		PublishedAt:   publishedAt,
		UpdatedAt:     c.UpdatedAt,
		Categories:    c.Categories,
		Tags:          c.Tags,
		ReadTime:      estimateReadTime(rawMD),
		Reactions:     c.Reactions,
		CommentCount:  c.CommentCount,
		Visibility:    c.Visibility,
		RequiredTier:  c.RequiredTier,
		HasPaidBlocks: hasPaidBlocks,
		Language:      c.Language,
		Version:       c.Version,
		Params:        make(map[string]interface{}),
		// Hugo-compatible fields
		Permalink:    permalink,
		RelPermalink: relPermalink,
		Kind:         "page",
		IsPage:       true,
	}

	// Merge front-matter params into ctx.Params.
	// DB-level fields (title, slug, etc.) take precedence over front matter.
	for k, v := range fmParams {
		ctx.Params[k] = v
	}

	// Prev / next links
	if i > 0 {
		p := contents[i-1]
		pa := time.Time{}
		if p.PublishedAt != nil {
			pa = *p.PublishedAt
		}
		ctx.NextPost = &template.PageSummary{Title: p.Title, Slug: p.Slug, PublishedAt: pa}
	}
	if i < len(contents)-1 {
		n := contents[i+1]
		na := time.Time{}
		if n.PublishedAt != nil {
			na = *n.PublishedAt
		}
		ctx.PrevPost = &template.PageSummary{Title: n.Title, Slug: n.Slug, PublishedAt: na}
	}

	// Choose layout — Hugo template lookup order for single pages:
	//   layouts/{type}/single.html  →  layouts/_default/single.html
	layoutName := resolveLayout(b.engine,
		c.Type+"/single.html",
		"_default/single.html",
	)

	relPath := filepath.Join(c.Slug, "index.html")

	if !needsDual {
		// --- Public content: single version ---
		out, renderErr := b.engine.Render(layoutName, ctx)
		if renderErr != nil {
			return fmt.Errorf("render single %q: %w", c.Slug, renderErr)
		}
		outPath := filepath.Join(b.outputDir, "public", relPath)
		if b.manifestBuilder != nil {
			b.manifestBuilder.AddPublic(relPath, c.ID)
		} else {
			// Legacy mode (no manifest): write to flat outputDir
			outPath = filepath.Join(b.outputDir, relPath)
		}
		return writeFile(outPath, out)
	}

	// --- Protected content: dual versions ---

	// 1. Full version
	fullOut, err := b.engine.Render(layoutName, ctx)
	if err != nil {
		return fmt.Errorf("render full %q: %w", c.Slug, err)
	}
	fullPath := filepath.Join(b.outputDir, "protected", "full", relPath)
	if err := writeFile(fullPath, fullOut); err != nil {
		return err
	}

	// 2. Blur version — render sections with paid blocks obfuscated
	blurHTML := b.renderSectionsToHTML(parsed.Sections, true)
	blurCtx := *ctx // shallow copy
	blurCtx.Content = htmltemplate.HTML(blurHTML)
	blurCtx.HasBlurredContent = true

	blurOut, err := b.engine.Render(layoutName, &blurCtx)
	if err != nil {
		return fmt.Errorf("render blur %q: %w", c.Slug, err)
	}
	blurPath := filepath.Join(b.outputDir, "protected", "blur", relPath)
	if err := writeFile(blurPath, blurOut); err != nil {
		return err
	}

	// 3. Manifest entry
	if b.manifestBuilder != nil {
		b.manifestBuilder.AddProtected(relPath, c.ID, c.Visibility, c.RequiredTier, maxTierLevel, hasPaidBlocks, hasPaidOnceBlocks)
	}

	return nil
}

// isPageProtected returns true if the page-level visibility requires a subscription.
func isPageProtected(visibility string) bool {
	switch visibility {
	case "subscribed", "subscribers_only", "subscription_required", "tier_required":
		return true
	}
	return false
}

// renderSectionsToHTML renders parsed markdown sections to HTML.
// If blurPaid is true, paid sections are obfuscated via the blur package
// and a login/subscribe CTA overlay is injected below the blurred content.
func (b *SSGBuilder) renderSectionsToHTML(sections []block.ContentSection, blurPaid bool) string {
	blurCfg := blur.DefaultConfig()
	var buf strings.Builder
	for _, sec := range sections {
		html := b.renderMarkdown(sec.Content)
		isPaid := sec.Access.Type == "paid" || sec.Access.Type == "paid_once"
		if blurPaid && isPaid {
			cta := b.buildPaidCTA(sec.Access.Tier)
			html = `<div class="cms-paid-section cms-blurred">` +
				blur.HTML(html, blurCfg) +
				cta +
				`</div>`
		}
		buf.WriteString(html)
	}
	return buf.String()
}

// buildPaidCTA returns an HTML CTA overlay for a blurred paid section.
// loginURL is always relative (/login) so it works on any tenant domain.
// subscribeURL points to the platform membership page (absolute).
func (b *SSGBuilder) buildPaidCTA(tierSlug string) string {
	loginURL := "/login"
	subscribeURL := "/register"
	if b.platformURL != "" {
		if b.tenantSlug != "" {
			subscribeURL = b.platformURL + "/u/" + b.tenantSlug + "/membership"
		} else {
			subscribeURL = b.platformURL + "/register"
		}
	}
	tierLabel := "会员"
	if tierSlug != "" {
		tierLabel = tierSlug + " 会员"
	}
	return fmt.Sprintf(`<div class="cms-paid-gate">
  <div class="cms-paid-gate__icon">🔒</div>
  <p class="cms-paid-gate__msg">此内容仅对 <strong>%s</strong> 开放</p>
  <div class="cms-paid-gate__actions">
    <a href="%s" class="cms-btn cms-btn--primary">订阅解锁</a>
    <a href="%s" class="cms-btn cms-btn--secondary">已有账号？登录</a>
  </div>
</div>`, tierLabel, subscribeURL, loginURL)
}

// ---------------------------------------------------------------------------
// List pages (index with pagination)
// ---------------------------------------------------------------------------

func (b *SSGBuilder) buildListPages(site *template.SiteContext, contents []ContentRecord) error {
	// Sort by published_at desc (already sorted from query, but ensure)
	sort.Slice(contents, func(i, j int) bool {
		ti, tj := timeVal(contents[i].PublishedAt), timeVal(contents[j].PublishedAt)
		return ti.After(tj)
	})

	summaries := b.toPageSummaries(contents)
	totalPages := int(math.Ceil(float64(len(summaries)) / float64(b.perPage)))
	if totalPages == 0 {
		totalPages = 1
	}

	// Populate .Site.RegularPages / .Site.Pages for Hugo-compatible templates.
	site.RegularPages = summaries
	site.Pages = summaries

	// Prefer a dedicated homepage template over the generic list template.
	// Themes that define _default/index.html get a full hero+posts homepage;
	// themes without it fall back cleanly to _default/list.html.
	const homeTemplate = "_default/index.html"
	const listTemplate = "_default/list.html"

	homeRelPermalink := "/"
	homePermalink := strings.TrimRight(b.baseURL, "/") + "/"

	for page := 1; page <= totalPages; page++ {
		start := (page - 1) * b.perPage
		end := start + b.perPage
		if end > len(summaries) {
			end = len(summaries)
		}

		paginator := b.buildPaginator(page, totalPages, "")

		if page == 1 {
			// Homepage context — Kind = "home"
			homeCtx := &template.ListContext{
				Site:         site,
				Title:        site.Title,
				Excerpt:      site.Description,
				CoverImage:   site.Cover,
				Pages:        summaries[start:end],
				Paginator:    paginator,
				Kind:         "home",
				IsHome:       true,
				Permalink:    homePermalink,
				RelPermalink: homeRelPermalink,
			}

			// Homepage: render with dedicated index template (fallback to list).
			homeTmpl := listTemplate
			if b.engine.HasTemplate(homeTemplate) {
				homeTmpl = homeTemplate
			}
			homeOut, err := b.engine.Render(homeTmpl, homeCtx)
			if err != nil {
				return fmt.Errorf("render homepage: %w", err)
			}
			if err := writeFile(filepath.Join(b.outputDir, "index.html"), homeOut); err != nil {
				return err
			}

			// Always write a /list/ stable copy using the list template so
			// paginated browsing from /list/page/2/ etc. has a consistent root.
			listCtx := &template.ListContext{
				Site:         site,
				Title:        site.Title,
				Excerpt:      site.Description,
				CoverImage:   site.Cover,
				Pages:        summaries[start:end],
				Paginator:    paginator,
				Kind:         "section",
				IsSection:    true,
				Permalink:    strings.TrimRight(b.baseURL, "/") + "/list/",
				RelPermalink: "/list/",
			}
			listOut, err := b.engine.Render(listTemplate, listCtx)
			if err != nil {
				return fmt.Errorf("render list page 1: %w", err)
			}
			if err := writeFile(filepath.Join(b.outputDir, "list", "index.html"), listOut); err != nil {
				return err
			}
		} else {
			pagePermalink := fmt.Sprintf("/page/%d/", page)
			ctx := &template.ListContext{
				Site:         site,
				Title:        site.Title,
				Excerpt:      site.Description,
				CoverImage:   site.Cover,
				Pages:        summaries[start:end],
				Paginator:    paginator,
				Kind:         "section",
				IsSection:    true,
				Permalink:    strings.TrimRight(b.baseURL, "/") + pagePermalink,
				RelPermalink: pagePermalink,
			}
			out, err := b.engine.Render(listTemplate, ctx)
			if err != nil {
				return fmt.Errorf("render list page %d: %w", page, err)
			}
			outPath := filepath.Join(b.outputDir, "page", fmt.Sprintf("%d", page), "index.html")
			if err := writeFile(outPath, out); err != nil {
				return err
			}
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Taxonomy pages (categories, tags)
// ---------------------------------------------------------------------------

func (b *SSGBuilder) buildTaxonomyPages(site *template.SiteContext, contents []ContentRecord) error {
	// Group by category
	catMap := make(map[string][]ContentRecord)
	catMeta := make(map[string]template.CategoryContext)
	for _, c := range contents {
		if isBranchBundle(c) {
			continue
		}
		for _, cat := range c.Categories {
			catMap[cat.Slug] = append(catMap[cat.Slug], c)
			catMeta[cat.Slug] = cat
		}
	}

	for slug, items := range catMap {
		meta := catMeta[slug]
		summaries := b.toPageSummaries(items)
		totalPages := int(math.Ceil(float64(len(summaries)) / float64(b.perPage)))
		if totalPages == 0 {
			totalPages = 1
		}

		for page := 1; page <= totalPages; page++ {
			start := (page - 1) * b.perPage
			end := start + b.perPage
			if end > len(summaries) {
				end = len(summaries)
			}

			catRelPermalink := "/category/" + slug + "/"
			ctx := &template.ListContext{
				Site:         site,
				Title:        meta.Name,
				Excerpt:      site.Description,
				CoverImage:   site.Cover,
				Pages:        summaries[start:end],
				Paginator:    b.buildPaginator(page, totalPages, "category/"+slug),
				Term:         meta.Name,
				Taxonomy:     "category",
				Kind:         "term",
				IsSection:    true,
				RelPermalink: catRelPermalink,
				Permalink:    strings.TrimRight(b.baseURL, "/") + catRelPermalink,
			}

			layoutName := resolveLayout(b.engine,
				"taxonomy/category.html",
				"_default/list.html",
			)

			out, err := b.engine.Render(layoutName, ctx)
			if err != nil {
				return fmt.Errorf("render category %q page %d: %w", slug, page, err)
			}

			var outPath string
			if page == 1 {
				outPath = filepath.Join(b.outputDir, "category", slug, "index.html")
			} else {
				outPath = filepath.Join(b.outputDir, "category", slug, "page", fmt.Sprintf("%d", page), "index.html")
			}
			if err := writeFile(outPath, out); err != nil {
				return err
			}
		}
	}

	// Group by tag
	tagMap := make(map[string][]ContentRecord)
	tagMeta := make(map[string]template.TagContext)
	for _, c := range contents {
		if isBranchBundle(c) {
			continue
		}
		for _, tag := range c.Tags {
			tagMap[tag.Slug] = append(tagMap[tag.Slug], c)
			tagMeta[tag.Slug] = tag
		}
	}

	for slug, items := range tagMap {
		meta := tagMeta[slug]
		summaries := b.toPageSummaries(items)
		totalPages := int(math.Ceil(float64(len(summaries)) / float64(b.perPage)))
		if totalPages == 0 {
			totalPages = 1
		}

		for page := 1; page <= totalPages; page++ {
			start := (page - 1) * b.perPage
			end := start + b.perPage
			if end > len(summaries) {
				end = len(summaries)
			}

			tagRelPermalink := "/tag/" + slug + "/"
			ctx := &template.ListContext{
				Site:         site,
				Title:        meta.Name,
				Excerpt:      site.Description,
				CoverImage:   site.Cover,
				Pages:        summaries[start:end],
				Paginator:    b.buildPaginator(page, totalPages, "tag/"+slug),
				Term:         meta.Name,
				Taxonomy:     "tag",
				Kind:         "term",
				IsSection:    true,
				RelPermalink: tagRelPermalink,
				Permalink:    strings.TrimRight(b.baseURL, "/") + tagRelPermalink,
			}

			layoutName := resolveLayout(b.engine,
				"taxonomy/tag.html",
				"_default/list.html",
			)

			out, err := b.engine.Render(layoutName, ctx)
			if err != nil {
				return fmt.Errorf("render tag %q page %d: %w", slug, page, err)
			}

			var outPath string
			if page == 1 {
				outPath = filepath.Join(b.outputDir, "tag", slug, "index.html")
			} else {
				outPath = filepath.Join(b.outputDir, "tag", slug, "page", fmt.Sprintf("%d", page), "index.html")
			}
			if err := writeFile(outPath, out); err != nil {
				return err
			}
		}
	}

	return nil
}

// ---------------------------------------------------------------------------
// Static pages (about, etc.)  — placeholder for future expansion
// ---------------------------------------------------------------------------

func (b *SSGBuilder) buildStaticPages(site *template.SiteContext) error {
	// Static pages can be handled as content type == "page" in the single
	// pages pipeline. This hook exists for any future special-cased pages.
	return nil
}

func (b *SSGBuilder) writeHomeEntryRedirect(site *template.SiteContext, contents []ContentRecord) error {
	homeMap, defaultLang, autoDetect, err := b.resolveHomeEntry(site, contents)
	if err != nil {
		return err
	}
	if len(homeMap) == 0 {
		return nil
	}

	supported := make([]string, 0, len(homeMap))
	for lang := range homeMap {
		supported = append(supported, lang)
	}
	sort.Strings(supported)

	fallbackPath := homeMap[defaultLang]
	if fallbackPath == "" && len(supported) > 0 {
		fallbackPath = homeMap[supported[0]]
	}
	if fallbackPath == "" {
		return nil
	}

	homeMapJSON, _ := json.Marshal(homeMap)
	supportedJSON, _ := json.Marshal(supported)

	redirectHTML := fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta http-equiv="x-ua-compatible" content="ie=edge" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>%s</title>
  <meta http-equiv="refresh" content="0;url=%s" />
  <script>
    (function () {
      var homeMap = %s;
      var supported = %s;
      var defaultLang = %q;
      var autoDetect = %t;
      var fallback = %q;

      function normalizeLang(raw) {
        if (!raw) return "";
        raw = String(raw).toLowerCase().replace("_", "-").trim();
        if (!raw) return "";
        if (homeMap[raw]) return raw;
        var shortCode = raw.split("-")[0];
        if (homeMap[shortCode]) return shortCode;
        return "";
      }

      function getQueryLang() {
        try {
          var qs = new URLSearchParams(window.location.search || "");
          return normalizeLang(qs.get("lang"));
        } catch (e) {
          return "";
        }
      }

      function getCookieLang() {
        var match = document.cookie.match(/(?:^|;\s*)site_lang=([^;]+)/);
        return normalizeLang(match ? decodeURIComponent(match[1]) : "");
      }

      function getStorageLang() {
        try {
          return normalizeLang(window.localStorage.getItem("site_lang"));
        } catch (e) {
          return "";
        }
      }

      function getAcceptLang() {
        if (!autoDetect) return "";
        var langs = navigator.languages && navigator.languages.length
          ? navigator.languages
          : [navigator.language || ""];
        for (var i = 0; i < langs.length; i++) {
          var normalized = normalizeLang(langs[i]);
          if (normalized) return normalized;
        }
        return "";
      }

      var lang = getQueryLang();
      var fromQuery = !!lang;
      if (!lang) lang = getStorageLang() || getCookieLang();
      if (!lang) lang = getAcceptLang();
      if (!lang) lang = normalizeLang(defaultLang);
      if (!lang && supported.length) lang = supported[0];

      var target = homeMap[lang] || fallback;
      if (fromQuery && lang) {
        try { window.localStorage.setItem("site_lang", lang); } catch (e) {}
        document.cookie = "site_lang=" + encodeURIComponent(lang) + ";path=/;max-age=31536000";
      }

      if (target && target !== "/" && window.location.pathname !== target) {
        window.location.replace(target);
      }
    })();
  </script>
</head>
<body>
  <p>Redirecting to <a href="%s">%s</a> ...</p>
</body>
</html>
`, stdhtml.EscapeString(site.Title), fallbackPath, string(homeMapJSON), string(supportedJSON), defaultLang, autoDetect, fallbackPath, fallbackPath, fallbackPath)

	return writeFile(filepath.Join(b.outputDir, "index.html"), redirectHTML)
}

func (b *SSGBuilder) resolveHomeEntry(site *template.SiteContext, contents []ContentRecord) (map[string]string, string, bool, error) {
	slugSet := make(map[string]struct{}, len(contents))
	for _, c := range contents {
		slug := strings.TrimSpace(strings.ToLower(c.Slug))
		if slug != "" {
			slugSet[slug] = struct{}{}
		}
	}

	defaultLang := normalizeLangCode(site.Language)
	if defaultLang == "" {
		defaultLang = "zh"
	}

	if b.tenantCfg != nil && strings.TrimSpace(b.tenantCfg.Settings) != "" {
		type localization struct {
			Enabled            bool              `json:"enabled"`
			SupportedLanguages []string          `json:"supported_languages"`
			DefaultLanguage    string            `json:"default_language"`
			AutoDetect         bool              `json:"auto_detect"`
			HomeSlugs          map[string]string `json:"home_slugs"`
		}
		var settings struct {
			Localization localization `json:"localization"`
		}
		if err := json.Unmarshal([]byte(b.tenantCfg.Settings), &settings); err == nil {
			loc := settings.Localization
			if len(loc.SupportedLanguages) > 0 && len(loc.HomeSlugs) > 0 {
				homeMap := make(map[string]string)
				supported := make([]string, 0, len(loc.SupportedLanguages))
				seen := make(map[string]struct{}, len(loc.SupportedLanguages))
				for _, raw := range loc.SupportedLanguages {
					lang := normalizeLangCode(raw)
					if lang == "" {
						continue
					}
					if _, ok := seen[lang]; ok {
						continue
					}
					seen[lang] = struct{}{}
					supported = append(supported, lang)
				}
				if len(supported) > 0 {
					for _, lang := range supported {
						slug := strings.TrimSpace(strings.ToLower(loc.HomeSlugs[lang]))
						if slug == "" {
							return nil, "", false, fmt.Errorf("localization.home_slugs.%s is empty", lang)
						}
						if _, ok := slugSet[slug]; !ok {
							return nil, "", false, fmt.Errorf("localization.home_slugs.%s points to missing page: %s", lang, slug)
						}
						homeMap[lang] = "/" + slug + "/"
					}

					defaultLang = normalizeLangCode(loc.DefaultLanguage)
					if defaultLang == "" {
						defaultLang = supported[0]
					}
					if _, ok := homeMap[defaultLang]; !ok {
						return nil, "", false, fmt.Errorf("localization.default_language %q has no home slug mapping", defaultLang)
					}
					return homeMap, defaultLang, loc.AutoDetect, nil
				}
			}
		}
	}

	// No explicit localization settings configured.
	// Do NOT auto-detect "home" / "home-zh" / "home-en" slugs — these are too
	// common in imported content and would silently override the list-page
	// homepage without the creator intending it.  Multi-language home redirects
	// must be configured explicitly via the localization settings in the tenant
	// admin panel.
	return nil, "", false, nil
}

func normalizeLangCode(raw string) string {
	lang := strings.TrimSpace(strings.ToLower(raw))
	lang = strings.ReplaceAll(lang, "_", "-")
	return lang
}

// ---------------------------------------------------------------------------
// Static asset copy
// ---------------------------------------------------------------------------

func (b *SSGBuilder) copyStaticAssets(themePath, outputDir string) error {
	srcDir := filepath.Join(themePath, "static")
	dstDir := filepath.Join(outputDir, "public", "static")

	if _, err := os.Stat(srcDir); os.IsNotExist(err) {
		return nil // no static dir in theme, that's fine
	}

	return filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(srcDir, path)
		dst := filepath.Join(dstDir, rel)

		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}

		return copyFile(path, dst)
	})
}

// ---------------------------------------------------------------------------
// Sitemap
// ---------------------------------------------------------------------------

type urlSet struct {
	XMLName xml.Name  `xml:"urlset"`
	XMLNS   string    `xml:"xmlns,attr"`
	URLs    []siteURL `xml:"url"`
}

type siteURL struct {
	Loc        string `xml:"loc"`
	LastMod    string `xml:"lastmod,omitempty"`
	ChangeFreq string `xml:"changefreq,omitempty"`
	Priority   string `xml:"priority,omitempty"`
}

func (b *SSGBuilder) generateSitemap(site *template.SiteContext, pages []template.PageSummary) error {
	us := urlSet{XMLNS: "http://www.sitemaps.org/schemas/sitemap/0.9"}

	// Home page
	us.URLs = append(us.URLs, siteURL{
		Loc:        b.baseURL + "/",
		ChangeFreq: "daily",
		Priority:   "1.0",
	})

	for _, p := range pages {
		us.URLs = append(us.URLs, siteURL{
			Loc:        b.baseURL + "/" + p.Slug + "/",
			LastMod:    p.PublishedAt.Format("2006-01-02"),
			ChangeFreq: "weekly",
			Priority:   "0.8",
		})
	}

	data, err := xml.MarshalIndent(us, "", "  ")
	if err != nil {
		return err
	}

	out := xml.Header + string(data)
	return writeFile(filepath.Join(b.outputDir, "sitemap.xml"), out)
}

// ---------------------------------------------------------------------------
// RSS / Atom feed
// ---------------------------------------------------------------------------

type atomFeed struct {
	XMLName xml.Name    `xml:"feed"`
	XMLNS   string      `xml:"xmlns,attr"`
	Title   string      `xml:"title"`
	Link    atomLink    `xml:"link"`
	ID      string      `xml:"id"`
	Updated string      `xml:"updated"`
	Entries []atomEntry `xml:"entry"`
}

type atomLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr,omitempty"`
	Type string `xml:"type,attr,omitempty"`
}

type atomEntry struct {
	Title     string   `xml:"title"`
	Link      atomLink `xml:"link"`
	ID        string   `xml:"id"`
	Published string   `xml:"published"`
	Updated   string   `xml:"updated"`
	Summary   string   `xml:"summary"`
	Author    struct {
		Name string `xml:"name"`
	} `xml:"author"`
}

func (b *SSGBuilder) generateRSSFeed(site *template.SiteContext, pages []template.PageSummary) error {
	feed := atomFeed{
		XMLNS:   "http://www.w3.org/2005/Atom",
		Title:   site.Title,
		Link:    atomLink{Href: b.baseURL + "/feed.xml", Rel: "self", Type: "application/atom+xml"},
		ID:      b.baseURL + "/",
		Updated: time.Now().Format(time.RFC3339),
	}

	limit := 50
	if len(pages) < limit {
		limit = len(pages)
	}

	for _, p := range pages[:limit] {
		entry := atomEntry{
			Title:     p.Title,
			Link:      atomLink{Href: b.baseURL + "/" + p.Slug + "/"},
			ID:        b.baseURL + "/" + p.Slug + "/",
			Published: p.PublishedAt.Format(time.RFC3339),
			Updated:   p.PublishedAt.Format(time.RFC3339),
			Summary:   stdhtml.EscapeString(p.Excerpt),
		}
		entry.Author.Name = p.Author.DisplayName
		feed.Entries = append(feed.Entries, entry)
	}

	data, err := xml.MarshalIndent(feed, "", "  ")
	if err != nil {
		return err
	}

	out := xml.Header + string(data)
	return writeFile(filepath.Join(b.outputDir, "feed.xml"), out)
}

// ---------------------------------------------------------------------------
// Markdown rendering
// ---------------------------------------------------------------------------

func (b *SSGBuilder) renderMarkdown(raw string) string {
	var buf bytes.Buffer
	if err := b.md.Convert([]byte(raw), &buf); err != nil {
		log.Printf("[ssg] markdown conversion error: %v", err)
		return stdhtml.EscapeString(raw)
	}
	return buf.String()
}

// processShortcodes is now in shortcodes.go

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func (b *SSGBuilder) readContentFile(c ContentRecord) (string, error) {
	if c.BlockFilePath == "" {
		return "", fmt.Errorf("no block_file_path for content %d", c.ID)
	}

	candidates := make([]string, 0, 4)
	if filepath.IsAbs(c.BlockFilePath) {
		candidates = append(candidates, c.BlockFilePath)
	} else {
		if strings.TrimSpace(b.contentDir) != "" {
			candidates = append(candidates, filepath.Join(b.contentDir, c.BlockFilePath))
		}
		if envContentDir := strings.TrimSpace(os.Getenv("CMS_CONTENT_DIR")); envContentDir != "" {
			candidates = append(candidates, filepath.Join(envContentDir, c.BlockFilePath))
		}
		candidates = append(candidates,
			filepath.Join("./content-files", c.BlockFilePath),
			filepath.Join("/app/content-files", c.BlockFilePath),
		)
	}

	var lastErr error
	for _, p := range candidates {
		data, err := os.ReadFile(p)
		if err == nil {
			return string(data), nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = os.ErrNotExist
	}
	return "", fmt.Errorf("%w (tried: %s)", lastErr, strings.Join(candidates, ", "))
}

// isBranchBundle reports whether a ContentRecord represents a Hugo-style
// branch bundle (_index.md or index.md used as section/home metadata).
// Branch bundles are never rendered as standalone pages — in Hugo they only
// supply title/description/cover for their parent list context.
//
// Detection rules (any one is sufficient):
//  1. slug is "index", "_index" or empty — root-level branch bundle
//  2. slug ends with "/index" or "/_index" — section branch bundle
//  3. type is "home" or "section" — explicit marker set during Hugo import
func isBranchBundle(c ContentRecord) bool {
	slug := strings.ToLower(strings.Trim(c.Slug, "/"))
	if slug == "" || slug == "index" || slug == "_index" {
		return true
	}
	if strings.HasSuffix(slug, "/index") || strings.HasSuffix(slug, "/_index") {
		return true
	}
	t := strings.ToLower(strings.TrimSpace(c.Type))
	return t == "home" || t == "section"
}

func (b *SSGBuilder) toPageSummaries(contents []ContentRecord) []template.PageSummary {
	summaries := make([]template.PageSummary, 0, len(contents))
	for _, c := range contents {
		// Branch bundles (_index.md / index.md) are metadata carriers, not pages.
		if isBranchBundle(c) {
			continue
		}
		pa := time.Time{}
		if c.PublishedAt != nil {
			pa = *c.PublishedAt
		}
		relPermalink := "/" + strings.Trim(c.Slug, "/") + "/"
		permalink := strings.TrimRight(b.baseURL, "/") + relPermalink
		summaries = append(summaries, template.PageSummary{
			Title:      c.Title,
			Slug:       c.Slug,
			Excerpt:    c.Excerpt,
			CoverImage: c.CoverImage,
			Author: template.AuthorContext{
				ID:          uint(c.AuthorID),
				DisplayName: c.AuthorName,
				AvatarURL:   c.AuthorAvatar,
			},
			PublishedAt:  pa,
			ReadTime:     estimateReadTime(c.Excerpt),
			Type:         c.Type,
			Permalink:    permalink,
			RelPermalink: relPermalink,
			Categories:   c.Categories,
			Tags:         c.Tags,
		})
	}
	return summaries
}

func (b *SSGBuilder) buildPaginator(current, total int, prefix string) template.Paginator {
	p := template.Paginator{
		TotalPages:  total,
		CurrentPage: current,
		HasPrev:     current > 1,
		HasNext:     current < total,
	}

	base := "/"
	if prefix != "" {
		base = "/" + prefix + "/"
	}

	if p.HasPrev {
		if current-1 == 1 {
			p.PrevURL = base
		} else {
			p.PrevURL = fmt.Sprintf("%spage/%d/", base, current-1)
		}
	}
	if p.HasNext {
		p.NextURL = fmt.Sprintf("%spage/%d/", base, current+1)
	}

	for i := 1; i <= total; i++ {
		url := base
		if i > 1 {
			url = fmt.Sprintf("%spage/%d/", base, i)
		}
		p.Pages = append(p.Pages, template.PaginatorPage{
			Number:    i,
			URL:       url,
			IsCurrent: i == current,
		})
	}
	return p
}

func estimateReadTime(text string) int {
	words := len(strings.Fields(text))
	minutes := words / 200
	if minutes < 1 {
		minutes = 1
	}
	return minutes
}

func timeVal(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func writeFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	return err
}
