package scheduler

import (
	"context"
	"time"

	"gorm.io/gorm"
)

// PublishScheduledContents transitions due 'scheduled' content to 'published' and
// asks the tenant to rebuild. Content whose scheduled_at is in the future is left
// untouched. (Previously scheduled_at was stored but never executed.)
func PublishScheduledContents(db *gorm.DB, enqueue func(context.Context, uint64) error) JobFunc {
	return func(ctx context.Context) (int, error) {
		now := time.Now()
		var tenantIDs []uint64
		if err := db.WithContext(ctx).Raw(
			`SELECT DISTINCT tenant_id FROM contents
			 WHERE status = 'scheduled' AND scheduled_at IS NOT NULL AND scheduled_at <= ? AND deleted_at IS NULL`,
			now,
		).Scan(&tenantIDs).Error; err != nil {
			return 0, err
		}
		if len(tenantIDs) == 0 {
			return 0, nil
		}
		var affected int64
		err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			res := tx.Exec(
				`UPDATE contents SET status = 'published', published_at = COALESCE(published_at, ?), updated_at = ?
				 WHERE status = 'scheduled' AND scheduled_at IS NOT NULL AND scheduled_at <= ? AND deleted_at IS NULL`,
				now, now, now,
			)
			if res.Error != nil {
				return res.Error
			}
			affected = res.RowsAffected
			return nil
		})
		if err != nil {
			return 0, err
		}
		for _, tid := range tenantIDs {
			if enqueue != nil {
				_ = enqueue(ctx, tid)
			}
		}
		return int(affected), nil
	}
}

// ExpirePublishedContents archives published content whose expired_at has passed
// and rebuilds the tenant, so expired articles stop being served everywhere.
func ExpirePublishedContents(db *gorm.DB, enqueue func(context.Context, uint64) error) JobFunc {
	return func(ctx context.Context) (int, error) {
		now := time.Now()
		var tenantIDs []uint64
		if err := db.WithContext(ctx).Raw(
			`SELECT DISTINCT tenant_id FROM contents
			 WHERE status = 'published' AND expired_at IS NOT NULL AND expired_at <= ? AND deleted_at IS NULL`,
			now,
		).Scan(&tenantIDs).Error; err != nil {
			return 0, err
		}
		if len(tenantIDs) == 0 {
			return 0, nil
		}
		var affected int64
		err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			res := tx.Exec(
				`UPDATE contents SET status = 'archived', updated_at = ?
				 WHERE status = 'published' AND expired_at IS NOT NULL AND expired_at <= ? AND deleted_at IS NULL`,
				now, now,
			)
			if res.Error != nil {
				return res.Error
			}
			affected = res.RowsAffected
			return nil
		})
		if err != nil {
			return 0, err
		}
		for _, tid := range tenantIDs {
			if enqueue != nil {
				_ = enqueue(ctx, tid)
			}
		}
		return int(affected), nil
	}
}
