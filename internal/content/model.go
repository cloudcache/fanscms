package content

import (
	"time"

	"gorm.io/gorm"
)

// Content represents a CMS content item (post, page, creator content, etc.).
type Content struct {
	ID            uint64  `gorm:"primaryKey;autoIncrement" json:"-"`
	UUID          string  `gorm:"type:varchar(36);uniqueIndex" json:"id"`
	TenantID      uint64  `gorm:"index;default:0;uniqueIndex:idx_contents_tenant_slug,priority:1" json:"tenant_id"`
	Title         string  `gorm:"type:varchar(512)" json:"title"`
	Slug          string  `gorm:"type:varchar(255);uniqueIndex:idx_contents_tenant_slug,priority:2" json:"slug"`
	Excerpt       *string `gorm:"type:text" json:"excerpt,omitempty"`
	CoverImageURL *string `gorm:"type:varchar(512)" json:"cover_image_url,omitempty"`
	AuthorID      uint64  `json:"-"`
	Type          string  `gorm:"type:varchar(20);default:post" json:"type"`
	ContentKind   string  `gorm:"type:varchar(32);default:article" json:"content_kind"`
	// Layout — Hugo front matter `layout` value. Maps to layouts/<type>/<layout>.html
	// or layouts/_default/<layout>.html in Hugo's lookup chain.
	// Empty string = use Hugo's default lookup. Set per-content from the editor's
	// "Layout" selector (theme contract driven).
	// See docs/theme-fallback-architecture.md §4.5.
	Layout         string  `gorm:"type:varchar(64);default:''" json:"layout"`
	Status         string  `gorm:"type:varchar(20);default:draft" json:"status"`
	RenderMode     string  `gorm:"type:varchar(20);default:static" json:"render_mode"`
	Visibility     string  `gorm:"type:varchar(20);default:public" json:"visibility"`
	AdminNote      *string `gorm:"type:text" json:"admin_note,omitempty"`
	AccessPolicy   *string `gorm:"type:json" json:"access_policy,omitempty"`
	PricingRule    *string `gorm:"type:json" json:"pricing_rule,omitempty"`
	SinglePrice    *int64  `json:"single_price,omitempty"` // minor units (cents/分)
	SingleCurrency string  `gorm:"type:varchar(8);default:CNY" json:"single_currency"`
	BlockFilePath  *string `gorm:"type:varchar(512)" json:"-"`
	ContentHash    *string `gorm:"type:varchar(64)" json:"-"`
	Language       string  `gorm:"type:varchar(16);default:zh" json:"language"`
	Version        uint    `gorm:"default:1" json:"version"`
	SEOMeta        *string `gorm:"type:json" json:"seo_meta,omitempty"`
	// MetaJSON — theme-specific front matter passthrough (JSON object, free-form).
	// Reserved keys (title/slug/type/draft/date/layout/categories/tags/aliases/url)
	// are filtered at export time. Used for theme-declared custom front matter
	// surfaced via the contract (e.g. show_toc, hero_image).
	// See docs/theme-fallback-architecture.md §4.5.
	MetaJSON            *string        `gorm:"type:text;column:meta_json" json:"meta_json,omitempty"`
	SourcePath          *string        `gorm:"type:varchar(1024)" json:"source_path,omitempty"`
	LogicalPath         *string        `gorm:"type:varchar(1024)" json:"logical_path,omitempty"`
	BundleKind          *string        `gorm:"type:varchar(32)" json:"bundle_kind,omitempty"`
	SectionPath         *string        `gorm:"type:varchar(512)" json:"section_path,omitempty"`
	SourceFrontMatter   *string        `gorm:"type:json" json:"source_front_matter,omitempty"`
	SourceFormat        *string        `gorm:"type:varchar(32)" json:"source_format,omitempty"`
	WorkspaceRevisionID *uint64        `json:"workspace_revision_id,omitempty"`
	PublishedAt         *time.Time     `json:"published_at,omitempty"`
	ScheduledAt         *time.Time     `json:"scheduled_at,omitempty"`
	ExpiredAt           *time.Time     `json:"expired_at,omitempty"`
	CreatedAt           time.Time      `json:"created_at"`
	UpdatedAt           time.Time      `json:"updated_at"`
	DeletedAt           gorm.DeletedAt `gorm:"index" json:"-"`

	// Transient interaction counts (not stored on contents) populated on demand by
	// AttachInteractionCounts for the creator stats view.
	CommentCount   int                `gorm:"-" json:"comment_count"`
	ReactionCounts *ReactionCounts    `gorm:"-" json:"reaction_counts,omitempty"`
	Media          []ContentMediaItem `gorm:"-" json:"media,omitempty"`
	// CategoryIDs/TagIDs are populated on editor reads so the editor can show the
	// current taxonomy selection and avoid sending an empty list on save.
	CategoryIDs []uint `gorm:"-" json:"category_ids,omitempty"`
	TagIDs      []uint `gorm:"-" json:"tag_ids,omitempty"`
}

// ReactionCounts is the per-content like/dislike tally surfaced to the stats UI.
type ReactionCounts struct {
	Like    int64 `json:"like"`
	Dislike int64 `json:"dislike"`
}

// TenantScopedModel opts Content into automatic tenant isolation (gormtenant plugin).
func (Content) TenantScopedModel() {}

// ContentVersion stores historical versions of a content item.
type ContentVersion struct {
	ID            uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	ContentID     uint64    `json:"content_id"`
	Version       uint      `json:"version"`
	Title         string    `gorm:"type:varchar(512)" json:"title"`
	BlockFilePath *string   `gorm:"type:varchar(512)" json:"block_file_path,omitempty"`
	ContentHash   *string   `gorm:"type:varchar(64)" json:"content_hash,omitempty"`
	SnapshotJSON  *string   `gorm:"type:json" json:"snapshot_json,omitempty"`
	EditorID      uint64    `json:"editor_id"`
	ChangeNote    *string   `gorm:"type:varchar(256)" json:"change_note,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

// ContentCategory is the join table between contents and categories.
type ContentCategory struct {
	ContentID  uint64 `gorm:"primaryKey"`
	CategoryID uint   `gorm:"primaryKey"`
}

// ContentTag is the join table between contents and tags.
type ContentTag struct {
	ContentID uint64 `gorm:"primaryKey"`
	TagID     uint   `gorm:"primaryKey"`
}

type ContentMedia struct {
	ID           uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID     uint64    `json:"tenant_id"`
	ContentID    uint64    `json:"content_id"`
	MediaID      uint64    `json:"media_id"`
	Role         string    `gorm:"type:varchar(32);default:body" json:"role"`
	SortOrder    int       `json:"sort_order"`
	MetadataJSON *string   `gorm:"type:json" json:"metadata_json,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

func (ContentMedia) TableName() string { return "content_media" }

type ContentMediaItem struct {
	ID           string  `json:"id"`
	Filename     string  `json:"filename"`
	PublicURL    *string `json:"public_url,omitempty"`
	MimeType     string  `json:"mime_type"`
	FileSize     int64   `json:"file_size"`
	Width        *uint   `json:"width,omitempty"`
	Height       *uint   `json:"height,omitempty"`
	DurationMS   *int64  `json:"duration_ms,omitempty"`
	AltText      *string `json:"alt_text,omitempty"`
	Role         string  `json:"role"`
	SortOrder    int     `json:"sort_order"`
	MetadataJSON *string `json:"metadata_json,omitempty"`
}
