package memberhook

import "time"

// MemberWebhook is a creator-configured endpoint for member lifecycle events.
type MemberWebhook struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID  uint64    `json:"tenant_id"`
	URL       string    `gorm:"type:varchar(1024)" json:"url"`
	Secret    string    `gorm:"type:varchar(255)" json:"-"`
	Events    string    `gorm:"type:varchar(512)" json:"events"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (MemberWebhook) TableName() string { return "member_webhooks" }

// MemberWebhookView is the safe API representation (secret omitted, events expanded).
type MemberWebhookView struct {
	ID        uint64    `json:"id"`
	URL       string    `json:"url"`
	Events    []string  `json:"events"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
}
