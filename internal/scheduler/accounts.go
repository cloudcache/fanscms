package scheduler

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// EraseDeactivatedAccounts erases PII and soft-deletes accounts (and their sites +
// authored content) that have been deactivated longer than the retention window
// (report 12 §P1). PII is scrubbed to satisfy erasure; a soft-delete avoids the
// FK-cascade hazards of a hard row delete while removing the account from service.
// Reversible closures within the window are untouched.
func EraseDeactivatedAccounts(db *gorm.DB, retention time.Duration) JobFunc {
	return func(ctx context.Context) (int, error) {
		cutoff := time.Now().Add(-retention)
		var ids []uint64
		if err := db.WithContext(ctx).Raw(
			`SELECT id FROM users
			 WHERE status = 'deactivated' AND deactivated_at IS NOT NULL
			   AND deactivated_at < ? AND deleted_at IS NULL`, cutoff).
			Scan(&ids).Error; err != nil {
			return 0, err
		}

		now := time.Now()
		erased := 0
		for _, id := range ids {
			err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
				// Scrub PII + soft-delete the user. username/email are unique, so
				// anonymized values embed the id.
				if e := tx.Exec(`UPDATE users SET
					email = ?, username = ?, display_name = NULL, avatar_url = NULL,
					password = '', deleted_at = ?
					WHERE id = ?`,
					fmt.Sprintf("deleted+%d@deleted.invalid", id),
					fmt.Sprintf("deleted_%d", id), now, id).Error; e != nil {
					return e
				}
				// Soft-delete owned sites and authored content.
				if e := tx.Exec(`UPDATE tenants SET deleted_at = ? WHERE creator_id = ? AND deleted_at IS NULL`, now, id).Error; e != nil {
					return e
				}
				if e := tx.Exec(`UPDATE contents SET deleted_at = ? WHERE author_id = ? AND deleted_at IS NULL`, now, id).Error; e != nil {
					return e
				}
				return nil
			})
			if err != nil {
				return erased, err
			}
			erased++
		}
		return erased, nil
	}
}
