package subscription

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"cms/internal/payment"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Request and response types.

// CreateProductRequest holds fields for creating a new subscription product.
type CreateProductRequest struct {
	Name         string          `json:"name" binding:"required"`
	Description  string          `json:"description"`
	Type         string          `json:"type" binding:"required,oneof=one_time recurring"`
	Price        int64           `json:"price" binding:"required,gt=0"` // minor units (cents/分)
	Currency     string          `json:"currency" binding:"required"`
	DurationDays *uint           `json:"duration_days"`
	BillingCycle *string         `json:"billing_cycle"`
	AutoRenew    bool            `json:"auto_renew"`
	AccessGrant  json.RawMessage `json:"access_grant"`
	Tier         string          `json:"tier"` // optional tier level
}

// UpdateProductRequest holds fields for updating an existing product.
type UpdateProductRequest struct {
	Name         *string         `json:"name"`
	Description  *string         `json:"description"`
	Type         *string         `json:"type" binding:"omitempty,oneof=one_time recurring"`
	Price        *int64          `json:"price" binding:"omitempty,gt=0"` // minor units (cents/分)
	Currency     *string         `json:"currency"`
	DurationDays *uint           `json:"duration_days"`
	BillingCycle *string         `json:"billing_cycle"`
	AutoRenew    *bool           `json:"auto_renew"`
	AccessGrant  json.RawMessage `json:"access_grant"`
}

// UpdateProductStatusRequest holds the status field for changing product status.
type UpdateProductStatusRequest struct {
	Status string `json:"status" binding:"required,oneof=active inactive archived"`
}

// CreateOrderRequest holds fields for creating a new order.
type CreateOrderRequest struct {
	ProductID      uint   `json:"product_id" binding:"required"`
	PaymentChannel string `json:"payment_channel" binding:"required"`
	ReturnURL      string `json:"return_url"`
}

// OrderListParams holds query parameters for listing orders.
type OrderListParams struct {
	Page      int    `form:"page,default=1"`
	PerPage   int    `form:"per_page,default=20"`
	UserID    uint64 `form:"user_id"`
	Status    string `form:"status"`
	ProductID uint   `form:"product_id"`
}

// PaymentWebhookPayload represents an incoming payment notification.
type PaymentWebhookPayload struct {
	OrderNo   string `json:"order_no"`
	TradeNo   string `json:"trade_no"`
	Status    string `json:"status"` // paid | failed
	PaidAt    string `json:"paid_at"`
	Signature string `json:"signature"`
	Timestamp string `json:"timestamp"`
	// AmountMinor / Currency are the provider-reported settled amount (smallest unit)
	// and ISO currency. When AmountMinor > 0 the processor asserts they match the order
	// before granting access (server-side amount verification). 0 = not reported → skip.
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
	// Provider/CustomerID identify the gateway and its customer so the member can
	// later open the hosted billing portal.
	Provider   string `json:"provider"`
	CustomerID string `json:"customer_id"`
}

// Service error sentinels.
var (
	ErrProductNotFound       = errors.New("product not found")
	ErrOrderNotFound         = errors.New("order not found")
	ErrDuplicatePending      = errors.New("duplicate pending order exists")
	ErrInvalidTransition     = errors.New("invalid order status transition")
	ErrInvalidSignature      = errors.New("invalid payment signature")
	ErrOrderAlreadyHandled   = errors.New("order already processed")
	ErrGatewayNotConfigured  = errors.New("payment gateway not configured")
	ErrAmountMismatch        = errors.New("payment amount does not match order")
	ErrWebhookTenantMismatch = errors.New("webhook event does not belong to this tenant")
)

// RechargeProcessor is an optional hook invoked from processPayment when the
// incoming order_no does not match an entry in the `orders` table. This lets
// the wallet package handle recharge_orders webhooks without cross-package
// dependencies at the import level.
type RechargeProcessor interface {
	// HandleRechargeWebhook returns (handled, error). handled=true means the
	// order_no was a recharge and has been processed (successfully or not);
	// handled=false means the caller should fall back to its normal lookup.
	HandleRechargeWebhook(ctx context.Context, payload *PaymentWebhookPayload) (bool, error)
	// HandleRechargeRefund reverses a recharge on refund/chargeback.
	HandleRechargeRefundWebhook(ctx context.Context, orderNo string) (bool, error)
}

// EarningsCreditor credits a creator's earnings for a paid FIAT order, within the given
// tx (so it is atomic with activation). Implemented by the wallet service; wired in main
// to avoid an import cycle. `source` is the earning type for reporting.
type EarningsCreditor interface {
	CreditOrderEarnings(tx *gorm.DB, tenantID, creatorID uint64, fiatCents int64, source string, orderID, payerUserID uint64) error
}

// EarningsReverser reverses creator earnings when an order is refunded/charged back.
type EarningsReverser interface {
	ReverseOrderEarnings(tx *gorm.DB, orderID uint64) error
}

// MemberNotifier sends member lifecycle emails (best-effort).
type MemberNotifier interface {
	SubscriptionActivated(ctx context.Context, userID, tenantID uint64, planName string, expiresAt *time.Time)
	PaymentFailed(ctx context.Context, userID uint64, orderNo string)
	Refunded(ctx context.Context, userID uint64, orderNo string, amountMinor int64, currency string)
}

// Service contains business logic for subscriptions, orders, and products.
type Service struct {
	db                *gorm.DB
	repo              *Repository
	webhookSecret     string
	registry          *payment.Registry
	rechargeProcessor RechargeProcessor
	earningsCreditor  EarningsCreditor
	earningsReverser  EarningsReverser
	memberNotifier    MemberNotifier
	eventEmitter      MemberEventEmitter
}

// MemberEventEmitter delivers member lifecycle webhooks (memberhook.Service).
type MemberEventEmitter interface {
	Emit(tenantID uint64, event string, data map[string]interface{})
}

// NewService creates a new subscription Service.
func NewService(db *gorm.DB, webhookSecret string, registry *payment.Registry) *Service {
	return &Service{
		db:            db,
		repo:          NewRepository(db),
		webhookSecret: webhookSecret,
		registry:      registry,
	}
}

// SetRechargeProcessor installs the wallet recharge hook.
func (s *Service) SetRechargeProcessor(p RechargeProcessor) {
	s.rechargeProcessor = p
}

// SetEarningsCreditor installs the creator-earnings crediting hook (fiat path).
func (s *Service) SetEarningsCreditor(c EarningsCreditor) {
	s.earningsCreditor = c
}

// SetEarningsReverser installs the creator-earnings reversal hook (refunds).
func (s *Service) SetEarningsReverser(r EarningsReverser) {
	s.earningsReverser = r
}

// SetMemberNotifier installs the member lifecycle email sender.
func (s *Service) SetMemberNotifier(n MemberNotifier) {
	s.memberNotifier = n
}

// SetMemberEventEmitter installs the member webhook emitter.
func (s *Service) SetMemberEventEmitter(e MemberEventEmitter) {
	s.eventEmitter = e
}

// ---- Product operations ----

// ListActiveProducts returns all active subscription products.
func (s *Service) ListActiveProducts(_ context.Context) ([]SubscriptionProduct, error) {
	return s.repo.ListActiveProducts()
}

// ListAllProducts returns all products for admin management.
func (s *Service) ListAllProducts(_ context.Context) ([]SubscriptionProduct, error) {
	return s.repo.ListAllProducts()
}

// CreateProduct creates a new subscription product.
func (s *Service) CreateProduct(_ context.Context, req *CreateProductRequest) (*SubscriptionProduct, error) {
	product := &SubscriptionProduct{
		Name:         req.Name,
		Type:         req.Type,
		Price:        req.Price,
		Currency:     req.Currency,
		DurationDays: req.DurationDays,
		BillingCycle: req.BillingCycle,
		AutoRenew:    req.AutoRenew,
		Status:       "active",
	}

	if req.Description != "" {
		product.Description = &req.Description
	}

	if len(req.AccessGrant) > 0 {
		raw := string(req.AccessGrant)
		product.AccessGrant = &raw
	}

	if req.Tier != "" {
		product.Tier = req.Tier
	}

	if err := s.repo.CreateProduct(product); err != nil {
		return nil, fmt.Errorf("failed to create product: %w", err)
	}
	return product, nil
}

// UpdateProduct updates an existing subscription product.
func (s *Service) UpdateProduct(_ context.Context, id uint, req *UpdateProductRequest) (*SubscriptionProduct, error) {
	product, err := s.repo.FindProductByID(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrProductNotFound
		}
		return nil, err
	}

	if req.Name != nil {
		product.Name = *req.Name
	}
	if req.Description != nil {
		product.Description = req.Description
	}
	if req.Type != nil {
		product.Type = *req.Type
	}
	if req.Price != nil {
		product.Price = *req.Price
	}
	if req.Currency != nil {
		product.Currency = *req.Currency
	}
	if req.DurationDays != nil {
		product.DurationDays = req.DurationDays
	}
	if req.BillingCycle != nil {
		product.BillingCycle = req.BillingCycle
	}
	if req.AutoRenew != nil {
		product.AutoRenew = *req.AutoRenew
	}
	if len(req.AccessGrant) > 0 {
		raw := string(req.AccessGrant)
		product.AccessGrant = &raw
	}

	if err := s.repo.UpdateProduct(product); err != nil {
		return nil, fmt.Errorf("failed to update product: %w", err)
	}
	return product, nil
}

// UpdateProductStatus changes the status of a subscription product.
func (s *Service) UpdateProductStatus(_ context.Context, id uint, status string) error {
	_, err := s.repo.FindProductByID(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrProductNotFound
		}
		return err
	}
	return s.repo.UpdateProductStatus(id, status)
}

// ---- Order operations ----

// CreateOrder creates a new purchase order for a user.
func (s *Service) CreateOrder(ctx context.Context, userID uint64, req *CreateOrderRequest) (*Order, *payment.CheckoutResult, error) {
	// Check product exists and is active
	product, err := s.repo.FindProductByID(req.ProductID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, ErrProductNotFound
		}
		return nil, nil, err
	}
	if product.Status != "active" {
		return nil, nil, ErrProductNotFound
	}

	// Check for duplicate pending order
	existing, err := s.repo.FindPendingOrderByUserAndProduct(userID, req.ProductID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, err
	}
	if existing != nil {
		return nil, nil, ErrDuplicatePending
	}

	// Generate unique order number
	orderNo := generateOrderNo()
	channel := req.PaymentChannel
	if channel == "" {
		return nil, nil, fmt.Errorf("payment channel is required")
	}

	order := &Order{
		OrderNo:        orderNo,
		UserID:         userID,
		ProductID:      req.ProductID,
		Amount:         product.Price,
		Currency:       product.Currency,
		Status:         "pending",
		PaymentChannel: &channel,
		Source:         "platform",
	}

	if err := s.repo.CreateOrder(order); err != nil {
		return nil, nil, fmt.Errorf("failed to create order: %w", err)
	}

	if s.registry == nil {
		return nil, nil, ErrGatewayNotConfigured
	}

	gw, err := s.registry.GetPlatformGateway(channel)
	if err != nil {
		return nil, nil, ErrGatewayNotConfigured
	}

	// Stripe/PayPal require success + cancel URLs
	if req.ReturnURL == "" && (channel == "stripe" || channel == "paypal") {
		return nil, nil, fmt.Errorf("return_url is required for %s", channel)
	}

	params := &payment.CheckoutParams{
		OrderNo:     order.OrderNo,
		Amount:      product.Price, // already minor units (cents)
		Currency:    product.Currency,
		ProductName: product.Name,
		SuccessURL:  req.ReturnURL,
		CancelURL:   req.ReturnURL,
		Metadata: map[string]string{
			"source": "platform",
		},
	}

	checkout, err := gw.CreateCheckoutSession(params)
	if err != nil {
		return nil, nil, err
	}

	if checkout != nil && checkout.ProviderRef != "" {
		if err := s.updateOrderExtra(order, map[string]interface{}{
			"provider_ref": checkout.ProviderRef,
		}); err != nil {
			return nil, nil, err
		}
	}

	return order, checkout, nil
}

// GetOrderByOrderNo retrieves an order by order number, enforcing ownership for non-admin users.
func (s *Service) GetOrderByOrderNo(_ context.Context, orderNo string, userID uint64, isAdmin bool) (*Order, error) {
	order, err := s.repo.FindOrderByOrderNo(orderNo)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrOrderNotFound
		}
		return nil, err
	}

	if !isAdmin && order.UserID != userID {
		return nil, ErrOrderNotFound
	}

	return order, nil
}

// FindOrderByOrderNo retrieves an order without ownership checks (internal use).
func (s *Service) FindOrderByOrderNo(_ context.Context, orderNo string) (*Order, error) {
	order, err := s.repo.FindOrderByOrderNo(orderNo)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrOrderNotFound
		}
		return nil, err
	}
	return order, nil
}

// ListOrders retrieves a paginated list of orders (admin only).
func (s *Service) ListOrders(_ context.Context, params OrderListParams) ([]Order, int64, error) {
	if params.Page < 1 {
		params.Page = 1
	}
	if params.PerPage < 1 || params.PerPage > 100 {
		params.PerPage = 20
	}
	return s.repo.ListOrders(params)
}

// ---- Payment processing ----

// ProcessPayment handles an incoming payment webhook notification.
// It verifies the signature, updates the order, and creates a subscription if paid.
func (s *Service) ProcessPayment(ctx context.Context, payload *PaymentWebhookPayload) error {
	// Verify signature
	if !s.verifySignature(payload) {
		return ErrInvalidSignature
	}

	return s.processPayment(ctx, payload)
}

// ProcessVerifiedPayment handles a verified payment event (no HMAC).
func (s *Service) ProcessVerifiedPayment(ctx context.Context, payload *PaymentWebhookPayload) error {
	return s.processPayment(ctx, payload)
}

func (s *Service) processPayment(ctx context.Context, payload *PaymentWebhookPayload) error {
	// Recharge hook runs first: if the order_no belongs to a recharge_orders row,
	// the wallet package handles it end-to-end and we stop here.
	if s.rechargeProcessor != nil {
		handled, hErr := s.rechargeProcessor.HandleRechargeWebhook(ctx, payload)
		if handled {
			return hErr
		}
	}

	order, err := s.repo.FindOrderByOrderNo(payload.OrderNo)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrOrderNotFound
		}
		return err
	}

	// Idempotency: if already processed, return success
	if order.Status != "pending" {
		return ErrOrderAlreadyHandled
	}

	// Validate status transition
	if !isValidOrderTransition(order.Status, payload.Status) {
		return ErrInvalidTransition
	}

	// Server-side amount verification: never grant access for less than the order
	// amount. Only enforced when the provider reported an amount (AmountMinor > 0);
	// some providers omit it, in which case we cannot verify and skip the check.
	if payload.Status == "paid" && payload.AmountMinor > 0 {
		expected := order.Amount // already minor units (cents)
		if payload.AmountMinor != expected {
			return fmt.Errorf("%w: order %s expected %d, got %d", ErrAmountMismatch, order.OrderNo, expected, payload.AmountMinor)
		}
		if payload.Currency != "" && order.Currency != "" && !strings.EqualFold(payload.Currency, order.Currency) {
			return fmt.Errorf("%w: order %s currency expected %s, got %s", ErrAmountMismatch, order.OrderNo, order.Currency, payload.Currency)
		}
	}

	var notifyUserID, notifyTenantID uint64
	var notifyOrderID uint64
	var notifyOrderNo, notifySource string
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txRepo := &Repository{db: tx}

		// Re-load the order under a row lock and re-check pending INSIDE the tx, so
		// two concurrent deliveries of the same event serialize: the loser sees a
		// non-pending status and returns without a second activation. (report 12 §P0-3)
		q := tx
		if tx.Dialector.Name() == "mysql" {
			q = tx.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		var locked Order
		if err := q.First(&locked, order.ID).Error; err != nil {
			return err
		}
		if locked.Status != "pending" {
			return nil // already processed by a concurrent delivery — idempotent success
		}
		order = &locked

		// Update order status
		order.Status = payload.Status
		order.PaymentTradeNo = &payload.TradeNo

		if payload.Status == "paid" {
			paidAt, parseErr := time.Parse(time.RFC3339, payload.PaidAt)
			if parseErr != nil {
				now := time.Now()
				order.PaidAt = &now
			} else {
				order.PaidAt = &paidAt
			}
		}

		if err := txRepo.UpdateOrder(order); err != nil {
			return fmt.Errorf("failed to update order: %w", err)
		}

		// If paid, create subscription and grant access
		source := s.getOrderSource(order)
		if payload.Status == "paid" {
			switch source {
			case "visitor_plan":
				if err := s.activateVisitorSubscription(tx, order); err != nil {
					return err
				}
			case "creator_plan":
				if err := s.activateCreatorPlanSubscription(tx, order); err != nil {
					return err
				}
			case "content_purchase":
				if err := s.activateContentPurchase(tx, order); err != nil {
					return err
				}
			default:
				// Legacy platform subscription
				if err := s.activateSubscription(txRepo, order); err != nil {
					return err
				}
			}
			if err := s.upsertBillingCustomer(tx, order, payload); err != nil {
				return err
			}
		} else if source == "content_purchase" {
			if err := s.updateContentPurchaseStatus(tx, order, payload.Status); err != nil {
				return err
			}
		}

		notifyUserID = order.UserID
		notifyTenantID = orderTenantID(order)
		notifyOrderID = order.ID
		notifyOrderNo = order.OrderNo
		notifySource = source
		return nil
	})
	if err != nil {
		return err
	}
	if s.eventEmitter != nil && notifyUserID > 0 && payload.Status == "paid" && notifySource == "visitor_plan" {
		s.eventEmitter.Emit(notifyTenantID, "member.subscribed", map[string]interface{}{
			"user_id": notifyUserID, "order_no": notifyOrderNo,
		})
	}
	if s.memberNotifier != nil && notifyUserID > 0 {
		switch {
		case payload.Status == "paid" && notifySource == "visitor_plan":
			planName := s.visitorPlanName(notifyOrderID)
			var expires *time.Time
			s.db.Raw(`SELECT expires_at FROM visitor_subscriptions WHERE order_id = ? ORDER BY id DESC LIMIT 1`, notifyOrderID).Scan(&expires)
			s.memberNotifier.SubscriptionActivated(ctx, notifyUserID, notifyTenantID, planName, expires)
		case payload.Status != "paid" && notifySource == "visitor_plan":
			s.memberNotifier.PaymentFailed(ctx, notifyUserID, notifyOrderNo)
		}
	}
	return nil
}

// visitorPlanName resolves the plan name for a visitor-plan order.
func (s *Service) visitorPlanName(orderID uint64) string {
	if orderID == 0 {
		return ""
	}
	var extra struct {
		PlanID uint `json:"plan_id"`
	}
	var raw *string
	if err := s.db.Raw(`SELECT extra FROM orders WHERE id = ?`, orderID).Scan(&raw).Error; err != nil || raw == nil {
		return ""
	}
	if err := json.Unmarshal([]byte(*raw), &extra); err != nil {
		return ""
	}
	var name string
	s.db.Raw(`SELECT name FROM visitor_plans WHERE id = ?`, extra.PlanID).Scan(&name)
	return name
}

// orderTenantID returns the tenant recorded on the order's extra, falling back to
// the order's tenant column.
func orderTenantID(order *Order) uint64 {
	if order == nil {
		return 0
	}
	if order.Extra != nil && *order.Extra != "" {
		var extra struct {
			TenantID uint64 `json:"tenant_id"`
		}
		if err := json.Unmarshal([]byte(*order.Extra), &extra); err == nil && extra.TenantID > 0 {
			return extra.TenantID
		}
	}
	if order.TenantID != nil {
		return *order.TenantID
	}
	return 0
}

// upsertBillingCustomer records the provider customer id for the paying member so
// they can open the billing portal later (invoices / card update).
func (s *Service) upsertBillingCustomer(tx *gorm.DB, order *Order, payload *PaymentWebhookPayload) error {
	if payload.CustomerID == "" || payload.Provider == "" || order == nil {
		return nil
	}
	tenantID := orderTenantID(order)
	if tenantID == 0 {
		return nil
	}
	return tx.Exec(
		`INSERT INTO member_billing_customers (tenant_id, user_id, provider, customer_id, created_at, updated_at)
		 VALUES (?, ?, ?, ?, NOW(), NOW())
		 ON DUPLICATE KEY UPDATE customer_id = VALUES(customer_id), updated_at = NOW()`,
		tenantID, order.UserID, payload.Provider, payload.CustomerID,
	).Error
}

// activateSubscription creates a subscription record for a paid order.
func (s *Service) activateSubscription(repo *Repository, order *Order) error {
	product, err := repo.FindProductByID(order.ProductID)
	if err != nil {
		return fmt.Errorf("failed to find product for subscription: %w", err)
	}

	now := time.Now()
	sub := &Subscription{
		UserID:    order.UserID,
		ProductID: order.ProductID,
		OrderID:   order.ID,
		Status:    "active",
		StartedAt: &now,
		Tier:      product.Tier,
	}

	// Calculate expiration
	if product.DurationDays != nil && *product.DurationDays > 0 {
		expiresAt := now.AddDate(0, 0, int(*product.DurationDays))
		sub.ExpiresAt = &expiresAt
	}

	return repo.CreateSubscription(sub)
}

// ---- User subscriptions ----

// GetUserSubscriptions retrieves all subscriptions for the authenticated user.
func (s *Service) GetUserSubscriptions(_ context.Context, userID uint64) ([]Subscription, error) {
	return s.repo.FindSubscriptionsByUserID(userID)
}

// ---- Helpers ----

// generateOrderNo produces a unique order number based on a UUID.
func generateOrderNo() string {
	id := uuid.NewString()
	return "ORD-" + strings.ReplaceAll(id, "-", "")[:24]
}

// verifySignature checks the HMAC-SHA256 signature of a webhook payload.
func (s *Service) verifySignature(payload *PaymentWebhookPayload) bool {
	if s.webhookSecret == "" {
		return false
	}

	message := fmt.Sprintf("%s|%s|%s|%s", payload.OrderNo, payload.TradeNo, payload.Status, payload.Timestamp)
	mac := hmac.New(sha256.New, []byte(s.webhookSecret))
	mac.Write([]byte(message))
	expected := hex.EncodeToString(mac.Sum(nil))

	return hmac.Equal([]byte(expected), []byte(payload.Signature))
}

// ---- Tier-based access ----

// UserAccessInfo summarises a user's subscription state for access-gating.
type UserAccessInfo struct {
	IsLoggedIn    bool   `json:"is_logged_in"`
	HasRecurring  bool   `json:"has_recurring"`
	HasOneTime    bool   `json:"has_one_time"`
	Tier          string `json:"tier"`
	RemainingDays int    `json:"remaining_days"`
}

// tierWeight maps tier labels to numeric weights for comparison.
var tierWeight = map[string]int{
	"":         0, // free / no tier
	"basic":    1,
	"silver":   2,
	"gold":     3,
	"platinum": 4,
}

// HasMinTier returns true if userTier is at least as high as requiredTier.
func HasMinTier(userTier, requiredTier string) bool {
	return tierWeight[userTier] >= tierWeight[requiredTier]
}

// GetUserAccessInfo builds a UserAccessInfo for the given user by inspecting
// their active subscriptions (active / trialing / grace_period / past_due).
func (s *Service) GetUserAccessInfo(_ context.Context, userID uint64) (*UserAccessInfo, error) {
	subs, err := s.repo.FindActiveByUserID(userID)
	if err != nil {
		return nil, fmt.Errorf("failed to query active subscriptions: %w", err)
	}

	info := &UserAccessInfo{
		IsLoggedIn:    true,
		RemainingDays: -1, // -1 means no expiring subscription found
	}

	highestWeight := 0
	var earliestExpiry *time.Time

	for i := range subs {
		sub := &subs[i]

		// Determine subscription type from the preloaded product.
		if sub.Product != nil {
			switch sub.Product.Type {
			case "recurring":
				info.HasRecurring = true
			case "one_time":
				info.HasOneTime = true
			}
		}

		// Track highest tier.
		w := tierWeight[sub.Tier]
		if w > highestWeight {
			highestWeight = w
			info.Tier = sub.Tier
		}

		// Track earliest expiry among active subscriptions.
		if sub.ExpiresAt != nil {
			if earliestExpiry == nil || sub.ExpiresAt.Before(*earliestExpiry) {
				earliestExpiry = sub.ExpiresAt
			}
		}
	}

	if earliestExpiry != nil {
		remaining := int(time.Until(*earliestExpiry).Hours() / 24)
		if remaining < 0 {
			remaining = 0
		}
		info.RemainingDays = remaining
	}

	return info, nil
}

// getOrderSource extracts the source from the order's extra JSON.
func (s *Service) getOrderSource(order *Order) string {
	if order.Extra == nil || *order.Extra == "" {
		return "platform"
	}
	var extra map[string]interface{}
	if err := json.Unmarshal([]byte(*order.Extra), &extra); err != nil {
		return "platform"
	}
	if src, ok := extra["source"].(string); ok {
		return src
	}
	return "platform"
}

// activateVisitorSubscription creates a visitor_subscription for a paid visitor plan order.
func (s *Service) activateVisitorSubscription(tx *gorm.DB, order *Order) error {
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

	// Look up the visitor plan for duration calculation
	var billingCycle string
	tx.Raw("SELECT billing_cycle FROM visitor_plans WHERE id = ?", extra.PlanID).Scan(&billingCycle)

	var expiresAt *time.Time
	switch billingCycle {
	case "monthly":
		t := now.AddDate(0, 1, 0)
		expiresAt = &t
	case "quarterly":
		t := now.AddDate(0, 3, 0)
		expiresAt = &t
	case "yearly":
		t := now.AddDate(1, 0, 0)
		expiresAt = &t
	case "lifetime":
		// No expiry
	}

	if err := tx.Exec(
		`INSERT INTO visitor_subscriptions (tenant_id, user_id, plan_id, order_id, status, started_at, expires_at, source, created_at, updated_at)
		 VALUES (?, ?, ?, ?, 'active', ?, ?, 'gateway', NOW(), NOW())`,
		extra.TenantID, order.UserID, extra.PlanID, order.ID, now, expiresAt,
	).Error; err != nil {
		return err
	}

	// Credit the creator's earnings for this fiat sale (Ling path credits at purchase
	// time; the fiat path must credit here, atomically with activation).
	return s.creditFiatOrderEarnings(tx, extra.TenantID, order, "visitor_subscription")
}

// creditFiatOrderEarnings resolves the tenant's creator and credits earnings for a paid
// fiat order. No-op if no earnings creditor is wired or the creator can't be resolved.
func (s *Service) creditFiatOrderEarnings(tx *gorm.DB, tenantID uint64, order *Order, source string) error {
	if s.earningsCreditor == nil || tenantID == 0 {
		return nil
	}
	// Only credit Ling earnings when the PLATFORM held the funds. If the sale went through
	// the creator's own gateway (gateway_scope=creator), the creator was already paid
	// directly — crediting withdrawable earnings too would double-pay them.
	if orderGatewayScope(order) == "creator" {
		return nil
	}
	var creatorID uint64
	tx.Raw("SELECT creator_id FROM tenants WHERE id = ?", tenantID).Scan(&creatorID)
	if creatorID == 0 {
		return nil
	}
	return s.earningsCreditor.CreditOrderEarnings(tx, tenantID, creatorID, order.Amount, source, order.ID, order.UserID)
}

// orderGatewayScope reads the gateway_scope recorded on the order's extra ("platform"
// default, "creator" when the sale used the creator's own gateway).
func orderGatewayScope(order *Order) string {
	if order.Extra == nil || *order.Extra == "" {
		return "platform"
	}
	var extra struct {
		GatewayScope string `json:"gateway_scope"`
	}
	if err := json.Unmarshal([]byte(*order.Extra), &extra); err != nil {
		return "platform"
	}
	if extra.GatewayScope == "creator" {
		return "creator"
	}
	return "platform"
}

// activateCreatorPlanSubscription creates a creator_plan_subscription for a paid creator plan order.
func (s *Service) activateCreatorPlanSubscription(tx *gorm.DB, order *Order) error {
	if order.Extra == nil {
		return fmt.Errorf("order missing extra data for creator plan subscription")
	}
	var extra struct {
		PlanID   uint   `json:"plan_id"`
		TenantID uint64 `json:"tenant_id"`
	}
	if err := json.Unmarshal([]byte(*order.Extra), &extra); err != nil {
		return fmt.Errorf("failed to parse order extra: %w", err)
	}

	// Resolve the target tenant from the order itself (the upgrade handler records
	// tenant_id in extra). Do NOT key off creator_id = order.UserID: the paying user
	// is not necessarily the tenant's creator_id, which would upgrade the wrong tenant
	// or fail outright. Fall back to the creator lookup only for legacy orders that
	// predate tenant_id being recorded in extra.
	tenantID := extra.TenantID
	if tenantID == 0 {
		tx.Raw("SELECT id FROM tenants WHERE creator_id = ? AND deleted_at IS NULL LIMIT 1", order.UserID).Scan(&tenantID)
	}
	if tenantID == 0 {
		return fmt.Errorf("no tenant found for creator plan order %d (user %d)", order.ID, order.UserID)
	}

	// Get plan details for billing cycle
	var billingCycle, planSlug string
	tx.Raw("SELECT billing_cycle, slug FROM creator_plans WHERE id = ?", extra.PlanID).Row().Scan(&billingCycle, &planSlug)

	now := time.Now()
	var expiresAt *time.Time
	switch billingCycle {
	case "monthly":
		t := now.AddDate(0, 1, 0)
		expiresAt = &t
	case "quarterly":
		t := now.AddDate(0, 3, 0)
		expiresAt = &t
	case "yearly":
		t := now.AddDate(1, 0, 0)
		expiresAt = &t
	case "lifetime":
		// No expiry
	}

	// Create subscription
	if err := tx.Exec(
		`INSERT INTO creator_plan_subscriptions (tenant_id, plan_id, order_id, status, started_at, expires_at, created_at, updated_at)
		 VALUES (?, ?, ?, 'active', ?, ?, NOW(), NOW())`,
		tenantID, extra.PlanID, order.ID, now, expiresAt,
	).Error; err != nil {
		return err
	}

	// Update tenant plan
	return tx.Exec(
		`UPDATE tenants SET plan = ?, plan_id = ?, plan_expires_at = ? WHERE id = ? AND deleted_at IS NULL`,
		planSlug, extra.PlanID, expiresAt, tenantID,
	).Error
}

func (s *Service) activateContentPurchase(tx *gorm.DB, order *Order) error {
	if order.Extra == nil {
		return fmt.Errorf("order missing extra data for content purchase")
	}
	var extra struct {
		PurchaseID uint64 `json:"purchase_id"`
	}
	if err := json.Unmarshal([]byte(*order.Extra), &extra); err != nil {
		return fmt.Errorf("failed to parse order extra: %w", err)
	}
	if extra.PurchaseID == 0 {
		return fmt.Errorf("order missing purchase_id for content purchase")
	}
	now := time.Now()
	if err := tx.Exec(
		`UPDATE content_purchases
		 SET status = 'completed', purchased_at = ?
		 WHERE id = ?`,
		now, extra.PurchaseID,
	).Error; err != nil {
		return err
	}

	// Credit the creator's earnings for this fiat content purchase.
	var tenantID uint64
	tx.Raw("SELECT tenant_id FROM content_purchases WHERE id = ?", extra.PurchaseID).Scan(&tenantID)
	return s.creditFiatOrderEarnings(tx, tenantID, order, "content_purchase")
}

func (s *Service) updateContentPurchaseStatus(tx *gorm.DB, order *Order, status string) error {
	if order.Extra == nil {
		return nil
	}
	var extra struct {
		PurchaseID uint64 `json:"purchase_id"`
	}
	if err := json.Unmarshal([]byte(*order.Extra), &extra); err != nil {
		return nil
	}
	if extra.PurchaseID == 0 {
		return nil
	}
	targetStatus := "pending_payment"
	switch status {
	case "failed":
		targetStatus = "failed_payment"
	case "cancelled":
		targetStatus = "cancelled_payment"
	}
	return tx.Exec(
		`UPDATE content_purchases
		 SET status = ?
		 WHERE id = ?`,
		targetStatus, extra.PurchaseID,
	).Error
}

// updateOrderExtra merges extra data into the order's extra JSON.
func (s *Service) updateOrderExtra(order *Order, updates map[string]interface{}) error {
	var extra map[string]interface{}
	if order.Extra != nil && *order.Extra != "" {
		_ = json.Unmarshal([]byte(*order.Extra), &extra)
	}
	if extra == nil {
		extra = make(map[string]interface{})
	}
	for k, v := range updates {
		extra[k] = v
	}
	raw, err := json.Marshal(extra)
	if err != nil {
		return fmt.Errorf("failed to marshal order extra: %w", err)
	}
	str := string(raw)
	order.Extra = &str
	return s.repo.UpdateOrder(order)
}

// isValidOrderTransition checks if an order status transition is allowed.
// Allowed: pending->paid, pending->failed, pending->cancelled, paid->refunded
func isValidOrderTransition(from, to string) bool {
	allowed := map[string][]string{
		"pending": {"paid", "failed", "cancelled"},
		"paid":    {"refunded"},
	}

	targets, ok := allowed[from]
	if !ok {
		return false
	}
	for _, t := range targets {
		if t == to {
			return true
		}
	}
	return false
}

// AuthorizeGatewayWebhook ensures a per-tenant (creator gateway) webhook event
// refers to an order/subscription owned by that tenant with gateway_scope=creator.
// A zero tenantID means the platform webhook (trusted platform secret).
func (s *Service) AuthorizeGatewayWebhook(ctx context.Context, provider string, ev *payment.WebhookEvent, tenantID uint64) error {
	if ev == nil || tenantID == 0 {
		return nil
	}
	if ev.OrderNo != "" {
		order, err := s.repo.FindOrderByOrderNo(ev.OrderNo)
		if err != nil {
			return ErrOrderNotFound
		}
		if order.TenantID == nil || *order.TenantID != tenantID || orderGatewayScope(order) != "creator" {
			return ErrWebhookTenantMismatch
		}
		if order.PaymentChannel != nil && strings.TrimSpace(*order.PaymentChannel) != "" &&
			!strings.EqualFold(strings.TrimSpace(*order.PaymentChannel), provider) {
			return ErrWebhookTenantMismatch
		}
		return nil
	}
	if ev.SubscriptionID != "" {
		g, err := s.findGatewaySubscription(provider, ev.SubscriptionID)
		if err != nil {
			return ErrWebhookTenantMismatch
		}
		if g.TenantID != tenantID {
			return ErrWebhookTenantMismatch
		}
		return nil
	}
	if ev.TradeNo != "" {
		order, err := s.repo.FindOrderByTradeNo(ev.TradeNo)
		if err != nil || order == nil {
			return ErrWebhookTenantMismatch
		}
		if order.TenantID == nil || *order.TenantID != tenantID || orderGatewayScope(order) != "creator" {
			return ErrWebhookTenantMismatch
		}
		return nil
	}
	return ErrWebhookTenantMismatch
}

// RefundOrder refunds a paid order through its original gateway and then reverses
// the entitlement + creator earnings. Idempotent for already-refunded orders.
func (s *Service) RefundOrder(ctx context.Context, orderNo string) error {
	order, err := s.repo.FindOrderByOrderNo(orderNo)
	if err != nil {
		return ErrOrderNotFound
	}
	if order.Status == "refunded" {
		return nil
	}
	if order.Status != "paid" {
		return ErrInvalidTransition
	}
	gw, err := s.refundGatewayFor(order)
	if err != nil {
		return err
	}
	if order.PaymentTradeNo == nil || strings.TrimSpace(*order.PaymentTradeNo) == "" {
		return fmt.Errorf("order %s has no payment reference to refund", order.OrderNo)
	}
	if err := gw.Refund(*order.PaymentTradeNo, order.Amount, order.Currency); err != nil {
		return err
	}
	return s.applyRefund(ctx, order)
}

// ApplyRefundByTradeNo reverses a refund/chargeback webhook that carries only the
// provider payment reference (no order_no).
func (s *Service) ApplyRefundByTradeNo(ctx context.Context, tradeNo string) error {
	order, err := s.repo.FindOrderByTradeNo(tradeNo)
	if err != nil {
		return ErrOrderNotFound
	}
	return s.applyRefund(ctx, order)
}

// ApplyRefund reverses an order's entitlement and earnings without calling the
// gateway (used by admin-initiated refunds after Refund(), and by refund webhooks).
func (s *Service) ApplyRefund(ctx context.Context, orderNo string) error {
	if s.rechargeProcessor != nil && strings.TrimSpace(orderNo) != "" {
		if handled, rErr := s.rechargeProcessor.HandleRechargeRefundWebhook(ctx, orderNo); handled {
			return rErr
		}
	}
	order, err := s.repo.FindOrderByOrderNo(orderNo)
	if err != nil {
		return ErrOrderNotFound
	}
	return s.applyRefund(ctx, order)
}

func (s *Service) refundGatewayFor(order *Order) (payment.Gateway, error) {
	if s.registry == nil {
		return nil, ErrGatewayNotConfigured
	}
	channel := ""
	if order.PaymentChannel != nil {
		channel = strings.TrimSpace(*order.PaymentChannel)
	}
	if channel == "" {
		return nil, ErrGatewayNotConfigured
	}
	if orderGatewayScope(order) == "creator" && order.TenantID != nil && *order.TenantID > 0 {
		return s.registry.GetCreatorGateway(*order.TenantID, channel)
	}
	return s.registry.GetPlatformGateway(channel)
}

func (s *Service) applyRefund(ctx context.Context, order *Order) error {
	if order == nil {
		return ErrOrderNotFound
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var locked Order
		q := tx
		if tx.Dialector.Name() == "mysql" {
			q = tx.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		if err := q.Where("id = ?", order.ID).First(&locked).Error; err != nil {
			return ErrOrderNotFound
		}
		if locked.Status == "refunded" {
			return nil // idempotent
		}
		if locked.Status != "paid" {
			return ErrInvalidTransition
		}
		now := time.Now()
		if err := tx.Model(&Order{}).Where("id = ?", locked.ID).Updates(map[string]interface{}{
			"status":      "refunded",
			"refunded_at": now,
		}).Error; err != nil {
			return err
		}

		var extra struct {
			PlanID     uint   `json:"plan_id"`
			TenantID   uint64 `json:"tenant_id"`
			PurchaseID uint64 `json:"purchase_id"`
		}
		if locked.Extra != nil && *locked.Extra != "" {
			_ = json.Unmarshal([]byte(*locked.Extra), &extra)
		}
		tenantID := extra.TenantID
		if tenantID == 0 && locked.TenantID != nil {
			tenantID = *locked.TenantID
		}

		switch s.getOrderSource(&locked) {
		case "visitor_plan":
			if err := tx.Exec(
				`UPDATE visitor_subscriptions SET status = 'canceled', cancel_at_period_end = FALSE, canceled_at = ?, expires_at = ? WHERE order_id = ?`,
				now, now, locked.ID,
			).Error; err != nil {
				return err
			}
		case "content_purchase":
			if err := tx.Exec(`UPDATE content_purchases SET status = 'refunded' WHERE order_id = ?`, locked.ID).Error; err != nil {
				return err
			}
		case "creator_plan":
			if err := tx.Exec(`UPDATE creator_plan_subscriptions SET status = 'canceled', canceled_at = ? WHERE order_id = ?`, now, locked.ID).Error; err != nil {
				return err
			}
			if tenantID > 0 && extra.PlanID > 0 {
				if err := tx.Exec(
					`UPDATE tenants SET plan = 'free', plan_id = NULL, plan_expires_at = NULL
					 WHERE id = ? AND plan_id = ? AND deleted_at IS NULL`,
					tenantID, extra.PlanID,
				).Error; err != nil {
					return err
				}
			}
		case "visitor_subscription":
			// Renewal invoice: cancel the linked local membership and provider subscription.
			var sub struct {
				PlanID         uint   `json:"plan_id"`
				SubscriptionID string `json:"subscription_id"`
			}
			if locked.Extra != nil {
				_ = json.Unmarshal([]byte(*locked.Extra), &sub)
			}
			if sub.SubscriptionID != "" {
				var g GatewaySubscription
				if err := tx.Where("subscription_id = ? AND tenant_id = ?", sub.SubscriptionID, tenantID).First(&g).Error; err == nil {
					if g.VisitorSubscriptionID != nil {
						if err := tx.Exec(`UPDATE visitor_subscriptions SET status = 'canceled', cancel_at_period_end = FALSE, canceled_at = ?, expires_at = ? WHERE id = ?`,
							now, now, *g.VisitorSubscriptionID).Error; err != nil {
							return err
						}
					}
					if err := tx.Model(&GatewaySubscription{}).Where("id = ?", g.ID).Updates(map[string]interface{}{
						"status": "canceled", "cancel_at_period_end": false,
					}).Error; err != nil {
						return err
					}
				}
			}
		case "recharge":
			return fmt.Errorf("recharge refunds must be handled by the wallet service")
		}

		if s.earningsReverser != nil {
			if err := s.earningsReverser.ReverseOrderEarnings(tx, locked.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	// Stop the provider recurring subscription (if any) so a refunded member is not
	// charged again by the gateway.
	s.cancelGatewaySubscriptionForOrder(ctx, order.ID)
	if s.getOrderSource(order) == "visitor_subscription" && order.Extra != nil {
		var sub struct {
			SubscriptionID string `json:"subscription_id"`
			Scope          string `json:"gateway_scope"`
		}
		_ = json.Unmarshal([]byte(*order.Extra), &sub)
		provider := ""
		if order.PaymentChannel != nil {
			provider = strings.TrimSpace(*order.PaymentChannel)
		}
		s.cancelProviderSubscription(ctx, provider, sub.SubscriptionID, sub.Scope, orderTenantID(order))
	}
	if s.memberNotifier != nil && order != nil {
		s.memberNotifier.Refunded(ctx, order.UserID, order.OrderNo, order.Amount, order.Currency)
	}
	if s.eventEmitter != nil && order != nil {
		s.eventEmitter.Emit(orderTenantID(order), "member.refunded", map[string]interface{}{
			"user_id": order.UserID, "order_no": order.OrderNo,
		})
	}
	return nil
}

// cancelGatewaySubscriptionForOrder cancels the provider-side recurring subscription
// linked to a refunded order (best-effort; failures are logged).
// cancelProviderSubscription cancels a provider subscription by provider id.
func (s *Service) cancelProviderSubscription(ctx context.Context, provider, subscriptionID, scope string, tenantID uint64) {
	if s.registry == nil || strings.TrimSpace(subscriptionID) == "" {
		return
	}
	var gw payment.Gateway
	var err error
	if scope == "creator" {
		gw, err = s.registry.GetCreatorGateway(tenantID, provider)
	} else {
		gw, err = s.registry.GetPlatformGateway(provider)
	}
	if err != nil || gw == nil {
		return
	}
	if mgr, ok := gw.(payment.SubscriptionManager); ok {
		if err := mgr.CancelSubscription(subscriptionID); err != nil {
			log.Printf("[refund] cancel provider subscription %s failed: %v", subscriptionID, err)
		}
	}
}

func (s *Service) cancelGatewaySubscriptionForOrder(ctx context.Context, orderID uint64) {
	if s.registry == nil || orderID == 0 {
		return
	}
	var g GatewaySubscription
	if err := s.db.Where("order_id = ?", orderID).First(&g).Error; err != nil {
		return
	}
	var gw payment.Gateway
	var err error
	if g.GatewayScope == "creator" {
		gw, err = s.registry.GetCreatorGateway(g.TenantID, g.Provider)
	} else {
		gw, err = s.registry.GetPlatformGateway(g.Provider)
	}
	if err != nil || gw == nil {
		return
	}
	mgr, ok := gw.(payment.SubscriptionManager)
	if !ok {
		return
	}
	if err := mgr.CancelSubscription(g.SubscriptionID); err != nil {
		log.Printf("[refund] cancel provider subscription %s failed: %v", g.SubscriptionID, err)
	}
	s.db.Model(&GatewaySubscription{}).Where("id = ?", g.ID).Updates(map[string]interface{}{
		"status": "canceled", "cancel_at_period_end": false,
	})
}
