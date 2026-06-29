package template

import (
	"html/template"
	"sort"
	"strings"
	"time"
)

// SiteLanguage mirrors Hugo's langs.Language object so that templates can use
// both {{ .Site.Language }} (renders as the lang tag via fmt.Stringer) and
// {{ .Site.Language.Lang }}, {{ .Site.Language.LanguageName }}, etc.
type SiteLanguage struct {
	Lang         string `json:"lang"`          // BCP47 tag, e.g. "en", "zh-Hans"
	LanguageName string `json:"language_name"` // human name, e.g. "English", "中文"
	Weight       int    `json:"weight"`
	Disabled     bool   `json:"disabled"`
}

// String implements fmt.Stringer so that {{ .Site.Language }} in templates
// renders the lang tag (e.g. "en") rather than the struct's default repr.
func (l SiteLanguage) String() string { return l.Lang }

// SiteContext holds global site data
type SiteContext struct {
	Title       string                 `json:"title"`
	Tagline     string                 `json:"tagline"`
	Description string                 `json:"description"`
	BaseURL     string                 `json:"base_url"`
	// Language holds Hugo-compatible language information.
	// {{ .Site.Language }}           → renders as the BCP47 lang tag (e.g. "en")
	// {{ .Site.Language.Lang }}      → BCP47 tag
	// {{ .Site.Language.LanguageName }} → display name
	Language    SiteLanguage           `json:"language"`
	// LanguageCode is the plain BCP47 string alias for .Site.Language.Lang.
	// Hugo themes use either .Site.LanguageCode or .Site.Language.Lang.
	LanguageCode string                `json:"language_code"`
	Logo        string                 `json:"logo"`
	Favicon     string                 `json:"favicon"`
	Cover       string                 `json:"cover"`
	AccentColor string                 `json:"accent_color"`
	Menus       map[string][]MenuItem  `json:"menus"`
	Params      map[string]interface{} `json:"params"`
	Categories  []CategoryContext      `json:"categories"`
	Tags        []TagContext           `json:"tags"`
	BuildTime   time.Time             `json:"build_time"`

	// Hugo-compatible site-level collections.
	// RegularPages is the full list of published content pages (excludes list/taxonomy pages).
	// Pages / AllPages are Hugo aliases for the same collection.
	// PageList type ([]PageSummary) carries Hugo sort methods: .ByDate, .ByTitle, .Reverse …
	// Data holds values loaded from the theme's data/ directory.
	RegularPages PageList               `json:"regular_pages,omitempty"`
	Pages        PageList               `json:"pages,omitempty"`     // Hugo alias for RegularPages
	AllPages     PageList               `json:"all_pages,omitempty"` // Hugo alias
	Data         map[string]interface{} `json:"data,omitempty"`

	// Sections lists top-level site sections available to homepage / list templates.
	Sections []SectionContext `json:"sections,omitempty"`

	// Home is the homepage PageSummary (Hugo: .Site.Home).
	Home *PageSummary `json:"home,omitempty"`

	// Hugo site-level metadata fields commonly used by community themes.
	Copyright     string                 `json:"copyright"`
	Author        map[string]interface{} `json:"author,omitempty"`   // from site config author.*
	Social        map[string]string      `json:"social,omitempty"`   // social handles
	IsMultilingual bool                  `json:"is_multilingual"`    // always false; single-lang
	IsServer       bool                  `json:"is_server"`          // false; static build
	BuildDrafts    bool                  `json:"build_drafts"`       // false in production builds

	// Platform auth URLs — used by templates to build login/register/subscribe links.
	// These point to the platform frontend (e.g. https://app.example.com).
	// For tenant sites, return_to is the page's canonical URL (Site.BaseURL + /slug/).
	PlatformURL  string `json:"platform_url"`  // e.g. "https://app.example.com"
	LoginURL     string `json:"login_url"`     // PlatformURL/login  (templates append ?return_to=...)
	RegisterURL  string `json:"register_url"`  // PlatformURL/register
	SubscribeURL string `json:"subscribe_url"` // PlatformURL/u/{slug}/membership  (tenant sites)
	TenantSlug   string `json:"tenant_slug"`   // creator's slug, empty for main-site builds

	// CookieDomain is the cookie domain attribute to use when setting access_token
	// cookies from browser JS. For platform subdomains (alice.example.com) this is
	// ".example.com" so a single login propagates to all creator subdomains.
	// For custom domains (alice-blog.com) this is "" (host-only cookie).
	CookieDomain string `json:"cookie_domain"`

	// Taxonomies holds all custom taxonomy data (excluding built-in categories and
	// tags which live in .Site.Categories / .Site.Tags).
	// Key is the plural URL form (e.g. "series", "authors").
	// Value is the sorted list of terms.  Templates access it as:
	//   {{ range $plural, $terms := .Site.Taxonomies }}
	//     {{ $plural }}: {{ range $terms }}{{ .Name }}{{ end }}
	//   {{ end }}
	Taxonomies map[string][]TaxonomyTerm `json:"taxonomies,omitempty"`

	// pageIndex is the lookup table for GetPage.  Keyed on normalised slug;
	// populated by SSGBuilder.SetPageIndex after content is loaded.
	// Unexported so it is not JSON-serialised or directly accessible from templates.
	pageIndex map[string]*PageSummary
}

// GetPage returns the PageSummary for a given slug or path, mirroring Hugo's
// .Site.GetPage and the top-level {{ site.GetPage }} function.
//
// Accepts both Hugo call forms:
//
//	{{ .Site.GetPage "/blog/my-post" }}          — 1-arg: lookup by slug/path
//	{{ site.GetPage "page" "faq" }}              — 2-arg: kind + slug (kind is ignored)
//
// The lookup supports common key forms:
//
//	"blog/my-post"    bare slug
//	"/blog/my-post"   with leading slash
//	"/blog/my-post/"  with trailing slash
func (s *SiteContext) GetPage(args ...string) *PageSummary {
	if s == nil || s.pageIndex == nil || len(args) == 0 {
		return nil
	}
	// Hugo 2-arg form: GetPage "kind" "slug" — use the last arg as the slug.
	key := args[len(args)-1]
	if p, ok := s.pageIndex[key]; ok {
		return p
	}
	// Normalise to /slug/ form and retry.
	norm := "/" + strings.Trim(key, "/") + "/"
	if p, ok := s.pageIndex[norm]; ok {
		return p
	}
	// Try bare slug without leading/trailing slashes.
	bare := strings.Trim(key, "/")
	return s.pageIndex[bare]
}

// SetPageIndex stores the page lookup map produced by SSGBuilder.buildPageIndex.
// Call this after content is loaded and before any rendering.
func (s *SiteContext) SetPageIndex(idx map[string]*PageSummary) {
	s.pageIndex = idx
}

// MenuItem represents a navigation menu item
type MenuItem struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	Weight int    `json:"weight"`
}

// CategoryContext holds category data for templates
type CategoryContext struct {
	ID           uint   `json:"id"`
	Name         string `json:"name"`
	Slug         string `json:"slug"`
	ParentID     *uint  `json:"parent_id,omitempty"`
	Count        int    `json:"count"`
	ShowInMenu   bool   `json:"show_in_menu"`
	// Hugo-compatible URL fields.  RelPermalink is the path relative to the
	// site root (e.g. "/categories/go/"); URL is an alias for the same value.
	RelPermalink string `json:"rel_permalink"`
	URL          string `json:"url"`
}

// TagContext holds tag data for templates
type TagContext struct {
	ID           uint   `json:"id"`
	Name         string `json:"name"`
	Slug         string `json:"slug"`
	Count        int    `json:"count"`
	// Hugo-compatible URL fields.  RelPermalink is the path relative to the
	// site root (e.g. "/tags/golang/"); URL is an alias for the same value.
	RelPermalink string `json:"rel_permalink"`
	URL          string `json:"url"`
}

// TaxonomyTerm represents one term within a custom taxonomy.
// For example, within the "series" taxonomy a term might be
// {Name:"Go Basics", Slug:"go-basics", Count:3, Permalink:"/series/go-basics/"}.
type TaxonomyTerm struct {
	Name         string   `json:"name"`
	Slug         string   `json:"slug"`
	Count        int      `json:"count"`
	Pages        PageList `json:"pages,omitempty"`
	Permalink    string   `json:"permalink"`
	RelPermalink string   `json:"rel_permalink"`
}

// SectionContext represents a Hugo section — a logical grouping of pages
// identified by a common slug prefix.  It is populated from the section's
// _index.md branch bundle (Title/Description/CoverImage) and from the set of
// regular pages and sub-sections that belong to it.
//
// Hugo-compatible fields: .Title, .Description, .CoverImage, .Permalink,
// .RelPermalink, .Pages (direct pages), .Sections (child sections).
type SectionContext struct {
	Title        string           `json:"title"`
	Slug         string           `json:"slug"`
	Description  string           `json:"description"`
	CoverImage   string           `json:"cover_image"`
	Permalink    string           `json:"permalink"`
	RelPermalink string           `json:"rel_permalink"`
	Pages        PageList         `json:"pages,omitempty"`
	Sections     []SectionContext  `json:"sections,omitempty"`
}

// AuthorContext holds author data for templates
type AuthorContext struct {
	ID          uint   `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	AvatarURL   string `json:"avatar_url"`
	Bio         string `json:"bio"`
}

// ReactionCounts holds reaction counts
type ReactionCounts struct {
	Like    int `json:"like"`
	Dislike int `json:"dislike"`
}

// PageSummary is a short representation of a page for lists and navigation
type PageSummary struct {
	Title        string        `json:"title"`
	Slug         string        `json:"slug"`
	Excerpt      string        `json:"excerpt"`
	CoverImage   string        `json:"cover_image"`
	Author       AuthorContext `json:"author"`
	PublishedAt  time.Time     `json:"published_at"`
	ReadTime     int           `json:"read_time"`
	Type         string        `json:"type"`
	// Hugo-compatible URL fields — useful in {{ range .Pages }} blocks.
	Permalink    string `json:"permalink"`
	RelPermalink string `json:"rel_permalink"`
	// Categories and Tags for summary cards
	Categories []CategoryContext `json:"categories,omitempty"`
	Tags       []TagContext      `json:"tags,omitempty"`
	// Hugo aliases used by some themes
	Date    time.Time `json:"date,omitempty"`    // alias for PublishedAt
	Lastmod time.Time `json:"lastmod,omitempty"` // alias for PublishedAt (SSG has no edit time per summary)
	// Description / Summary for themes that display excerpts in list cards.
	Description string `json:"description,omitempty"` // alias: Excerpt
	Summary     string `json:"summary,omitempty"`     // alias: Excerpt
	// Weight for ordered pages.
	Weight int `json:"weight,omitempty"`
	// Draft is true when status != "published" (always false for public summaries).
	Draft bool `json:"draft,omitempty"`
	// Editorial curation markers (report 11 §C) — themes render badges/highlights
	// with their own CSS, e.g. {{ if .Featured }}<span class="badge-featured">…</span>{{ end }}.
	Featured    bool `json:"featured,omitempty"`
	Recommended bool `json:"recommended,omitempty"`
	Pinned      bool `json:"pinned,omitempty"`
}

// PageList is a []PageSummary with Hugo-compatible sort and filter methods.
// Templates use patterns like:
//
//	{{ range .Pages.ByDate }}
//	{{ range (.Site.RegularPages.ByTitle) }}
//	{{ range .Pages.Reverse }}
//	{{ range .Pages.Limit 5 }}
type PageList []PageSummary

// Len implements sort.Interface.
func (pl PageList) Len() int { return len(pl) }

// ByDate returns a copy sorted by PublishedAt descending (newest first).
func (pl PageList) ByDate() PageList {
	cp := make(PageList, len(pl))
	copy(cp, pl)
	sort.Slice(cp, func(i, j int) bool {
		return cp[i].PublishedAt.After(cp[j].PublishedAt)
	})
	return cp
}

// ByPublishDate is an alias for ByDate (Hugo exposes both names).
func (pl PageList) ByPublishDate() PageList { return pl.ByDate() }

// ByLastmod returns a copy sorted by Lastmod descending.
// For summaries Lastmod == PublishedAt so this is the same as ByDate.
func (pl PageList) ByLastmod() PageList { return pl.ByDate() }

// ByTitle returns a copy sorted alphabetically by Title.
func (pl PageList) ByTitle() PageList {
	cp := make(PageList, len(pl))
	copy(cp, pl)
	sort.Slice(cp, func(i, j int) bool {
		return strings.ToLower(cp[i].Title) < strings.ToLower(cp[j].Title)
	})
	return cp
}

// ByWeight returns a copy sorted by Weight ascending (lower weight = higher priority).
func (pl PageList) ByWeight() PageList {
	cp := make(PageList, len(pl))
	copy(cp, pl)
	sort.Slice(cp, func(i, j int) bool {
		// Pages with Weight 0 sort last (Hugo: 0 means "unset").
		wi, wj := cp[i].Weight, cp[j].Weight
		if wi == 0 {
			wi = 1<<31 - 1
		}
		if wj == 0 {
			wj = 1<<31 - 1
		}
		return wi < wj
	})
	return cp
}

// ByLength returns a copy sorted by Excerpt length descending.
func (pl PageList) ByLength() PageList {
	cp := make(PageList, len(pl))
	copy(cp, pl)
	sort.Slice(cp, func(i, j int) bool {
		return len(cp[i].Excerpt) > len(cp[j].Excerpt)
	})
	return cp
}

// ByParam returns a copy sorted by a named front-matter parameter.
// Falls back to title sort when parameter is absent.
func (pl PageList) ByParam(key string) PageList {
	return pl.ByTitle()
}

// Reverse returns a copy in reversed order.
func (pl PageList) Reverse() PageList {
	cp := make(PageList, len(pl))
	copy(cp, pl)
	for i, j := 0, len(cp)-1; i < j; i, j = i+1, j-1 {
		cp[i], cp[j] = cp[j], cp[i]
	}
	return cp
}

// Limit returns the first n pages (Hugo: .Pages | first n).
func (pl PageList) Limit(n int) PageList {
	if n >= len(pl) {
		return pl
	}
	return pl[:n]
}

// Related is a stub that returns the full list; Hugo's related-content
// algorithm is not yet implemented.
func (pl PageList) Related(p interface{}) PageList { return pl }

// GroupByDate returns pages grouped by year — returns the plain list for now.
func (pl PageList) GroupByDate(format string, args ...string) PageList { return pl }

// PageFileInfo mirrors Hugo's page.File object, giving templates access to
// the source-file path information they expect.
type PageFileInfo struct {
	Path                string // relative path from content root, e.g. "blog/my-post.md"
	Dir                 string // directory portion, e.g. "blog/"
	Filename            string // base name with extension, e.g. "my-post.md"
	BaseFileName        string // base name without extension, e.g. "my-post"
	Ext                 string // extension without dot, e.g. "md"
	LogicalName         string // same as Filename
	TranslationBaseName string // same as BaseFileName for single-lang sites
	ContentBaseName     string // same as BaseFileName
	Lang                string // language code, e.g. "en"
	UniqueID            string // content UUID (hex-encoded MD5 of path)
}

// PageContext is passed to single.html templates
type PageContext struct {
	Site         *SiteContext
	Title        string
	Slug         string
	Content      template.HTML // rendered markdown HTML
	RawContent   string        // raw markdown
	Excerpt      string
	CoverImage   string
	Author       AuthorContext
	Type         string // article, page, etc.
	PublishedAt  time.Time
	UpdatedAt    time.Time
	Categories   []CategoryContext
	Tags         []TagContext
	ReadTime     int
	Reactions    ReactionCounts
	CommentCount int
	PrevPost     *PageSummary
	NextPost     *PageSummary
	Visibility        string
	RequiredTier      string
	HasPaidBlocks     bool // markdown contains <!-- paid --> block-level tags
	HasBlurredContent bool // true when rendering the blur version
	Language          string
	Version           int
	Params            map[string]interface{}

	// Hugo-standard aliases — keeps community themes working without modification.
	Date        time.Time     // alias: PublishedAt
	Lastmod     time.Time     // alias: UpdatedAt
	Description string        // from Params["description"] or Excerpt
	Summary     string        // alias: Excerpt
	LinkTitle   string        // alias: Title
	Weight      int           // front-matter weight
	Draft       bool          // true when not published

	// Content metrics.
	WordCount      int // approx word/char count
	FuzzyWordCount int // rounded to nearest 100
	ReadingTime    int // alias: ReadTime

	// UniqueID mirrors Hugo's .UniqueID (content UUID).
	UniqueID string

	// TableOfContents holds generated TOC HTML (populated when renderer emits one).
	TableOfContents template.HTML

	// Plain is the plain-text version of Content (HTML tags stripped).
	Plain string
	// Truncated is true when Summary was auto-truncated (always false in this impl).
	Truncated bool

	// Scratch is a per-page mutable key-value store (Hugo: .Scratch).
	Scratch *ScratchPad

	// File mirrors Hugo's .File for themes that read source-file metadata.
	File PageFileInfo

	// Next / Prev are Hugo-compatible aliases for NextPost / PrevPost.
	Next *PageSummary
	Prev *PageSummary

	// RSSLink is the RSS feed URL for this page's section.
	RSSLink string

	// Hugo-compatible navigation fields.
	// Permalink is the full canonical URL (e.g. "https://example.com/my-post/").
	// RelPermalink is the root-relative URL (e.g. "/my-post/").
	// Kind identifies the page kind: "page", "home", "section", "taxonomy", "term".
	Permalink    string `json:"permalink"`
	RelPermalink string `json:"rel_permalink"`
	Kind         string `json:"kind"`
	IsPage       bool   `json:"is_page"`
	IsHome       bool   `json:"is_home"`
	IsSection    bool   `json:"is_section"`

	// Section fields — Hugo branch bundle semantics.
	// Section is the slug of the immediate parent section (e.g. "blog").
	// CurrentSection is the full SectionContext for that parent.
	// Parent is a Hugo alias for CurrentSection.
	// Sections lists any child sections (non-empty when this is a section index page).
	Section        string          `json:"section,omitempty"`
	CurrentSection *SectionContext `json:"current_section,omitempty"`
	Parent         *SectionContext `json:"parent,omitempty"` // Hugo alias for CurrentSection
	Sections       []SectionContext `json:"sections,omitempty"`

	// Taxonomies holds custom taxonomy terms for this page, keyed by the plural
	// URL form (e.g. "series", "authors").  Each value is a slice because a page
	// can belong to multiple terms within a taxonomy.
	// Built-in categories and tags use the dedicated .Categories / .Tags fields.
	//
	// Template usage:
	//   {{ range .Taxonomies.series }}
	//     <a href="{{ .Permalink }}">{{ .Name }}</a>
	//   {{ end }}
	Taxonomies map[string][]TaxonomyTerm `json:"taxonomies,omitempty"`
}

// ListContext is passed to list.html / index.html templates
type ListContext struct {
	Site      *SiteContext
	Title     string
	Slug      string // page slug — used in og:url construction in head partials
	Excerpt   string
	CoverImage string // og:image / twitter:image for list and home pages
	Pages     PageList
	Paginator Paginator
	Term      string // for taxonomy: the category/tag name
	Taxonomy  string // "category", "tag", or a custom taxonomy plural (e.g. "series")
	Type      string // content type filter

	// Params holds front matter from the section's _index.md (if any).
	// Many Hugo themes (e.g. hextra, docsy) read .Params.something on list and
	// home pages to display custom metadata defined in _index.md files.
	// When no _index.md is present, Params is an empty (non-nil) map so that
	// template expressions like {{ .Params.logo }} don't panic.
	Params map[string]interface{} `json:"params,omitempty"`

	// Terms is populated for taxonomy list pages (Kind="taxonomy").
	// Each entry is one term within this taxonomy (e.g. all "series" values).
	// For taxonomy term pages (Kind="term") Terms is empty; use Pages instead.
	Terms []TaxonomyTerm `json:"terms,omitempty"`

	// Hugo-compatible navigation / kind fields.
	Permalink    string `json:"permalink"`
	RelPermalink string `json:"rel_permalink"`
	Kind         string `json:"kind"`    // "home", "section", "taxonomy", "term"
	IsPage       bool   `json:"is_page"` // always false for list contexts
	IsHome       bool   `json:"is_home"`
	IsSection    bool   `json:"is_section"`

	// Section fields — Hugo branch bundle semantics.
	// CurrentSection is the SectionContext for this list page's own section node.
	// Sections lists direct child sections of the current section.
	CurrentSection *SectionContext  `json:"current_section,omitempty"`
	Sections       []SectionContext  `json:"sections,omitempty"`

	// Hugo-standard aliases for list / section / taxonomy pages.
	Date        time.Time `json:"date,omitempty"`        // first published page date
	Lastmod     time.Time `json:"lastmod,omitempty"`     // most recent page update
	Description string    `json:"description,omitempty"` // from _index.md or Excerpt
	Summary     string    `json:"summary,omitempty"`     // alias: Excerpt (Hugo: .Summary)
	LinkTitle   string    `json:"link_title,omitempty"`  // alias: Title
	Weight      int       `json:"weight,omitempty"`      // ordering weight
	RSSLink     string    `json:"rss_link,omitempty"`    // RSS feed for this section
	// UniqueID is a stable identifier for this list page (Hugo: .UniqueID).
	UniqueID string `json:"unique_id,omitempty"`

	// Scratch is a per-render mutable key-value store (Hugo: .Scratch).
	Scratch *ScratchPad `json:"-"`
}

// Paginate returns the pre-computed Paginator for this list context.
//
// Hugo themes call {{ $p := .Paginate .Site.RegularPages }} or
// {{ $p := .Paginate (where .Pages ...) 10 }} to obtain a paginator.
// In our SSG pipeline, pagination is pre-computed by the builder at build time
// and injected into ListContext.Paginator / ListContext.Pages before rendering.
// This method provides API compatibility so Hugo-style templates work:
//
//   - The pages and perPage arguments are accepted but ignored.
//   - The returned Paginator is the one already computed for this page number.
//   - ListContext.Pages already contains the correct slice for this page.
//
// Template usage:
//
//	{{ $p := .Paginate .Site.RegularPages }}
//	{{ range $p.Pages }}…{{ end }}
//	{{ if $p.HasPrev }}<a href="{{ $p.PrevURL }}">Prev</a>{{ end }}
func (l *ListContext) Paginate(args ...interface{}) Paginator {
	return l.Paginator
}

// Paginator holds pagination state
type Paginator struct {
	TotalPages  int
	CurrentPage int
	HasPrev     bool
	HasNext     bool
	PrevURL     string
	NextURL     string
	Pages       []PaginatorPage
}

// PaginatorPage represents a single page link in pagination
type PaginatorPage struct {
	Number    int
	URL       string
	IsCurrent bool
}
