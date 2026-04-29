package template

import (
	"html/template"
	"strings"
	"time"
)

// SiteContext holds global site data
type SiteContext struct {
	Title       string                 `json:"title"`
	Tagline     string                 `json:"tagline"`
	Description string                 `json:"description"`
	BaseURL     string                 `json:"base_url"`
	Language    string                 `json:"language"`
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
	// Pages is the same collection (Hugo alias).
	// Data holds values loaded from the theme's data/ directory.
	RegularPages []PageSummary          `json:"regular_pages,omitempty"`
	Pages        []PageSummary          `json:"pages,omitempty"` // Hugo alias for RegularPages
	Data         map[string]interface{} `json:"data,omitempty"`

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
	Name         string        `json:"name"`
	Slug         string        `json:"slug"`
	Count        int           `json:"count"`
	Pages        []PageSummary `json:"pages,omitempty"`
	Permalink    string        `json:"permalink"`
	RelPermalink string        `json:"rel_permalink"`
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
	Pages        []PageSummary    `json:"pages,omitempty"`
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
	Pages     []PageSummary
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
