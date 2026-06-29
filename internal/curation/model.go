// Package curation implements editorial operations (featured / recommended /
// pinned) on content, scoped to global / category / tag, for both creators
// (their own site) and platform admins (cross-tenant aggregation).
//
// See docs/reviews/11-rbac-collab-curation-design.md §C.
package curation

import "time"

// Kind enumerates the curation marker types.
const (
	KindFeatured    = "featured"
	KindRecommended = "recommended"
	KindPinned      = "pinned"
)

// ScopeType enumerates how broadly a curation applies.
const (
	ScopeGlobal   = "global"
	ScopeCategory = "category"
	ScopeTag      = "tag"
)

// OwnerType distinguishes creator-site curation from platform-wide curation.
const (
	OwnerCreator  = "creator"
	OwnerPlatform = "platform"
)

// ContentCuration is one curation entry: (content, kind, scope).
// Multiple categories/tags = multiple rows.
type ContentCuration struct {
	ID        uint64 `gorm:"primaryKey;autoIncrement" json:"id"`
	ContentID uint64 `gorm:"index;not null;uniqueIndex:uk_curation,priority:1" json:"content_id"`

	// owner_type: creator (per-site) vs platform (cross-tenant)
	OwnerType string `gorm:"type:varchar(16);not null;uniqueIndex:uk_curation,priority:2" json:"owner_type"`
	// tenant_id: creator => the site; platform => 0. Drives gormtenant isolation.
	TenantID uint64 `gorm:"index;default:0;uniqueIndex:uk_curation,priority:3" json:"tenant_id"`

	Kind string `gorm:"type:varchar(16);not null;uniqueIndex:uk_curation,priority:4" json:"kind"`

	// scope
	ScopeType string `gorm:"type:varchar(16);not null;uniqueIndex:uk_curation,priority:5" json:"scope_type"`
	// scope_id: creator scope => local category/tag id; 0 for global (NOT NULL so the
	// unique index dedups reliably — MySQL treats NULLs as distinct).
	ScopeID uint `gorm:"not null;default:0;uniqueIndex:uk_curation,priority:6" json:"scope_id"`
	// scope_key: slug for the scope term ('' for global). Platform scope matches across
	// tenants by slug; creator scope stores the slug so the build step can use it directly.
	ScopeKey string `gorm:"type:varchar(128);not null;default:'';uniqueIndex:uk_curation,priority:7" json:"scope_key"`

	SortOrder int `gorm:"default:0" json:"sort_order"`

	StartsAt *time.Time `json:"starts_at,omitempty"`
	EndsAt   *time.Time `json:"ends_at,omitempty"`

	CreatedBy uint64    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// TableName pins the table name.
func (ContentCuration) TableName() string { return "content_curations" }

// TenantScopedModel opts ContentCuration into automatic tenant isolation
// (gormtenant plugin). Platform rows use tenant_id=0 and are written/read via
// admin contexts that carry no tenant, so they are not filtered.
func (ContentCuration) TenantScopedModel() {}

// CurationItem is one (kind, scope) entry in a set request.
type CurationItem struct {
	Kind      string `json:"kind" binding:"required"`
	ScopeType string `json:"scope_type" binding:"required"`
	ScopeID   uint   `json:"scope_id"`
	ScopeKey  string `json:"scope_key"`
	SortOrder int    `json:"sort_order"`
}

// SetCurationsRequest replaces the full curation set for a content item.
type SetCurationsRequest struct {
	Items []CurationItem `json:"items"`
}

// ReorderRequest updates sort_order within one (kind, scope) bucket.
type ReorderRequest struct {
	Kind             string   `json:"kind" binding:"required"`
	ScopeType        string   `json:"scope_type" binding:"required"`
	ScopeID          uint     `json:"scope_id"`
	ScopeKey         string   `json:"scope_key"`
	OrderedContentID []uint64 `json:"ordered_content_ids" binding:"required"`
}
