package template

import (
	"html/template"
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
}

// MenuItem represents a navigation menu item
type MenuItem struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	Weight int    `json:"weight"`
}

// CategoryContext holds category data for templates
type CategoryContext struct {
	ID       uint   `json:"id"`
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	ParentID *uint  `json:"parent_id,omitempty"`
	Count    int    `json:"count"`
}

// TagContext holds tag data for templates
type TagContext struct {
	ID    uint   `json:"id"`
	Name  string `json:"name"`
	Slug  string `json:"slug"`
	Count int    `json:"count"`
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
	Taxonomy  string // "category" or "tag"
	Type      string // content type filter

	// Hugo-compatible navigation / kind fields.
	Permalink    string `json:"permalink"`
	RelPermalink string `json:"rel_permalink"`
	Kind         string `json:"kind"`    // "home", "section", "taxonomy", "term"
	IsPage       bool   `json:"is_page"` // always false for list contexts
	IsHome       bool   `json:"is_home"`
	IsSection    bool   `json:"is_section"`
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
