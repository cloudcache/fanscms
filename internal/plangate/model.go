package plangate

import (
	"time"
)

// CreatorPlan represents an admin-defined tier for creators.
type CreatorPlan struct {
	ID          uint    `gorm:"primaryKey;autoIncrement" json:"id"`
	Name        string  `gorm:"type:varchar(64)" json:"name"`
	Slug        string  `gorm:"type:varchar(64);uniqueIndex" json:"slug"`
	Description *string `gorm:"type:text" json:"description,omitempty"`

	// Pricing
	Price        int64  `gorm:"default:0" json:"price"` // minor units (cents/分)
	Currency     string `gorm:"type:varchar(8);default:CNY" json:"currency"`
	BillingCycle string `gorm:"type:varchar(20);default:free" json:"billing_cycle"` // monthly|quarterly|yearly|lifetime|free
	TrialDays    uint   `gorm:"default:0" json:"trial_days"`

	// Feature limits (JSON string)
	Features string `gorm:"type:json;not null" json:"features"`

	// Display
	SortOrder uint   `gorm:"default:0" json:"sort_order"`
	IsDefault bool   `gorm:"default:false" json:"is_default"`
	Highlight bool   `gorm:"default:false" json:"highlight"`
	Status    string `gorm:"type:varchar(20);default:active" json:"status"` // active|inactive|archived

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (CreatorPlan) TableName() string { return "creator_plans" }

// CreatorPlanSubscription records a creator's subscription to a plan.
type CreatorPlanSubscription struct {
	ID       uint64  `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID uint64  `json:"tenant_id"`
	PlanID   uint    `json:"plan_id"`
	OrderID  *uint64 `json:"order_id,omitempty"`

	Status                string     `gorm:"type:varchar(20);default:active" json:"status"`
	StartedAt             time.Time  `json:"started_at"`
	ExpiresAt             *time.Time `json:"expires_at,omitempty"`
	CanceledAt            *time.Time `json:"canceled_at,omitempty"`
	TrialEndsAt           *time.Time `json:"trial_ends_at,omitempty"`
	CancelAtPeriodEnd     bool       `gorm:"column:cancel_at_period_end;default:false" json:"cancel_at_period_end"`
	Source                string     `gorm:"type:varchar(32)" json:"source,omitempty"`
	AutoRenew             bool       `gorm:"column:auto_renew;default:false" json:"auto_renew"`
	RenewalReminderSentAt *time.Time `gorm:"column:renewal_reminder_sent_at" json:"renewal_reminder_sent_at,omitempty"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Plan *CreatorPlan `gorm:"foreignKey:PlanID" json:"plan,omitempty"`
}

func (CreatorPlanSubscription) TableName() string { return "creator_plan_subscriptions" }

// VisitorPlan represents a creator-defined subscription plan for readers.
type VisitorPlan struct {
	ID       uint   `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID uint64 `json:"tenant_id"`

	Name        string  `gorm:"type:varchar(128)" json:"name"`
	Slug        string  `gorm:"type:varchar(128)" json:"slug"`
	Description *string `gorm:"type:text" json:"description,omitempty"`

	// Pricing
	Price        int64  `gorm:"default:0" json:"price"` // minor units (cents/分)
	Currency     string `gorm:"type:varchar(8);default:CNY" json:"currency"`
	BillingCycle string `gorm:"type:varchar(20);default:monthly" json:"billing_cycle"`
	TrialDays    uint   `gorm:"default:0" json:"trial_days"`

	// Access scope
	AccessScope  string  `gorm:"type:varchar(20);default:all" json:"access_scope"` // all|tagged
	AccessFilter *string `gorm:"type:json" json:"access_filter,omitempty"`

	// Tier level: 0=generic subscription, 1+=ascending tier (higher sees lower)
	TierLevel uint `gorm:"default:0" json:"tier_level"`

	// Display
	SortOrder uint   `gorm:"default:0" json:"sort_order"`
	Highlight bool   `gorm:"default:false" json:"highlight"`
	Status    string `gorm:"type:varchar(20);default:active" json:"status"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (VisitorPlan) TableName() string { return "visitor_plans" }

// VisitorSubscription records a reader's subscription to a creator's plan.
type VisitorSubscription struct {
	ID       uint64  `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID uint64  `json:"tenant_id"`
	UserID   uint64  `json:"user_id"`
	PlanID   uint    `json:"plan_id"`
	OrderID  *uint64 `json:"order_id,omitempty"`

	Status                string     `gorm:"type:varchar(20);default:active" json:"status"`
	StartedAt             time.Time  `json:"started_at"`
	ExpiresAt             *time.Time `json:"expires_at,omitempty"`
	CanceledAt            *time.Time `json:"canceled_at,omitempty"`
	TrialEndsAt           *time.Time `json:"trial_ends_at,omitempty"`
	CancelAtPeriodEnd     bool       `gorm:"column:cancel_at_period_end;default:false" json:"cancel_at_period_end"`
	Source                string     `gorm:"type:varchar(32)" json:"source,omitempty"`
	AutoRenew             bool       `gorm:"column:auto_renew;default:false" json:"auto_renew"`
	RenewalReminderSentAt *time.Time `gorm:"column:renewal_reminder_sent_at" json:"renewal_reminder_sent_at,omitempty"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Plan *VisitorPlan `gorm:"foreignKey:PlanID" json:"plan,omitempty"`
}

func (VisitorSubscription) TableName() string { return "visitor_subscriptions" }

// ──────────────────── Feature Definitions ────────────────────

// PlanFeatures represents the parsed features JSON from a CreatorPlan.
// Numeric fields: 0 = use global default, -1 = unlimited, N = explicit limit.
// Boolean fields: true/false.
type PlanFeatures struct {
	StorageMB     int `json:"storage_mb"`
	CustomDomains int `json:"custom_domains"`
	VisitorPlans  int `json:"visitor_plans"`
	CustomPages   int `json:"custom_pages"`
	Collaborators int `json:"collaborators"`
	// MaxImportSizeMB limits the import upload file size for this plan tier.
	// 0  = fall back to platform.import.max_file_size_mb site_config.
	// -1 = unlimited (no size check).
	// N  = limit in megabytes (overrides the global default).
	MaxImportSizeMB int `json:"max_import_size_mb"`
	// MaxMediaSizeMB limits media/image uploads (media library + editor) for this plan tier.
	// 0  = fall back to platform.media.max_upload_size_mb site_config.
	// -1 = unlimited (no size check).
	// N  = limit in megabytes (overrides the global default).
	MaxMediaSizeMB int  `json:"max_media_size_mb"`
	CustomPayment  bool `json:"custom_payment"`
	CustomAds      bool `json:"custom_ads"`
	CustomBranding bool `json:"custom_branding"`
	PaidThemes     bool `json:"paid_themes"`
	APIAccess      bool `json:"api_access"`
	PriorityBuild  bool `json:"priority_build"`
	MultiLanguage  bool `json:"multi_language"`
}

// ──────────────────── Request DTOs ────────────────────

// CreateCreatorPlanRequest is the body for POST /admin/creator-plans.
type CreateCreatorPlanRequest struct {
	Name         string       `json:"name" binding:"required,max=64"`
	Slug         string       `json:"slug" binding:"required,max=64"`
	Description  *string      `json:"description"`
	Price        int64        `json:"price" binding:"min=0"` // minor units (cents/分)
	Currency     string       `json:"currency" binding:"omitempty,max=8"`
	BillingCycle string       `json:"billing_cycle" binding:"required,oneof=monthly quarterly yearly lifetime free"`
	TrialDays    uint         `json:"trial_days"`
	Features     PlanFeatures `json:"features" binding:"required"`
	SortOrder    uint         `json:"sort_order"`
	IsDefault    bool         `json:"is_default"`
	Highlight    bool         `json:"highlight"`
}

// UpdateCreatorPlanRequest is the body for PUT /admin/creator-plans/:id.
type UpdateCreatorPlanRequest struct {
	Name         *string       `json:"name" binding:"omitempty,max=64"`
	Description  *string       `json:"description"`
	Price        *int64        `json:"price" binding:"omitempty,min=0"` // minor units (cents/分)
	Currency     *string       `json:"currency" binding:"omitempty,max=8"`
	BillingCycle *string       `json:"billing_cycle" binding:"omitempty,oneof=monthly quarterly yearly lifetime free"`
	TrialDays    *uint         `json:"trial_days"`
	Features     *PlanFeatures `json:"features"`
	SortOrder    *uint         `json:"sort_order"`
	IsDefault    *bool         `json:"is_default"`
	Highlight    *bool         `json:"highlight"`
}

// AssignPlanRequest is the body for POST /admin/tenants/:id/assign-plan.
type AssignPlanRequest struct {
	PlanID uint   `json:"plan_id" binding:"required"`
	Reason string `json:"reason" binding:"max=500"`
	// DurationDays, when > 0, sets an expiry (now + days) on the grant; nil/0 means
	// a permanent admin grant (no expiry). report 12 §P1.
	DurationDays *int `json:"duration_days"`
}

// CreateVisitorPlanRequest is the body for POST /creator/visitor-plans.
type CreateVisitorPlanRequest struct {
	Name         string  `json:"name" binding:"required,max=128"`
	Slug         string  `json:"slug" binding:"required,max=128"`
	Description  *string `json:"description"`
	Price        int64   `json:"price" binding:"min=0"` // minor units (cents/分)
	Currency     string  `json:"currency" binding:"omitempty,max=8"`
	BillingCycle string  `json:"billing_cycle" binding:"required,oneof=monthly quarterly yearly lifetime free"`
	TrialDays    uint    `json:"trial_days"`
	AccessScope  string  `json:"access_scope" binding:"required,oneof=all tagged"`
	AccessFilter *string `json:"access_filter"`
	TierLevel    uint    `json:"tier_level"`
	SortOrder    uint    `json:"sort_order"`
	Highlight    bool    `json:"highlight"`
}

// UpdateVisitorPlanRequest is the body for PUT /creator/visitor-plans/:id.
type UpdateVisitorPlanRequest struct {
	Name         *string `json:"name" binding:"omitempty,max=128"`
	Description  *string `json:"description"`
	Price        *int64  `json:"price" binding:"omitempty,min=0"` // minor units (cents/分)
	Currency     *string `json:"currency" binding:"omitempty,max=8"`
	BillingCycle *string `json:"billing_cycle" binding:"omitempty,oneof=monthly quarterly yearly lifetime free"`
	TrialDays    *uint   `json:"trial_days"`
	AccessScope  *string `json:"access_scope" binding:"omitempty,oneof=all tagged"`
	AccessFilter *string `json:"access_filter"`
	TierLevel    *uint   `json:"tier_level"`
	SortOrder    *uint   `json:"sort_order"`
	Highlight    *bool   `json:"highlight"`
}
