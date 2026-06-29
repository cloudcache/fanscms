package wallet

import (
	"strconv"

	"gorm.io/gorm"
)

// LingConfig captures the current platform-level ling configuration snapshot.
// Values are resolved live from site_configs on each read (cheap, <1ms).
type LingConfig struct {
	Name                       string  `json:"name"`
	Symbol                     string  `json:"symbol"`
	ExchangeRate               float64 `json:"exchange_rate"`       // 1 CNY = N ling
	MinRecharge                uint64  `json:"min_recharge"`
	MaxRecharge                uint64  `json:"max_recharge"`
	CreatorFeeRate             float64 `json:"creator_fee_rate"`    // 0~1
	WithdrawalFeeRate          float64 `json:"withdrawal_fee_rate"` // 0~1
	MinWithdrawal              uint64  `json:"min_withdrawal"`
	WithdrawalRequireApproval  bool    `json:"withdrawal_require_approval"`
	WithdrawalAutoThreshold    uint64  `json:"withdrawal_auto_threshold"`
	VisitorPayWithLing         bool    `json:"visitor_pay_with_ling"`
}

// ConfigKey is the site_configs.config_key namespace prefix.
const ConfigKey = "platform.ling."

// LoadConfig reads the full Ling configuration from site_configs.
// Missing keys fall back to sane defaults so the system degrades gracefully.
func LoadConfig(db *gorm.DB) LingConfig {
	kv := loadKV(db, ConfigKey)

	cfg := LingConfig{
		Name:                      firstNonEmpty(kv["platform.ling.name"], "灵"),
		Symbol:                    firstNonEmpty(kv["platform.ling.symbol"], "✦"),
		ExchangeRate:              parseFloat(kv["platform.ling.exchange_rate"], 1.0),
		MinRecharge:               parseUint(kv["platform.ling.min_recharge"], 10),
		MaxRecharge:               parseUint(kv["platform.ling.max_recharge"], 50000),
		CreatorFeeRate:            parseFloat(kv["platform.ling.creator_fee_rate"], 0.1),
		WithdrawalFeeRate:         parseFloat(kv["platform.ling.withdrawal_fee_rate"], 0.01),
		MinWithdrawal:             parseUint(kv["platform.ling.min_withdrawal"], 100),
		WithdrawalRequireApproval: parseBool(kv["platform.ling.withdrawal_require_approval"], true),
		WithdrawalAutoThreshold:   parseUint(kv["platform.ling.withdrawal_auto_threshold"], 0),
		VisitorPayWithLing:        parseBool(kv["platform.ling.visitor_pay_with_ling"], true),
	}
	return cfg
}

// ResolveCreatorFeeRate returns the effective platform fee rate for a tenant,
// honoring the decision: global → creator_plans.earning_fee_rate override →
// (future) tenant-level override.
func ResolveCreatorFeeRate(db *gorm.DB, tenantID uint64, global float64) float64 {
	// Look up the creator's currently active plan.
	var planFeeRate *float64
	row := struct {
		Rate *float64 `gorm:"column:earning_fee_rate"`
	}{}
	err := db.Raw(`
		SELECT cp.earning_fee_rate
		  FROM tenants t
		  JOIN creator_plans cp ON cp.id = t.plan_id
		 WHERE t.id = ? AND t.deleted_at IS NULL
		 LIMIT 1`, tenantID).Scan(&row).Error
	if err == nil && row.Rate != nil {
		planFeeRate = row.Rate
	}
	if planFeeRate != nil {
		return *planFeeRate
	}
	return global
}

// IsLingDisabledForTenant returns true if the admin has opted this tenant out
// of the ling payment system (visitor payments fall back to direct creator gateway).
func IsLingDisabledForTenant(db *gorm.DB, tenantID uint64) bool {
	var disabled int
	db.Raw(`SELECT ling_disabled FROM tenants WHERE id = ? AND deleted_at IS NULL`, tenantID).Scan(&disabled)
	return disabled != 0
}

// FiatToLing converts a fiat amount in minor units (cents/分) to ling using the
// current rate. fiatCents is an integer count of cents (e.g. 1999 = ¥19.99).
func (c LingConfig) FiatToLing(fiatCents int64) uint64 {
	if fiatCents <= 0 {
		return 0
	}
	fiat := float64(fiatCents) / 100.0
	if c.ExchangeRate <= 0 {
		return uint64(fiat + 0.5)
	}
	v := fiat * c.ExchangeRate
	if v < 0 {
		return 0
	}
	return uint64(v + 0.5)
}

// LingToFiat converts ling back to a fiat amount in minor units (cents/分).
func (c LingConfig) LingToFiat(ling uint64) int64 {
	if c.ExchangeRate <= 0 {
		return int64(ling) * 100
	}
	return int64(float64(ling)/c.ExchangeRate*100 + 0.5)
}

// --- helpers ---

func loadKV(db *gorm.DB, prefix string) map[string]string {
	out := make(map[string]string)
	var rows []struct {
		K string `gorm:"column:config_key"`
		V string `gorm:"column:config_value"`
	}
	db.Raw(`SELECT config_key, config_value FROM site_configs WHERE config_key LIKE ?`,
		prefix+"%").Scan(&rows)
	for _, r := range rows {
		out[r.K] = r.V
	}
	return out
}

func firstNonEmpty(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func parseFloat(s string, fallback float64) float64 {
	if s == "" {
		return fallback
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return fallback
	}
	return v
}

func parseUint(s string, fallback uint64) uint64 {
	if s == "" {
		return fallback
	}
	v, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return fallback
	}
	return v
}

func parseBool(s string, fallback bool) bool {
	if s == "" {
		return fallback
	}
	v, err := strconv.ParseBool(s)
	if err != nil {
		return fallback
	}
	return v
}
