package subscription

import "time"

// SubscriptionProduct represents a purchasable subscription product.
type SubscriptionProduct struct {
	ID           uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Name         string    `gorm:"type:varchar(255)" json:"name"`
	Description  *string   `gorm:"type:text" json:"description,omitempty"`
	Type         string    `gorm:"type:varchar(20)" json:"type"` // one_time | recurring
	Price        float64   `gorm:"type:decimal(10,2)" json:"price"`
	Currency     string    `gorm:"type:varchar(8);default:CNY" json:"currency"`
	DurationDays *uint     `json:"duration_days,omitempty"`
	BillingCycle *string   `gorm:"type:varchar(20)" json:"billing_cycle,omitempty"` // monthly|quarterly|yearly
	AutoRenew    bool      `gorm:"default:false" json:"auto_renew"`
	AccessGrant  *string   `gorm:"type:json" json:"access_grant,omitempty"`
	Tier         string    `gorm:"type:varchar(64);default:''" json:"tier"` // e.g. "basic", "silver", "gold", "platinum"; empty = no tier
	Status       string    `gorm:"type:varchar(20);default:active" json:"status"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Order represents a purchase order.
type Order struct {
	ID             uint64     `gorm:"primaryKey;autoIncrement" json:"-"`
	OrderNo        string     `gorm:"type:varchar(64);uniqueIndex" json:"order_no"`
	UserID         uint64     `json:"-"`
	TenantID       *uint64    `json:"tenant_id,omitempty"`
	ProductID      uint       `json:"product_id"`
	Amount         float64    `gorm:"type:decimal(10,2)" json:"amount"`
	Currency       string     `gorm:"type:varchar(8);default:CNY" json:"currency"`
	Status         string     `gorm:"type:varchar(20);default:pending" json:"status"`
	PaymentChannel *string    `gorm:"type:varchar(64)" json:"payment_channel,omitempty"`
	PaymentTradeNo *string    `gorm:"type:varchar(128)" json:"payment_trade_no,omitempty"`
	PaidAt         *time.Time `json:"paid_at,omitempty"`
	RefundedAt     *time.Time `json:"refunded_at,omitempty"`
	IdempotencyKey *string    `gorm:"type:varchar(128);uniqueIndex" json:"-"`
	Extra          *string    `gorm:"type:json" json:"extra,omitempty"`
	Source         string     `gorm:"type:varchar(32);default:platform" json:"source,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// Subscription represents a user's active subscription.
type Subscription struct {
	ID            uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID        uint64     `json:"-"`
	ProductID     uint       `json:"product_id"`
	OrderID       uint64     `json:"order_id"`
	Status        string     `gorm:"type:varchar(20);default:pending" json:"status"`
	StartedAt     *time.Time `json:"started_at,omitempty"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	CanceledAt    *time.Time `json:"canceled_at,omitempty"`
	ExternalSubID *string    `gorm:"type:varchar(128)" json:"external_sub_id,omitempty"`
	Tier          string     `gorm:"type:varchar(64);default:''" json:"tier"` // inherited from product at purchase time
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`

	Product *SubscriptionProduct `gorm:"foreignKey:ProductID" json:"product,omitempty"`
}
