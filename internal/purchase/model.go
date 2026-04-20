package purchase

import "time"

// ContentPurchase records a one-time content purchase by a visitor.
type ContentPurchase struct {
	ID          uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID    uint64    `json:"tenant_id"`
	ContentID   uint64    `json:"content_id"`
	UserID      uint64    `json:"user_id"`
	OrderID     *uint64   `json:"order_id,omitempty"`
	Amount      float64   `gorm:"type:decimal(10,2)" json:"amount"`
	Currency    string    `gorm:"type:varchar(8);default:CNY" json:"currency"`
	Status      string    `gorm:"type:varchar(20);default:completed" json:"status"` // completed | refunded
	PurchasedAt time.Time `json:"purchased_at"`
	CreatedAt   time.Time `json:"created_at"`
}

func (ContentPurchase) TableName() string { return "content_purchases" }
