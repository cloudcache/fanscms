package wallet

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"cms/internal/payment"
	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// RechargeService owns creation, lookup, and finalization of recharge_orders.
// Finalization credits the user's wallet atomically.
type RechargeService struct {
	db       *gorm.DB
	wallet   *Service
	registry *payment.Registry
}

// NewRechargeService wires the recharge flow.
func NewRechargeService(db *gorm.DB, wallet *Service, registry *payment.Registry) *RechargeService {
	return &RechargeService{db: db, wallet: wallet, registry: registry}
}

// CreateRechargeRequest is the payload for POST /wallet/recharge.
type CreateRechargeRequest struct {
	LingAmount     uint64 `json:"ling_amount" binding:"required,min=1"`
	PaymentChannel string `json:"payment_channel" binding:"required"`
	ReturnURL      string `json:"return_url"`
}

// Recharge-specific errors.
var (
	ErrRechargeAmountBelowMin = errors.New("recharge: amount below minimum")
	ErrRechargeAmountAboveMax = errors.New("recharge: amount above maximum")
	ErrRechargeChannelMissing = errors.New("recharge: payment channel not configured")
	ErrRechargeOrderNotFound  = errors.New("recharge: order not found")
)

// CreateRecharge creates a recharge_orders row and initiates a platform gateway
// checkout session. Returns the persisted order plus the redirect URL.
func (s *RechargeService) CreateRecharge(ctx context.Context, userID uint64, req *CreateRechargeRequest) (*RechargeOrder, *payment.CheckoutResult, error) {
	cfg := LoadConfig(s.db)

	if req.LingAmount < cfg.MinRecharge {
		return nil, nil, fmt.Errorf("%w: min %d", ErrRechargeAmountBelowMin, cfg.MinRecharge)
	}
	if cfg.MaxRecharge > 0 && req.LingAmount > cfg.MaxRecharge {
		return nil, nil, fmt.Errorf("%w: max %d", ErrRechargeAmountAboveMax, cfg.MaxRecharge)
	}

	channel := strings.ToLower(strings.TrimSpace(req.PaymentChannel))
	if channel == "" {
		return nil, nil, ErrRechargeChannelMissing
	}

	// Fiat amount = ling / rate. Compute the charge in integer minor units (cents)
	// once and derive the 2-dp fiat from that, so the stored amount and the amount
	// charged via the gateway can never disagree due to double rounding.
	rate := cfg.ExchangeRate
	if rate <= 0 {
		rate = 1.0
	}
	fiatCents := int64(math.Round(float64(req.LingAmount) / rate * 100))

	orderNo := generateRechargeOrderNo()
	chanCopy := channel
	order := RechargeOrder{
		OrderNo:        orderNo,
		UserID:         userID,
		FiatAmount:     fiatCents,
		FiatCurrency:   "CNY",
		LingAmount:     req.LingAmount,
		ExchangeRate:   rate,
		PaymentChannel: &chanCopy,
		Status:         RechargeStatusPending,
	}
	if err := s.db.WithContext(ctx).Create(&order).Error; err != nil {
		return nil, nil, fmt.Errorf("recharge: create order: %w", err)
	}

	// Talk to the gateway.
	if s.registry == nil {
		return nil, nil, ErrRechargeChannelMissing
	}
	gw, err := s.registry.GetPlatformGateway(channel)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrRechargeChannelMissing, err)
	}

	// Stripe/PayPal require return URLs.
	returnURL := req.ReturnURL
	if returnURL == "" && (channel == "stripe" || channel == "paypal") {
		return nil, nil, fmt.Errorf("recharge: return_url is required for %s", channel)
	}

	amountCents := order.FiatAmount
	params := &payment.CheckoutParams{
		OrderNo:     order.OrderNo,
		Amount:      amountCents,
		Currency:    order.FiatCurrency,
		ProductName: fmt.Sprintf("灵充值 %d", order.LingAmount),
		SuccessURL:  returnURL,
		CancelURL:   returnURL,
		Metadata: map[string]string{
			"source":      "recharge",
			"recharge_id": fmt.Sprintf("%d", order.ID),
			"ling_amount": fmt.Sprintf("%d", order.LingAmount),
		},
	}
	checkout, err := gw.CreateCheckoutSession(params)
	if err != nil {
		return nil, nil, fmt.Errorf("recharge: gateway checkout: %w", err)
	}

	if checkout != nil && checkout.ProviderRef != "" {
		ref := checkout.ProviderRef
		order.ProviderRef = &ref
		_ = s.db.WithContext(ctx).Save(&order).Error
	}

	return &order, checkout, nil
}

// FindByOrderNo returns a recharge order by its order_no.
func (s *RechargeService) FindByOrderNo(ctx context.Context, orderNo string) (*RechargeOrder, error) {
	var o RechargeOrder
	err := s.db.WithContext(ctx).Where("order_no = ?", orderNo).First(&o).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRechargeOrderNotFound
		}
		return nil, err
	}
	return &o, nil
}

// MarkPaid atomically flips the order to "paid" and credits the wallet.
// Idempotent: repeat calls return the current snapshot without double-credit.
func (s *RechargeService) MarkPaid(ctx context.Context, orderNo, providerRef string, paidAt time.Time) (*RechargeOrder, *Wallet, error) {
	var (
		outOrder  RechargeOrder
		outWallet Wallet
	)

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var o RechargeOrder
		if err := tx.Where("order_no = ?", orderNo).First(&o).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrRechargeOrderNotFound
			}
			return err
		}
		// Idempotency: already paid → no-op.
		if o.Status == RechargeStatusPaid {
			outOrder = o
			return tx.Where("user_id = ?", o.UserID).First(&outWallet).Error
		}
		if o.Status != RechargeStatusPending {
			return fmt.Errorf("recharge: order in non-pending state: %s", o.Status)
		}

		o.Status = RechargeStatusPaid
		paidAtCopy := paidAt
		o.PaidAt = &paidAtCopy
		if providerRef != "" {
			ref := providerRef
			o.ProviderRef = &ref
		}
		if err := tx.Save(&o).Error; err != nil {
			return err
		}

		// Credit wallet (uses its own sub-transaction but inside the outer tx
		// GORM reuses the same DB session).
		w, err := s.wallet.Credit(ctx, CreditRequest{
			UserID:  o.UserID,
			Amount:  o.LingAmount,
			Type:    TxTypeRecharge,
			RefType: RefTypeRechargeOrder,
			RefID:   o.ID,
			Remark:  fmt.Sprintf("充值 %.2f %s → %d 灵", float64(o.FiatAmount)/100, o.FiatCurrency, o.LingAmount),
		})
		if err != nil {
			return err
		}
		outOrder = o
		outWallet = *w
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return &outOrder, &outWallet, nil
}

// MarkFailed flips a pending recharge to failed.
func (s *RechargeService) MarkFailed(ctx context.Context, orderNo string) error {
	return s.db.WithContext(ctx).Exec(
		`UPDATE recharge_orders SET status = ? WHERE order_no = ? AND status = ?`,
		RechargeStatusFailed, orderNo, RechargeStatusPending,
	).Error
}

// subscriptionPayload matches the minimal shape of subscription.PaymentWebhookPayload
// we need. We re-declare it via an interface in the consumer side to avoid
// creating an import cycle.

// WebhookPayload is the minimal payload shape consumed by HandleRechargeWebhook.
type WebhookPayload struct {
	OrderNo string
	TradeNo string
	Status  string
	PaidAt  string
	// AmountMinor / Currency are the provider-reported settled amount (smallest unit)
	// and ISO currency. When AmountMinor > 0 the recharge is credited only if they
	// match the order's fiat amount (prevents underpayment crediting full Ling).
	AmountMinor int64
	Currency    string
}

// HandleRechargeWebhookData is the adapter invoked by the subscription service
// via its RechargeProcessor interface. Returns (handled, error):
//
//	handled=false → order_no is not a recharge, caller should fall back to orders.
//	handled=true  → we matched a recharge order and processed it (err may be non-nil).
func (s *RechargeService) HandleRechargeWebhookData(ctx context.Context, p WebhookPayload) (bool, error) {
	// Look up recharge_orders first. If not found → not a recharge.
	order, err := s.FindByOrderNo(ctx, p.OrderNo)
	if err != nil {
		if errors.Is(err, ErrRechargeOrderNotFound) {
			return false, nil
		}
		return true, err
	}

	// Already paid → idempotent success.
	if order.Status == RechargeStatusPaid {
		return true, nil
	}

	switch p.Status {
	case "paid":
		// Server-side amount verification: never credit Ling for less than the order's
		// fiat amount. Only enforced when the provider reported an amount (some omit it).
		if p.AmountMinor > 0 {
			expected := order.FiatAmount
			if p.AmountMinor != expected {
				return true, fmt.Errorf("recharge: amount mismatch for order %s: expected %d, got %d", p.OrderNo, expected, p.AmountMinor)
			}
			if p.Currency != "" && order.FiatCurrency != "" && !strings.EqualFold(p.Currency, order.FiatCurrency) {
				return true, fmt.Errorf("recharge: currency mismatch for order %s: expected %s, got %s", p.OrderNo, order.FiatCurrency, p.Currency)
			}
		}
		paidAt := time.Now()
		if p.PaidAt != "" {
			if t, err := time.Parse(time.RFC3339, p.PaidAt); err == nil {
				paidAt = t
			}
		}
		_, _, mErr := s.MarkPaid(ctx, p.OrderNo, p.TradeNo, paidAt)
		return true, mErr
	case "failed", "cancelled":
		return true, s.MarkFailed(ctx, p.OrderNo)
	default:
		return true, fmt.Errorf("recharge: unsupported webhook status: %s", p.Status)
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// HTTP handler for recharge endpoints.
// ─────────────────────────────────────────────────────────────────────────────

// RechargeHandler wires POST/GET recharge endpoints.
type RechargeHandler struct {
	svc *RechargeService
}

// NewRechargeHandler creates the handler.
func NewRechargeHandler(svc *RechargeService) *RechargeHandler {
	return &RechargeHandler{svc: svc}
}

// RegisterRoutes installs recharge routes under the authenticated group.
func (h *RechargeHandler) RegisterRoutes(authedGroup *gin.RouterGroup) {
	authedGroup.POST("/wallet/recharge", h.Create)
	authedGroup.GET("/wallet/recharge/:order_no", h.GetStatus)
}

// Create handles POST /wallet/recharge.
func (h *RechargeHandler) Create(c *gin.Context) {
	uid, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	var req CreateRechargeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}
	order, checkout, err := h.svc.CreateRecharge(c.Request.Context(), uid, &req)
	if err != nil {
		switch {
		case errors.Is(err, ErrRechargeAmountBelowMin), errors.Is(err, ErrRechargeAmountAboveMax):
			response.BadRequest(c, err.Error())
		case errors.Is(err, ErrRechargeChannelMissing):
			response.BadRequest(c, "支付通道未配置: "+err.Error())
		default:
			response.InternalError(c, "创建充值订单失败: "+err.Error())
		}
		return
	}
	c.JSON(http.StatusCreated, response.Response{
		Code:    0,
		Message: "success",
		Data: gin.H{
			"order_no":      order.OrderNo,
			"ling_amount":   order.LingAmount,
			"fiat_amount":   order.FiatAmount,
			"fiat_currency": order.FiatCurrency,
			"exchange_rate": order.ExchangeRate,
			"status":        order.Status,
			"checkout_url":  firstStr(checkout != nil, checkout),
			"provider_ref":  provRef(checkout),
		},
	})
}

// GetStatus handles GET /wallet/recharge/:order_no.
func (h *RechargeHandler) GetStatus(c *gin.Context) {
	uid, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	orderNo := c.Param("order_no")
	order, err := h.svc.FindByOrderNo(c.Request.Context(), orderNo)
	if err != nil {
		if errors.Is(err, ErrRechargeOrderNotFound) {
			response.NotFound(c, "订单不存在")
			return
		}
		response.InternalError(c, "查询失败")
		return
	}
	if order.UserID != uid {
		// Admin can query anyone via a different endpoint; here it's private.
		response.Forbidden(c, "无权查看该订单")
		return
	}
	response.Success(c, order)
}

// ─────────────────────────────────────────────────────────────────────────────
// Helpers
// ─────────────────────────────────────────────────────────────────────────────

// generateRechargeOrderNo produces a unique 24-hex-char order number prefixed "RCH-".
func generateRechargeOrderNo() string {
	id := uuid.NewString()
	return "RCH-" + strings.ReplaceAll(id, "-", "")[:24]
}

func firstStr(cond bool, r *payment.CheckoutResult) string {
	if !cond || r == nil {
		return ""
	}
	return r.RedirectURL
}

func provRef(r *payment.CheckoutResult) string {
	if r == nil {
		return ""
	}
	return r.ProviderRef
}

// HandleRechargeRefundWebhookData reverses a recharge on refund/chargeback.
// Returns handled=false when the order_no is not a recharge order.
func (s *RechargeService) HandleRechargeRefundWebhookData(ctx context.Context, orderNo string) (bool, error) {
	order, err := s.FindByOrderNo(ctx, orderNo)
	if err != nil {
		if errors.Is(err, ErrRechargeOrderNotFound) {
			return false, nil
		}
		return true, err
	}
	if order.Status == RechargeStatusRefunded {
		return true, nil
	}
	return true, s.refundRecharge(ctx, order)
}

func (s *RechargeService) refundRecharge(ctx context.Context, order *RechargeOrder) error {
	if order == nil {
		return nil
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var o RechargeOrder
		q := tx
		if tx.Dialector.Name() == "mysql" {
			q = tx.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		if err := q.Where("id = ?", order.ID).First(&o).Error; err != nil {
			return err
		}
		if o.Status == RechargeStatusRefunded {
			return nil
		}
		// Claw back the credited Ling; clamp at zero if already spent.
		var w Wallet
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ?", o.UserID).First(&w).Error; err == nil {
			debit := o.LingAmount
			actual := debit
			if w.Balance < debit {
				actual = w.Balance
				w.Balance = 0
			} else {
				w.Balance -= debit
			}
			w.UpdatedAt = time.Now()
			if err := tx.Save(&w).Error; err != nil {
				return err
			}
			rt := RefTypeRechargeOrder
			rid := o.ID
			remark := "recharge refund / chargeback"
			if err := tx.Create(&Transaction{
				UserID: o.UserID, Type: TxTypeRefund, Amount: -int64(actual),
				BalanceAfter: w.Balance, RefType: &rt, RefID: &rid, Remark: &remark,
			}).Error; err != nil {
				return err
			}
		}
		return tx.Model(&RechargeOrder{}).Where("id = ?", o.ID).Update("status", RechargeStatusRefunded).Error
	})
}
