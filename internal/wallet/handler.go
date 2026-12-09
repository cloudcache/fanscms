package wallet

import (
	"strconv"

	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Handler exposes wallet / earnings / withdrawal HTTP endpoints.
type Handler struct {
	svc *Service
	db  *gorm.DB
}

// NewHandler creates the Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc, db: svc.db}
}

// RegisterRoutes installs read-side wallet endpoints. Write flows (recharge /
// withdrawal / admin approval) are wired in their respective P2/P4 handlers.
func (h *Handler) RegisterRoutes(authedGroup, creatorGroup, adminGroup *gin.RouterGroup) {
	// Every logged-in user can inspect their own wallet.
	authedGroup.GET("/wallet/me", h.GetMyWallet)
	authedGroup.GET("/wallet/me/transactions", h.ListMyTransactions)
	// Public (authenticated) view of current Ling config (name/symbol/rate/etc)
	authedGroup.GET("/wallet/config", h.GetPublicConfig)

	// Creator earning views.
	creatorGroup.GET("/earnings", h.GetMyEarnings)
	creatorGroup.GET("/earnings/records", h.ListMyEarningRecords)

	// Admin read-only listings (mutation endpoints live in their own files).
	// Gated by the finance-read capability so the `finance` role can view money data;
	// admin/super_admin auto-pass (report 11 §A).
	finRead := middleware.RequireAdminCapability("admin.action.finance.read")
	adminGroup.GET("/wallets", finRead, h.AdminListWallets)
	adminGroup.GET("/wallets/:user_id", finRead, h.AdminGetWallet)
	adminGroup.GET("/wallets/:user_id/transactions", finRead, h.AdminListWalletTransactions)
	adminGroup.GET("/creator-earnings", finRead, h.AdminListCreatorEarnings)
	adminGroup.GET("/recharge-orders", finRead, h.AdminListRechargeOrders)
}

// GetMyWallet handles GET /wallet/me.
func (h *Handler) GetMyWallet(c *gin.Context) {
	uid, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	w, err := h.svc.GetOrCreate(c.Request.Context(), uid)
	if err != nil {
		response.InternalError(c, "读取钱包失败")
		return
	}
	cfg := LoadConfig(h.db)
	response.Success(c, gin.H{
		"wallet": w,
		"config": gin.H{
			"name":          cfg.Name,
			"symbol":        cfg.Symbol,
			"exchange_rate": cfg.ExchangeRate,
			"min_recharge":  cfg.MinRecharge,
			"max_recharge":  cfg.MaxRecharge,
		},
	})
}

// ListMyTransactions handles GET /wallet/me/transactions.
func (h *Handler) ListMyTransactions(c *gin.Context) {
	uid, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	perPage, _ := strconv.Atoi(c.DefaultQuery("per_page", "20"))
	txType := c.Query("type")

	rows, total, err := h.svc.ListTransactions(c.Request.Context(), uid, txType, page, perPage)
	if err != nil {
		response.InternalError(c, "读取流水失败")
		return
	}
	response.SuccessWithMeta(c, rows, &response.Meta{Page: page, PerPage: perPage, Total: total})
}

// GetPublicConfig returns the non-sensitive Ling display configuration (used
// by the frontend wallet UI). Reuses authenticated access to avoid scraping.
func (h *Handler) GetPublicConfig(c *gin.Context) {
	cfg := LoadConfig(h.db)
	response.Success(c, gin.H{
		"name":                        cfg.Name,
		"symbol":                      cfg.Symbol,
		"exchange_rate":               cfg.ExchangeRate,
		"min_recharge":                cfg.MinRecharge,
		"max_recharge":                cfg.MaxRecharge,
		"min_withdrawal":              cfg.MinWithdrawal,
		"visitor_pay_with_ling":       cfg.VisitorPayWithLing,
		"creator_fee_rate":            cfg.CreatorFeeRate,
		"withdrawal_fee_rate":         cfg.WithdrawalFeeRate,
		"withdrawal_require_approval": cfg.WithdrawalRequireApproval,
	})
}

// GetMyEarnings handles GET /creator/earnings.
func (h *Handler) GetMyEarnings(c *gin.Context) {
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

	earn, err := h.svc.GetOrCreateEarnings(c.Request.Context(), tenantID, uid)
	if err != nil {
		response.InternalError(c, "读取收益失败")
		return
	}
	cfg := LoadConfig(h.db)
	response.Success(c, gin.H{
		"earnings": earn,
		"config": gin.H{
			"exchange_rate":          cfg.ExchangeRate,
			"min_withdrawal":         cfg.MinWithdrawal,
			"withdrawal_fee_rate":    cfg.WithdrawalFeeRate,
			"withdrawal_require_ok":  cfg.WithdrawalRequireApproval,
			"withdraw_auto_threshold": cfg.WithdrawalAutoThreshold,
		},
	})
}

// ListMyEarningRecords handles GET /creator/earnings/records.
func (h *Handler) ListMyEarningRecords(c *gin.Context) {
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
	if perPage <= 0 || perPage > 100 {
		perPage = 20
	}
	if page <= 0 {
		page = 1
	}
	recType := c.Query("type")

	q := h.db.Model(&EarningRecord{}).Where("tenant_id = ?", tenantID)
	if recType != "" {
		q = q.Where("type = ?", recType)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		response.InternalError(c, "统计记录失败")
		return
	}
	var rows []EarningRecord
	if err := q.Order("id DESC").Offset((page - 1) * perPage).Limit(perPage).Find(&rows).Error; err != nil {
		response.InternalError(c, "读取记录失败")
		return
	}
	response.SuccessWithMeta(c, rows, &response.Meta{Page: page, PerPage: perPage, Total: total})
}

// AdminListWallets handles GET /admin/wallets.
func (h *Handler) AdminListWallets(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	perPage, _ := strconv.Atoi(c.DefaultQuery("per_page", "20"))
	if perPage <= 0 || perPage > 100 {
		perPage = 20
	}
	if page <= 0 {
		page = 1
	}
	search := c.Query("search")

	q := h.db.Table("user_wallets w").
		Joins("LEFT JOIN users u ON u.id = w.user_id").
		Select("w.*, u.username, u.email")
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("u.username LIKE ? OR u.email LIKE ?", like, like)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		response.InternalError(c, "统计钱包失败")
		return
	}
	var rows []struct {
		Wallet
		Username *string `json:"username"`
		Email    *string `json:"email"`
	}
	if err := q.Order("w.id DESC").Offset((page - 1) * perPage).Limit(perPage).Scan(&rows).Error; err != nil {
		response.InternalError(c, "读取钱包失败")
		return
	}
	response.SuccessWithMeta(c, rows, &response.Meta{Page: page, PerPage: perPage, Total: total})
}

// AdminGetWallet handles GET /admin/wallets/:user_id.
func (h *Handler) AdminGetWallet(c *gin.Context) {
	uid, err := strconv.ParseUint(c.Param("user_id"), 10, 64)
	if err != nil || uid == 0 {
		response.BadRequest(c, "无效的 user_id")
		return
	}
	w, err := h.svc.GetOrCreate(c.Request.Context(), uid)
	if err != nil {
		response.InternalError(c, "读取钱包失败")
		return
	}
	response.Success(c, w)
}

// AdminListWalletTransactions handles GET /admin/wallets/:user_id/transactions.
func (h *Handler) AdminListWalletTransactions(c *gin.Context) {
	uid, err := strconv.ParseUint(c.Param("user_id"), 10, 64)
	if err != nil || uid == 0 {
		response.BadRequest(c, "无效的 user_id")
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	perPage, _ := strconv.Atoi(c.DefaultQuery("per_page", "20"))
	txType := c.Query("type")

	rows, total, err := h.svc.ListTransactions(c.Request.Context(), uid, txType, page, perPage)
	if err != nil {
		response.InternalError(c, "读取流水失败")
		return
	}
	response.SuccessWithMeta(c, rows, &response.Meta{Page: page, PerPage: perPage, Total: total})
}

// AdminListCreatorEarnings handles GET /admin/creator-earnings.
func (h *Handler) AdminListCreatorEarnings(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	perPage, _ := strconv.Atoi(c.DefaultQuery("per_page", "20"))
	if perPage <= 0 || perPage > 100 {
		perPage = 20
	}
	if page <= 0 {
		page = 1
	}
	search := c.Query("search")

	q := h.db.Table("creator_earnings ce").
		Joins("JOIN tenants t ON t.id = ce.tenant_id AND t.deleted_at IS NULL").
		Joins("LEFT JOIN users u ON u.id = ce.creator_id").
		Select("ce.*, t.slug AS tenant_slug, t.name AS tenant_name, u.username AS creator_username")
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("t.slug LIKE ? OR t.name LIKE ? OR u.username LIKE ?", like, like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		response.InternalError(c, "统计收益失败")
		return
	}
	var rows []struct {
		CreatorEarnings
		TenantSlug      *string `json:"tenant_slug"`
		TenantName      *string `json:"tenant_name"`
		CreatorUsername *string `json:"creator_username"`
	}
	if err := q.Order("ce.total_earned_ling DESC").
		Offset((page - 1) * perPage).
		Limit(perPage).
		Scan(&rows).Error; err != nil {
		response.InternalError(c, "读取收益失败")
		return
	}
	response.SuccessWithMeta(c, rows, &response.Meta{Page: page, PerPage: perPage, Total: total})
}

// AdminListRechargeOrders handles GET /admin/recharge-orders.
func (h *Handler) AdminListRechargeOrders(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	perPage, _ := strconv.Atoi(c.DefaultQuery("per_page", "20"))
	if perPage <= 0 || perPage > 100 {
		perPage = 20
	}
	if page <= 0 {
		page = 1
	}
	status := c.Query("status")

	q := h.db.Model(&RechargeOrder{})
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		response.InternalError(c, "统计订单失败")
		return
	}
	var rows []RechargeOrder
	if err := q.Order("id DESC").Offset((page - 1) * perPage).Limit(perPage).Find(&rows).Error; err != nil {
		response.InternalError(c, "读取订单失败")
		return
	}
	response.SuccessWithMeta(c, rows, &response.Meta{Page: page, PerPage: perPage, Total: total})
}

// ─────────────────────────────────────────────────────────────────────────────
// Helpers
// ─────────────────────────────────────────────────────────────────────────────

// resolveTenantIDForCreator returns the tenant_id for a user who owns a tenant.
// Shared by creator-side earnings/withdrawal handlers.
func resolveTenantIDForCreator(db *gorm.DB, userID uint64) (uint64, error) {
	var tenantID uint64
	err := db.Raw(`SELECT id FROM tenants WHERE creator_id = ? AND deleted_at IS NULL LIMIT 1`, userID).
		Scan(&tenantID).Error
	if err != nil {
		return 0, err
	}
	if tenantID == 0 {
		return 0, gorm.ErrRecordNotFound
	}
	return tenantID, nil
}
