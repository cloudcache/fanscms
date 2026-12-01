package subscription

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"cms/internal/payment"

	"gorm.io/gorm"
)

// GatewaySubscription links a provider subscription (e.g. Stripe Subscription) to
// the local visitor subscription + order.
type GatewaySubscription struct {
	ID                    uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Provider              string     `gorm:"type:varchar(32)" json:"provider"`
	SubscriptionID        string     `gorm:"type:varchar(128)" json:"subscription_id"`
	TenantID              uint64     `json:"tenant_id"`
	UserID                uint64     `json:"user_id"`
	OrderID               *uint64    `json:"order_id,omitempty"`
	PlanID                uint       `json:"plan_id"`
	VisitorSubscriptionID *uint64    `json:"visitor_subscription_id,omitempty"`
	GatewayScope          string     `gorm:"type:varchar(16);default:platform" json:"gateway_scope"`
	Status                string     `gorm:"type:varchar(32);default:active" json:"status"`
	CurrentPeriodEnd      *time.Time `json:"current_period_end,omitempty"`
	CancelAtPeriodEnd     bool       `json:"cancel_at_period_end"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
}

func (GatewaySubscription) TableName() string { return "gateway_subscriptions" }

func (s *Service) findGatewaySubscription(provider, subscriptionID string) (*GatewaySubscription, error) {
	if strings.TrimSpace(subscriptionID) == "" {
		return nil, gorm.ErrRecordNotFound
	}
	var g GatewaySubscription
	if err := s.db.Where("provider = ? AND subscription_id = ?", provider, subscriptionID).First(&g).Error; err != nil {
		return nil, err
	}
	return &g, nil
}

// RegisterGatewaySubscription records the provider subscription at checkout so
// invoice webhooks can be matched before the first invoice is processed.
func (s *Service) RegisterGatewaySubscription(ctx context.Context, provider, orderNo, subscriptionID, customerID string) error {
	if strings.TrimSpace(subscriptionID) == "" {
		return nil
	}
	if existing, err := s.findGatewaySubscription(provider, subscriptionID); err == nil && existing != nil {
		return nil
	}
	order, err := s.repo.FindOrderByOrderNo(orderNo)
	if err != nil {
		return ErrOrderNotFound
	}
	var extra struct {
		TenantID     uint64 `json:"tenant_id"`
		PlanID       uint   `json:"plan_id"`
		GatewayScope string `json:"gateway_scope"`
	}
	if order.Extra != nil {
		_ = json.Unmarshal([]byte(*order.Extra), &extra)
	}
	scope := extra.GatewayScope
	if scope == "" {
		scope = "platform"
	}
	tenantID := extra.TenantID
	if tenantID == 0 && order.TenantID != nil {
		tenantID = *order.TenantID
	}
	orderID := order.ID
	g := &GatewaySubscription{
		Provider: provider, SubscriptionID: subscriptionID,
		TenantID: tenantID, UserID: order.UserID, OrderID: &orderID, PlanID: extra.PlanID,
		GatewayScope: scope, Status: "pending",
	}
	if err := s.db.WithContext(ctx).Create(g).Error; err != nil {
		return err
	}
	if customerID != "" && tenantID > 0 {
		// Billing portal needs the provider customer id; subscription checkout does
		// not pass through processPayment, so record it here.
		s.db.Exec(
			`INSERT INTO member_billing_customers (tenant_id, user_id, provider, customer_id, created_at, updated_at)
			 VALUES (?, ?, ?, ?, NOW(), NOW())
			 ON DUPLICATE KEY UPDATE customer_id = VALUES(customer_id), updated_at = NOW()`,
			tenantID, order.UserID, provider, customerID,
		)
	}
	return nil
}

// HandleGatewaySubscriptionEvent applies invoice/subscription lifecycle events.
func (s *Service) HandleGatewaySubscriptionEvent(ctx context.Context, provider string, ev *payment.WebhookEvent) error {
	switch ev.Type {
	case "invoice.paid":
		return s.handleInvoicePaid(ctx, provider, ev)
	case "invoice.payment_failed":
		return s.handleInvoiceFailed(ctx, provider, ev)
	case "customer.subscription.updated":
		return s.handleSubscriptionUpdated(ctx, provider, ev)
	case "customer.subscription.deleted":
		return s.handleSubscriptionDeleted(ctx, provider, ev)
	}
	return nil
}

func (s *Service) handleInvoicePaid(ctx context.Context, provider string, ev *payment.WebhookEvent) error {
	g, err := s.ensureGatewayMapping(ctx, provider, ev)
	if err != nil {
		return err
	}
	if g == nil {
		return nil
	}
	if ev.CustomerID != "" && g.TenantID > 0 {
		s.db.Exec(
			`INSERT INTO member_billing_customers (tenant_id, user_id, provider, customer_id, created_at, updated_at)
			 VALUES (?, ?, ?, ?, NOW(), NOW())
			 ON DUPLICATE KEY UPDATE customer_id = VALUES(customer_id), updated_at = NOW()`,
			g.TenantID, g.UserID, provider, ev.CustomerID,
		)
	}
	// Idempotency: renewal invoices are keyed by invoice id.
	if ev.InvoiceID != "" {
		var existing int64
		s.db.Model(&Order{}).Where("order_no = ?", "SIRS-"+ev.InvoiceID).Count(&existing)
		if existing > 0 {
			return nil
		}
	}

	var notifier struct {
		userID   uint64
		tenantID uint64
		planName string
		expires  *time.Time
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if g.VisitorSubscriptionID == nil {
			// First invoice: activate from the pending order and link the mapping.
			var order *Order
			var err error
			if g.OrderID != nil && *g.OrderID > 0 {
				var o Order
				if findErr := tx.Where("id = ?", *g.OrderID).First(&o).Error; findErr == nil {
					order = &o
				}
			}
			if order == nil && ev.OrderNo != "" {
				order, err = s.repo.FindOrderByOrderNo(ev.OrderNo)
			}
			if err != nil || order == nil {
				return ErrOrderNotFound
			}
			now := time.Now()
			orderUpdates := map[string]interface{}{"status": "paid", "paid_at": now}
			if ev.TradeNo != "" {
				orderUpdates["payment_trade_no"] = ev.TradeNo
			}
			if err := tx.Model(&Order{}).Where("id = ?", order.ID).Updates(orderUpdates).Error; err != nil {
				return err
			}
			order.Status = "paid"
			expires := ev.PeriodEnd
			var localID uint64
			tx.Raw(`SELECT id FROM visitor_subscriptions WHERE order_id = ? ORDER BY id DESC LIMIT 1`, order.ID).Scan(&localID)
			if localID == 0 {
				if err := s.activateVisitorSubscriptionAt(tx, order, expires); err != nil {
					return err
				}
				tx.Raw(`SELECT id FROM visitor_subscriptions WHERE order_id = ? ORDER BY id DESC LIMIT 1`, order.ID).Scan(&localID)
			}
			if localID > 0 {
				gid := localID
				g.VisitorSubscriptionID = &gid
			}
			if err := tx.Model(&GatewaySubscription{}).Where("id = ?", g.ID).Updates(map[string]interface{}{
				"visitor_subscription_id": g.VisitorSubscriptionID,
				"status":                  "active",
				"current_period_end":      expires,
			}).Error; err != nil {
				return err
			}
			notifier.userID = order.UserID
			notifier.tenantID = orderTenantID(order)
			notifier.expires = expires
			notifier.planName = s.visitorPlanName(order.ID)
			return nil
		}

		// Renewal: extend the local membership and record/credit the invoice.
		expires := ev.PeriodEnd
		if expires == nil {
			t := time.Now().AddDate(0, 1, 0)
			expires = &t
		}
		if err := tx.Model(&plangateVisitorSubscription{}).Where("id = ?", *g.VisitorSubscriptionID).
			Updates(map[string]interface{}{"status": "active", "expires_at": expires, "cancel_at_period_end": false}).Error; err != nil {
			return err
		}
		renewal, err := s.createRenewalOrderTx(tx, g, ev)
		if err != nil {
			return err
		}
		if renewal != nil {
			if err := s.creditFiatOrderEarnings(tx, g.TenantID, renewal, "visitor_subscription"); err != nil {
				return err
			}
		}
		if err := tx.Model(&GatewaySubscription{}).Where("id = ?", g.ID).Updates(map[string]interface{}{
			"status": "active", "current_period_end": expires,
		}).Error; err != nil {
			return err
		}
		notifier.userID = g.UserID
		notifier.tenantID = g.TenantID
		notifier.expires = expires
		return nil
	})
	if err != nil {
		return err
	}
	if s.memberNotifier != nil && notifier.userID > 0 {
		s.memberNotifier.SubscriptionActivated(ctx, notifier.userID, notifier.tenantID, notifier.planName, notifier.expires)
	}
	if s.eventEmitter != nil && notifier.userID > 0 {
		s.eventEmitter.Emit(notifier.tenantID, "member.subscribed", map[string]interface{}{"user_id": notifier.userID})
	}
	return nil
}

// plangateVisitorSubscription is a tiny table-name helper to avoid importing the
// model just for an update.
type plangateVisitorSubscription struct{}

func (plangateVisitorSubscription) TableName() string { return "visitor_subscriptions" }

func (s *Service) ensureGatewayMapping(ctx context.Context, provider string, ev *payment.WebhookEvent) (*GatewaySubscription, error) {
	if g, err := s.findGatewaySubscription(provider, ev.SubscriptionID); err == nil {
		return g, nil
	}
	if ev.OrderNo == "" {
		return nil, nil
	}
	if err := s.RegisterGatewaySubscription(ctx, provider, ev.OrderNo, ev.SubscriptionID, ev.CustomerID); err != nil {
		if errors.Is(err, ErrOrderNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return s.findGatewaySubscription(provider, ev.SubscriptionID)
}

func (s *Service) createRenewalOrderTx(tx *gorm.DB, g *GatewaySubscription, ev *payment.WebhookEvent) (*Order, error) {
	invoiceID := ev.InvoiceID
	if invoiceID == "" {
		invoiceID = fmt.Sprintf("%d", time.Now().UnixNano())
	}
	orderNo := "SIRS-" + invoiceID
	scope := g.GatewayScope
	if scope == "" {
		scope = "platform"
	}
	extra := fmt.Sprintf(`{"source":"visitor_subscription","tenant_id":%d,"plan_id":%d,"subscription_id":%q,"gateway_scope":%q}`,
		g.TenantID, g.PlanID, g.SubscriptionID, scope)
	now := time.Now()
	order := &Order{
		OrderNo: orderNo, UserID: g.UserID, TenantID: &g.TenantID,
		Amount: ev.AmountMinor, Currency: ev.Currency, Status: "paid",
		PaidAt: &now, Extra: &extra, Source: "creator",
	}
	if ev.TradeNo != "" {
		tradeNo := ev.TradeNo
		order.PaymentTradeNo = &tradeNo
	}
	if order.Currency == "" {
		order.Currency = "CNY"
	}
	if err := tx.Create(order).Error; err != nil {
		// Duplicate invoice delivery → already processed.
		return nil, nil
	}
	return order, nil
}

func (s *Service) handleInvoiceFailed(ctx context.Context, provider string, ev *payment.WebhookEvent) error {
	g, err := s.findGatewaySubscription(provider, ev.SubscriptionID)
	if err != nil || g == nil {
		return nil
	}
	if g.VisitorSubscriptionID != nil {
		s.db.Model(&plangateVisitorSubscription{}).Where("id = ?", *g.VisitorSubscriptionID).Update("status", "past_due")
	}
	s.db.Model(&GatewaySubscription{}).Where("id = ?", g.ID).Update("status", "past_due")
	if s.memberNotifier != nil {
		orderNo := ev.OrderNo
		if orderNo == "" {
			orderNo = ev.InvoiceID
		}
		s.memberNotifier.PaymentFailed(ctx, g.UserID, orderNo)
	}
	return nil
}

func (s *Service) handleSubscriptionUpdated(ctx context.Context, provider string, ev *payment.WebhookEvent) error {
	g, err := s.findGatewaySubscription(provider, ev.SubscriptionID)
	if err != nil || g == nil {
		return nil
	}
	updates := map[string]interface{}{
		"cancel_at_period_end": ev.CancelAtPeriodEnd,
		"current_period_end":   ev.PeriodEnd,
	}
	s.db.Model(&GatewaySubscription{}).Where("id = ?", g.ID).Updates(updates)
	if g.VisitorSubscriptionID != nil {
		subUpdates := map[string]interface{}{"cancel_at_period_end": ev.CancelAtPeriodEnd}
		if ev.PeriodEnd != nil {
			subUpdates["expires_at"] = ev.PeriodEnd
		}
		s.db.Model(&plangateVisitorSubscription{}).Where("id = ?", *g.VisitorSubscriptionID).Updates(subUpdates)
	}
	return nil
}

func (s *Service) handleSubscriptionDeleted(ctx context.Context, provider string, ev *payment.WebhookEvent) error {
	g, err := s.findGatewaySubscription(provider, ev.SubscriptionID)
	if err != nil || g == nil {
		return nil
	}
	now := time.Now()
	s.db.Model(&GatewaySubscription{}).Where("id = ?", g.ID).Updates(map[string]interface{}{
		"status": "canceled", "cancel_at_period_end": false,
	})
	if g.VisitorSubscriptionID != nil {
		s.db.Model(&plangateVisitorSubscription{}).Where("id = ?", *g.VisitorSubscriptionID).Updates(map[string]interface{}{
			"status": "canceled", "expires_at": now, "cancel_at_period_end": false,
		})
	}
	return nil
}

// activateVisitorSubscriptionAt is like activateVisitorSubscription but uses the
// provider's billing period end instead of computing one from the plan.
func (s *Service) activateVisitorSubscriptionAt(tx *gorm.DB, order *Order, expiresAt *time.Time) error {
	if order.Extra == nil {
		return fmt.Errorf("order missing extra data for visitor subscription")
	}
	var extra struct {
		PlanID   uint   `json:"plan_id"`
		TenantID uint64 `json:"tenant_id"`
	}
	if err := json.Unmarshal([]byte(*order.Extra), &extra); err != nil {
		return fmt.Errorf("failed to parse order extra: %w", err)
	}
	now := time.Now()
	if err := tx.Exec(
		`INSERT INTO visitor_subscriptions (tenant_id, user_id, plan_id, order_id, status, started_at, expires_at, source, created_at, updated_at)
		 VALUES (?, ?, ?, ?, 'active', ?, ?, 'gateway', ?, ?)`,
		extra.TenantID, order.UserID, extra.PlanID, order.ID, now, expiresAt, now, now,
	).Error; err != nil {
		return err
	}
	return s.creditFiatOrderEarnings(tx, extra.TenantID, order, "visitor_subscription")
}
