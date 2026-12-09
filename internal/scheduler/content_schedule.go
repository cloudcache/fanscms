package scheduler

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
)

type scheduledContentRow struct {
	ID       uint64 `gorm:"column:id"`
	TenantID uint64 `gorm:"column:tenant_id"`
}

func groupContentIDsByTenant(rows []scheduledContentRow) ([]uint64, map[uint64][]uint64) {
	order := make([]uint64, 0, len(rows))
	byTenant := make(map[uint64][]uint64, len(rows))
	for _, row := range rows {
		if _, ok := byTenant[row.TenantID]; !ok {
			order = append(order, row.TenantID)
		}
		byTenant[row.TenantID] = append(byTenant[row.TenantID], row.ID)
	}
	return order, byTenant
}

// PublishScheduledContents transitions due 'scheduled' content to 'published' and
// asks the tenant to rebuild. Content whose scheduled_at is in the future is left
// untouched. If the rebuild cannot be enqueued, that tenant's status change is
// reverted so the next scan retries instead of silently leaving the article
// "published" in the DB but missing from the live site.
func PublishScheduledContents(db *gorm.DB, enqueue func(context.Context, uint64) error) JobFunc {
	return func(ctx context.Context) (int, error) {
		now := time.Now()
		var rows []scheduledContentRow
		if err := db.WithContext(ctx).Raw(
			`SELECT id, tenant_id FROM contents
			 WHERE status = 'scheduled' AND scheduled_at IS NOT NULL AND scheduled_at <= ? AND deleted_at IS NULL`,
			now,
		).Scan(&rows).Error; err != nil {
			return 0, err
		}
		if len(rows) == 0 {
			return 0, nil
		}
		order, byTenant := groupContentIDsByTenant(rows)

		var total int
		var firstErr error
		for _, tenantID := range order {
			ids := byTenant[tenantID]
			res := db.WithContext(ctx).Exec(
				`UPDATE contents SET status = 'published', published_at = COALESCE(published_at, ?),
				    version = version + 1, updated_at = ?
				 WHERE id IN ? AND status = 'scheduled' AND deleted_at IS NULL`,
				now, now, ids,
			)
			if res.Error != nil {
				if firstErr == nil {
					firstErr = res.Error
				}
				continue
			}
			affected := int(res.RowsAffected)
			if affected == 0 {
				continue
			}
			if enqueue != nil {
				if err := enqueue(ctx, tenantID); err != nil {
					// Revert so this tenant's due content is retried on the next scan.
					revertErr := db.WithContext(ctx).Exec(
						`UPDATE contents SET status = 'scheduled', updated_at = ?
						 WHERE id IN ? AND status = 'published'`,
						now, ids,
					).Error
					if firstErr == nil {
						firstErr = fmt.Errorf("enqueue build for tenant %d: %w", tenantID, err)
					}
					if revertErr != nil && firstErr == nil {
						firstErr = revertErr
					}
					continue
				}
			}
			total += affected
		}
		return total, firstErr
	}
}

// ExpirePublishedContents archives published content whose expired_at has passed
// and rebuilds the tenant, so expired articles stop being served everywhere. As
// with scheduled publishing, a failed enqueue reverts the archive so the next
// scan retries.
func ExpirePublishedContents(db *gorm.DB, enqueue func(context.Context, uint64) error) JobFunc {
	return func(ctx context.Context) (int, error) {
		now := time.Now()
		var rows []scheduledContentRow
		if err := db.WithContext(ctx).Raw(
			`SELECT id, tenant_id FROM contents
			 WHERE status = 'published' AND expired_at IS NOT NULL AND expired_at <= ? AND deleted_at IS NULL`,
			now,
		).Scan(&rows).Error; err != nil {
			return 0, err
		}
		if len(rows) == 0 {
			return 0, nil
		}
		order, byTenant := groupContentIDsByTenant(rows)

		var total int
		var firstErr error
		for _, tenantID := range order {
			ids := byTenant[tenantID]
			res := db.WithContext(ctx).Exec(
				`UPDATE contents SET status = 'archived', version = version + 1, updated_at = ?
				 WHERE id IN ? AND status = 'published' AND deleted_at IS NULL`,
				now, ids,
			)
			if res.Error != nil {
				if firstErr == nil {
					firstErr = res.Error
				}
				continue
			}
			affected := int(res.RowsAffected)
			if affected == 0 {
				continue
			}
			if enqueue != nil {
				if err := enqueue(ctx, tenantID); err != nil {
					revertErr := db.WithContext(ctx).Exec(
						`UPDATE contents SET status = 'published', updated_at = ?
						 WHERE id IN ? AND status = 'archived'`,
						now, ids,
					).Error
					if firstErr == nil {
						firstErr = fmt.Errorf("enqueue build for tenant %d: %w", tenantID, err)
					}
					if revertErr != nil && firstErr == nil {
						firstErr = revertErr
					}
					continue
				}
			}
			total += affected
		}
		return total, firstErr
	}
}
