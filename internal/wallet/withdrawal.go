package wallet

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"

	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ─────────────────────────────────────────────────────────────────────────────
// Request / response types
// ─────────────────────────────────────────────────────────────────────────────

// CreateWithdrawalRequest is the payload for POST /creator/withdraw.
type CreateWithdrawalRequest struct {
	LingAmount     uint64  `json:"ling_amount"      binding:"required,min=1"`
	PaymentChannel *string `json:"payment_channel"`
	PaymentAccount *string `json:"payment_account"`
}

// AdminRejectWithdrawalRequest carries optional admin note.
type AdminRejectWithdrawalRequest struct {
	AdminNote string `json:"admin_note"`
}

// Withdrawal-specific errors.
var (
	ErrWithdrawalBelowMin    = errors.New("withdrawal: amount below minimum")
	ErrWithdrawalNotFound    = errors.New("withdrawal: request not found")
	ErrWithdrawalWrongStatus = errors.New("withdrawal: cannot operate on this status")
	ErrWithdrawalSelfReview  = errors.New("withdrawal: cannot review own request")
)

// ─────────────────────────────────────────────────────────────────────────────
// Routes — appended to Handler.RegisterRoutes
// ─────────────────────────────────────────────────────────────────────────────

// RegisterWithdrawalRoutes adds withdrawal endpoints. Call after RegisterRoutes.
func (h *Handler) RegisterWithdrawalRoutes(creatorGroup, adminGroup *gin.RouterGroup) {
	creatorGroup.POST("/withdraw", h.CreateWithdrawal)
	creatorGroup.GET("/withdrawals", h.ListMyWithdrawals)

	adminGroup.GET("/withdrawals", middleware.RequireAdminCapability("admin.action.finance.read"), h.AdminListWithdrawals)
	// Approving/rejecting payouts moves money. Gated by the withdrawal.review capability
	// (held by finance; admin/super_admin auto-pass). Creators lack this capability, so
	// separation of duty (a creator cannot approve their own withdrawal) is preserved.
	review := middleware.RequireAdminCapability("admin.action.withdrawal.review")
	adminGroup.PUT("/withdrawals/:id/approve", review, h.AdminApproveWithdrawal)
	adminGroup.PUT("/withdrawals/:id/reject", review, h.AdminRejectWithdrawal)
	// Confirm the actual payout (bank/Stripe/…) and attach a reference. Only this
	// step finalizes the frozen balance; approving alone does not move money.
	adminGroup.PUT("/withdrawals/:id/mark-paid", review, h.AdminMarkWithdrawalPaid)
}

// ─────────────────────────────────────────────────────────────────────────────
// Creator: POST /creator/withdraw
// ─────────────────────────────────────────────────────────────────────────────

// CreateWithdrawal creates a withdrawal request and freezes the earnings.
// When the amount is within the auto-approval threshold and manual approval is
// not required, the request is immediately finalized (status = completed).
func (h *Handler) CreateWithdrawal(c *gin.Context) {
	uid, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	var req CreateWithdrawalRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	tenantID, err := resolveTenantIDForCreator(h.db, uid)
	if err != nil {
		response.NotFound(c, "未找到创作者站点")
		return
	}

	cfg := LoadConfig(h.db)

	// Minimum check.
	if cfg.MinWithdrawal > 0 && req.LingAmount < cfg.MinWithdrawal {
		response.BadRequest(c, fmt.Sprintf("提现金额不能低于 %d 灵", cfg.MinWithdrawal))
		return
	}

	// Verify available earnings (pre-flight; FreezeEarnings does the atomic check).
	earn, err := h.svc.GetOrCreateEarnings(c.Request.Context(), tenantID, uid)
	if err != nil {
		response.InternalError(c, "读取收益失败")
		return
	}
	if earn.AvailableLing < req.LingAmount {
		response.BadRequest(c, fmt.Sprintf("可提现灵不足，当前可用 %d 灵", earn.AvailableLing))
		return
	}

	// Calculate fiat amounts.
	rate := cfg.ExchangeRate
	if rate <= 0 {
		rate = 1.0
	}
	feeRate := cfg.WithdrawalFeeRate
	// All fiat amounts are integer minor units (cents/分).
	fiatGross := int64(math.Round(float64(req.LingAmount) / rate * 100))
	fiatFee := int64(math.Round(float64(fiatGross) * feeRate))
	fiatNet := fiatGross - fiatFee

	// Create the withdrawal request row and freeze earnings atomically. If the
	// freeze fails the row insert rolls back with it.
	wr := WithdrawalRequest{
		CreatorID:         uid,
		TenantID:          tenantID,
		LingAmount:        req.LingAmount,
		ExchangeRate:      rate,
		FiatAmountGross:   fiatGross,
		WithdrawalFeeRate: feeRate,
		WithdrawalFeeFiat: fiatFee,
		FiatAmountNet:     fiatNet,
		FiatCurrency:      "CNY",
		PaymentChannel:    req.PaymentChannel,
		PaymentAccount:    req.PaymentAccount,
		Status:            WithdrawalStatusPending,
	}

	// Auto-approval: no manual approval required AND amount within threshold.
	autoApprove := !cfg.WithdrawalRequireApproval &&
		(cfg.WithdrawalAutoThreshold == 0 || req.LingAmount <= cfg.WithdrawalAutoThreshold)

	err = h.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&wr).Error; err != nil {
			return err
		}
		earn, err := h.svc.FreezeEarningsTx(tx, tenantID, req.LingAmount)
		if err != nil {
			return err
		}
		if err := h.svc.RecordCreatorLedgerTx(tx, uid, TxTypeFreeze, -int64(req.LingAmount), earn.AvailableLing, wr.ID, "withdrawal freeze"); err != nil {
			return err
		}
		if autoApprove {
			// Auto-approval only moves the request to "processing"; the earnings stay
			// frozen until an operator confirms the payout via mark-paid.
			now := time.Now()
			if err := tx.Model(&wr).Updates(map[string]interface{}{
				"status":        WithdrawalStatusProcessing,
				"auto_approved": true,
				"processed_at":  now,
			}).Error; err != nil {
				return err
			}
			wr.Status = WithdrawalStatusProcessing
			wr.AutoApproved = true
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrInsufficientEarnings) {
			response.BadRequest(c, "可提现灵不足")
			return
		}
		response.InternalError(c, "冻结收益失败: "+err.Error())
		return
	}

	c.JSON(http.StatusCreated, response.Response{
		Code:    0,
		Message: "success",
		Data:    wr,
	})
}

// ─────────────────────────────────────────────────────────────────────────────
// Creator: GET /creator/withdrawals
// ─────────────────────────────────────────────────────────────────────────────

// ListMyWithdrawals handles GET /creator/withdrawals.
func (h *Handler) ListMyWithdrawals(c *gin.Context) {
	uid, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	tenantID, err := resolveTenantIDForCreator(h.db, uid)
	if err != nil {
		response.NotFound(c, "未找到创作者站点")
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	perPage, _ := strconv.Atoi(c.DefaultQuery("per_page", "20"))
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}
	status := c.Query("status")

	q := h.db.Model(&WithdrawalRequest{}).Where("tenant_id = ?", tenantID)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var total int64
	q.Count(&total)
	var rows []WithdrawalRequest
	q.Order("id DESC").Offset((page - 1) * perPage).Limit(perPage).Find(&rows)

	response.SuccessWithMeta(c, rows, &response.Meta{Page: page, PerPage: perPage, Total: total})
}

// ─────────────────────────────────────────────────────────────────────────────
// Admin: GET /admin/withdrawals
// ─────────────────────────────────────────────────────────────────────────────

// AdminListWithdrawals handles GET /admin/withdrawals.
func (h *Handler) AdminListWithdrawals(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	perPage, _ := strconv.Atoi(c.DefaultQuery("per_page", "20"))
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}
	status := c.Query("status")

	q := h.db.Table("withdrawal_requests wr").
		Joins("JOIN tenants t ON t.id = wr.tenant_id AND t.deleted_at IS NULL").
		Joins("LEFT JOIN users u ON u.id = wr.creator_id").
		Select("wr.*, t.slug AS tenant_slug, t.name AS tenant_name, u.username AS creator_username")
	if status != "" {
		q = q.Where("wr.status = ?", status)
	}

	var total int64
	q.Count(&total)

	var rows []struct {
		WithdrawalRequest
		TenantSlug      *string `json:"tenant_slug"`
		TenantName      *string `json:"tenant_name"`
		CreatorUsername *string `json:"creator_username"`
	}
	q.Order("wr.id DESC").Offset((page - 1) * perPage).Limit(perPage).Scan(&rows)

	response.SuccessWithMeta(c, rows, &response.Meta{Page: page, PerPage: perPage, Total: total})
}

// ─────────────────────────────────────────────────────────────────────────────
// Admin: PUT /admin/withdrawals/:id/approve
// ─────────────────────────────────────────────────────────────────────────────

// AdminApproveWithdrawal finalizes a pending withdrawal.
func (h *Handler) AdminApproveWithdrawal(c *gin.Context) {
	adminUID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "无效的提现申请 ID")
		return
	}

	var wr WithdrawalRequest
	if err := h.db.First(&wr, id).Error; err != nil {
		response.NotFound(c, "提现申请不存在")
		return
	}
	if wr.CreatorID == adminUID {
		response.Forbidden(c, "不能审批自己的提现申请")
		return
	}
	if wr.Status != WithdrawalStatusPending {
		response.BadRequest(c, fmt.Sprintf("当前状态 %s 无法审批", wr.Status))
		return
	}

	// Approval marks the request processing; the earnings remain frozen until an
	// operator records the actual payout (mark-paid).
	now := time.Now()
	h.db.Model(&wr).Updates(map[string]interface{}{
		"status":       WithdrawalStatusProcessing,
		"processed_by": adminUID,
		"processed_at": now,
	})
	wr.Status = WithdrawalStatusProcessing
	wr.ProcessedBy = &adminUID
	wr.ProcessedAt = &now

	response.Success(c, wr)
}

// AdminMarkWithdrawalPaid records the real payout and finalizes the frozen ling.
// PUT /admin/withdrawals/:id/mark-paid
func (h *Handler) AdminMarkWithdrawalPaid(c *gin.Context) {
	adminUID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "无效的提现申请 ID")
		return
	}
	var req struct {
		PayoutReference string `json:"payout_reference" binding:"required,max=255"`
		PayoutProof     string `json:"payout_proof" binding:"max=1024"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	var wr WithdrawalRequest
	now := time.Now()
	err = h.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		q := tx
		if tx.Dialector.Name() == "mysql" {
			q = tx.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		if err := q.First(&wr, id).Error; err != nil {
			return err
		}
		if wr.CreatorID == adminUID {
			return ErrWithdrawalSelfReview
		}
		if wr.Status != WithdrawalStatusProcessing {
			return ErrWithdrawalWrongStatus
		}
		earn, err := h.svc.FinalizeWithdrawalTx(tx, wr.TenantID, wr.LingAmount)
		if err != nil {
			return err
		}
		if err := h.svc.RecordCreatorLedgerTx(tx, wr.CreatorID, TxTypeWithdraw, -int64(wr.LingAmount), earn.AvailableLing, wr.ID, "withdrawal paid"); err != nil {
			return err
		}
		updates := map[string]interface{}{
			"status":           WithdrawalStatusCompleted,
			"processed_by":     adminUID,
			"processed_at":     now,
			"paid_at":          now,
			"payout_reference": req.PayoutReference,
		}
		if req.PayoutProof != "" {
			updates["payout_proof"] = req.PayoutProof
		}
		return tx.Model(&wr).Updates(updates).Error
	})
	if err != nil {
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			response.NotFound(c, "提现申请不存在")
		case errors.Is(err, ErrWithdrawalWrongStatus):
			response.BadRequest(c, fmt.Sprintf("当前状态 %s 无法确认打款（需先审批为 processing）", wr.Status))
		case errors.Is(err, ErrWithdrawalSelfReview):
			response.Forbidden(c, "不能确认自己提现申请的打款")
		case errors.Is(err, ErrInsufficientFreeze):
			response.BadRequest(c, "冻结额不足，可能已结算")
		default:
			response.InternalError(c, "结算失败: "+err.Error())
		}
		return
	}

	wr.Status = WithdrawalStatusCompleted
	wr.ProcessedBy = &adminUID
	wr.ProcessedAt = &now
	wr.PaidAt = &now
	wr.PayoutReference = &req.PayoutReference
	if req.PayoutProof != "" {
		wr.PayoutProof = &req.PayoutProof
	}
	response.Success(c, wr)
}

// ─────────────────────────────────────────────────────────────────────────────
// Admin: PUT /admin/withdrawals/:id/reject
// ─────────────────────────────────────────────────────────────────────────────

// AdminRejectWithdrawal unfreezes earnings and marks the request rejected.
func (h *Handler) AdminRejectWithdrawal(c *gin.Context) {
	adminUID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "无效的提现申请 ID")
		return
	}

	var req AdminRejectWithdrawalRequest
	_ = c.ShouldBindJSON(&req) // note optional; ignore bind error

	var wr WithdrawalRequest
	now := time.Now()
	err = h.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		q := tx
		if tx.Dialector.Name() == "mysql" {
			q = tx.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		if err := q.First(&wr, id).Error; err != nil {
			return err
		}
		if wr.CreatorID == adminUID {
			return ErrWithdrawalSelfReview
		}
		if wr.Status != WithdrawalStatusPending && wr.Status != WithdrawalStatusProcessing {
			return ErrWithdrawalWrongStatus
		}
		earn, err := h.svc.UnfreezeEarningsTx(tx, wr.TenantID, wr.LingAmount)
		if err != nil {
			return err
		}
		if err := h.svc.RecordCreatorLedgerTx(tx, wr.CreatorID, TxTypeUnfreeze, int64(wr.LingAmount), earn.AvailableLing, wr.ID, "withdrawal rejected"); err != nil {
			return err
		}
		updates := map[string]interface{}{
			"status":       WithdrawalStatusRejected,
			"processed_by": adminUID,
			"processed_at": now,
		}
		if req.AdminNote != "" {
			updates["admin_note"] = req.AdminNote
		}
		return tx.Model(&wr).Updates(updates).Error
	})
	if err != nil {
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			response.NotFound(c, "提现申请不存在")
		case errors.Is(err, ErrWithdrawalWrongStatus):
			response.BadRequest(c, fmt.Sprintf("当前状态 %s 无法拒绝", wr.Status))
		case errors.Is(err, ErrWithdrawalSelfReview):
			response.Forbidden(c, "不能拒绝自己的提现申请")
		case errors.Is(err, ErrInsufficientFreeze):
			response.BadRequest(c, "冻结额不足，可能已结算")
		default:
			response.InternalError(c, "解冻失败: "+err.Error())
		}
		return
	}

	wr.Status = WithdrawalStatusRejected
	wr.ProcessedBy = &adminUID
	wr.ProcessedAt = &now
	if req.AdminNote != "" {
		wr.AdminNote = &req.AdminNote
	}

	response.Success(c, wr)
}
