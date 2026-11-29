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
		res := db.WithContext(ctx).Exec(`UPDATE visitor_subscriptions
			SET status = 'expired'
			WHERE status IN ('active','grace_period','past_due')
			  AND expires_at IS NOT NULL AND expires_at < ?`, time.Now())
		return int(res.RowsAffected), res.Error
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
