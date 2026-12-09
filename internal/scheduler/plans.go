package scheduler

import (
	"context"
	"time"

	"gorm.io/gorm"
)

// DowngradeExpiredPlans resets tenants whose paid plan has expired back to the
// free/default plan and marks the matching plan subscriptions expired. This is
// what stops the "paid plan never expires" revenue leak at the data level; the
// Gate read-path (GetTenantPlan) already treats an expired plan as free, so this
// sweep keeps stored state consistent. (report 12 §P0-1/§P0-2)
//
// Returned as a JobFunc closure over db so it is unit-testable in isolation.
func DowngradeExpiredPlans(db *gorm.DB) JobFunc {
	return func(ctx context.Context) (int, error) {
		now := time.Now()
		var affected int64
		err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			// Mark expired subscriptions first (active/grace with an elapsed expiry).
			if e := tx.Exec(`UPDATE creator_plan_subscriptions
				SET status = 'expired'
				WHERE status IN ('active','grace_period','past_due')
				  AND expires_at IS NOT NULL AND expires_at < ?`, now).Error; e != nil {
				return e
			}
			// Reset the tenant's effective plan to free/default. plan_id = NULL makes
			// GetTenantPlan fall through to the default plan.
			res := tx.Exec(`UPDATE tenants
				SET plan_id = NULL, plan = 'free', plan_expires_at = NULL
				WHERE deleted_at IS NULL
				  AND plan_expires_at IS NOT NULL AND plan_expires_at < ?`, now)
			if res.Error != nil {
				return res.Error
			}
			affected = res.RowsAffected
			return nil
		})
		return int(affected), err
	}
}
