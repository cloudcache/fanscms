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
	BuildTime   time.Time              `json:"build_time"`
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
	Title       string        `json:"title"`
	Slug        string        `json:"slug"`
	Excerpt     string        `json:"excerpt"`
	CoverImage  string        `json:"cover_image"`
	Author      AuthorContext `json:"author"`
	PublishedAt time.Time     `json:"published_at"`
	ReadTime    int           `json:"read_time"`
	Type        string        `json:"type"`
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
}

// ListContext is passed to list.html templates
type ListContext struct {
	Site      *SiteContext
	Title     string
	Excerpt   string
	Pages     []PageSummary
	Paginator Paginator
	Term      string // for taxonomy: the category/tag name
	Taxonomy  string // "category" or "tag"
	Type      string // content type filter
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
