package purchase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"cms/internal/payment"
	"cms/internal/plangate"
	"cms/internal/wallet"
	"cms/pkg/contentpolicy"
	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Handler holds HTTP handlers for content purchase endpoints.
type Handler struct {
	db        *gorm.DB
	walletSvc *wallet.Service
	registry  *payment.Registry
	gate      *plangate.Gate
}

// NewHandler creates a new purchase Handler.
func NewHandler(db *gorm.DB) *Handler {
	return &Handler{db: db}
}

// SetWalletService wires the wallet service for ling-based purchases.
func (h *Handler) SetWalletService(svc *wallet.Service) {
	h.walletSvc = svc
}

// SetPaymentRegistry wires creator/platform payment gateways for checkout flows.
func (h *Handler) SetPaymentRegistry(registry *payment.Registry) {
	h.registry = registry
}

// SetGate wires the plan gate (used to check the custom_payment feature at checkout).
func (h *Handler) SetGate(g *plangate.Gate) {
	h.gate = g
}

// allowCustomPayment reports whether the tenant's plan grants the custom_payment feature.
func (h *Handler) allowCustomPayment(ctx context.Context, tenantID uint64) bool {
	if h.gate == nil {
		return false
	}
	res, err := h.gate.CanUseFeature(ctx, tenantID, "custom_payment")
	return err == nil && res != nil && res.Allowed
}

// RegisterRoutes registers purchase-related routes.
// creatorGroup: authenticated creator-only routes
// authedGroup:  authenticated user routes (any logged-in user)
// publicGroup:  public routes (no auth required)
func (h *Handler) RegisterRoutes(creatorGroup, authedGroup, publicGroup *gin.RouterGroup) {
	// Creator: set/update single-content pricing
	creatorGroup.PUT("/contents/:id/pricing", h.CreatorUpdatePricing)

	// Authenticated: purchase a single content, check purchase status
	authedGroup.POST("/site/:slug/content/:content_id/purchase", h.Purchase)
	authedGroup.GET("/site/:slug/content/:content_id/purchased", h.CheckPurchased)
	authedGroup.GET("/site/:slug/purchases", h.ListPurchases)
	authedGroup.GET("/site/:slug/purchases/:purchase_id", h.GetPurchase)

	// Public: get single-content price (no auth required)
	publicGroup.GET("/site/:slug/content/:content_id/price", h.GetPrice)
}

// ─────────────────────────────────────────────────────────────────────────────
// Creator: PUT /creator/contents/:id/pricing
// ─────────────────────────────────────────────────────────────────────────────

// UpdatePricingRequest is the payload for updating content single-purchase price.
type UpdatePricingRequest struct {
	SinglePrice    *int64 `json:"single_price"`    // nil clears the price; minor units (cents/分)
	SingleCurrency string `json:"single_currency"` // default: CNY
}

// CreatorUpdatePricing lets a creator set or clear the one-time purchase price for a content.
func (h *Handler) CreatorUpdatePricing(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "请先登录")
		return
	}

	contentUUID := c.Param("id")

	// Resolve content and verify ownership
	var content struct {
		ID       uint64 `gorm:"column:id"`
		TenantID uint64 `gorm:"column:tenant_id"`
		AuthorID uint64 `gorm:"column:author_id"`
	}
	if err := h.db.Raw(
		`SELECT c.id, c.tenant_id, c.author_id
		   FROM contents c
		  WHERE c.uuid = ? AND c.deleted_at IS NULL`, contentUUID,
	).Scan(&content).Error; err != nil || content.ID == 0 {
		response.NotFound(c, "内容不存在")
		return
	}

	// Verify the user is the creator of the tenant that owns this content
	var creatorID uint64
	h.db.Raw("SELECT creator_id FROM tenants WHERE id = ? AND deleted_at IS NULL", content.TenantID).Scan(&creatorID)
	if creatorID == 0 || creatorID != userID {
		// Also allow if user is the author (editor scenario)
		if content.AuthorID != userID {
			response.Forbidden(c, "无权操作此内容")
			return
		}
	}

	var req UpdatePricingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	currency := req.SingleCurrency
	if currency == "" {
		currency = "CNY"
	}

	updates := map[string]interface{}{
		"single_price":    req.SinglePrice,
		"single_currency": currency,
	}
	// Couple pricing to the paywall (M-2): a priced content must be purchase-gated so the
	// build emits a paid_once access rule. Setting a price flips visibility to "purchased";
	// clearing it reverts a purchase-gated content back to public (leaving subscription/tier
	// gating untouched). Takes effect on the next publish/build.
	if req.SinglePrice != nil && *req.SinglePrice > 0 {
		updates["visibility"] = "purchased"
	} else {
		var vis string
		h.db.Raw("SELECT visibility FROM contents WHERE id = ?", content.ID).Scan(&vis)
		if vis == "purchased" {
			updates["visibility"] = "public"
		}
	}
	if err := h.db.Model(&struct{ ID uint64 }{}).
		Table("contents").
		Where("id = ?", content.ID).
		Updates(updates).Error; err != nil {
		response.InternalError(c, "更新定价失败")
		return
	}

	response.Success(c, gin.H{
		"single_price":    req.SinglePrice,
		"single_currency": currency,
		"visibility":      updates["visibility"],
	})
}

// ─────────────────────────────────────────────────────────────────────────────
// Public: GET /site/:slug/content/:content_id/price
// ─────────────────────────────────────────────────────────────────────────────

// GetPrice returns the single-purchase price for a content item.
func (h *Handler) GetPrice(c *gin.Context) {
	slug := c.Param("slug")
	contentIDStr := c.Param("content_id")

	var tenantID uint64
	h.db.Raw("SELECT id FROM tenants WHERE slug = ? AND deleted_at IS NULL", slug).Scan(&tenantID)
	if tenantID == 0 {
		response.NotFound(c, "站点不存在")
		return
	}

	var result struct {
		ID             uint64 `gorm:"column:id"`
		SinglePrice    *int64 `gorm:"column:single_price"`
		SingleCurrency string `gorm:"column:single_currency"`
	}
	if err := h.db.Raw(
		`SELECT id, single_price, single_currency, status, visibility, scheduled_at, expired_at FROM contents
		  WHERE (uuid = ? OR id = ?) AND tenant_id = ? AND deleted_at IS NULL`,
		contentIDStr, contentIDStr, tenantID,
	).Scan(&result).Error; err != nil || result.ID == 0 {
		response.NotFound(c, "内容不存在")
		return
	}

	response.Success(c, gin.H{
		"content_id":      result.ID,
		"single_price":    result.SinglePrice,
		"single_currency": result.SingleCurrency,
		"purchasable":     result.SinglePrice != nil && *result.SinglePrice > 0,
	})
}

// ─────────────────────────────────────────────────────────────────────────────
// Authed: POST /site/:slug/content/:content_id/purchase
// ─────────────────────────────────────────────────────────────────────────────

// Purchase creates a one-time content purchase record.
// For free or already-purchased content, returns immediately.
// For paid content, creates a completed record directly (payment integration TBD).
func (h *Handler) Purchase(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "请先登录")
		return
	}

	slug := c.Param("slug")
	contentIDStr := c.Param("content_id")

	// Resolve tenant
	var tenantID uint64
	h.db.Raw("SELECT id FROM tenants WHERE slug = ? AND deleted_at IS NULL", slug).Scan(&tenantID)
	if tenantID == 0 {
		response.NotFound(c, "站点不存在")
		return
	}

	// Resolve content
	var content struct {
		ID             uint64     `gorm:"column:id"`
		SinglePrice    *int64     `gorm:"column:single_price"`
		SingleCurrency string     `gorm:"column:single_currency"`
		Status         string     `gorm:"column:status"`
		Visibility     string     `gorm:"column:visibility"`
		ScheduledAt    *time.Time `gorm:"column:scheduled_at"`
		ExpiredAt      *time.Time `gorm:"column:expired_at"`
	}
	if err := h.db.Raw(
		`SELECT id, single_price, single_currency, status, visibility, scheduled_at, expired_at FROM contents
		  WHERE (uuid = ? OR CAST(id AS CHAR) = ? OR id = ?) AND tenant_id = ? AND deleted_at IS NULL`,
		contentIDStr, contentIDStr, contentIDStr, tenantID,
	).Scan(&content).Error; err != nil || content.ID == 0 {
		response.NotFound(c, "内容不存在")
		return
	}
	if !contentpolicy.Visible(content.Status, content.Visibility, false, content.ScheduledAt, content.ExpiredAt, time.Now()) {
		response.NotFound(c, "内容不存在")
		return
	}

	if content.SinglePrice == nil || *content.SinglePrice <= 0 {
		response.BadRequest(c, "该内容未开放单篇购买")
		return
	}

	// Idempotency: check if already purchased
	var existing ContentPurchase
	err := h.db.Where(
		"tenant_id = ? AND content_id = ? AND user_id = ? AND status = 'completed'",
		tenantID, content.ID, userID,
	).First(&existing).Error
	if err == nil {
		// Already purchased
		response.Success(c, gin.H{
			"already_purchased": true,
			"purchase_id":       existing.ID,
			"purchased_at":      existing.PurchasedAt,
		})
		return
	}

	currency := content.SingleCurrency
	if currency == "" {
		currency = "CNY"
	}

	now := time.Now()

	// ── Ling payment path ──────────────────────────────────────────────────────
	// Use ling if: (1) walletSvc is wired, (2) global flag is on,
	// (3) this tenant has not opted out.
	if h.walletSvc != nil {
		cfg := wallet.LoadConfig(h.db)
		if cfg.VisitorPayWithLing && !wallet.IsLingDisabledForTenant(h.db, tenantID) {
			lingCost := cfg.FiatToLing(*content.SinglePrice)
			if lingCost < 1 {
				lingCost = 1
			}

			// Resolve creator_id for the tenant.
			var creatorID uint64
			h.db.Raw("SELECT creator_id FROM tenants WHERE id = ? AND deleted_at IS NULL", tenantID).Scan(&creatorID)
			if creatorID == 0 {
				response.InternalError(c, "无法确定内容归属的创作者")
				return
			}

			feeRate := wallet.ResolveCreatorFeeRate(h.db, tenantID, cfg.CreatorFeeRate)

			// Reuse a non-completed purchase row (refunded/expired/abandoned) so a
			// member can buy again; only a completed row blocks a new purchase.
			purch, created, prepErr := h.preparePurchase(tenantID, content.ID, userID, *content.SinglePrice, currency, now)
			if prepErr != nil {
				response.InternalError(c, "创建购买记录失败")
				return
			}
			if purch.Status == "completed" {
				response.Success(c, gin.H{"already_purchased": true, "purchase_id": purch.ID})
				return
			}

			// Deduct from visitor wallet → credit creator earnings.
			_, spendErr := h.walletSvc.SpendForCreator(c.Request.Context(), wallet.SpendForCreatorInput{
				PayerUserID: userID,
				TenantID:    tenantID,
				CreatorID:   creatorID,
				Gross:       lingCost,
				FeeRate:     feeRate,
				RefType:     wallet.RefTypeContentPurchase,
				RefID:       purch.ID,
			})
			if spendErr != nil {
				// Roll back only a newly created row; reuse an existing row as expired.
				if created {
					h.db.Delete(purch)
				} else {
					h.db.Model(purch).Update("status", "expired")
				}
				if errors.Is(spendErr, wallet.ErrInsufficientBalance) {
					c.JSON(http.StatusPaymentRequired, gin.H{
						"code":    40200,
						"message": fmt.Sprintf("灵余额不足，需 %d 灵", lingCost),
						"data":    gin.H{"required_ling": lingCost},
					})
					return
				}
				response.InternalError(c, "灵扣款失败: "+spendErr.Error())
				return
			}

			// Mark purchase completed.
			h.db.Model(purch).Update("status", "completed")

			c.JSON(http.StatusCreated, gin.H{
				"code":    0,
				"message": "购买成功",
				"data": gin.H{
					"purchase_id": purch.ID,
					"ling_amount": lingCost,
					"status":      "completed",
				},
			})
			return
		}
	}

	// ── Gateway payment path (fallback / ling disabled) ────────────────────────
	// Fail closed: without a configured, working gateway we must not create a
	// dangling "pending_payment" purchase or report success to the buyer.
	if h.registry == nil {
		response.BadRequest(c, "支付网关未配置")
		return
	}
	allowCustom := h.allowCustomPayment(c.Request.Context(), tenantID)
	channel, gw, scope, gwErr := h.registry.ResolveSalesGateway(tenantID, allowCustom)
	if gwErr != nil || gw == nil {
		response.BadRequest(c, "支付网关未配置")
		return
	}

	purchase, purchaseCreated, prepErr := h.preparePurchase(tenantID, content.ID, userID, *content.SinglePrice, currency, now)
	if prepErr != nil {
		response.InternalError(c, "创建购买记录失败")
		return
	}
	if purchase.Status == "completed" {
		response.Success(c, gin.H{"already_purchased": true, "purchase_id": purchase.ID})
		return
	}

	orderNo := fmt.Sprintf("CPO-%s", strings.ReplaceAll(time.Now().Format("20060102150405.000"), ".", ""))
	extraJSON, _ := json.Marshal(map[string]interface{}{
		"source":        "content_purchase",
		"tenant_id":     tenantID,
		"content_id":    content.ID,
		"purchase_id":   purchase.ID,
		"content_slug":  contentIDStr,
		"gateway_scope": scope,
	})
	extraStr := string(extraJSON)

	type orderRow struct {
		ID uint64 `gorm:"column:id"`
	}
	var order orderRow
	if err := h.db.Exec(
		`INSERT INTO orders (order_no, user_id, product_id, tenant_id, amount, currency, status, payment_channel, source, extra, created_at, updated_at)
		 VALUES (?, ?, 0, ?, ?, ?, 'pending', ?, 'creator', ?, NOW(), NOW())`,
		orderNo, userID, tenantID, purchase.Amount, purchase.Currency, channel, extraStr,
	).Error; err != nil {
		h.rollbackPurchase(purchase, purchaseCreated)
		response.InternalError(c, "创建订单失败")
		return
	}
	h.db.Raw(`SELECT id FROM orders WHERE order_no = ? LIMIT 1`, orderNo).Scan(&order)
	if order.ID == 0 {
		h.rollbackPurchase(purchase, purchaseCreated)
		response.InternalError(c, "创建订单失败")
		return
	}
	h.db.Model(&purchase).Updates(map[string]interface{}{
		"order_id": order.ID,
		"status":   "pending_payment",
	})

	successURL := purchaseReturnURL(c, purchase.ID, content.ID, c.Query("return_to"))
	checkout, checkoutErr := gw.CreateCheckoutSession(&payment.CheckoutParams{
		OrderNo:       orderNo,
		Amount:        purchase.Amount, // already minor units (cents)
		Currency:      purchase.Currency,
		ProductName:   fmt.Sprintf("Content #%d", content.ID),
		SuccessURL:    successURL,
		CancelURL:     successURL,
		CustomerEmail: "",
		Metadata: map[string]string{
			"source":      "content_purchase",
			"tenant_id":   fmt.Sprintf("%d", tenantID),
			"content_id":  fmt.Sprintf("%d", content.ID),
			"purchase_id": fmt.Sprintf("%d", purchase.ID),
		},
	})
	if checkoutErr != nil || checkout == nil {
		// Roll back so the buyer can retry cleanly.
		h.db.Exec(`DELETE FROM orders WHERE id = ?`, order.ID)
		h.rollbackPurchase(purchase, purchaseCreated)
		response.InternalError(c, "创建支付会话失败")
		return
	}
	if checkout.ProviderRef != "" {
		var extra map[string]interface{}
		if err := json.Unmarshal([]byte(extraStr), &extra); err == nil {
			extra["provider_ref"] = checkout.ProviderRef
			if raw, mErr := json.Marshal(extra); mErr == nil {
				h.db.Exec(`UPDATE orders SET extra = ? WHERE id = ?`, string(raw), order.ID)
			}
		}
	}
	c.JSON(http.StatusCreated, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"purchase_id":  purchase.ID,
			"order_id":     order.ID,
			"order_no":     orderNo,
			"amount":       purchase.Amount,
			"currency":     purchase.Currency,
			"status":       "pending_payment",
			"checkout_url": checkout.RedirectURL,
		},
	})
}

// ─────────────────────────────────────────────────────────────────────────────
// Authed: GET /site/:slug/content/:content_id/purchased
// ─────────────────────────────────────────────────────────────────────────────

// CheckPurchased checks whether the current user has purchased a specific content.
func (h *Handler) CheckPurchased(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "请先登录")
		return
	}

	slug := c.Param("slug")
	contentIDStr := c.Param("content_id")

	var tenantID uint64
	h.db.Raw("SELECT id FROM tenants WHERE slug = ? AND deleted_at IS NULL", slug).Scan(&tenantID)
	if tenantID == 0 {
		response.NotFound(c, "站点不存在")
		return
	}

	var contentID uint64
	h.db.Raw(
		`SELECT id FROM contents WHERE (uuid = ? OR CAST(id AS CHAR) = ?) AND tenant_id = ? AND deleted_at IS NULL`,
		contentIDStr, contentIDStr, tenantID,
	).Scan(&contentID)
	if contentID == 0 {
		response.NotFound(c, "内容不存在")
		return
	}

	var purchase ContentPurchase
	err := h.db.Where(
		"tenant_id = ? AND content_id = ? AND user_id = ? AND status = 'completed'",
		tenantID, contentID, userID,
	).First(&purchase).Error

	if err != nil {
		response.Success(c, gin.H{"purchased": false})
		return
	}

	response.Success(c, gin.H{
		"purchased":    true,
		"purchase_id":  purchase.ID,
		"purchased_at": purchase.PurchasedAt,
	})
}

// ListPurchases returns the current visitor's completed/pending content purchases
// for a tenant, newest first.
func (h *Handler) ListPurchases(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "请先登录")
		return
	}

	slug := c.Param("slug")

	var tenantID uint64
	h.db.Raw("SELECT id FROM tenants WHERE slug = ? AND deleted_at IS NULL", slug).Scan(&tenantID)
	if tenantID == 0 {
		response.NotFound(c, "站点不存在")
		return
	}

	type purchaseRow struct {
		ID          uint64    `json:"id"`
		ContentID   uint64    `json:"content_id"`
		OrderID     *uint64   `json:"order_id,omitempty"`
		OrderNo     string    `json:"order_no,omitempty"`
		OrderStatus string    `json:"order_status,omitempty"`
		ContentUUID string    `json:"content_uuid"`
		ContentSlug string    `json:"content_slug"`
		Title       string    `json:"title"`
		Amount      int64     `json:"amount"`
		Currency    string    `json:"currency"`
		Status      string    `json:"status"`
		PurchasedAt time.Time `json:"purchased_at"`
		CreatedAt   time.Time `json:"created_at"`
	}

	var rows []purchaseRow
	if err := h.db.Raw(
		`SELECT
			cp.id,
			cp.content_id,
			cp.order_id,
			COALESCE(o.order_no, '') AS order_no,
			COALESCE(o.status, '') AS order_status,
			COALESCE(c.uuid, '') AS content_uuid,
			COALESCE(c.slug, '') AS content_slug,
			COALESCE(c.title, '') AS title,
			cp.amount,
			cp.currency,
			cp.status,
			cp.purchased_at,
			cp.created_at
		FROM content_purchases cp
		LEFT JOIN orders o ON o.id = cp.order_id
		LEFT JOIN contents c ON c.id = cp.content_id AND c.deleted_at IS NULL
		WHERE cp.tenant_id = ? AND cp.user_id = ?
		ORDER BY cp.purchased_at DESC, cp.id DESC`,
		tenantID, userID,
	).Scan(&rows).Error; err != nil {
		response.InternalError(c, "查询购买记录失败")
		return
	}

	response.Success(c, rows)
}

// GetPurchase returns a single purchase record for the current visitor.
func (h *Handler) GetPurchase(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "请先登录")
		return
	}

	slug := c.Param("slug")
	purchaseID := c.Param("purchase_id")

	var tenantID uint64
	h.db.Raw("SELECT id FROM tenants WHERE slug = ? AND deleted_at IS NULL", slug).Scan(&tenantID)
	if tenantID == 0 {
		response.NotFound(c, "站点不存在")
		return
	}

	type purchaseRow struct {
		ID          uint64    `json:"id"`
		ContentID   uint64    `json:"content_id"`
		OrderID     *uint64   `json:"order_id,omitempty"`
		OrderNo     string    `json:"order_no,omitempty"`
		OrderStatus string    `json:"order_status,omitempty"`
		ContentUUID string    `json:"content_uuid"`
		ContentSlug string    `json:"content_slug"`
		Title       string    `json:"title"`
		Amount      int64     `json:"amount"`
		Currency    string    `json:"currency"`
		Status      string    `json:"status"`
		PurchasedAt time.Time `json:"purchased_at"`
		CreatedAt   time.Time `json:"created_at"`
	}

	var row purchaseRow
	if err := h.db.Raw(
		`SELECT
			cp.id,
			cp.content_id,
			cp.order_id,
			COALESCE(o.order_no, '') AS order_no,
			COALESCE(o.status, '') AS order_status,
			COALESCE(c.uuid, '') AS content_uuid,
			COALESCE(c.slug, '') AS content_slug,
			COALESCE(c.title, '') AS title,
			cp.amount,
			cp.currency,
			cp.status,
			cp.purchased_at,
			cp.created_at
		FROM content_purchases cp
		LEFT JOIN orders o ON o.id = cp.order_id
		LEFT JOIN contents c ON c.id = cp.content_id AND c.deleted_at IS NULL
		WHERE cp.id = ? AND cp.tenant_id = ? AND cp.user_id = ?
		LIMIT 1`,
		purchaseID, tenantID, userID,
	).Scan(&row).Error; err != nil {
		response.InternalError(c, "查询购买记录失败")
		return
	}
	if row.ID == 0 {
		response.NotFound(c, "购买记录不存在")
		return
	}

	response.Success(c, row)
}

// isUniqueConstraintError checks if the error is a MySQL duplicate-key error.
func (h *Handler) preparePurchase(tenantID, contentID, userID uint64, amount int64, currency string, now time.Time) (*ContentPurchase, bool, error) {
	var p ContentPurchase
	err := h.db.Where("tenant_id = ? AND content_id = ? AND user_id = ?", tenantID, contentID, userID).First(&p).Error
	if err == nil {
		if p.Status == "completed" {
			return &p, false, nil
		}
		if err := h.db.Model(&p).Updates(map[string]interface{}{
			"amount": amount, "currency": currency, "status": "pending_payment",
			"order_id": nil, "purchased_at": now,
		}).Error; err != nil {
			return nil, false, err
		}
		p.Amount = amount
		p.Currency = currency
		p.Status = "pending_payment"
		p.OrderID = nil
		p.PurchasedAt = now
		return &p, false, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, err
	}
	p = ContentPurchase{
		TenantID: tenantID, ContentID: contentID, UserID: userID,
		Amount: amount, Currency: currency, Status: "pending_payment",
		PurchasedAt: now, CreatedAt: now,
	}
	if err := h.db.Create(&p).Error; err != nil {
		if isUniqueConstraintError(err) {
			var again ContentPurchase
			if h.db.Where("tenant_id = ? AND content_id = ? AND user_id = ?", tenantID, contentID, userID).First(&again).Error == nil {
				return &again, false, nil
			}
		}
		return nil, false, err
	}
	return &p, true, nil
}

func (h *Handler) rollbackPurchase(p *ContentPurchase, created bool) {
	if p == nil {
		return
	}
	if created {
		h.db.Delete(p)
		return
	}
	h.db.Model(p).Update("status", "expired")
}

func isUniqueConstraintError(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return contains(s, "Duplicate entry") || contains(s, "duplicate key")
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && func() bool {
		for i := 0; i <= len(s)-len(sub); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	}()
}

func purchaseReturnURL(c *gin.Context, purchaseID, contentID uint64, rawReturnTo string) string {
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	if forwarded := strings.TrimSpace(c.GetHeader("X-Forwarded-Proto")); forwarded != "" {
		scheme = forwarded
	}
	u := url.URL{
		Scheme: scheme,
		Host:   c.Request.Host,
		Path:   "/_cms/purchase",
	}
	q := u.Query()
	q.Set("purchase_id", fmt.Sprintf("%d", purchaseID))
	q.Set("content_id", fmt.Sprintf("%d", contentID))
	if strings.TrimSpace(rawReturnTo) != "" {
		q.Set("return_to", rawReturnTo)
	}
	u.RawQuery = q.Encode()
	return u.String()
}
