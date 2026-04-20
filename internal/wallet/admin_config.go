package wallet

import (
	"fmt"
	"strconv"

	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AdminConfigHandler serves GET/PUT /admin/ling-config — a convenience wrapper
// around the underlying site_configs keys so admins can manage all ling-related
// settings in one batch request.
type AdminConfigHandler struct {
	db *gorm.DB
}

// NewAdminConfigHandler wires the handler to the DB.
func NewAdminConfigHandler(db *gorm.DB) *AdminConfigHandler {
	return &AdminConfigHandler{db: db}
}

// RegisterRoutes installs routes on the admin router group. Super_admin only.
func (h *AdminConfigHandler) RegisterRoutes(admin *gin.RouterGroup) {
	g := admin.Group("/ling-config")
	g.Use(middleware.RequireRole("super_admin"))
	g.GET("", h.Get)
	g.PUT("", h.Update)

	// Per-plan fee override editor (decision #2).
	planFees := admin.Group("/creator-plans")
	planFees.Use(middleware.RequireRole("super_admin"))
	planFees.PUT("/:id/fee-rate", h.UpdatePlanFeeRate)

	// Per-tenant ling disable switch (decision #7).
	tenantsGroup := admin.Group("/tenants")
	tenantsGroup.Use(middleware.RequireRole("super_admin"))
	tenantsGroup.PUT("/:id/ling-payment", h.UpdateTenantLingDisabled)
}

// Get handles GET /admin/ling-config.
func (h *AdminConfigHandler) Get(c *gin.Context) {
	cfg := LoadConfig(h.db)
	response.Success(c, cfg)
}

// UpdateConfigRequest is the full batch payload for ling config.
type UpdateConfigRequest struct {
	Name                       *string  `json:"name"`
	Symbol                     *string  `json:"symbol"`
	ExchangeRate               *float64 `json:"exchange_rate"`
	MinRecharge                *uint64  `json:"min_recharge"`
	MaxRecharge                *uint64  `json:"max_recharge"`
	CreatorFeeRate             *float64 `json:"creator_fee_rate"`
	WithdrawalFeeRate          *float64 `json:"withdrawal_fee_rate"`
	MinWithdrawal              *uint64  `json:"min_withdrawal"`
	WithdrawalRequireApproval  *bool    `json:"withdrawal_require_approval"`
	WithdrawalAutoThreshold    *uint64  `json:"withdrawal_auto_threshold"`
	VisitorPayWithLing         *bool    `json:"visitor_pay_with_ling"`
}

// Update handles PUT /admin/ling-config. Partial updates supported.
func (h *AdminConfigHandler) Update(c *gin.Context) {
	uid, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	var req UpdateConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}
	// Validation — keep rates within [0,1].
	if req.CreatorFeeRate != nil && (*req.CreatorFeeRate < 0 || *req.CreatorFeeRate > 1) {
		response.BadRequest(c, "creator_fee_rate 必须在 0~1 之间")
		return
	}
	if req.WithdrawalFeeRate != nil && (*req.WithdrawalFeeRate < 0 || *req.WithdrawalFeeRate > 1) {
		response.BadRequest(c, "withdrawal_fee_rate 必须在 0~1 之间")
		return
	}
	if req.ExchangeRate != nil && *req.ExchangeRate <= 0 {
		response.BadRequest(c, "exchange_rate 必须大于 0")
		return
	}

	// Apply each non-nil field as a site_configs UPSERT.
	updates := make(map[string]string)
	if req.Name != nil {
		updates["platform.ling.name"] = *req.Name
	}
	if req.Symbol != nil {
		updates["platform.ling.symbol"] = *req.Symbol
	}
	if req.ExchangeRate != nil {
		updates["platform.ling.exchange_rate"] = strconv.FormatFloat(*req.ExchangeRate, 'f', 4, 64)
	}
	if req.MinRecharge != nil {
		updates["platform.ling.min_recharge"] = strconv.FormatUint(*req.MinRecharge, 10)
	}
	if req.MaxRecharge != nil {
		updates["platform.ling.max_recharge"] = strconv.FormatUint(*req.MaxRecharge, 10)
	}
	if req.CreatorFeeRate != nil {
		updates["platform.ling.creator_fee_rate"] = strconv.FormatFloat(*req.CreatorFeeRate, 'f', 4, 64)
	}
	if req.WithdrawalFeeRate != nil {
		updates["platform.ling.withdrawal_fee_rate"] = strconv.FormatFloat(*req.WithdrawalFeeRate, 'f', 4, 64)
	}
	if req.MinWithdrawal != nil {
		updates["platform.ling.min_withdrawal"] = strconv.FormatUint(*req.MinWithdrawal, 10)
	}
	if req.WithdrawalRequireApproval != nil {
		updates["platform.ling.withdrawal_require_approval"] = strconv.FormatBool(*req.WithdrawalRequireApproval)
	}
	if req.WithdrawalAutoThreshold != nil {
		updates["platform.ling.withdrawal_auto_threshold"] = strconv.FormatUint(*req.WithdrawalAutoThreshold, 10)
	}
	if req.VisitorPayWithLing != nil {
		updates["platform.ling.visitor_pay_with_ling"] = strconv.FormatBool(*req.VisitorPayWithLing)
	}

	if len(updates) == 0 {
		response.BadRequest(c, "没有可更新的字段")
		return
	}

	err := h.db.Transaction(func(tx *gorm.DB) error {
		for k, v := range updates {
			if err := tx.Exec(
				`UPDATE site_configs SET config_value = ?, updated_by = ? WHERE config_key = ?`,
				v, uid, k,
			).Error; err != nil {
				return fmt.Errorf("update %s: %w", k, err)
			}
		}
		return nil
	})
	if err != nil {
		response.InternalError(c, "更新配置失败: "+err.Error())
		return
	}
	response.Success(c, LoadConfig(h.db))
}

// UpdatePlanFeeRateRequest toggles a per-plan earning fee override.
type UpdatePlanFeeRateRequest struct {
	// Nil to clear (fall back to global). 0~1 otherwise.
	EarningFeeRate *float64 `json:"earning_fee_rate"`
}

// UpdatePlanFeeRate handles PUT /admin/creator-plans/:id/fee-rate.
// Updates creator_plans.earning_fee_rate for decision #2.
func (h *AdminConfigHandler) UpdatePlanFeeRate(c *gin.Context) {
	planID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || planID == 0 {
		response.BadRequest(c, "无效的套餐 ID")
		return
	}
	var req UpdatePlanFeeRateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}
	if req.EarningFeeRate != nil && (*req.EarningFeeRate < 0 || *req.EarningFeeRate > 1) {
		response.BadRequest(c, "earning_fee_rate 必须在 0~1 之间")
		return
	}
	if req.EarningFeeRate == nil {
		if err := h.db.Exec(`UPDATE creator_plans SET earning_fee_rate = NULL WHERE id = ?`, planID).Error; err != nil {
			response.InternalError(c, "更新失败")
			return
		}
	} else {
		if err := h.db.Exec(`UPDATE creator_plans SET earning_fee_rate = ? WHERE id = ?`, *req.EarningFeeRate, planID).Error; err != nil {
			response.InternalError(c, "更新失败")
			return
		}
	}
	response.Success(c, gin.H{"plan_id": planID, "earning_fee_rate": req.EarningFeeRate})
}

// UpdateTenantLingDisabledRequest is the payload for PUT /admin/tenants/:id/ling-payment.
type UpdateTenantLingDisabledRequest struct {
	LingDisabled bool `json:"ling_disabled"`
}

// UpdateTenantLingDisabled handles PUT /admin/tenants/:id/ling-payment.
// Allows admin to opt a specific tenant out of the ling payment flow
// (decision #7: per-creator override). Only admin may toggle.
func (h *AdminConfigHandler) UpdateTenantLingDisabled(c *gin.Context) {
	tenantID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || tenantID == 0 {
		response.BadRequest(c, "无效的 tenant_id")
		return
	}
	var req UpdateTenantLingDisabledRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}
	v := 0
	if req.LingDisabled {
		v = 1
	}
	if err := h.db.Exec(`UPDATE tenants SET ling_disabled = ? WHERE id = ?`, v, tenantID).Error; err != nil {
		response.InternalError(c, "更新失败")
		return
	}
	response.Success(c, gin.H{"tenant_id": tenantID, "ling_disabled": req.LingDisabled})
}
