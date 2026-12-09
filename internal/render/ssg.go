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
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"cms/internal/block"
	"cms/internal/template"
	"cms/pkg/blur"
	"cms/pkg/contentpolicy"
	"cms/pkg/manifest"
	"cms/pkg/mdrender"
	"cms/pkg/tenantfs"

	"github.com/google/uuid"
	"github.com/yuin/goldmark"
	"gorm.io/gorm"
)

// ---------------------------------------------------------------------------
// Config & record types
// ---------------------------------------------------------------------------

// SSGConfig holds all configuration needed by the SSG builder.
type SSGConfig struct {
	EngineType   string // "go" (only Go html/template supported)
	ThemesDir    string
	ActiveTheme  string
	OutputDir    string
	BaseURL      string
	PlatformURL  string // platform frontend URL, e.g. "https://app.example.com"
	CookieDomain string // cookie Domain attribute, e.g. ".example.com" or "" for custom domains
	ContentDir   string
	PerPage      int
	TenantID     uint64            // 0 = global build, >0 = per-tenant build
	TenantSlug   string            // e.g. "alice" → output to public/@alice/
	TenantFS     *tenantfs.Manager // per-tenant filesystem manager (nil = legacy mode)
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
	// VisitorPlans carries active visitor subscription plans so builder can
	// emit explicit required_plan_ids into access contracts.
	VisitorPlans []VisitorPlanRecord
}

type VisitorPlanRecord struct {
	ID        uint64
	Slug      string
	TierLevel uint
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
	// SiteURL is the resolved canonical URL for this tenant's site.
	// Set to the tenant's primary custom domain (https://custom.com) when one
	// exists, otherwise filled in by the Executor as https://slug.platformDomain.
	SiteURL string
}

// ContentRecord is the denormalised row fetched from the database for each
// published piece of content.
type ContentRecord struct {
	ID           uint64
	UUID         string // content UUID for Hugo .UniqueID
	Title        string
	Slug         string
	Type         string
	ContentKind  string
	Excerpt      string
	CoverImage   string
	AuthorID     uint64
	AuthorName   string
	AuthorAvatar string
	Status       string
	Visibility   string
	RequiredTier string
	// RequiredPlanSlugs limits page-level subscription access to specific visitor plans.
	RequiredPlanSlugs []string
	Language          string
	// Layout — Hugo front matter "layout" value. See docs §4.5.
	Layout string
	// MetaJSON — theme-specific front matter passthrough (JSON object string).
	MetaJSON            string
	Version             int
	PublishedAt         *time.Time
	UpdatedAt           time.Time
	BlockFilePath       string
	Categories          []template.CategoryContext
	Tags                []template.TagContext
	Reactions           template.ReactionCounts
	CommentCount        int
	SourcePath          string
	LogicalPath         string
	BundleKind          string
	SectionPath         string
	SourceFormat        string
	WorkspaceRevisionID *uint64

	// Editorial curation params (report 11 §C). Populated from content_curations
	// at build time and surfaced as front matter / template params + ordering weight,
	// so themes render pinned/featured natively (badge/highlight via theme CSS).
	Weight      int  // Hugo-style ordering weight; >0 floats the page to the top of lists
	Featured    bool // .Params.featured — global "精华/精选" marker
	Recommended bool // .Params.recommended — global "推荐" marker
	Pinned      bool // .Params.pinned — global "置顶" marker
}

func normalizeContentRecordKind(kind string) string {
	switch strings.TrimSpace(kind) {
	case "text_post", "photo", "video":
		return strings.TrimSpace(kind)
	default:
		return "article"
	}
}

// BuildResult summarises the outcome of a build run.
type BuildResult struct {
	BuildID      string        `json:"build_id"`
	PagesBuilt   int           `json:"pages_built"`
	SkippedPages int           `json:"skipped_pages,omitempty"`
	Duration     time.Duration `json:"duration"`
	OutputDir    string        `json:"output_dir"`
	Errors       []string      `json:"errors,omitempty"`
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
	tenantCfg       *TenantBuildConfig     // nil for main site
	activeThemeCfg  *template.ThemeConfig  // loaded in Build(), used for param defaults
	themeData       map[string]interface{} // loaded from theme data/ dir; → .Site.Data
	md              goldmark.Markdown
	tenantFS        *tenantfs.Manager
	manifestBuilder *manifest.Builder
	preFetched      *PreFetchedData                  // nil = query DB; non-nil = use pre-fetched data
	sectionTree     map[string]*sectionNode          // built once per Build(); key = section slug ("" = root)
	pageIndex       map[string]*template.PageSummary // built after content is loaded; key = normalised slug
	curations       *curationIndex                   // editorial featured/recommended/pinned (report 11 §C); nil until loaded
}

// ---------------------------------------------------------------------------
// Section tree — Hugo branch bundle semantics
// ---------------------------------------------------------------------------

// sectionNode is the internal representation of a Hugo section during the build.
// It is keyed by its slug (e.g. "blog", "blog/tutorials").  The root section
// has slug "".
type sectionNode struct {
	Slug        string
	Title       string
	Description string
	CoverImage  string
	Parent      *sectionNode
	Children    []*sectionNode         // direct child sections, sorted by Slug
	Pages       []template.PageSummary // direct pages (one level deep, not sub-sections)
}

// sectionSlugFromBundle extracts the section slug from a branch bundle
// ContentRecord.  Examples:
//
//	"blog/_index"  → "blog"
//	"blog/posts/_index" → "blog/posts"
//	"_index" / "index" / "" → "" (root section)
func sectionSlugFromBundle(c ContentRecord) string {
	slug := strings.ToLower(strings.Trim(c.Slug, "/"))
	// Strip trailing /index or /_index
	for _, suffix := range []string{"/_index", "/index"} {
		if strings.HasSuffix(slug, suffix) {
			return strings.TrimSuffix(slug, suffix)
		}
	}
	// Root bundle
	if slug == "" || slug == "index" || slug == "_index" {
		return ""
	}
	// type=="home" or type=="section" with no index suffix → treat slug as-is
	return slug
}

// pageSection returns the section slug a regular (non-bundle) page belongs to.
// It is the directory component of the slug:
//
//	"blog/my-post" → "blog"
//	"my-post"      → "" (root)
//	"a/b/c"        → "a/b"
func pageSection(c ContentRecord) string {
	slug := strings.Trim(c.Slug, "/")
	idx := strings.LastIndex(slug, "/")
	if idx < 0 {
		return "" // root section
	}
	return slug[:idx]
}

// parentSectionSlug returns the slug of the immediate parent section.
//
//	"blog/tutorials" → "blog"
//	"blog"           → ""
//	""               → "" (root has no parent)
func parentSectionSlug(sectionSlug string) string {
	s := strings.Trim(sectionSlug, "/")
	idx := strings.LastIndex(s, "/")
	if idx < 0 {
		return ""
	}
	return s[:idx]
}

// buildSectionTree constructs the section hierarchy from a flat list of
// ContentRecords.
//
// Pass 1: iterate branch bundles (isBranchBundle == true) to create section
// nodes with their metadata (title / description / cover image from front matter).
//
// Pass 2: iterate regular pages and assign each to its parent section node,
// creating implicit (metadata-free) nodes for any section that has no
// corresponding branch bundle.
//
// Pass 3: wire parent↔child relationships, sort children by slug.
func (b *SSGBuilder) buildSectionTree(contents []ContentRecord) map[string]*sectionNode {
	tree := map[string]*sectionNode{
		"": {Slug: ""}, // root section always exists
	}

	// ensure returns or creates the node for the given slug.
	ensure := func(slug string) *sectionNode {
		if n, ok := tree[slug]; ok {
			return n
		}
		n := &sectionNode{Slug: slug}
		tree[slug] = n
		return n
	}

	// Pass 1: branch bundles → populate node metadata.
	for _, c := range contents {
		if !isBranchBundle(c) {
			continue
		}
		sectionSlug := sectionSlugFromBundle(c)
		node := ensure(sectionSlug)

		// Title: DB field > front matter "title" key.
		if c.Title != "" {
			node.Title = c.Title
		}
		// Description: DB excerpt > front matter description.
		if c.Excerpt != "" {
			node.Description = c.Excerpt
		}
		if c.CoverImage != "" {
			node.CoverImage = c.CoverImage
		}

		// Also check front matter for any fields missing from the DB record.
		// parseFrontMatter is expensive; only call it when we're missing fields.
		if node.Title == "" || node.Description == "" || node.CoverImage == "" {
			if rawMD, err := b.readContentFile(c); err == nil {
				fm, _ := parseFrontMatter(rawMD)
				if node.Title == "" {
					if v, _ := fm["title"].(string); v != "" {
						node.Title = v
					}
				}
				if node.Description == "" {
					for _, key := range []string{"description", "summary", "excerpt"} {
						if v, _ := fm[key].(string); v != "" {
							node.Description = v
							break
						}
					}
				}
				if node.CoverImage == "" {
					for _, key := range []string{"cover", "cover_image", "image", "featured_image"} {
						if v, _ := fm[key].(string); v != "" {
							node.CoverImage = v
							break
						}
					}
				}
			}
		}
	}

	// Pass 2: regular pages → ensure their section node exists, accumulate
	// page summaries.
	for _, c := range contents {
		if isBranchBundle(c) {
			continue
		}
		sec := pageSection(c)
		node := ensure(sec)

		pa := time.Time{}
		if c.PublishedAt != nil {
			pa = *c.PublishedAt
		}
		relPermalink := "/" + strings.Trim(c.Slug, "/") + "/"
		permalink := strings.TrimRight(b.baseURL, "/") + relPermalink
		node.Pages = append(node.Pages, template.PageSummary{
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

	// Pass 3: wire parent ↔ child, ensure all ancestor nodes exist.
	// Iterate a deterministic order so tree is stable.
	slugs := make([]string, 0, len(tree))
	for s := range tree {
		slugs = append(slugs, s)
	}
	sort.Strings(slugs)

	for _, s := range slugs {
		if s == "" {
			continue // root has no parent
		}
		node := tree[s]
		parentSlug := parentSectionSlug(s)
		parent := ensure(parentSlug)
		node.Parent = parent
		parent.Children = append(parent.Children, node)
	}

	// Sort children of each node by slug for deterministic output.
	for _, node := range tree {
		sort.Slice(node.Children, func(i, j int) bool {
			return node.Children[i].Slug < node.Children[j].Slug
		})
	}

	return tree
}

// toSectionContext converts a sectionNode to the template-visible SectionContext,
// populating Pages from the node's direct pages and Sections from its children.
func (b *SSGBuilder) toSectionContext(node *sectionNode) template.SectionContext {
	if node == nil {
		return template.SectionContext{}
	}
	sectionSlug := node.Slug
	relPermalink := "/"
	if sectionSlug != "" {
		relPermalink = "/" + strings.Trim(sectionSlug, "/") + "/"
	}
	sc := template.SectionContext{
		Title:        node.Title,
		Slug:         sectionSlug,
		Description:  node.Description,
		CoverImage:   node.CoverImage,
		Permalink:    strings.TrimRight(b.baseURL, "/") + relPermalink,
		RelPermalink: relPermalink,
		Pages:        node.Pages,
	}
	for _, child := range node.Children {
		sc.Sections = append(sc.Sections, b.toSectionContext(child))
	}
	return sc
}

// NewSSGBuilder creates a ready-to-use builder. Goldmark is configured with
// GFM tables, strikethrough, autolinks, task lists, footnotes and safe HTML.
func NewSSGBuilder(db *gorm.DB, cfg *SSGConfig) *SSGBuilder {
	if cfg.PerPage <= 0 {
		cfg.PerPage = 20
	}

	// Shared canonical goldmark config (also used by the creator instant-preview
	// endpoint, so preview == published Go-engine output). See pkg/mdrender.
	md := mdrender.New()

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
		tenantCfg:    cfg.TenantCfg,  // pre-loaded by caller; nil = load in Build()
		preFetched:   cfg.PreFetched, // nil = query DB for content/taxa/tiers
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

	// 4. Query content records.
	//
	// Structural data (section tree, page index, menus, list pages, taxonomy
	// pages) always requires ALL published content so that inter-page
	// relationships are correct.  Single-page rendering for incremental builds
	// only processes the pages that actually changed.
	//
	// ┌──────────────────────┬────────────────────────────────────────────────┐
	// │ Build mode           │ Content set used                               │
	// ├──────────────────────┼────────────────────────────────────────────────┤
	// │ FullRebuild / all    │ allContents for everything                     │
	// │ Incremental (IDs)    │ allContents for structure + list/taxonomy       │
	// │                      │ renderContents (filtered) for single pages only │
	// └──────────────────────┴────────────────────────────────────────────────┘
	allContents, err := b.queryAllPublished()
	if err != nil {
		return nil, fmt.Errorf("query contents: %w", err)
	}

	// Load editorial curation (featured/recommended/pinned) for this tenant, then
	// stamp the properties onto records so they flow into page params + weight.
	b.loadCurations()
	b.applyCurationToRecords(allContents)

	// renderContents is the subset of pages whose single-page HTML must be
	// (re-)written.  For full builds this equals allContents.  For incremental
	// builds it is narrowed to the requested IDs so unchanged pages are not
	// re-rendered needlessly.
	renderContents := allContents
	if !req.FullRebuild && len(req.ContentIDs) > 0 {
		renderContents = filterContentsByIDs(allContents, req.ContentIDs)
	}

	// Ensure output dir
	if err := os.MkdirAll(b.outputDir, 0o755); err != nil {
		return nil, fmt.Errorf("create output dir: %w", err)
	}

	// 4b. Build the section tree from ALL content.
	// This must happen after content is loaded and before any page rendering
	// so that single pages can reference their section context.
	b.sectionTree = b.buildSectionTree(allContents)
	// Seed sections from known categories so a temporarily-empty category still
	// gets a list page (/category/) instead of a 404. A single excluded article
	// must not remove an entire section from the site.
	for _, cat := range site.Categories {
		slug := strings.ToLower(strings.TrimSpace(cat.Slug))
		if slug == "" {
			continue
		}
		if _, ok := b.sectionTree[slug]; !ok {
			b.sectionTree[slug] = &sectionNode{Slug: slug, Title: cat.Name}
		}
	}

	// 4c. Build page index for GetPage / ref / relref from ALL content.
	// The index is keyed on normalised slug; it must be built before any page
	// rendering so that the closures registered in initEngine() can resolve.
	b.pageIndex = b.buildPageIndex(allContents)
	site.SetPageIndex(b.pageIndex)

	// 4d. Populate menus from ALL content.
	// Priority (highest → lowest): tenant nav > content frontmatter > theme defaults.
	b.loadThemeMenus(site)
	b.buildContentMenus(site, allContents)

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

	// Single pages: only re-render the changed subset (renderContents).
	// For full builds renderContents == allContents.
	failedSingle, singleErr := b.buildSinglePages(site, renderContents)
	if singleErr != nil {
		result.Errors = append(result.Errors, "single pages: "+singleErr.Error())
	} else {
		pagesBuilt += len(renderContents) - len(failedSingle)
	}
	// A page whose single template failed to render has no HTML on disk. Remove it
	// from the content set used by lists/taxonomy/sitemap/RSS/access-rules so the
	// site never links to a page that 404s.
	if len(failedSingle) > 0 {
		live := make([]ContentRecord, 0, len(allContents))
		for _, c := range allContents {
			if !failedSingle[c.ID] {
				live = append(live, c)
			}
		}
		allContents = live
		// Rebuild structural indexes without the failed pages so section lists and
		// ref/GetPage lookups do not point at pages that were never written.
		b.sectionTree = b.buildSectionTree(allContents)
		for _, cat := range site.Categories {
			slug := strings.ToLower(strings.TrimSpace(cat.Slug))
			if slug == "" {
				continue
			}
			if _, ok := b.sectionTree[slug]; !ok {
				b.sectionTree[slug] = &sectionNode{Slug: slug, Title: cat.Name}
			}
		}
		b.pageIndex = b.buildPageIndex(allContents)
		site.SetPageIndex(b.pageIndex)
		result.SkippedPages = len(failedSingle)
		result.Errors = append(result.Errors, fmt.Sprintf(
			"single pages: %d page(s) failed to render and were excluded from lists/sitemap/feed", len(failedSingle)))
	}

	// List, section, taxonomy pages always use allContents so they reflect the
	// complete site even on incremental builds.
	// Structural pages (home/list/section/taxonomy) are all-or-nothing: if one
	// fails, do not swap a site with missing lists (404s) live. Single-page
	// failures remain isolated above.
	if err := b.buildListPages(site, allContents); err != nil {
		return result, fmt.Errorf("list pages: %w", err)
	}
	totalPages := int(math.Ceil(float64(len(allContents)) / float64(b.perPage)))
	if totalPages == 0 {
		totalPages = 1
	}
	pagesBuilt += totalPages

	// Generate per-section list pages for every non-root section.
	// e.g. /blog/, /blog/page/2/, /tutorials/, etc.
	if n, err := b.buildSectionListPages(site); err != nil {
		return result, fmt.Errorf("section list pages: %w", err)
	} else {
		pagesBuilt += n
	}

	// If tenant content defines explicit home pages (home / home-zh / home-en),
	// make root "/" deterministic by writing a language-aware index redirect.
	if err := b.writeHomeEntryRedirect(site, allContents); err != nil {
		return result, fmt.Errorf("home entry redirect: %w", err)
	}

	if err := b.buildTaxonomyPages(site, allContents); err != nil {
		return result, fmt.Errorf("taxonomy pages: %w", err)
	}

	if err := b.buildCustomTaxonomyPages(site, allContents); err != nil {
		return result, fmt.Errorf("custom taxonomy pages: %w", err)
	}

	// Emit data/curations.json + .Site.Data.curations (featured/recommended/pinned).
	if err := b.writeCurationData(site, allContents); err != nil {
		result.Errors = append(result.Errors, "curation data: "+err.Error())
	}

	if err := b.buildStaticPages(site); err != nil {
		result.Errors = append(result.Errors, "static pages: "+err.Error())
	}

	if err := b.copyStaticAssets(b.themeManager.GetThemePath(), b.outputDir); err != nil {
		result.Errors = append(result.Errors, "copy static: "+err.Error())
	}

	summaries := b.toPageSummaries(allContents)

	if err := b.generateSitemap(site, summaries); err != nil {
		result.Errors = append(result.Errors, "sitemap: "+err.Error())
	}

	if err := b.generateRSSFeed(site, summaries); err != nil {
		result.Errors = append(result.Errors, "rss: "+err.Error())
	}

	// Access rules are the router's source of truth for gated pages. The Go engine
	// must emit them too; otherwise protected pages are denied to subscribers (and
	// page-level gating cannot be enforced).
	if b.tenantID > 0 {
		if err := b.writeAccessRules(allContents); err != nil {
			return result, fmt.Errorf("access rules: %w", err)
		}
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

	// ref / relref — Hugo cross-page reference functions.
	//
	// Usage in templates:
	//   {{ ref . "/blog/my-post" }}     → full permalink (Permalink)
	//   {{ relref . "/blog/my-post" }}  → root-relative URL (RelPermalink)
	//
	// Both functions accept the same variadic arg pattern as Hugo so that
	// the pipe form works:  {{ "/path" | ref . }}
	//
	// The closures capture b (the builder) and read b.pageIndex at call time.
	// b.pageIndex is populated after content is loaded (before any rendering),
	// so the lookup is always valid when a template executes.
	eng.RegisterFunc("ref", func(args ...interface{}) (string, error) {
		key := b.resolveRefKey(args)
		if p := b.lookupPage(key); p != nil {
			return p.Permalink, nil
		}
		return "/" + strings.Trim(key, "/") + "/", nil
	})
	eng.RegisterFunc("relref", func(args ...interface{}) (string, error) {
		key := b.resolveRefKey(args)
		if p := b.lookupPage(key); p != nil {
			return p.RelPermalink, nil
		}
		return "/" + strings.Trim(key, "/") + "/", nil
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
		    COALESCE(t.settings,      '{}')        AS settings,
		    COALESCE(
		        (SELECT CONCAT('https://', domain)
		         FROM tenant_domains
		         WHERE tenant_id = t.id AND is_primary = 1 AND ssl_status = 'active'
		         LIMIT 1),
		        ''
		    ) AS site_url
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
		site.Language = template.SiteLanguage{Lang: tcfg.Language, LanguageName: langDisplayName(tcfg.Language)}
		if site.Language.Lang == "" {
			site.Language = template.SiteLanguage{Lang: "zh", LanguageName: "中文"}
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
				site.Language = template.SiteLanguage{Lang: kv.Value, LanguageName: langDisplayName(kv.Value)}
			}
		}
		if site.Title == "" {
			site.Title = "My Site"
		}
		if site.Language.Lang == "" {
			site.Language = template.SiteLanguage{Lang: "en", LanguageName: "English"}
		}
	} else {
		// Pre-fetched / no-DB mode without tenantCfg: use safe defaults.
		if site.Title == "" {
			site.Title = "My Site"
		}
		if site.Language.Lang == "" {
			site.Language = template.SiteLanguage{Lang: "en", LanguageName: "English"}
		}
	}
	// Sync LanguageCode alias (Hugo: .Site.LanguageCode == .Site.Language.Lang)
	site.LanguageCode = site.Language.Lang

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
			       COALESCE(c.show_in_menu, 1) AS show_in_menu,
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

	// Populate Hugo-compatible URL fields on categories and tags so templates
	// can use {{ .RelPermalink }} / {{ .URL }} without hardcoding path prefixes.
	base := strings.TrimRight(b.baseURL, "/")
	for i := range site.Categories {
		rel := "/categories/" + site.Categories[i].Slug + "/"
		site.Categories[i].RelPermalink = rel
		site.Categories[i].URL = base + rel
	}
	for i := range site.Tags {
		rel := "/tags/" + site.Tags[i].Slug + "/"
		site.Tags[i].RelPermalink = rel
		site.Tags[i].URL = base + rel
	}

	return site, nil
}

// resolveLayout returns the first layout name from candidates that exists in
// resolveLayout walks the candidate list and returns the first template that
// exists in the engine.  Returns "" when none of the candidates are present —
// callers must check for the empty string and handle gracefully (warn+skip
// for optional list pages, hard-error for required single pages).
//
// Hugo's full lookup order is respected: callers should pass candidates from
// most-specific to least-specific so the first match wins.
func resolveLayout(eng template.Engine, candidates ...string) string {
	for _, c := range candidates {
		if c != "" && eng.HasTemplate(c) {
			return c
		}
	}
	return ""
}

// resolveListLayout returns the best available list template for the engine,
// following Hugo's full fallback chain for list / section pages:
//
//	extra...  →  list.html (root-level)  →  _default/list.html  →  _default/single.html
//
// The root-level layouts/list.html is tried before _default/ because some
// community themes place their layouts directly in layouts/ without _default/.
//
// Returns "" when the theme provides no usable list template at all — the
// caller should log a warning and skip writing the list page rather than
// returning an error.
func resolveListLayout(eng template.Engine, extra ...string) string {
	candidates := make([]string, 0, len(extra)+3)
	candidates = append(candidates, extra...)
	candidates = append(candidates, "list.html", "_default/list.html", "_default/single.html")
	return resolveLayout(eng, candidates...)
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
// F.2: Multi-menu helpers
// ---------------------------------------------------------------------------

// loadThemeMenus copies menus defined in theme.yaml into site.Menus for any
// named menu not already populated by a higher-priority source (tenant nav).
// Theme menus serve as the fallback default.
func (b *SSGBuilder) loadThemeMenus(site *template.SiteContext) {
	if b.activeThemeCfg == nil || len(b.activeThemeCfg.Menus) == 0 {
		return
	}
	for menuName, items := range b.activeThemeCfg.Menus {
		if _, exists := site.Menus[menuName]; exists {
			// Higher-priority source (e.g. tenant nav) already owns this menu.
			continue
		}
		// Copy and sort by Weight ascending.
		copied := make([]template.MenuItem, len(items))
		copy(copied, items)
		sort.Slice(copied, func(i, j int) bool {
			return copied[i].Weight < copied[j].Weight
		})
		site.Menus[menuName] = copied
	}
}

// buildContentMenus scans published content front matter for `menu:` entries
// and adds items to site.Menus for any named menu not already set.
//
// Front matter format (YAML):
//
//	menu:
//	  main:
//	    name: My Post
//	    weight: 10
//	  footer:
//	    name: My Post
//	    weight: 5
//
// Content-level items are only used when no higher-priority source (tenant nav
// or explicit theme menu) owns the named menu.
func (b *SSGBuilder) buildContentMenus(site *template.SiteContext, contents []ContentRecord) {
	// Gather entries per named menu from all content frontmatter.
	// Key: menu name → slice of items (to be sorted by weight then title).
	gathered := make(map[string][]template.MenuItem)

	for _, c := range contents {
		if c.Slug == "" {
			continue
		}
		rawMD, err := b.readContentFile(c)
		if err != nil {
			continue // no file on disk; nothing to parse
		}
		fm, _ := parseFrontMatter(rawMD)
		menuVal, ok := fm["menu"]
		if !ok {
			continue
		}
		// menu: can be:
		//   - a string: "main"                  → add to that menu with defaults
		//   - a map[string]interface{}:          → key=menuName, value=attrs map
		switch v := menuVal.(type) {
		case string:
			// Simple: menu: "main" — add with page title and no weight.
			relPermalink := "/" + strings.Trim(c.Slug, "/") + "/"
			gathered[v] = append(gathered[v], template.MenuItem{
				Name: c.Title,
				URL:  relPermalink,
			})
		case map[string]interface{}:
			for menuName, attrVal := range v {
				attrs, _ := attrVal.(map[string]interface{})
				name := c.Title
				weight := 0
				url := "/" + strings.Trim(c.Slug, "/") + "/"
				if attrs != nil {
					if n, ok := attrs["name"].(string); ok && n != "" {
						name = n
					}
					if w, ok := attrs["weight"]; ok {
						switch wv := w.(type) {
						case int:
							weight = wv
						case int64:
							weight = int(wv)
						case float64:
							weight = int(wv)
						}
					}
					if u, ok := attrs["url"].(string); ok && u != "" {
						url = u
					}
				}
				gathered[menuName] = append(gathered[menuName], template.MenuItem{
					Name:   name,
					URL:    url,
					Weight: weight,
				})
			}
		}
	}

	// Merge into site.Menus only for menus not already owned.
	for menuName, items := range gathered {
		if _, exists := site.Menus[menuName]; exists {
			continue
		}
		sort.Slice(items, func(i, j int) bool {
			if items[i].Weight != items[j].Weight {
				return items[i].Weight < items[j].Weight
			}
			return items[i].Name < items[j].Name
		})
		site.Menus[menuName] = items
	}
}

// ---------------------------------------------------------------------------
// F.3: Page index — GetPage / ref / relref helpers
// ---------------------------------------------------------------------------

// buildPageIndex constructs a map of normalised slug → PageSummary for all
// published content records.  Several key forms are indexed so that templates
// can look up pages using any of the common Hugo patterns:
//
//   - "blog/my-post"    (bare slug, no leading slash)
//   - "/blog/my-post"   (absolute root-relative path)
//   - "/blog/my-post/"  (with trailing slash)
func (b *SSGBuilder) buildPageIndex(contents []ContentRecord) map[string]*template.PageSummary {
	idx := make(map[string]*template.PageSummary, len(contents))
	for i := range contents {
		c := &contents[i]
		if c.Slug == "" {
			continue
		}
		relPermalink := "/" + strings.Trim(c.Slug, "/") + "/"
		summary := &template.PageSummary{
			Title:        c.Title,
			Slug:         c.Slug,
			RelPermalink: relPermalink,
			Permalink:    strings.TrimRight(b.baseURL, "/") + relPermalink,
			Type:         c.Type,
		}
		// Index under several key forms.
		bare := strings.Trim(c.Slug, "/")
		idx[bare] = summary
		idx["/"+bare] = summary
		idx["/"+bare+"/"] = summary
	}
	return idx
}

// lookupPage finds a PageSummary in b.pageIndex by normalised key.
// Returns nil when not found.
func (b *SSGBuilder) lookupPage(key string) *template.PageSummary {
	if b.pageIndex == nil {
		return nil
	}
	// Try exact key first.
	if p, ok := b.pageIndex[key]; ok {
		return p
	}
	// Normalise and retry.
	norm := "/" + strings.Trim(key, "/") + "/"
	return b.pageIndex[norm]
}

// resolveRefKey extracts the path string from variadic ref/relref args.
// Hugo template pipe appends the context as the FIRST argument and the
// path as the SECOND, i.e.: {{ ref . "/path" }} → args = [ctx, "/path"].
// A plain call {{ ref "/path" }} → args = ["/path"].
func (b *SSGBuilder) resolveRefKey(args []interface{}) string {
	// Walk args in reverse; take the last string value.
	for i := len(args) - 1; i >= 0; i-- {
		if s, ok := args[i].(string); ok {
			return s
		}
	}
	return ""
}

// ---------------------------------------------------------------------------
// Content queries
// ---------------------------------------------------------------------------

// filterContentsByIDs returns the subset of records whose ID is in ids.
// Used for incremental builds: structural data (section tree, page index,
// menus) uses the full allContents slice, while single-page rendering uses
// the filtered subset so only changed pages are re-written to disk.
func filterContentsByIDs(all []ContentRecord, ids []uint64) []ContentRecord {
	if len(ids) == 0 {
		return all
	}
	idSet := make(map[uint64]struct{}, len(ids))
	for _, id := range ids {
		idSet[id] = struct{}{}
	}
	out := make([]ContentRecord, 0, len(ids))
	for _, c := range all {
		if _, ok := idSet[c.ID]; ok {
			out = append(out, c)
		}
	}
	return out
}

func (b *SSGBuilder) queryAllPublished() ([]ContentRecord, error) {
	// Fast path: use pre-fetched data when available (builder DB-independence).
	if b.preFetched != nil {
		return b.preFetched.Contents, nil
	}
	now := time.Now()
	where := contentpolicy.SQLPredicate("c")
	args := []interface{}{now, now}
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
	now := time.Now()
	where := "c.id IN ? AND " + contentpolicy.SQLPredicate("c")
	args := []interface{}{ids, now, now}
	if b.tenantID > 0 {
		where += " AND c.tenant_id = ?"
		args = append(args, b.tenantID)
	}
	return b.queryContents(where, args)
}

func (b *SSGBuilder) queryContents(where string, args []interface{}) ([]ContentRecord, error) {
	type row struct {
		ID            uint64     `gorm:"column:id"`
		UUID          string     `gorm:"column:uuid"`
		Title         string     `gorm:"column:title"`
		Slug          string     `gorm:"column:slug"`
		Type          string     `gorm:"column:type"`
		ContentKind   string     `gorm:"column:content_kind"`
		Excerpt       string     `gorm:"column:excerpt"`
		CoverImage    string     `gorm:"column:cover_image"`
		AuthorID      uint64     `gorm:"column:author_id"`
		AuthorName    string     `gorm:"column:author_name"`
		AuthorAvatar  string     `gorm:"column:avatar_url"`
		Status        string     `gorm:"column:status"`
		Visibility    string     `gorm:"column:visibility"`
		RequiredTier  string     `gorm:"column:required_tier"`
		PricingRule   string     `gorm:"column:pricing_rule"`
		Language      string     `gorm:"column:language"`
		Layout        string     `gorm:"column:layout"`
		MetaJSON      string     `gorm:"column:meta_json"`
		SourcePath    string     `gorm:"column:source_path"`
		LogicalPath   string     `gorm:"column:logical_path"`
		BundleKind    string     `gorm:"column:bundle_kind"`
		SectionPath   string     `gorm:"column:section_path"`
		SourceFormat  string     `gorm:"column:source_format"`
		Version       int        `gorm:"column:version"`
		PublishedAt   *time.Time `gorm:"column:published_at"`
		UpdatedAt     time.Time  `gorm:"column:updated_at"`
		BlockFilePath string     `gorm:"column:block_file_path"`
	}

	query := `
		SELECT c.id, c.uuid, c.title, c.slug, c.type, COALESCE(c.content_kind, 'article') AS content_kind, c.excerpt,
		       c.cover_image_url AS cover_image,
		       c.author_id, u.display_name AS author_name, u.avatar_url,
		       c.status, c.visibility,
		       COALESCE(
		         NULLIF(JSON_UNQUOTE(JSON_EXTRACT(c.access_policy, '$.required_tier')), 'null'),
		         NULLIF(JSON_UNQUOTE(JSON_EXTRACT(c.pricing_rule, '$.required_tier')), 'null'),
		         ''
		       ) AS required_tier,
		       COALESCE(c.pricing_rule, '') AS pricing_rule,
		       c.language, c.layout, c.meta_json, c.source_path, c.logical_path, c.bundle_kind,
		       c.section_path, c.source_format, c.version, c.published_at, c.updated_at, c.block_file_path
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
			ID:                r.ID,
			UUID:              r.UUID,
			Title:             r.Title,
			Slug:              r.Slug,
			Type:              r.Type,
			ContentKind:       normalizeContentRecordKind(r.ContentKind),
			Excerpt:           r.Excerpt,
			CoverImage:        r.CoverImage,
			AuthorID:          r.AuthorID,
			AuthorName:        r.AuthorName,
			AuthorAvatar:      r.AuthorAvatar,
			Status:            r.Status,
			Visibility:        r.Visibility,
			RequiredTier:      r.RequiredTier,
			RequiredPlanSlugs: parseRequiredPlanSlugsFromPricingRule(r.PricingRule),
			Language:          r.Language,
			Layout:            r.Layout,
			MetaJSON:          r.MetaJSON,
			SourcePath:        r.SourcePath,
			LogicalPath:       r.LogicalPath,
			BundleKind:        r.BundleKind,
			SectionPath:       r.SectionPath,
			SourceFormat:      r.SourceFormat,
			Version:           r.Version,
			PublishedAt:       r.PublishedAt,
			UpdatedAt:         r.UpdatedAt,
			BlockFilePath:     r.BlockFilePath,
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

func parseRequiredPlanSlugsFromPricingRule(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil
	}
	var payload struct {
		PlanIDs []string `json:"plan_ids"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return nil
	}
	if len(payload.PlanIDs) == 0 {
		return nil
	}
	out := make([]string, 0, len(payload.PlanIDs))
	seen := make(map[string]struct{}, len(payload.PlanIDs))
	for _, slug := range payload.PlanIDs {
		slug = strings.TrimSpace(slug)
		if slug == "" {
			continue
		}
		if _, ok := seen[slug]; ok {
			continue
		}
		seen[slug] = struct{}{}
		out = append(out, slug)
	}
	return out
}

// ---------------------------------------------------------------------------
// Single pages
// ---------------------------------------------------------------------------

func (b *SSGBuilder) buildSinglePages(site *template.SiteContext, contents []ContentRecord) (map[uint64]bool, error) {
	failed := make(map[uint64]bool)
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
			// Log but continue — one page failure must not halt the build. The page
			// is recorded so callers can drop it from lists/sitemap/feed.
			log.Printf("[ssg] warn: failed to build page %q (tenant %d): %v", c.Slug, b.tenantID, err)
			failed[c.ID] = true
		}
	}
	return failed, nil
}

// renderPageHTML is the core of the single-page rendering pipeline.
// It loads the markdown content, processes front matter and shortcodes,
// builds the PageContext, and calls the template engine.
//
// Parameters:
//   - site: populated SiteContext (menus, taxonomies, page index, …)
//   - allContents: full content slice for prev/next navigation links
//   - idx: position of c in allContents (for prev/next); -1 disables nav links
//   - c: content record to render
//   - blurPaid: when true, paid blocks are replaced by blur/CTA HTML
//
// Returns the final HTML string produced by the template engine.
// This method is used by both buildOneSinglePage (static build) and
// DynamicRenderer (on-demand rendering for authenticated requests).
func (b *SSGBuilder) renderPageHTML(
	site *template.SiteContext,
	allContents []ContentRecord,
	idx int,
	c ContentRecord,
	blurPaid bool,
) (string, error) {
	rawMD, err := b.readContentFile(c)
	if err != nil {
		return "", fmt.Errorf("read content file: %w", err)
	}

	fmParams, mdBody := parseFrontMatter(rawMD)
	rawMD = mdBody

	// Fall back to front-matter when DB fields are empty.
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

	processed, _ := b.processShortcodes(rawMD, site)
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
	_ = hasPaidOnceBlocks // used by caller via manifest; kept for future

	var maxTierLevel uint
	if len(tierSlugs) > 0 && b.tenantID > 0 {
		if b.preFetched != nil && b.preFetched.TierLevels != nil {
			for _, slug := range tierSlugs {
				if lvl, ok := b.preFetched.TierLevels[slug]; ok && lvl > maxTierLevel {
					maxTierLevel = lvl
				}
			}
		} else if b.db != nil {
			var maxLevel uint
			b.db.Raw(`
				SELECT COALESCE(MAX(tier_level), 0) FROM visitor_plans
				WHERE tenant_id = ? AND slug IN ? AND status = 'active'
			`, b.tenantID, tierSlugs).Scan(&maxLevel)
			maxTierLevel = maxLevel
		}
	}
	_ = maxTierLevel // used by manifest in static build; available for dynamic gating

	contentHTML := b.renderSectionsToHTML(parsed.Sections, blurPaid)

	publishedAt := time.Time{}
	if c.PublishedAt != nil {
		publishedAt = *c.PublishedAt
	}

	relPermalink := "/" + strings.Trim(c.Slug, "/") + "/"
	permalink := strings.TrimRight(b.baseURL, "/") + relPermalink

	secSlug := pageSection(c)
	var currentSection *template.SectionContext
	if b.sectionTree != nil {
		if secNode, ok := b.sectionTree[secSlug]; ok {
			sc := b.toSectionContext(secNode)
			currentSection = &sc
		}
	}

	// Populate Hugo-compatible URL fields on per-content tags and categories
	// so templates can use {{ range .Params.tags }}{{ .RelPermalink }}{{ end }}.
	siteBase := strings.TrimRight(b.baseURL, "/")
	cats := make([]template.CategoryContext, len(c.Categories))
	copy(cats, c.Categories)
	for i := range cats {
		if cats[i].RelPermalink == "" {
			rel := "/categories/" + cats[i].Slug + "/"
			cats[i].RelPermalink = rel
			cats[i].URL = siteBase + rel
		}
	}
	tags := make([]template.TagContext, len(c.Tags))
	copy(tags, c.Tags)
	for i := range tags {
		if tags[i].RelPermalink == "" {
			rel := "/tags/" + tags[i].Slug + "/"
			tags[i].RelPermalink = rel
			tags[i].URL = siteBase + rel
		}
	}

	ctx := &template.PageContext{
		Site:       site,
		Title:      c.Title,
		Slug:       c.Slug,
		Content:    htmltemplate.HTML(contentHTML),
		RawContent: rawMD,
		Excerpt:    c.Excerpt,
		CoverImage: c.CoverImage,
		Author: template.AuthorContext{
			ID:          uint(c.AuthorID),
			DisplayName: c.AuthorName,
			AvatarURL:   c.AuthorAvatar,
		},
		Type:              c.Type,
		PublishedAt:       publishedAt,
		UpdatedAt:         c.UpdatedAt,
		Categories:        cats,
		Tags:              tags,
		ReadTime:          estimateReadTime(rawMD),
		Reactions:         c.Reactions,
		CommentCount:      c.CommentCount,
		Visibility:        c.Visibility,
		RequiredTier:      c.RequiredTier,
		HasPaidBlocks:     hasPaidBlocks,
		HasBlurredContent: blurPaid && hasPaidBlocks,
		Language:          c.Language,
		Version:           c.Version,
		Params:            make(map[string]interface{}),
		Permalink:         permalink,
		RelPermalink:      relPermalink,
		Kind:              "page",
		IsPage:            true,
		Section:           secSlug,
		CurrentSection:    currentSection,
		Parent:            currentSection,
	}

	for k, v := range fmParams {
		ctx.Params[k] = v
	}
	stampCurationParams(ctx, c)

	if taxDefs := b.activeTaxonomyDefs(); len(taxDefs) > 0 {
		ctx.Taxonomies = b.pageCustomTaxonomies(fmParams, taxDefs)
	}

	// Populate Hugo-standard alias fields so community themes work without changes.
	ctx.Date = ctx.PublishedAt
	ctx.Lastmod = ctx.UpdatedAt
	ctx.Summary = ctx.Excerpt
	ctx.LinkTitle = ctx.Title
	ctx.ReadingTime = ctx.ReadTime
	ctx.UniqueID = c.UUID // content UUID from DB
	ctx.Next = ctx.NextPost
	ctx.Prev = ctx.PrevPost
	ctx.Scratch = template.NewScratchForTest() // per-page Scratch pad
	ctx.Draft = c.Status != "published"
	ctx.RSSLink = strings.TrimRight(b.baseURL, "/") + "/index.xml"
	// Description: prefer Params["description"], fall back to Excerpt.
	if d, ok := ctx.Params["description"].(string); ok && d != "" {
		ctx.Description = d
	} else {
		ctx.Description = ctx.Excerpt
	}
	// Word count (rough: split by whitespace; adequate for CJK + Latin mix).
	words := strings.Fields(rawMD)
	ctx.WordCount = len(words)
	ctx.FuzzyWordCount = ((ctx.WordCount + 99) / 100) * 100
	// Plain: strip HTML tags for themes that render plaintext previews.
	ctx.Plain = stripHTMLTags(string(htmltemplate.HTML(contentHTML)))
	// File metadata: derive from slug path so .File.Path etc. work.
	{
		slugPath := strings.TrimPrefix(c.Slug, "/")
		dir := path.Dir(slugPath)
		if dir == "." {
			dir = ""
		} else {
			dir += "/"
		}
		base := path.Base(slugPath)
		ctx.File = template.PageFileInfo{
			Path:                slugPath + ".md",
			Dir:                 dir,
			Filename:            base + ".md",
			BaseFileName:        base,
			Ext:                 "md",
			LogicalName:         base + ".md",
			TranslationBaseName: base,
			ContentBaseName:     base,
			Lang:                c.Language,
			UniqueID:            c.UUID,
		}
	}

	// Prev / next navigation links (from allContents position).
	if idx > 0 && idx < len(allContents) {
		p := allContents[idx-1]
		pa := time.Time{}
		if p.PublishedAt != nil {
			pa = *p.PublishedAt
		}
		ctx.NextPost = &template.PageSummary{Title: p.Title, Slug: p.Slug, PublishedAt: pa}
		ctx.Next = ctx.NextPost
	}
	if idx >= 0 && idx < len(allContents)-1 {
		n := allContents[idx+1]
		na := time.Time{}
		if n.PublishedAt != nil {
			na = *n.PublishedAt
		}
		ctx.PrevPost = &template.PageSummary{Title: n.Title, Slug: n.Slug, PublishedAt: na}
		ctx.Prev = ctx.PrevPost
	}

	// Front-matter layout override: Hugo lets content specify `layout: foo` to
	// use layouts/foo.html instead of the default single-page template.
	// Lookup order: {type}/foo.html → foo.html → _default/foo.html.
	var layoutName string
	if fmLayoutVal, ok := fmParams["layout"].(string); ok && fmLayoutVal != "" {
		layoutName = resolveLayout(b.engine,
			c.Type+"/"+fmLayoutVal+".html",
			fmLayoutVal+".html",
			"_default/"+fmLayoutVal+".html",
		)
		if layoutName == "" {
			// Direct name match (theme may store it at root level without _default/).
			layoutName = b.engine.FindLayoutBySuffix("/" + fmLayoutVal + ".html")
		}
	}

	// Default Hugo single-page lookup order (most-specific → least-specific):
	//   layouts/{type}/single.html
	//   layouts/single.html          ← root-level (no _default/)
	//   layouts/_default/single.html
	//   any */single.html in theme   ← last-resort scan
	if layoutName == "" {
		layoutName = resolveLayout(b.engine,
			c.Type+"/single.html",
			"single.html",
			"_default/single.html",
		)
	}
	if layoutName == "" {
		layoutName = b.engine.FindLayoutBySuffix("/single.html")
	}
	if layoutName == "" {
		return "", fmt.Errorf("no single-page template found (tried %s/single.html, single.html, _default/single.html)", c.Type)
	}
	return b.engine.Render(layoutName, ctx)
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
		// Graceful degradation: if the block file is missing or unreadable, render
		// the page with an empty body rather than leaving no static file at all.
		// Without this, the content would appear in the list page (included in
		// allContents) but clicking through would return a 404.
		log.Printf("[ssg] warn: content %q has no readable block file (%v) — rendering empty body", c.Slug, err)
		rawMD = ""
	}

	// Parse Hugo-style front matter (YAML/TOML/JSON).
	// The params map is merged into ctx.Params so templates can access
	// custom fields via .Params.myField.  The stripped body is used for
	// markdown rendering so front matter doesn't appear in the HTML output.
	fmParams, mdBody := parseFrontMatter(rawMD)
	rawMD = mdBody // use body-only for rendering

	// Respect Hugo-style draft flag in front matter.
	// If `draft: true` is set, skip building this page so draft content
	// is not included in the static output even if the DB status is 'published'.
	if isDraft, _ := fmParams["draft"].(bool); isDraft {
		log.Printf("[ssg] skip draft page %q (front matter draft=true)", c.Slug)
		return nil
	}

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
	pageProt := contentpolicy.ProtectionFor(c.Visibility)
	needsDual := hasPaidBlocks || pageProt.Protected

	// Render full HTML: all sections, including paid ones
	fullHTML := b.renderSectionsToHTML(parsed.Sections, false)

	publishedAt := time.Time{}
	if c.PublishedAt != nil {
		publishedAt = *c.PublishedAt
	}

	relPermalink := "/" + strings.Trim(c.Slug, "/") + "/"
	permalink := strings.TrimRight(b.baseURL, "/") + relPermalink

	// Resolve section context for this page.
	secSlug := pageSection(c)
	var currentSection *template.SectionContext
	if b.sectionTree != nil {
		if secNode, ok := b.sectionTree[secSlug]; ok {
			sc := b.toSectionContext(secNode)
			currentSection = &sc
		}
	}

	// Populate Hugo-compatible URL fields on per-content tags and categories.
	siteBase2 := strings.TrimRight(b.baseURL, "/")
	cats2 := make([]template.CategoryContext, len(c.Categories))
	copy(cats2, c.Categories)
	for i2 := range cats2 {
		if cats2[i2].RelPermalink == "" {
			rel := "/categories/" + cats2[i2].Slug + "/"
			cats2[i2].RelPermalink = rel
			cats2[i2].URL = siteBase2 + rel
		}
	}
	tags2 := make([]template.TagContext, len(c.Tags))
	copy(tags2, c.Tags)
	for i2 := range tags2 {
		if tags2[i2].RelPermalink == "" {
			rel := "/tags/" + tags2[i2].Slug + "/"
			tags2[i2].RelPermalink = rel
			tags2[i2].URL = siteBase2 + rel
		}
	}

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
		Categories:    cats2,
		Tags:          tags2,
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
		// Section fields
		Section:        secSlug,
		CurrentSection: currentSection,
		Parent:         currentSection, // Hugo alias: .Parent == .CurrentSection for pages
	}

	// Merge front-matter params into ctx.Params.
	// DB-level fields (title, slug, etc.) take precedence over front matter.
	for k, v := range fmParams {
		ctx.Params[k] = v
	}
	stampCurationParams(ctx, c)

	// Populate custom taxonomy terms for this page (e.g. .Taxonomies.series).
	if taxDefs := b.activeTaxonomyDefs(); len(taxDefs) > 0 {
		ctx.Taxonomies = b.pageCustomTaxonomies(fmParams, taxDefs)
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

	// Front-matter layout override: Hugo lets content specify `layout: foo`.
	var layoutName string
	if fmLayoutVal, ok := fmParams["layout"].(string); ok && fmLayoutVal != "" {
		layoutName = resolveLayout(b.engine,
			c.Type+"/"+fmLayoutVal+".html",
			fmLayoutVal+".html",
			"_default/"+fmLayoutVal+".html",
		)
		if layoutName == "" {
			layoutName = b.engine.FindLayoutBySuffix("/" + fmLayoutVal + ".html")
		}
	}

	// Default Hugo single-page lookup order (most-specific → least-specific):
	//   layouts/{type}/single.html
	//   layouts/single.html          ← root-level (no _default/)
	//   layouts/_default/single.html
	//   any */single.html in theme   ← last-resort scan
	if layoutName == "" {
		layoutName = resolveLayout(b.engine,
			c.Type+"/single.html",
			"single.html",
			"_default/single.html",
		)
	}
	if layoutName == "" {
		layoutName = b.engine.FindLayoutBySuffix("/single.html")
	}
	if layoutName == "" {
		return fmt.Errorf("no single-page template found (tried %s/single.html, single.html, _default/single.html)", c.Type)
	}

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

	// 2. Blur version. Page-level gating blurs the WHOLE page (inline block blur
	// only protects marked sections and would leak the rest of a gated page).
	var blurHTML string
	if pageProt.Protected {
		blurCfg := blur.DefaultConfig()
		blurCfg.PreviewChars = 0
		blurHTML = `<div class="cms-paid-section cms-blurred">` +
			blur.HTML(fullHTML, blurCfg) +
			b.buildPaidCTA(c.RequiredTier) +
			`</div>`
	} else {
		blurHTML = b.renderSectionsToHTML(parsed.Sections, true)
	}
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
	return contentpolicy.ProtectionFor(visibility).Protected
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

// tierLevelForSlug resolves a visitor plan tier level by slug.
func (b *SSGBuilder) tierLevelForSlug(slug string) uint {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return 0
	}
	if b.preFetched != nil && b.preFetched.TierLevels != nil {
		if lvl, ok := b.preFetched.TierLevels[slug]; ok {
			return lvl
		}
	}
	if b.db == nil || b.tenantID == 0 {
		return 0
	}
	var lvl uint
	b.db.Raw(`SELECT COALESCE(tier_level, 0) FROM visitor_plans
		WHERE tenant_id = ? AND slug = ? AND status = 'active' LIMIT 1`, b.tenantID, slug).Scan(&lvl)
	return lvl
}

// writeAccessRules emits access-rules.json for the Go engine so the router can
// enforce page/block gating exactly like the Hugo build.
func (b *SSGBuilder) writeAccessRules(contents []ContentRecord) error {
	if b.outputDir == "" || b.tenantID == 0 {
		return nil
	}
	rules := make([]map[string]interface{}, 0)
	for _, c := range contents {
		if isBranchBundle(c) {
			continue
		}
		pageProt := contentpolicy.ProtectionFor(c.Visibility)
		rawMD, _ := b.readContentFile(c)
		parsed := block.ParseAccessTags(rawMD)
		blocks := make([]map[string]interface{}, 0)
		hasPaidOnce := false
		maxBlockTier := uint(0)
		for i, sec := range parsed.Sections {
			mode := ""
			switch sec.Access.Type {
			case "paid":
				mode = "subscription_required"
			case "paid_once":
				mode = "paid_once"
				hasPaidOnce = true
			default:
				continue
			}
			level := b.tierLevelForSlug(sec.Access.Tier)
			if level > maxBlockTier {
				maxBlockTier = level
			}
			blocks = append(blocks, map[string]interface{}{
				"block_id":            fmt.Sprintf("block-%d-%d", c.ID, i),
				"mode":                mode,
				"required_tier_level": level,
				"required_plan_ids":   []uint64{},
				"supports_paid_once":  mode == "paid_once",
			})
		}
		if !pageProt.Protected && len(blocks) == 0 {
			continue
		}
		pageMode := pageProt.Mode
		if !pageProt.Protected {
			pageMode = "mixed_blocks"
		}
		requiredTierLevel := uint(0)
		if pageProt.Mode == "tier_required" {
			requiredTierLevel = b.tierLevelForSlug(c.RequiredTier)
			if requiredTierLevel == 0 {
				requiredTierLevel = maxBlockTier
			}
		}
		rules = append(rules, map[string]interface{}{
			"rule_id":    fmt.Sprintf("route-%d", c.ID),
			"route_path": "/" + strings.Trim(c.Slug, "/") + "/",
			"content_id": c.ID,
			"page_access": map[string]interface{}{
				"mode":                pageMode,
				"required_tier_level": requiredTierLevel,
				"required_plan_ids":   []uint64{},
				"supports_paid_once":  pageProt.SupportsPaidOnce || hasPaidOnce,
			},
			"blocks": blocks,
		})
	}
	data, err := json.Marshal(map[string]interface{}{"rules": rules})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(b.outputDir, "access-rules.json"), data, 0o644)
}

// ---------------------------------------------------------------------------
// List pages (index with pagination)
// ---------------------------------------------------------------------------

func (b *SSGBuilder) buildListPages(site *template.SiteContext, contents []ContentRecord) error {
	// Globally-pinned content sorts first by Hugo weight (set from curation), then
	// the rest by published_at desc. Reads per-record Weight so it also applies in
	// prefetched builds. (report 11 §C)
	sortByWeight(contents)

	summaries := b.toPageSummaries(contents)
	totalPages := int(math.Ceil(float64(len(summaries)) / float64(b.perPage)))
	if totalPages == 0 {
		totalPages = 1
	}

	// Populate .Site.RegularPages / .Site.Pages for Hugo-compatible templates.
	site.RegularPages = summaries
	site.Pages = summaries

	// Hugo homepage template lookup order (most-specific → least-specific):
	//   layouts/index.html          – root-level (most Hugo community themes)
	//   layouts/home.html           – alias
	//   layouts/_default/index.html – _default variant
	//   layouts/_default/home.html  – alias
	//   layouts/_default/list.html  – generic list fallback
	//   layouts/_default/single.html – last resort (docs themes often only have this)
	homeTmpl := resolveLayout(b.engine,
		"index.html",
		"home.html",
		"_default/index.html",
		"_default/home.html",
		"_default/list.html",
		"_default/single.html",
	)

	// The list template is used for /list/ root and paginated /page/N/ pages.
	listTmpl := resolveListLayout(b.engine)

	homeRelPermalink := "/"
	homePermalink := strings.TrimRight(b.baseURL, "/") + "/"

	// Resolve root section context once; used for all paginated list pages.
	var rootSectionCtx *template.SectionContext
	var rootChildSections []template.SectionContext
	if b.sectionTree != nil {
		if root, ok := b.sectionTree[""]; ok {
			sc := b.toSectionContext(root)
			rootSectionCtx = &sc
			rootChildSections = sc.Sections
		}
	}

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
				Site:           site,
				Title:          site.Title,
				Excerpt:        site.Description,
				CoverImage:     site.Cover,
				Pages:          summaries[start:end],
				Paginator:      paginator,
				Kind:           "home",
				IsHome:         true,
				Permalink:      homePermalink,
				RelPermalink:   homeRelPermalink,
				CurrentSection: rootSectionCtx,
				Sections:       rootChildSections,
			}

			enrichListContext(homeCtx, b.baseURL)
			if homeTmpl == "" {
				log.Printf("[ssg] warn: no homepage template found (tried index.html, home.html, _default/index.html, _default/list.html, _default/single.html) — skipping homepage")
			} else {
				homeOut, err := b.engine.Render(homeTmpl, homeCtx)
				if err != nil {
					return fmt.Errorf("render homepage: %w", err)
				}
				if err := writeFile(filepath.Join(b.outputDir, "index.html"), homeOut); err != nil {
					return err
				}
			}

			// Write a /list/ stable copy for paginated browsing (/list/page/2/ etc.).
			// Skip gracefully when the theme provides no list template.
			if listTmpl == "" {
				log.Printf("[ssg] warn: no list template found — skipping /list/ index")
			} else {
				listCtx := &template.ListContext{
					Site:           site,
					Title:          site.Title,
					Excerpt:        site.Description,
					CoverImage:     site.Cover,
					Pages:          summaries[start:end],
					Paginator:      paginator,
					Kind:           "section",
					IsSection:      true,
					Permalink:      strings.TrimRight(b.baseURL, "/") + "/list/",
					RelPermalink:   "/list/",
					CurrentSection: rootSectionCtx,
					Sections:       rootChildSections,
				}
				enrichListContext(listCtx, b.baseURL)
				listOut, err := b.engine.Render(listTmpl, listCtx)
				if err != nil {
					return fmt.Errorf("render list page 1: %w", err)
				}
				if err := writeFile(filepath.Join(b.outputDir, "list", "index.html"), listOut); err != nil {
					return err
				}
			}
		} else {
			if listTmpl == "" {
				continue // no list template — skip paginated pages silently
			}
			pagePermalink := fmt.Sprintf("/page/%d/", page)
			ctx := &template.ListContext{
				Site:           site,
				Title:          site.Title,
				Excerpt:        site.Description,
				CoverImage:     site.Cover,
				Pages:          summaries[start:end],
				Paginator:      paginator,
				Kind:           "section",
				IsSection:      true,
				Permalink:      strings.TrimRight(b.baseURL, "/") + pagePermalink,
				RelPermalink:   pagePermalink,
				CurrentSection: rootSectionCtx,
				Sections:       rootChildSections,
			}
			enrichListContext(ctx, b.baseURL)
			out, err := b.engine.Render(listTmpl, ctx)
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
// Section list pages
// ---------------------------------------------------------------------------

// buildSectionListPages generates a paginated list page for every non-root
// section in the section tree.  For example, if the site has a "blog" section,
// this produces:
//
//	/blog/index.html
//	/blog/page/2/index.html
//	...
//
// The section node's metadata (Title / Description / CoverImage) takes
// precedence over site-level defaults, implementing the config priority:
//
//	branch bundle frontmatter > tenant settings > theme defaults
//
// Returns the total number of HTML files written.
func (b *SSGBuilder) buildSectionListPages(site *template.SiteContext) (int, error) {
	if b.sectionTree == nil {
		return 0, nil
	}

	written := 0

	// Collect non-root section slugs in sorted order for deterministic output.
	slugs := make([]string, 0, len(b.sectionTree))
	for slug := range b.sectionTree {
		if slug != "" {
			slugs = append(slugs, slug)
		}
	}
	sort.Strings(slugs)

	for _, secSlug := range slugs {
		node := b.sectionTree[secSlug]

		// Collect all pages that belong to this section or any of its
		// descendants so the section list is comprehensive.
		allPages := b.collectSectionPages(node)
		// Render even when empty: a section that temporarily has no in-scope
		// content should still answer 200 (with an empty list), not 404.

		// Sort pages by published_at desc.
		sort.Slice(allPages, func(i, j int) bool {
			return allPages[i].PublishedAt.After(allPages[j].PublishedAt)
		})

		totalPages := int(math.Ceil(float64(len(allPages)) / float64(b.perPage)))
		if totalPages == 0 {
			totalPages = 1
		}

		// Metadata: branch bundle > tenant site settings.
		title := node.Title
		if title == "" {
			title = site.Title
		}
		description := node.Description
		if description == "" {
			description = site.Description
		}
		coverImage := node.CoverImage
		if coverImage == "" {
			coverImage = site.Cover
		}

		sc := b.toSectionContext(node)
		sectionCtxPtr := &sc

		// Layout lookup (Hugo-compatible):
		//   layouts/{secSlug}/list.html  →  layouts/section/list.html
		//   →  _default/list.html  →  _default/single.html
		layoutName := resolveListLayout(b.engine,
			secSlug+"/list.html",
			"section/list.html",
		)
		if layoutName == "" {
			log.Printf("[ssg] warn: no list template for section %q — skipping section list page", secSlug)
			continue
		}

		for page := 1; page <= totalPages; page++ {
			start := (page - 1) * b.perPage
			end := start + b.perPage
			if end > len(allPages) {
				end = len(allPages)
			}

			secRelPermalink := "/" + strings.Trim(secSlug, "/") + "/"
			var relPermalink string
			if page == 1 {
				relPermalink = secRelPermalink
			} else {
				relPermalink = fmt.Sprintf("%spage/%d/", secRelPermalink, page)
			}

			paginator := b.buildPaginator(page, totalPages, secSlug)

			ctx := &template.ListContext{
				Site:           site,
				Title:          title,
				Slug:           secSlug,
				Excerpt:        description,
				CoverImage:     coverImage,
				Pages:          allPages[start:end],
				Paginator:      paginator,
				Kind:           "section",
				IsSection:      true,
				Permalink:      strings.TrimRight(b.baseURL, "/") + relPermalink,
				RelPermalink:   relPermalink,
				CurrentSection: sectionCtxPtr,
				Sections:       sc.Sections,
			}
			enrichListContext(ctx, b.baseURL)

			out, err := b.engine.Render(layoutName, ctx)
			if err != nil {
				return written, fmt.Errorf("render section %q page %d: %w", secSlug, page, err)
			}

			var outPath string
			if page == 1 {
				outPath = filepath.Join(b.outputDir, filepath.FromSlash(secSlug), "index.html")
			} else {
				outPath = filepath.Join(b.outputDir, filepath.FromSlash(secSlug), "page", fmt.Sprintf("%d", page), "index.html")
			}
			if err := writeFile(outPath, out); err != nil {
				return written, err
			}
			written++
		}
	}

	return written, nil
}

// collectSectionPages gathers all PageSummary entries from a section node and
// all its descendant nodes recursively.  This gives a section list page its
// "full subtree" page set (matching Hugo's behaviour where /blog/ lists all
// pages under blog/, including blog/tutorials/).
func (b *SSGBuilder) collectSectionPages(node *sectionNode) []template.PageSummary {
	out := make([]template.PageSummary, len(node.Pages))
	copy(out, node.Pages)
	for _, child := range node.Children {
		out = append(out, b.collectSectionPages(child)...)
	}
	return out
}

// ---------------------------------------------------------------------------
// Custom taxonomy (theme-defined beyond built-in categories/tags)
// ---------------------------------------------------------------------------

// builtinTaxonomySingulars is the set of singular forms that map to the
// built-in category/tag pipeline.  They are excluded from custom taxonomy
// scanning so we don't double-process them.
var builtinTaxonomySingulars = map[string]bool{
	"tag": true, "tags": true,
	"category": true, "categories": true,
}

// slugifyTerm converts a taxonomy term display name into a URL-safe slug.
//
//	"Go Basics"     → "go-basics"
//	"C++ Advanced"  → "c-advanced"
//	"  Vue.js  "    → "vuejs"
func slugifyTerm(name string) string {
	var buf strings.Builder
	prevDash := true // suppress leading dash
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			buf.WriteRune(r)
			prevDash = false
		default:
			if !prevDash {
				buf.WriteByte('-')
				prevDash = true
			}
		}
	}
	s := buf.String()
	return strings.TrimRight(s, "-")
}

// taxTermAccum accumulates pages per taxonomy term during a build scan.
type taxTermAccum struct {
	name  string // original display name (first-seen wins)
	pages []template.PageSummary
}

// activeTaxonomyDefs returns the custom taxonomy definitions from the active
// theme config, excluding built-in categories and tags.
// Returns nil when no custom taxonomies are configured.
func (b *SSGBuilder) activeTaxonomyDefs() map[string]string {
	if b.activeThemeCfg == nil || len(b.activeThemeCfg.Taxonomies) == 0 {
		return nil
	}
	defs := make(map[string]string, len(b.activeThemeCfg.Taxonomies))
	for singular, plural := range b.activeThemeCfg.Taxonomies {
		s := strings.ToLower(strings.TrimSpace(singular))
		p := strings.ToLower(strings.TrimSpace(plural))
		if s == "" || p == "" {
			continue
		}
		if builtinTaxonomySingulars[s] || builtinTaxonomySingulars[p] {
			continue
		}
		defs[s] = p
	}
	return defs
}

// extractCustomTaxonomies scans all content records, reads their front matter,
// and groups pages by taxonomy term.
//
// Returns a two-level map: plural → (term-slug → accum).
// The outer key is the plural URL form (e.g. "series").
// The inner key is the slugified term (e.g. "go-basics").
func (b *SSGBuilder) extractCustomTaxonomies(
	contents []ContentRecord,
	defs map[string]string, // singular → plural
) map[string]map[string]*taxTermAccum {
	// Build a set of all singular names so we can match against frontmatter keys.
	// We look up both the singular and plural key in frontmatter for flexibility:
	//   series: ["Go Basics"]  — singular (Hugo style)
	//   series: "Go Basics"    — single string
	//   authors: ["Alice"]     — plural key also accepted
	pluralToSingular := make(map[string]string, len(defs))
	for singular, plural := range defs {
		pluralToSingular[plural] = singular
	}

	// result: plural → termSlug → accum
	result := make(map[string]map[string]*taxTermAccum, len(defs))
	for _, plural := range defs {
		result[plural] = make(map[string]*taxTermAccum)
	}

	for _, c := range contents {
		if isBranchBundle(c) {
			continue
		}

		// Read frontmatter — expensive but unavoidable for custom taxonomies since
		// these fields are not stored in the DB.  The file is also read by
		// buildOneSinglePage later; we accept the double-read to keep Build()
		// simple.  A future optimisation could cache parsed front matter.
		rawMD, err := b.readContentFile(c)
		if err != nil {
			continue
		}
		fm, _ := parseFrontMatter(rawMD)
		if len(fm) == 0 {
			continue
		}

		// Build page summary once; reused across multiple taxonomies.
		var summary *template.PageSummary
		makeSummary := func() *template.PageSummary {
			if summary != nil {
				return summary
			}
			pa := time.Time{}
			if c.PublishedAt != nil {
				pa = *c.PublishedAt
			}
			relPermalink := "/" + strings.Trim(c.Slug, "/") + "/"
			s := &template.PageSummary{
				Title:        c.Title,
				Slug:         c.Slug,
				Excerpt:      c.Excerpt,
				CoverImage:   c.CoverImage,
				Author:       template.AuthorContext{ID: uint(c.AuthorID), DisplayName: c.AuthorName, AvatarURL: c.AuthorAvatar},
				PublishedAt:  pa,
				ReadTime:     estimateReadTime(c.Excerpt),
				Type:         c.Type,
				Permalink:    strings.TrimRight(b.baseURL, "/") + relPermalink,
				RelPermalink: relPermalink,
				Categories:   c.Categories,
				Tags:         c.Tags,
			}
			summary = s
			return s
		}

		// Try both singular and plural key names for each taxonomy.
		for singular, plural := range defs {
			termNames := extractStringSlice(fm, singular)
			if len(termNames) == 0 {
				termNames = extractStringSlice(fm, plural)
			}
			for _, name := range termNames {
				name = strings.TrimSpace(name)
				if name == "" {
					continue
				}
				slug := slugifyTerm(name)
				if slug == "" {
					continue
				}
				bySlug := result[plural]
				if bySlug[slug] == nil {
					bySlug[slug] = &taxTermAccum{name: name}
				}
				ps := *makeSummary()
				bySlug[slug].pages = append(bySlug[slug].pages, ps)
			}
		}
	}
	return result
}

// extractStringSlice reads a frontmatter value that may be either
// a []interface{} (YAML list) or a plain string, and returns []string.
func extractStringSlice(fm map[string]interface{}, key string) []string {
	v, ok := fm[key]
	if !ok {
		return nil
	}
	switch val := v.(type) {
	case string:
		if val != "" {
			return []string{val}
		}
	case []interface{}:
		out := make([]string, 0, len(val))
		for _, item := range val {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	case []string:
		return val
	}
	return nil
}

// buildCustomTaxonomyPages generates Hugo-compatible taxonomy pages for every
// custom taxonomy declared in the active theme's Taxonomies map.
//
// For each taxonomy (e.g. "series") it produces:
//
//	/{plural}/            — taxonomy list page  (Kind="taxonomy") listing all terms
//	/{plural}/{term}/     — taxonomy term page  (Kind="term")    listing pages in that term
//
// It also populates site.Taxonomies so templates can enumerate all terms via
// .Site.Taxonomies.series, etc.
func (b *SSGBuilder) buildCustomTaxonomyPages(site *template.SiteContext, contents []ContentRecord) error {
	defs := b.activeTaxonomyDefs()
	if len(defs) == 0 {
		return nil // no custom taxonomies configured
	}

	rawData := b.extractCustomTaxonomies(contents, defs)

	// Initialise site-level taxonomy map.
	if site.Taxonomies == nil {
		site.Taxonomies = make(map[string][]template.TaxonomyTerm, len(defs))
	}

	// Iterate in deterministic order.
	plurals := make([]string, 0, len(defs))
	for _, p := range defs {
		plurals = append(plurals, p)
	}
	sort.Strings(plurals)

	for _, plural := range plurals {
		bySlug := rawData[plural]
		if len(bySlug) == 0 {
			continue // no content uses this taxonomy
		}

		// Sort terms by name for stable output.
		termSlugs := make([]string, 0, len(bySlug))
		for s := range bySlug {
			termSlugs = append(termSlugs, s)
		}
		sort.Strings(termSlugs)

		// Build the full TaxonomyTerm slice for .Site.Taxonomies.
		siteTerms := make([]template.TaxonomyTerm, 0, len(termSlugs))
		for _, termSlug := range termSlugs {
			acc := bySlug[termSlug]
			relPermalink := "/" + plural + "/" + termSlug + "/"
			siteTerms = append(siteTerms, template.TaxonomyTerm{
				Name:         acc.name,
				Slug:         termSlug,
				Count:        len(acc.pages),
				RelPermalink: relPermalink,
				Permalink:    strings.TrimRight(b.baseURL, "/") + relPermalink,
			})
		}
		site.Taxonomies[plural] = siteTerms

		// --- Taxonomy list page: /{plural}/ ---
		//
		// Layout lookup (Hugo-compatible):
		//   layouts/{plural}/list.html
		//   layouts/taxonomy/list.html
		//   layouts/_default/list.html  →  _default/single.html
		taxListLayout := resolveListLayout(b.engine,
			plural+"/list.html",
			"taxonomy/list.html",
		)
		taxRelPermalink := "/" + plural + "/"
		if taxListLayout == "" {
			log.Printf("[ssg] warn: no list template for taxonomy %q — skipping taxonomy list page", plural)
		} else {
			taxListCtx := &template.ListContext{
				Site:         site,
				Title:        strings.Title(plural), //nolint:staticcheck // acceptable for display names
				Excerpt:      site.Description,
				Slug:         plural,
				Taxonomy:     plural,
				Kind:         "taxonomy",
				IsSection:    true,
				RelPermalink: taxRelPermalink,
				Permalink:    strings.TrimRight(b.baseURL, "/") + taxRelPermalink,
				Terms:        siteTerms,
			}
			enrichListContext(taxListCtx, b.baseURL)
			taxListOut, err := b.engine.Render(taxListLayout, taxListCtx)
			if err != nil {
				return fmt.Errorf("render taxonomy list %q: %w", plural, err)
			}
			if err := writeFile(filepath.Join(b.outputDir, plural, "index.html"), taxListOut); err != nil {
				return err
			}
		}

		// --- Taxonomy term pages: /{plural}/{term}/ ---
		//
		// Layout lookup (Hugo-compatible):
		//   layouts/{plural}/terms.html
		//   layouts/taxonomy/terms.html
		//   layouts/_default/list.html  →  _default/single.html
		termLayout := resolveListLayout(b.engine,
			plural+"/terms.html",
			"taxonomy/terms.html",
		)
		if termLayout == "" {
			log.Printf("[ssg] warn: no term template for taxonomy %q — skipping term pages", plural)
			continue
		}

		for _, termSlug := range termSlugs {
			acc := bySlug[termSlug]

			// Sort term pages by published_at desc.
			sort.Slice(acc.pages, func(i, j int) bool {
				return acc.pages[i].PublishedAt.After(acc.pages[j].PublishedAt)
			})

			totalPages := int(math.Ceil(float64(len(acc.pages)) / float64(b.perPage)))
			if totalPages == 0 {
				totalPages = 1
			}

			termRelPermalink := "/" + plural + "/" + termSlug + "/"

			for page := 1; page <= totalPages; page++ {
				start := (page - 1) * b.perPage
				end := start + b.perPage
				if end > len(acc.pages) {
					end = len(acc.pages)
				}

				var relPermalink string
				if page == 1 {
					relPermalink = termRelPermalink
				} else {
					relPermalink = fmt.Sprintf("%spage/%d/", termRelPermalink, page)
				}

				termCtx := &template.ListContext{
					Site:         site,
					Title:        acc.name,
					Excerpt:      site.Description,
					Slug:         plural + "/" + termSlug,
					Pages:        acc.pages[start:end],
					Paginator:    b.buildPaginator(page, totalPages, plural+"/"+termSlug),
					Term:         acc.name,
					Taxonomy:     plural,
					Kind:         "term",
					IsSection:    true,
					RelPermalink: relPermalink,
					Permalink:    strings.TrimRight(b.baseURL, "/") + relPermalink,
				}
				enrichListContext(termCtx, b.baseURL)

				out, err := b.engine.Render(termLayout, termCtx)
				if err != nil {
					return fmt.Errorf("render taxonomy term %q/%q page %d: %w", plural, termSlug, page, err)
				}

				var outPath string
				if page == 1 {
					outPath = filepath.Join(b.outputDir, plural, termSlug, "index.html")
				} else {
					outPath = filepath.Join(b.outputDir, plural, termSlug, "page", fmt.Sprintf("%d", page), "index.html")
				}
				if err := writeFile(outPath, out); err != nil {
					return err
				}
			}
		}
	}

	return nil
}

// pageCustomTaxonomies returns the TaxonomyTerm slices for a single page's
// custom taxonomy membership.  The returned map is keyed by plural form.
// It reads front matter from rawFM (already parsed by the caller).
func (b *SSGBuilder) pageCustomTaxonomies(
	rawFM map[string]interface{},
	defs map[string]string, // singular → plural (from activeTaxonomyDefs)
) map[string][]template.TaxonomyTerm {
	if len(defs) == 0 || len(rawFM) == 0 {
		return nil
	}
	result := make(map[string][]template.TaxonomyTerm)
	for singular, plural := range defs {
		names := extractStringSlice(rawFM, singular)
		if len(names) == 0 {
			names = extractStringSlice(rawFM, plural)
		}
		if len(names) == 0 {
			continue
		}
		terms := make([]template.TaxonomyTerm, 0, len(names))
		for _, name := range names {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			slug := slugifyTerm(name)
			if slug == "" {
				continue
			}
			relPermalink := "/" + plural + "/" + slug + "/"
			terms = append(terms, template.TaxonomyTerm{
				Name:         name,
				Slug:         slug,
				RelPermalink: relPermalink,
				Permalink:    strings.TrimRight(b.baseURL, "/") + relPermalink,
			})
		}
		if len(terms) > 0 {
			result[plural] = terms
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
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
		// Per-category pinning when available (db build); else global weight.
		if b.curations != nil && len(b.curations.pinnedScope["category:"+slug]) > 0 {
			sortByPin(items, b.curations.pinnedScope["category:"+slug])
		} else {
			sortByWeight(items)
		}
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

			// Hugo standard: categories live under /categories/ (plural).
			catRelPermalink := "/categories/" + slug + "/"
			ctx := &template.ListContext{
				Site:         site,
				Title:        meta.Name,
				Excerpt:      site.Description,
				CoverImage:   site.Cover,
				Pages:        summaries[start:end],
				Paginator:    b.buildPaginator(page, totalPages, "categories/"+slug),
				Term:         meta.Name,
				Taxonomy:     "categories",
				Kind:         "term",
				IsSection:    true,
				RelPermalink: catRelPermalink,
				Permalink:    strings.TrimRight(b.baseURL, "/") + catRelPermalink,
			}
			enrichListContext(ctx, b.baseURL)

			layoutName := resolveListLayout(b.engine,
				"taxonomy/category.html",
				"categories/category.html",
			)
			if layoutName == "" {
				log.Printf("[ssg] warn: no category template — skipping category %q", slug)
				break // skip all pages for this category
			}

			out, err := b.engine.Render(layoutName, ctx)
			if err != nil {
				return fmt.Errorf("render category %q page %d: %w", slug, page, err)
			}

			var outPath string
			if page == 1 {
				outPath = filepath.Join(b.outputDir, "categories", slug, "index.html")
			} else {
				outPath = filepath.Join(b.outputDir, "categories", slug, "page", fmt.Sprintf("%d", page), "index.html")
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
		if b.curations != nil && len(b.curations.pinnedScope["tag:"+slug]) > 0 {
			sortByPin(items, b.curations.pinnedScope["tag:"+slug])
		} else {
			sortByWeight(items)
		}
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

			// Hugo standard: tags live under /tags/ (plural).
			tagRelPermalink := "/tags/" + slug + "/"
			ctx := &template.ListContext{
				Site:         site,
				Title:        meta.Name,
				Excerpt:      site.Description,
				CoverImage:   site.Cover,
				Pages:        summaries[start:end],
				Paginator:    b.buildPaginator(page, totalPages, "tags/"+slug),
				Term:         meta.Name,
				Taxonomy:     "tags",
				Kind:         "term",
				IsSection:    true,
				RelPermalink: tagRelPermalink,
				Permalink:    strings.TrimRight(b.baseURL, "/") + tagRelPermalink,
			}
			enrichListContext(ctx, b.baseURL)

			layoutName := resolveListLayout(b.engine,
				"taxonomy/tag.html",
				"tags/tag.html",
			)
			if layoutName == "" {
				log.Printf("[ssg] warn: no tag template — skipping tag %q", slug)
				break // skip all pages for this tag
			}

			out, err := b.engine.Render(layoutName, ctx)
			if err != nil {
				return fmt.Errorf("render tag %q page %d: %w", slug, page, err)
			}

			var outPath string
			if page == 1 {
				outPath = filepath.Join(b.outputDir, "tags", slug, "index.html")
			} else {
				outPath = filepath.Join(b.outputDir, "tags", slug, "page", fmt.Sprintf("%d", page), "index.html")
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

	defaultLang := normalizeLangCode(site.Language.Lang)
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

// langDisplayName returns a human-readable display name for a BCP47 language tag.
func langDisplayName(lang string) string {
	switch strings.ToLower(strings.TrimSpace(lang)) {
	case "zh", "zh-cn", "zh-hans":
		return "中文"
	case "zh-tw", "zh-hk", "zh-hant":
		return "繁體中文"
	case "en", "en-us", "en-gb":
		return "English"
	case "ja":
		return "日本語"
	case "ko":
		return "한국어"
	case "fr":
		return "Français"
	case "de":
		return "Deutsch"
	case "es":
		return "Español"
	case "pt", "pt-br":
		return "Português"
	case "ru":
		return "Русский"
	case "ar":
		return "العربية"
	default:
		if lang == "" {
			return ""
		}
		return lang
	}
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
		// Defensive: skip non-published content.  The DB query already filters
		// by status='published', but this guard ensures that stale pre-fetched data
		// or test fixtures with draft records never surface in list pages.
		if c.Status != "" && c.Status != "published" {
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
			Weight:       c.Weight,
			Featured:     c.Featured,
			Recommended:  c.Recommended,
			Pinned:       c.Pinned,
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

// enrichListContext fills in Hugo-compatible alias fields on a ListContext after
// the core fields have been set.  Call this before rendering every list page so
// community themes can use .Date, .Lastmod, .Description, .Scratch, .LinkTitle
// and .RSSLink without hitting nil-pointer errors.
func enrichListContext(ctx *template.ListContext, baseURL string) {
	if ctx == nil {
		return
	}
	// Date / Lastmod: derive from the first/last page if available.
	if len(ctx.Pages) > 0 {
		if ctx.Date.IsZero() {
			ctx.Date = ctx.Pages[0].PublishedAt
		}
		last := ctx.Pages[len(ctx.Pages)-1]
		if ctx.Lastmod.IsZero() {
			ctx.Lastmod = last.PublishedAt
		}
	}
	if ctx.Description == "" {
		ctx.Description = ctx.Excerpt
	}
	if ctx.Summary == "" {
		ctx.Summary = ctx.Excerpt
	}
	if ctx.LinkTitle == "" {
		ctx.LinkTitle = ctx.Title
	}
	if ctx.UniqueID == "" && ctx.Slug != "" {
		ctx.UniqueID = ctx.Slug
	}
	if ctx.RSSLink == "" {
		ctx.RSSLink = strings.TrimRight(baseURL, "/") + "/index.xml"
	}
	if ctx.Scratch == nil {
		ctx.Scratch = template.NewScratchForTest()
	}
	// Ensure Params is never nil so {{ .Params.foo }} doesn't panic.
	if ctx.Params == nil {
		ctx.Params = make(map[string]interface{})
	}
}

// htmlTagRE matches HTML tags for plain-text extraction.
var htmlTagRE = regexp.MustCompile(`<[^>]+>`)

// stripHTMLTags removes all HTML tags from s, returning plain text.
// Used to populate PageContext.Plain for themes that need plain-text snippets.
func stripHTMLTags(s string) string {
	plain := htmlTagRE.ReplaceAllString(s, "")
	// Decode HTML entities (&amp; → &, &lt; → <, etc.)
	return stdhtml.UnescapeString(plain)
}
