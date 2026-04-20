package purchase

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"cms/internal/wallet"
	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Handler holds HTTP handlers for content purchase endpoints.
type Handler struct {
	db        *gorm.DB
	walletSvc *wallet.Service
}

// NewHandler creates a new purchase Handler.
func NewHandler(db *gorm.DB) *Handler {
	return &Handler{db: db}
}

// SetWalletService wires the wallet service for ling-based purchases.
func (h *Handler) SetWalletService(svc *wallet.Service) {
	h.walletSvc = svc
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

	// Public: get single-content price (no auth required)
	publicGroup.GET("/site/:slug/content/:content_id/price", h.GetPrice)
}

// ─────────────────────────────────────────────────────────────────────────────
// Creator: PUT /creator/contents/:id/pricing
// ─────────────────────────────────────────────────────────────────────────────

// UpdatePricingRequest is the payload for updating content single-purchase price.
type UpdatePricingRequest struct {
	SinglePrice    *float64 `json:"single_price"`            // nil clears the price
	SingleCurrency string   `json:"single_currency"`         // default: CNY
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
		ID             uint64   `gorm:"column:id"`
		SinglePrice    *float64 `gorm:"column:single_price"`
		SingleCurrency string   `gorm:"column:single_currency"`
	}
	if err := h.db.Raw(
		`SELECT id, single_price, single_currency FROM contents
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
		ID             uint64   `gorm:"column:id"`
		SinglePrice    *float64 `gorm:"column:single_price"`
		SingleCurrency string   `gorm:"column:single_currency"`
	}
	if err := h.db.Raw(
		`SELECT id, single_price, single_currency FROM contents
		  WHERE (uuid = ? OR CAST(id AS CHAR) = ?) AND tenant_id = ? AND deleted_at IS NULL`,
		contentIDStr, contentIDStr, tenantID,
	).Scan(&content).Error; err != nil || content.ID == 0 {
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

			// Create the purchase record in pending state first (provides RefID for idempotency).
			purch := ContentPurchase{
				TenantID:    tenantID,
				ContentID:   content.ID,
				UserID:      userID,
				Amount:      *content.SinglePrice,
				Currency:    currency,
				Status:      "pending_payment",
				PurchasedAt: now,
				CreatedAt:   now,
			}
			if err := h.db.Create(&purch).Error; err != nil {
				if isUniqueConstraintError(err) {
					response.Success(c, gin.H{"already_purchased": true})
					return
				}
				response.InternalError(c, "创建购买记录失败")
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
				// Roll back purchase record if wallet deduction fails.
				h.db.Delete(&purch)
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
			h.db.Model(&purch).Update("status", "completed")

			c.JSON(http.StatusCreated, gin.H{
				"code":    0,
				"message": "购买成功",
				"data": gin.H{
					"purchase_id":  purch.ID,
					"ling_amount":  lingCost,
					"status":       "completed",
				},
			})
			return
		}
	}

	// ── Gateway payment path (fallback / ling disabled) ────────────────────────
	purchase := ContentPurchase{
		TenantID:    tenantID,
		ContentID:   content.ID,
		UserID:      userID,
		Amount:      *content.SinglePrice,
		Currency:    currency,
		Status:      "pending_payment",
		PurchasedAt: now,
		CreatedAt:   now,
	}

	if err := h.db.Create(&purchase).Error; err != nil {
		if isUniqueConstraintError(err) {
			// Race condition: already purchased
			response.Success(c, gin.H{"already_purchased": true})
			return
		}
		response.InternalError(c, "创建购买记录失败")
		return
	}

	// Return purchase info with checkout URL placeholder
	c.JSON(http.StatusCreated, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"purchase_id":   purchase.ID,
			"amount":        purchase.Amount,
			"currency":      purchase.Currency,
			"status":        purchase.Status,
			"checkout_url":  "", // TODO: integrate with payment gateway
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

// isUniqueConstraintError checks if the error is a MySQL duplicate-key error.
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
