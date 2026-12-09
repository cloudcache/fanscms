package mq

import (
	"encoding/json"
	"time"
)

// BuildMessage is published by API Server, consumed by Build Worker.
type BuildMessage struct {
	BuildJobID  uint64   `json:"build_job_id"`
	TenantID    uint64   `json:"tenant_id"`
	Priority    uint8    `json:"priority"`
	Reason      string   `json:"reason"`
	ContentIDs  []uint64 `json:"content_ids"`
	FullRebuild bool     `json:"full_rebuild"`
	// Generation is the build_jobs.generation this message was published for. A
	// worker skips the message when the job has since moved to a newer generation.
	Generation uint64 `json:"generation,omitempty"`
	// WorkspaceRevisionID pins the build to a specific workspace revision when
	// the builder is running in workspace-aware mode.
	WorkspaceRevisionID *uint64 `json:"workspace_revision_id,omitempty"`
	// BuildInputMode indicates how the build input was produced.
	// Examples: "db_export_legacy", "workspace_overlay".
	BuildInputMode string `json:"build_input_mode,omitempty"`

	// Git source
	GitMode    string `json:"git_mode"`     // "local" | "remote"
	CommitHash string `json:"commit_hash"`  // local: commit to build
	GitRepoURL string `json:"git_repo_url"` // remote: clone URL
	GitBranch  string `json:"git_branch"`   // remote: branch
	GitRef     string `json:"git_ref"`      // remote: webhook ref

	// Retry
	RetryCount int `json:"retry_count"`
	MaxRetry   int `json:"max_retry"`

	EnqueuedAt time.Time `json:"enqueued_at"`

	// Payload carries all site data pre-fetched by the API server so the
	// build worker does not need to query the database for content or config.
	// When nil the worker falls back to querying the DB itself (legacy path).
	Payload *BuildPayload `json:"payload,omitempty"`
}

// ─── Pre-fetched payload types ────────────────────────────────────────────────

// BuildPayload carries the full site snapshot needed to produce a static build
// without any additional database queries in the worker.
type BuildPayload struct {
	Tenant     *TenantPayload    `json:"tenant"`
	Contents   []ContentPayload  `json:"contents"`
	Categories []CategoryPayload `json:"categories"`
	Tags       []TagPayload      `json:"tags"`
	// TierLevels maps tier slug → tier_level for paid-content gating.
	TierLevels   map[string]uint      `json:"tier_levels,omitempty"`
	VisitorPlans []VisitorPlanPayload `json:"visitor_plans,omitempty"`
}

// TenantPayload mirrors render.TenantBuildConfig; defined here so pkg/mq
// does not import internal packages.
type TenantPayload struct {
	TenantID    uint64  `json:"tenant_id"`
	Slug        string  `json:"slug"`
	Name        string  `json:"name"`
	Tagline     string  `json:"tagline"`
	Description string  `json:"description"`
	LogoURL     string  `json:"logo_url"`
	FaviconURL  string  `json:"favicon_url"`
	CoverURL    string  `json:"cover_url"`
	AccentColor string  `json:"accent_color"`
	Language    string  `json:"language"`
	PerPage     int     `json:"per_page"`
	ThemeMode   string  `json:"theme_mode"`
	ThemeEngine string  `json:"theme_engine"`
	ThemeName   string  `json:"theme_name"`
	ThemeID     *uint64 `json:"theme_id,omitempty"`
	ThemeParams string  `json:"theme_params,omitempty"`
	CustomCSS   string  `json:"custom_css,omitempty"`
	Settings    string  `json:"settings,omitempty"`
	// SiteURL is the resolved canonical URL for this tenant's site, e.g.
	// "https://alice.263x.com" or "https://custom.com".  Used as Hugo --baseURL.
	SiteURL string `json:"site_url,omitempty"`
}

// ContentPayload carries content metadata for a single published piece.
// Block file content is still read from disk; this carries only DB-sourced fields.
type ContentPayload struct {
	ID                uint64   `json:"id"`
	Title             string   `json:"title"`
	Slug              string   `json:"slug"`
	Type              string   `json:"type"`
	ContentKind       string   `json:"content_kind,omitempty"`
	Excerpt           string   `json:"excerpt,omitempty"`
	CoverImage        string   `json:"cover_image,omitempty"`
	AuthorID          uint64   `json:"author_id"`
	AuthorName        string   `json:"author_name"`
	AuthorAvatar      string   `json:"author_avatar,omitempty"`
	Status            string   `json:"status"`
	Visibility        string   `json:"visibility"`
	RequiredTier      string   `json:"required_tier,omitempty"`
	RequiredPlanSlugs []string `json:"required_plan_slugs,omitempty"`
	Language          string   `json:"language,omitempty"`
	// Layout — Hugo front matter "layout" passthrough (theme contract driven).
	// See docs/theme-fallback-architecture.md §4.5.
	Layout string `json:"layout,omitempty"`
	// MetaJSON — theme-specific front matter (JSON object string, free-form).
	// Reserved system keys are filtered at export time.
	MetaJSON            string     `json:"meta_json,omitempty"`
	SourcePath          string     `json:"source_path,omitempty"`
	LogicalPath         string     `json:"logical_path,omitempty"`
	BundleKind          string     `json:"bundle_kind,omitempty"`
	SectionPath         string     `json:"section_path,omitempty"`
	SourceFormat        string     `json:"source_format,omitempty"`
	WorkspaceRevisionID *uint64    `json:"workspace_revision_id,omitempty"`
	Version             int        `json:"version"`
	PublishedAt         *time.Time `json:"published_at,omitempty"`
	UpdatedAt           time.Time  `json:"updated_at"`
	BlockFilePath       string     `json:"block_file_path,omitempty"`
	// Per-content associations
	Categories   []ContentCategoryPayload `json:"categories,omitempty"`
	Tags         []ContentTagPayload      `json:"tags,omitempty"`
	LikeCount    int                      `json:"like_count"`
	DislikeCount int                      `json:"dislike_count"`
	CommentCount int                      `json:"comment_count"`
}

// ContentCategoryPayload is a category attached to a single content item.
type ContentCategoryPayload struct {
	ID       uint64 `json:"id"`
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	ParentID uint64 `json:"parent_id,omitempty"`
}

// ContentTagPayload is a tag attached to a single content item.
type ContentTagPayload struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

// CategoryPayload is a site-level category (for the global categories list).
type CategoryPayload struct {
	ID       uint64 `json:"id"`
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	ParentID uint64 `json:"parent_id,omitempty"`
	Count    int    `json:"count"`
}

// TagPayload is a site-level tag (for the global tags list).
type TagPayload struct {
	ID    uint64 `json:"id"`
	Name  string `json:"name"`
	Slug  string `json:"slug"`
	Count int    `json:"count"`
}

type VisitorPlanPayload struct {
	ID        uint64 `json:"id"`
	Slug      string `json:"slug"`
	TierLevel uint   `json:"tier_level"`
}

// BuildResultMessage is published by Build Worker for API Server to consume (optional).
type BuildResultMessage struct {
	BuildJobID uint64        `json:"build_job_id"`
	TenantID   uint64        `json:"tenant_id"`
	Status     string        `json:"status"` // success | failed
	PagesBuilt int           `json:"pages_built"`
	Duration   time.Duration `json:"duration"`
	ErrorLog   string        `json:"error_log"`
	CommitHash string        `json:"commit_hash"`
}

// PriorityForReason returns the build priority for a given reason.
func PriorityForReason(reason string) uint8 {
	switch reason {
	case "rollback":
		return 1
	case "publish":
		return 3
	case "template_edit", "theme_change", "git_push", "manual_sync":
		return 5
	case "full_rebuild", "scheduled_sync":
		return 8
	default:
		return 5
	}
}

// RoutingKeyForPriority returns the AMQP routing key based on priority.
func RoutingKeyForPriority(priority uint8) string {
	switch {
	case priority <= 3:
		return "build.high.task"
	case priority <= 7:
		return "build.normal.task"
	default:
		return "build.low.task"
	}
}

// QueueForPriority returns the queue name based on priority.
func QueueForPriority(priority uint8) string {
	switch {
	case priority <= 3:
		return QueueHigh
	case priority <= 7:
		return QueueNormal
	default:
		return QueueLow
	}
}

func (m *BuildMessage) Marshal() ([]byte, error) {
	return json.Marshal(m)
}

func UnmarshalBuildMessage(data []byte) (*BuildMessage, error) {
	var msg BuildMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		return nil, err
	}
	return &msg, nil
}

// AMQP topology constants
const (
	ExchangeName = "build.topic"
	QueueHigh    = "build.high"
	QueueNormal  = "build.normal"
	QueueLow     = "build.low"
	QueueDLX     = "build.dlx"
	QueueFailed  = "build.failed"

	ExchangeDLX = "build.dlx.exchange"
)
