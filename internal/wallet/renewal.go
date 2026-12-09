package wallet

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"
)

// nextRenewalExpiry extends a billing period. Lifetime/free or unknown cycles do
// not renew. Base is the later of now and the current expiry.
func nextRenewalExpiry(now time.Time, current *time.Time, cycle string) (time.Time, bool) {
	base := now
	if current != nil && current.After(now) {
		base = *current
	}
	switch cycle {
	case "monthly":
		return base.AddDate(0, 1, 0), true
	case "quarterly":
		return base.AddDate(0, 3, 0), true
	case "yearly":
		return base.AddDate(1, 0, 0), true
	default:
		return time.Time{}, false
	}
}

type dueRenewalRow struct {
	ID           uint64     `gorm:"column:id"`
	TenantID     uint64     `gorm:"column:tenant_id"`
	UserID       uint64     `gorm:"column:user_id"`
	PlanID       uint       `gorm:"column:plan_id"`
	ExpiresAt    *time.Time `gorm:"column:expires_at"`
	PlanName     string     `gorm:"column:plan_name"`
	Price        int64      `gorm:"column:price"`
	Currency     string     `gorm:"column:currency"`
	BillingCycle string     `gorm:"column:billing_cycle"`
	CreatorID    uint64     `gorm:"column:creator_id"`
}

// RenewDueVisitorSubscriptions auto-renews due visitor memberships for members who
// opted in and pay with Ling. Charging is idempotent per (subscription, period) via
// a deterministic renewal order number, so a crash/retry cannot double-charge.
func (s *Service) RenewDueVisitorSubscriptions(ctx context.Context) (int, error) {
	if s == nil || s.db == nil {
		return 0, nil
	}
	cfg := LoadConfig(s.db)
	if !cfg.VisitorPayWithLing {
		return 0, nil
	}
	now := time.Now()
	var rows []dueRenewalRow
	if err := s.db.WithContext(ctx).Raw(`
		SELECT vs.id, vs.tenant_id, vs.user_id, vs.plan_id, vs.expires_at,
		       vp.name AS plan_name, vp.price, vp.currency, vp.billing_cycle,
		       t.creator_id
		  FROM visitor_subscriptions vs
		  JOIN visitor_plans vp ON vp.id = vs.plan_id
		  JOIN tenants t ON t.id = vs.tenant_id
		 WHERE vs.auto_renew = TRUE
		   AND vs.cancel_at_period_end = FALSE
		   AND vs.status IN ('active','grace_period','past_due')
		   AND vs.expires_at IS NOT NULL
		   AND vs.expires_at <= ?
		   AND NOT EXISTS (
		       SELECT 1 FROM gateway_subscriptions gs
		        WHERE gs.visitor_subscription_id = vs.id
		          AND gs.status NOT IN ('canceled','cancelled','expired')
		   )`, now).Scan(&rows).Error; err != nil {
		return 0, err
	}

	renewed := 0
	for _, r := range rows {
		if r.Price <= 0 || IsLingDisabledForTenant(s.db, r.TenantID) {
			continue
		}
		newExpiry, ok := nextRenewalExpiry(now, r.ExpiresAt, r.BillingCycle)
		if !ok {
			continue
		}
		orderNo := fmt.Sprintf("VSR-%d-%d", r.ID, r.ExpiresAt.Unix())
		orderID, status, err := s.ensureRenewalOrder(ctx, orderNo, r)
		if err != nil || orderID == 0 {
			log.Printf("[renew] order for subscription %d failed: %v", r.ID, err)
			continue
		}
		// Already charged for this period (e.g. crash after charge) → just extend.
		if status == "paid" {
			s.db.WithContext(ctx).Exec(
				`UPDATE visitor_subscriptions SET status='active', expires_at=?, renewal_reminder_sent_at=NULL WHERE id=? AND expires_at < ?`,
				newExpiry, r.ID, newExpiry)
			renewed++
			continue
		}

		lingCost := cfg.FiatToLing(r.Price)
		if lingCost < 1 {
			lingCost = 1
		}
		feeRate := ResolveCreatorFeeRate(s.db, r.TenantID, cfg.CreatorFeeRate)
		_, spendErr := s.SpendForCreator(ctx, SpendForCreatorInput{
			PayerUserID: r.UserID,
			TenantID:    r.TenantID,
			CreatorID:   r.CreatorID,
			Gross:       lingCost,
			FeeRate:     feeRate,
			RefType:     RefTypeVisitorRenewal,
			RefID:       orderID,
		})
		if spendErr != nil {
			if errors.Is(spendErr, ErrInsufficientBalance) {
				s.db.WithContext(ctx).Exec(`UPDATE orders SET status='failed' WHERE id=?`, orderID)
				s.db.WithContext(ctx).Exec(`UPDATE visitor_subscriptions SET status='past_due' WHERE id=?`, r.ID)
				if s.renewalNotifier != nil {
					s.renewalNotifier.PaymentFailed(ctx, r.UserID, orderNo)
				}
				log.Printf("[renew] subscription %d insufficient ling for renewal", r.ID)
			} else {
				log.Printf("[renew] subscription %d charge failed: %v", r.ID, spendErr)
			}
			continue
		}
		s.db.WithContext(ctx).Exec(`UPDATE orders SET status='paid' WHERE id=?`, orderID)
		s.db.WithContext(ctx).Exec(
			`UPDATE visitor_subscriptions SET status='active', expires_at=?, renewal_reminder_sent_at=NULL WHERE id=?`,
			newExpiry, r.ID)
		if s.renewalNotifier != nil {
			s.renewalNotifier.SubscriptionActivated(ctx, r.UserID, r.TenantID, r.PlanName, &newExpiry)
		}
		renewed++
	}
	return renewed, nil
}

// ensureRenewalOrder creates (or finds) the deterministic renewal order for a
// subscription period and returns its id + status.
func (s *Service) ensureRenewalOrder(ctx context.Context, orderNo string, r dueRenewalRow) (uint64, string, error) {
	var id uint64
	s.db.WithContext(ctx).Raw(`SELECT id FROM orders WHERE order_no = ?`, orderNo).Scan(&id)
	if id == 0 {
		now := time.Now()
		extra := fmt.Sprintf(`{"source":"visitor_renewal","tenant_id":%d,"plan_id":%d,"subscription_id":%d}`,
			r.TenantID, r.PlanID, r.ID)
		err := s.db.WithContext(ctx).Exec(
			`INSERT INTO orders (order_no, user_id, product_id, tenant_id, amount, currency, status, payment_channel, source, extra, created_at, updated_at)
			 VALUES (?, ?, 0, ?, ?, ?, 'pending', 'ling', 'creator', ?, ?, ?)`,
			orderNo, r.UserID, r.TenantID, r.Price, r.Currency, extra, now, now,
		).Error
		if err != nil {
			// Duplicate race: fall through to re-select.
			s.db.WithContext(ctx).Raw(`SELECT id FROM orders WHERE order_no = ?`, orderNo).Scan(&id)
			if id == 0 {
				return 0, "", err
			}
		} else {
			s.db.WithContext(ctx).Raw(`SELECT id FROM orders WHERE order_no = ?`, orderNo).Scan(&id)
		}
	}
	if id == 0 {
		return 0, "", fmt.Errorf("renewal order not created")
	}
	var status string
	s.db.WithContext(ctx).Raw(`SELECT status FROM orders WHERE id = ?`, id).Scan(&status)
	return id, status, nil
}

// SendVisitorRenewalReminders emails members whose subscription expires within the
// next 3 days (once per period).
func (s *Service) SendVisitorRenewalReminders(ctx context.Context) (int, error) {
	if s == nil || s.db == nil || s.renewalNotifier == nil {
		return 0, nil
	}
	now := time.Now()
	horizon := now.Add(3 * 24 * time.Hour)
	type reminderRow struct {
		ID        uint64    `gorm:"column:id"`
		TenantID  uint64    `gorm:"column:tenant_id"`
		UserID    uint64    `gorm:"column:user_id"`
		ExpiresAt time.Time `gorm:"column:expires_at"`
		PlanName  string    `gorm:"column:plan_name"`
	}
	var rows []reminderRow
	if err := s.db.WithContext(ctx).Raw(`
		SELECT vs.id, vs.tenant_id, vs.user_id, vs.expires_at, vp.name AS plan_name
		  FROM visitor_subscriptions vs
		  JOIN visitor_plans vp ON vp.id = vs.plan_id
		 WHERE vs.status = 'active'
		   AND vs.expires_at IS NOT NULL
		   AND vs.expires_at > ?
		   AND vs.expires_at <= ?
		   AND vs.renewal_reminder_sent_at IS NULL`, now, horizon).Scan(&rows).Error; err != nil {
		return 0, err
	}
	sent := 0
	for _, r := range rows {
		s.renewalNotifier.RenewalReminder(ctx, r.UserID, r.TenantID, r.PlanName, r.ExpiresAt)
		s.db.WithContext(ctx).Exec(`UPDATE visitor_subscriptions SET renewal_reminder_sent_at = ? WHERE id = ?`, now, r.ID)
		sent++
	}
	return sent, nil
}
