package scheduler

import (
	"context"
	"time"

	"gorm.io/gorm"
)

// ExpireVisitorSubscriptions transitions visitor subscriptions whose paid period
// has elapsed to 'expired'. Content access is already gated lazily by expiry, but
// keeping the status column consistent is needed for accurate reporting and for
// the auto-renew pipeline to find renewable subscriptions. (report 12 §P1)
func ExpireVisitorSubscriptions(db *gorm.DB) JobFunc {
	return func(ctx context.Context) (int, error) {
		now := time.Now()
		// Give lapsed paid memberships a short grace window before revoking access.
		const graceWindow = 3 * 24 * time.Hour
		graceCutoff := now.Add(-graceWindow)

		var expired, graced int64
		err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			// 1) Memberships past the grace window (or trials) become expired.
			res := tx.Exec(`UPDATE visitor_subscriptions
				SET status = 'expired'
				WHERE status IN ('active','grace_period','past_due','trialing')
				  AND expires_at IS NOT NULL AND expires_at < ?`, graceCutoff)
			if res.Error != nil {
				return res.Error
			}
			expired = res.RowsAffected

			// 2) Recently-lapsed active memberships enter grace_period (access stays).
			res = tx.Exec(`UPDATE visitor_subscriptions
				SET status = 'grace_period'
				WHERE status = 'active'
				  AND expires_at IS NOT NULL AND expires_at < ? AND expires_at >= ?`, now, graceCutoff)
			if res.Error != nil {
				return res.Error
			}
			graced = res.RowsAffected
			return nil
		})
		return int(expired + graced), err
	}
}

// CleanupAbandonedOrders marks never-paid orders (and their pending content
// purchases) as expired after a TTL, so pending rows don't accumulate forever and
// a stale checkout can't be completed much later. (report 12 §P1)
func CleanupAbandonedOrders(db *gorm.DB, ttl time.Duration) JobFunc {
	return func(ctx context.Context) (int, error) {
		cutoff := time.Now().Add(-ttl)
		var affected int64
		err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			// Expire the pending content purchases tied to stale pending orders.
			if e := tx.Exec(`UPDATE content_purchases
				SET status = 'expired'
				WHERE status = 'pending_payment'
				  AND order_id IN (SELECT id FROM orders WHERE status = 'pending' AND created_at < ?)`, cutoff).Error; e != nil {
				return e
			}
			res := tx.Exec(`UPDATE orders SET status = 'expired'
				WHERE status = 'pending' AND created_at < ?`, cutoff)
			affected = res.RowsAffected
			return res.Error
		})
		return int(affected), err
	}
}
