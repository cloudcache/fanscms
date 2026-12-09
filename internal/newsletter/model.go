package newsletter

import (
	"encoding/json"
	"time"
)

// MemberLabel is a creator-defined segment label for members.
type MemberLabel struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID  uint64    `json:"tenant_id"`
	Name      string    `gorm:"type:varchar(128)" json:"name"`
	Slug      string    `gorm:"type:varchar(128)" json:"slug"`
	Color     *string   `gorm:"type:varchar(16)" json:"color,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (MemberLabel) TableName() string { return "member_labels" }

// MemberLabelAssignment links a member to a label for a tenant.
type MemberLabelAssignment struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID  uint64    `json:"tenant_id"`
	UserID    uint64    `json:"user_id"`
	LabelID   uint64    `json:"label_id"`
	CreatedAt time.Time `json:"created_at"`
}

func (MemberLabelAssignment) TableName() string { return "member_label_assignments" }

// MemberNewsletterPref records a member's newsletter opt-out for a tenant.
type MemberNewsletterPref struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID  uint64    `json:"tenant_id"`
	UserID    uint64    `json:"user_id"`
	OptedOut  bool      `json:"opted_out"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (MemberNewsletterPref) TableName() string { return "member_newsletter_prefs" }

// NewsletterCampaign is a queued/sent newsletter.
type NewsletterCampaign struct {
	ID             uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID       uint64     `json:"tenant_id"`
	Subject        string     `gorm:"type:varchar(255)" json:"subject"`
	BodyHTML       string     `gorm:"type:mediumtext;column:body_html" json:"body_html"`
	AudienceType   string     `gorm:"type:varchar(20);column:audience_type" json:"audience_type"`
	LabelID        *uint64    `gorm:"column:label_id" json:"label_id,omitempty"`
	SegmentID      *uint64    `gorm:"column:segment_id" json:"segment_id,omitempty"`
	Status         string     `gorm:"type:varchar(20)" json:"status"`
	RecipientCount int        `json:"recipient_count"`
	SentCount      int        `json:"sent_count"`
	FailedCount    int        `json:"failed_count"`
	CreatedBy      *uint64    `json:"created_by,omitempty"`
	QueuedAt       *time.Time `json:"queued_at,omitempty"`
	SentAt         *time.Time `json:"sent_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

func (NewsletterCampaign) TableName() string { return "newsletter_campaigns" }

// NewsletterDelivery is a per-recipient delivery record (idempotency/audit).
type NewsletterDelivery struct {
	ID         uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	CampaignID uint64     `json:"campaign_id"`
	TenantID   uint64     `json:"tenant_id"`
	UserID     uint64     `json:"user_id"`
	Email      string     `gorm:"type:varchar(255)" json:"email"`
	Status     string     `gorm:"type:varchar(20)" json:"status"`
	Attempts   int        `gorm:"default:0" json:"attempts"`
	Error      *string    `gorm:"type:varchar(512)" json:"error,omitempty"`
	SentAt     *time.Time `json:"sent_at,omitempty"`
	OpenedAt   *time.Time `json:"opened_at,omitempty"`
	OpenCount  int        `gorm:"default:0" json:"open_count"`
}

func (NewsletterDelivery) TableName() string { return "newsletter_deliveries" }

// MemberRow is a member directory row with subscription summary + labels.
type MemberRow struct {
	UserID      uint64        `json:"user_id"`
	Username    string        `json:"username"`
	Email       string        `json:"email"`
	DisplayName string        `json:"display_name"`
	SubStatus   string        `json:"subscription_status"`
	PlanName    string        `json:"plan_name"`
	ExpiresAt   *time.Time    `json:"expires_at,omitempty"`
	Labels      []MemberLabel `gorm:"-" json:"labels"`
}

// MemberSegment is a saved rule-based audience segment.
type MemberSegment struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID  uint64    `json:"tenant_id"`
	Name      string    `gorm:"type:varchar(128)" json:"name"`
	Slug      string    `gorm:"type:varchar(128)" json:"slug"`
	RulesJSON string    `gorm:"type:mediumtext;column:rules_json" json:"-"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (MemberSegment) TableName() string { return "member_segments" }

// MemberSegmentView is the API representation with rules as a JSON value.
type MemberSegmentView struct {
	ID        uint64          `json:"id"`
	Name      string          `json:"name"`
	Slug      string          `json:"slug"`
	Rules     json.RawMessage `json:"rules"`
	CreatedAt time.Time       `json:"created_at"`
}
