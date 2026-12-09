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

// MemberWebhookDelivery is a durable webhook delivery attempt (retry/audit).
type MemberWebhookDelivery struct {
	ID            uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	WebhookID     uint64     `json:"webhook_id"`
	TenantID      uint64     `json:"tenant_id"`
	Event         string     `gorm:"type:varchar(64)" json:"event"`
	Payload       string     `gorm:"type:mediumtext" json:"-"`
	Status        string     `gorm:"type:varchar(16)" json:"status"`
	Attempts      int        `json:"attempts"`
	LastError     *string    `gorm:"type:varchar(512)" json:"last_error,omitempty"`
	NextAttemptAt *time.Time `json:"next_attempt_at,omitempty"`
	DeliveredAt   *time.Time `json:"delivered_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func (MemberWebhookDelivery) TableName() string { return "member_webhook_deliveries" }

// MemberWebhookDeliveryView is the API representation.
type MemberWebhookDeliveryView struct {
	ID            uint64     `json:"id"`
	WebhookID     uint64     `json:"webhook_id"`
	Event         string     `json:"event"`
	Status        string     `json:"status"`
	Attempts      int        `json:"attempts"`
	LastError     *string    `json:"last_error,omitempty"`
	NextAttemptAt *time.Time `json:"next_attempt_at,omitempty"`
	DeliveredAt   *time.Time `json:"delivered_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}
