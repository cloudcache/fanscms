package wallet

import "time"

// Wallet represents a user's Ling (灵) balance and lifetime aggregates.
// 1 Ling = 1 unit (BIGINT, no decimals) — to avoid float precision issues.
type Wallet struct {
	ID             uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID         uint64    `gorm:"uniqueIndex" json:"user_id"`
	Balance        uint64    `json:"balance"`
	FrozenBalance  uint64    `json:"frozen_balance"`
	TotalRecharged uint64    `json:"total_recharged"`
	TotalSpent     uint64    `json:"total_spent"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (Wallet) TableName() string { return "user_wallets" }

// Transaction types. Kept as package-level consts for grep-ability.
const (
	TxTypeRecharge = "recharge" // user recharges fiat → ling
	TxTypeSpend    = "spend"    // ling deducted (subscribe / content purchase)
	TxTypeRefund   = "refund"   // refund returned to balance
	TxTypeReward   = "reward"   // platform gift / promotion
	TxTypeFreeze   = "freeze"   // ling frozen for pending withdrawal
	TxTypeUnfreeze = "unfreeze" // freeze released (withdrawal rejected)
	TxTypeWithdraw = "withdraw" // withdrawal finalized (frozen → out)
)

// Ref types for wallet_transactions.ref_type and creator_earning_records.ref_type.
const (
	RefTypeRechargeOrder       = "recharge_order"
	RefTypeVisitorSubscription = "visitor_subscription"
	RefTypeContentPurchase     = "content_purchase"
	RefTypeWithdrawalRequest   = "withdrawal_request"
	// RefTypeFiatOrder marks earnings credited from a fiat (gateway) order. It uses the
	// orders.id as ref_id, which is globally unique, so it never collides with the Ling
	// path's per-purchase/subscription ref_ids.
	RefTypeFiatOrder = "fiat_order"
	// RefTypeVisitorRenewal marks an automatic Ling renewal charge.
	RefTypeVisitorRenewal = "visitor_renewal"
)

// Transaction is an immutable ledger entry for wallet balance changes.
type Transaction struct {
	ID           uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID       uint64    `gorm:"index:idx_wt_user,priority:1" json:"user_id"`
	Type         string    `gorm:"type:varchar(32)" json:"type"`
	Amount       int64     `json:"amount"` // signed: +=in, -=out
	BalanceAfter uint64    `json:"balance_after"`
	RefType      *string   `gorm:"type:varchar(32)" json:"ref_type,omitempty"`
	RefID        *uint64   `json:"ref_id,omitempty"`
	Remark       *string   `gorm:"type:varchar(256)" json:"remark,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

func (Transaction) TableName() string { return "wallet_transactions" }

// Recharge order status values.
const (
	RechargeStatusPending  = "pending"
	RechargeStatusPaid     = "paid"
	RechargeStatusFailed   = "failed"
	RechargeStatusRefunded = "refunded"
)

// RechargeOrder records a user's fiat → ling recharge.
type RechargeOrder struct {
	ID             uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	OrderNo        string     `gorm:"type:varchar(64);uniqueIndex" json:"order_no"`
	UserID         uint64     `json:"user_id"`
	FiatAmount     int64      `json:"fiat_amount"` // minor units (cents/分)
	FiatCurrency   string     `gorm:"type:varchar(8);default:CNY" json:"fiat_currency"`
	LingAmount     uint64     `json:"ling_amount"`
	ExchangeRate   float64    `gorm:"type:decimal(10,4);default:1.0000" json:"exchange_rate"`
	PaymentChannel *string    `gorm:"type:varchar(32)" json:"payment_channel,omitempty"`
	ProviderRef    *string    `gorm:"type:varchar(128)" json:"provider_ref,omitempty"`
	Status         string     `gorm:"type:varchar(20);default:pending" json:"status"`
	PaidAt         *time.Time `json:"paid_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

func (RechargeOrder) TableName() string { return "recharge_orders" }

// CreatorEarnings is the per-tenant aggregate of a creator's ling earnings.
type CreatorEarnings struct {
	ID                 uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID           uint64    `gorm:"uniqueIndex" json:"tenant_id"`
	CreatorID          uint64    `json:"creator_id"`
	AvailableLing      uint64    `json:"available_ling"`
	FrozenLing         uint64    `json:"frozen_ling"`
	TotalEarnedLing    uint64    `json:"total_earned_ling"`
	TotalPlatformFee   uint64    `json:"total_platform_fee"`
	TotalWithdrawnLing uint64    `json:"total_withdrawn_ling"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

func (CreatorEarnings) TableName() string { return "creator_earnings" }

// Earning record types.
const (
	EarningTypeVisitorSubscription = "visitor_subscription"
	EarningTypeContentPurchase     = "content_purchase"
	EarningTypeRefund              = "refund"
)

// EarningRecord is an immutable per-transaction breakdown.
type EarningRecord struct {
	ID          uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID    uint64    `json:"tenant_id"`
	CreatorID   uint64    `json:"creator_id"`
	Type        string    `gorm:"type:varchar(32)" json:"type"`
	GrossLing   uint64    `json:"gross_ling"`
	FeeLing     uint64    `json:"fee_ling"`
	FeeRate     float64   `gorm:"type:decimal(5,4)" json:"fee_rate"`
	NetLing     uint64    `json:"net_ling"`
	PayerUserID *uint64   `json:"payer_user_id,omitempty"`
	RefType     *string   `gorm:"type:varchar(32)" json:"ref_type,omitempty"`
	RefID       *uint64   `json:"ref_id,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

func (EarningRecord) TableName() string { return "creator_earning_records" }

// Withdrawal status values.
const (
	WithdrawalStatusPending    = "pending"
	WithdrawalStatusApproved   = "approved"
	WithdrawalStatusRejected   = "rejected"
	WithdrawalStatusProcessing = "processing"
	WithdrawalStatusCompleted  = "completed"
)

// WithdrawalRequest is a creator's ling → fiat withdrawal application.
type WithdrawalRequest struct {
	ID                uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	CreatorID         uint64     `json:"creator_id"`
	TenantID          uint64     `json:"tenant_id"`
	LingAmount        uint64     `json:"ling_amount"`
	ExchangeRate      float64    `gorm:"type:decimal(10,4)" json:"exchange_rate"`
	FiatAmountGross   int64      `json:"fiat_amount_gross"` // minor units (cents/分)
	WithdrawalFeeRate float64    `gorm:"type:decimal(5,4)" json:"withdrawal_fee_rate"`
	WithdrawalFeeFiat int64      `json:"withdrawal_fee_fiat"` // minor units (cents/分)
	FiatAmountNet     int64      `json:"fiat_amount_net"`     // minor units (cents/分)
	FiatCurrency      string     `gorm:"type:varchar(8);default:CNY" json:"fiat_currency"`
	PaymentChannel    *string    `gorm:"type:varchar(32)" json:"payment_channel,omitempty"`
	PaymentAccount    *string    `gorm:"type:varchar(512)" json:"payment_account,omitempty"`
	Status            string     `gorm:"type:varchar(20);default:pending" json:"status"`
	AutoApproved      bool       `json:"auto_approved"`
	AdminNote         *string    `gorm:"type:varchar(512)" json:"admin_note,omitempty"`
	ProcessedBy       *uint64    `json:"processed_by,omitempty"`
	ProcessedAt       *time.Time `json:"processed_at,omitempty"`
	PayoutReference   *string    `gorm:"type:varchar(255)" json:"payout_reference,omitempty"`
	PayoutProof       *string    `gorm:"type:varchar(1024)" json:"payout_proof,omitempty"`
	PaidAt            *time.Time `json:"paid_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

func (WithdrawalRequest) TableName() string { return "withdrawal_requests" }
