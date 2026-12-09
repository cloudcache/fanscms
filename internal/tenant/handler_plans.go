package tenant

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"cms/internal/payment"
	"cms/internal/plangate"
	"cms/internal/wallet"
	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// SetWalletService wires the wallet service for ling-based visitor subscriptions.
func (h *Handler) SetWalletService(svc *wallet.Service) {
	h.walletSvc = svc
}

// ═══════════════════════════ Admin: Creator Plans ═══════════════════════════

// AdminListCreatorPlans handles GET /admin/creator-plans
func (h *Handler) AdminListCreatorPlans(c *gin.Context) {
	var plans []plangate.CreatorPlan
	q := h.db.Order("sort_order ASC, id ASC")

	if status := c.Query("status"); status != "" {
		q = q.Where("status = ?", status)
	}

	if err := q.Find(&plans).Error; err != nil {
		response.InternalError(c, "查询创作者计划失败")
		return
	}
	response.Success(c, plans)
}

// AdminCreateCreatorPlan handles POST /admin/creator-plans
func (h *Handler) AdminCreateCreatorPlan(c *gin.Context) {
	var req plangate.CreateCreatorPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	featuresJSON, err := json.Marshal(req.Features)
	if err != nil {
		response.InternalError(c, "序列化功能配置失败")
		return
	}

	plan := plangate.CreatorPlan{
		Name:         req.Name,
		Slug:         req.Slug,
		Description:  req.Description,
		Price:        req.Price,
		Currency:     req.Currency,
		BillingCycle: req.BillingCycle,
		TrialDays:    req.TrialDays,
		Features:     string(featuresJSON),
		SortOrder:    req.SortOrder,
		IsDefault:    req.IsDefault,
		Highlight:    req.Highlight,
		Status:       "active",
	}
	if plan.Currency == "" {
		plan.Currency = "CNY"
	}

	// If this plan is marked as default, clear other defaults
	if req.IsDefault {
		h.db.Model(&plangate.CreatorPlan{}).Where("is_default = ?", true).Update("is_default", false)
	}

	if err := h.db.Create(&plan).Error; err != nil {
		if isDuplicateError(err) {
			response.BadRequest(c, "计划 slug 已存在")
			return
		}
		response.InternalError(c, "创建计划失败")
		return
	}
	response.Success(c, plan)
}

// AdminUpdateCreatorPlan handles PUT /admin/creator-plans/:id
func (h *Handler) AdminUpdateCreatorPlan(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.BadRequest(c, "无效的计划 ID")
		return
	}

	var plan plangate.CreatorPlan
	if err := h.db.First(&plan, id).Error; err != nil {
		response.NotFound(c, "计划不存在")
		return
	}

	var req plangate.UpdateCreatorPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	if req.Name != nil {
		plan.Name = *req.Name
	}
	if req.Description != nil {
		plan.Description = req.Description
	}
	if req.Price != nil {
		plan.Price = *req.Price
	}
	if req.Currency != nil {
		plan.Currency = *req.Currency
	}
	if req.BillingCycle != nil {
		plan.BillingCycle = *req.BillingCycle
	}
	if req.TrialDays != nil {
		plan.TrialDays = *req.TrialDays
	}
	if req.Features != nil {
		featuresJSON, err := json.Marshal(req.Features)
		if err != nil {
			response.InternalError(c, "序列化功能配置失败")
			return
		}
		plan.Features = string(featuresJSON)
	}
	if req.SortOrder != nil {
		plan.SortOrder = *req.SortOrder
	}
	if req.IsDefault != nil {
		if *req.IsDefault {
			h.db.Model(&plangate.CreatorPlan{}).Where("is_default = ? AND id != ?", true, plan.ID).Update("is_default", false)
		}
		plan.IsDefault = *req.IsDefault
	}
	if req.Highlight != nil {
		plan.Highlight = *req.Highlight
	}

	if err := h.db.Save(&plan).Error; err != nil {
		response.InternalError(c, "更新计划失败")
		return
	}
	response.Success(c, plan)
}

// AdminUpdateCreatorPlanStatus handles PUT /admin/creator-plans/:id/status
func (h *Handler) AdminUpdateCreatorPlanStatus(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.BadRequest(c, "无效的计划 ID")
		return
	}

	var req struct {
		Status string `json:"status" binding:"required,oneof=active inactive archived"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	result := h.db.Model(&plangate.CreatorPlan{}).Where("id = ?", id).Update("status", req.Status)
	if result.Error != nil {
		response.InternalError(c, "更新计划状态失败")
		return
	}
	if result.RowsAffected == 0 {
		response.NotFound(c, "计划不存在")
		return
	}
	response.Success(c, nil)
}

// AdminListPlanSubscribers handles GET /admin/creator-plans/:id/subscribers
func (h *Handler) AdminListPlanSubscribers(c *gin.Context) {
	planID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.BadRequest(c, "无效的计划 ID")
		return
	}

	page, perPage := parsePagination(c)

	var subs []plangate.CreatorPlanSubscription
	var total int64

	q := h.db.Where("plan_id = ?", planID)
	q.Model(&plangate.CreatorPlanSubscription{}).Count(&total)
	if err := q.Offset((page - 1) * perPage).Limit(perPage).
		Order("created_at DESC").Find(&subs).Error; err != nil {
		response.InternalError(c, "查询订阅者失败")
		return
	}

	c.JSON(http.StatusOK, response.Response{
		Code:    0,
		Message: "ok",
		Data:    subs,
		Meta:    &response.Meta{Total: total, Page: page, PerPage: perPage},
	})
}

// AdminAssignPlan handles POST /admin/tenants/:id/assign-plan
func (h *Handler) AdminAssignPlan(c *gin.Context) {
	tenantID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的站点 ID")
		return
	}

	var req plangate.AssignPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	// Verify plan exists and is active
	var plan plangate.CreatorPlan
	if err := h.db.First(&plan, req.PlanID).Error; err != nil {
		response.NotFound(c, "计划不存在")
		return
	}
	if plan.Status != "active" {
		response.BadRequest(c, "计划已停用，无法分配")
		return
	}

	// Verify tenant exists
	var t Tenant
	if err := h.db.First(&t, tenantID).Error; err != nil {
		response.NotFound(c, "站点不存在")
		return
	}

	now := time.Now()
	var expiresAt *time.Time
	if req.DurationDays != nil && *req.DurationDays > 0 {
		e := now.AddDate(0, 0, *req.DurationDays)
		expiresAt = &e
	}

	sub := plangate.CreatorPlanSubscription{
		TenantID:  tenantID,
		PlanID:    req.PlanID,
		Status:    "active",
		StartedAt: now,
		ExpiresAt: expiresAt,
	}
	// One active subscription per tenant: cancel any existing active grant, create
	// the new one, and sync the tenant plan + expiry — all atomically (report 12 §P1).
	err = h.db.Transaction(func(tx *gorm.DB) error {
		if e := tx.Model(&plangate.CreatorPlanSubscription{}).
			Where("tenant_id = ? AND status IN ('active','trialing','grace_period','past_due')", tenantID).
			Updates(map[string]interface{}{"status": "canceled", "canceled_at": now}).Error; e != nil {
			return e
		}
		if e := tx.Create(&sub).Error; e != nil {
			return e
		}
		return tx.Model(&Tenant{}).Where("id = ?", tenantID).Updates(map[string]interface{}{
			"plan":            plan.Slug,
			"plan_id":         req.PlanID,
			"plan_expires_at": expiresAt, // nil → permanent grant
		}).Error
	})
	if err != nil {
		response.InternalError(c, "分配计划失败")
		return
	}

	response.Success(c, gin.H{
		"subscription": sub,
		"plan":         plan,
	})
}

// ═══════════════════════════ Creator: Plan Info ═══════════════════════════

// CreatorGetPlan handles GET /creator/plan
func (h *Handler) CreatorGetPlan(c *gin.Context) {
	t, ok := h.getTenant(c)
	if !ok {
		return
	}

	plan, err := h.gate.GetTenantPlan(c.Request.Context(), t.ID)
	if err != nil {
		response.InternalError(c, "查询计划失败")
		return
	}

	features, _ := plangate.ParseFeatures(plan.Features)
	usage, _ := h.gate.GetUsageSummary(c.Request.Context(), t.ID)

	// Get subscription info
	var sub plangate.CreatorPlanSubscription
	subFound := h.db.Where("tenant_id = ? AND status IN ('active','trialing')", t.ID).
		Order("created_at DESC").First(&sub).Error == nil

	result := gin.H{
		"plan":     plan,
		"features": features,
		"usage":    usage,
	}
	if subFound {
		result["subscription"] = sub
	}

	response.Success(c, result)
}

// CreatorUpgradePlan handles POST /creator/plan/upgrade.
func (h *Handler) CreatorUpgradePlan(c *gin.Context) {
	t, ok := h.getTenant(c)
	if !ok {
		return
	}

	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	var req struct {
		PlanID    uint   `json:"plan_id" binding:"required"`
		ReturnURL string `json:"return_url"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	var plan plangate.CreatorPlan
	if err := h.db.Where("id = ? AND status = ?", req.PlanID, "active").First(&plan).Error; err != nil {
		response.NotFound(c, "计划不存在或已停用")
		return
	}

	currentPlan, err := h.gate.GetTenantPlan(c.Request.Context(), t.ID)
	if err != nil || currentPlan == nil {
		// Do not silently skip the guards below on a lookup failure.
		response.InternalError(c, "无法获取当前套餐，请稍后重试")
		return
	}
	if currentPlan.ID == plan.ID {
		response.BadRequest(c, "当前已经是该套餐")
		return
	}
	// Direction guard: there is no proration/credit system yet. A paid plan change
	// charges the full new-plan price and overwrites plan_expires_at, so moving to a
	// same-or-cheaper plan (including switching to a free plan) would forfeit remaining
	// paid time for full price. Until proration exists, only permit upgrades to a
	// strictly higher-priced plan; downgrades must go through a dedicated flow.
	if plan.Price <= currentPlan.Price {
		response.BadRequest(c, "暂不支持降级或平移套餐（仅支持升级到更高价位的套餐）")
		return
	}

	now := time.Now()
	if plan.Price == 0 {
		sub := plangate.CreatorPlanSubscription{
			TenantID:  t.ID,
			PlanID:    plan.ID,
			Status:    "active",
			StartedAt: now,
		}
		if err := h.db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Model(&plangate.CreatorPlanSubscription{}).
				Where("tenant_id = ? AND status IN ('active','trialing')", t.ID).
				Updates(map[string]interface{}{
					"status":      "cancelled",
					"canceled_at": now,
				}).Error; err != nil {
				return err
			}
			if err := tx.Create(&sub).Error; err != nil {
				return err
			}
			return tx.Model(&Tenant{}).
				Where("id = ? AND deleted_at IS NULL", t.ID).
				Updates(map[string]interface{}{
					"plan":            plan.Slug,
					"plan_id":         plan.ID,
					"plan_expires_at": nil,
				}).Error
		}); err != nil {
			response.InternalError(c, "升级套餐失败")
			return
		}

		response.Success(c, gin.H{
			"subscription": sub,
			"plan":         plan,
			"message":      "套餐已升级",
		})
		return
	}

	channel, gw, err := h.resolvePlatformCheckoutGateway()
	if err != nil {
		response.BadRequest(c, "平台支付网关未配置")
		return
	}

	orderNo := fmt.Sprintf("CPS-%s", strings.ReplaceAll(time.Now().Format("20060102150405.000"), ".", ""))
	extraJSON, _ := json.Marshal(map[string]interface{}{
		"source":    "creator_plan",
		"plan_id":   plan.ID,
		"tenant_id": t.ID,
		"plan_name": plan.Name,
	})
	extraStr := string(extraJSON)

	if err := h.db.Exec(
		`INSERT INTO orders (order_no, user_id, product_id, tenant_id, amount, currency, status, payment_channel, source, extra, created_at, updated_at)
		 VALUES (?, ?, 0, ?, ?, ?, 'pending', ?, 'platform', ?, NOW(), NOW())`,
		orderNo, userID, t.ID, plan.Price, plan.Currency, channel, extraStr,
	).Error; err != nil {
		response.InternalError(c, "创建订单失败")
		return
	}

	successURL := creatorPlanReturnURL(c, orderNo, req.ReturnURL)
	checkout, checkoutErr := gw.CreateCheckoutSession(&payment.CheckoutParams{
		OrderNo:       orderNo,
		Amount:        plan.Price,
		Currency:      plan.Currency,
		ProductName:   plan.Name,
		SuccessURL:    successURL,
		CancelURL:     successURL,
		CustomerEmail: "",
		Metadata: map[string]string{
			"source":    "creator_plan",
			"tenant_id": fmt.Sprintf("%d", t.ID),
			"plan_id":   fmt.Sprintf("%d", plan.ID),
		},
	})
	if checkoutErr != nil || checkout == nil {
		response.InternalError(c, "创建支付会话失败")
		return
	}

	if checkout.ProviderRef != "" {
		var extra map[string]interface{}
		if err := json.Unmarshal([]byte(extraStr), &extra); err == nil {
			extra["provider_ref"] = checkout.ProviderRef
			if raw, mErr := json.Marshal(extra); mErr == nil {
				h.db.Exec(`UPDATE orders SET extra = ? WHERE order_no = ?`, string(raw), orderNo)
			}
		}
	}

	response.Success(c, gin.H{
		"order_no":        orderNo,
		"amount":          plan.Price,
		"currency":        plan.Currency,
		"plan":            plan,
		"message":         "订单已创建，请完成支付",
		"checkout_url":    checkout.RedirectURL,
		"payment_channel": channel,
	})
}

func (h *Handler) resolvePlatformCheckoutGateway() (string, payment.Gateway, error) {
	if h.paymentReg == nil {
		return "", nil, fmt.Errorf("payment registry not configured")
	}
	return h.paymentReg.DefaultPlatformGateway()
}

func creatorPlanReturnURL(c *gin.Context, orderNo, rawReturnURL string) string {
	target := strings.TrimSpace(rawReturnURL)
	if target == "" {
		target = "/creator/settings/billing"
	}

	u, err := url.Parse(target)
	if err != nil || (!u.IsAbs() && !strings.HasPrefix(target, "/")) {
		u, _ = url.Parse("/creator/settings/billing")
	}
	if u == nil {
		u, _ = url.Parse("/creator/settings/billing")
	}

	if !u.IsAbs() {
		scheme := "http"
		if c.Request.TLS != nil {
			scheme = "https"
		}
		if forwarded := strings.TrimSpace(c.GetHeader("X-Forwarded-Proto")); forwarded != "" {
			scheme = forwarded
		}
		u.Scheme = scheme
		u.Host = c.Request.Host
	}

	q := u.Query()
	q.Set("order_no", orderNo)
	u.RawQuery = q.Encode()
	return u.String()
}

// ═══════════════════════════ Creator: Visitor Plans ═══════════════════════════

// CreatorListVisitorPlans handles GET /creator/visitor-plans
func (h *Handler) CreatorListVisitorPlans(c *gin.Context) {
	t, ok := h.getTenant(c)
	if !ok {
		return
	}

	var plans []plangate.VisitorPlan
	if err := h.db.Where("tenant_id = ?", t.ID).
		Order("sort_order ASC, id ASC").Find(&plans).Error; err != nil {
		response.InternalError(c, "查询访客计划失败")
		return
	}
	response.Success(c, plans)
}

// CreatorCreateVisitorPlan handles POST /creator/visitor-plans
func (h *Handler) CreatorCreateVisitorPlan(c *gin.Context) {
	t, ok := h.getTenant(c)
	if !ok {
		return
	}

	// Plan gate: check visitor_plans quota (fail closed).
	result, gerr := h.gate.CheckQuota(c.Request.Context(), t.ID, "visitor_plans")
	if gerr != nil || result == nil {
		response.InternalError(c, "读取套餐配额失败")
		return
	}
	if !result.Allowed {
		gateError(c, result)
		return
	}

	var req plangate.CreateVisitorPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	vp := plangate.VisitorPlan{
		TenantID:     t.ID,
		Name:         req.Name,
		Slug:         req.Slug,
		Description:  req.Description,
		Price:        req.Price,
		Currency:     req.Currency,
		BillingCycle: req.BillingCycle,
		TrialDays:    req.TrialDays,
		AccessScope:  req.AccessScope,
		AccessFilter: req.AccessFilter,
		TierLevel:    req.TierLevel,
		SortOrder:    req.SortOrder,
		Highlight:    req.Highlight,
		Status:       "active",
	}
	if vp.Currency == "" {
		vp.Currency = "CNY"
	}

	if err := h.db.Create(&vp).Error; err != nil {
		if isDuplicateError(err) {
			response.BadRequest(c, "访客计划 slug 已存在")
			return
		}
		response.InternalError(c, "创建访客计划失败")
		return
	}
	response.Success(c, vp)
}

// CreatorUpdateVisitorPlan handles PUT /creator/visitor-plans/:id
func (h *Handler) CreatorUpdateVisitorPlan(c *gin.Context) {
	t, ok := h.getTenant(c)
	if !ok {
		return
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.BadRequest(c, "无效的计划 ID")
		return
	}

	var vp plangate.VisitorPlan
	if err := h.db.Where("id = ? AND tenant_id = ?", id, t.ID).First(&vp).Error; err != nil {
		response.NotFound(c, "访客计划不存在")
		return
	}

	var req plangate.UpdateVisitorPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	if req.Name != nil {
		vp.Name = *req.Name
	}
	if req.Description != nil {
		vp.Description = req.Description
	}
	if req.Price != nil {
		vp.Price = *req.Price
	}
	if req.Currency != nil {
		vp.Currency = *req.Currency
	}
	if req.BillingCycle != nil {
		vp.BillingCycle = *req.BillingCycle
	}
	if req.TrialDays != nil {
		vp.TrialDays = *req.TrialDays
	}
	if req.AccessScope != nil {
		vp.AccessScope = *req.AccessScope
	}
	if req.AccessFilter != nil {
		vp.AccessFilter = req.AccessFilter
	}
	if req.TierLevel != nil {
		vp.TierLevel = *req.TierLevel
	}
	if req.SortOrder != nil {
		vp.SortOrder = *req.SortOrder
	}
	if req.Highlight != nil {
		vp.Highlight = *req.Highlight
	}

	if err := h.db.Save(&vp).Error; err != nil {
		response.InternalError(c, "更新访客计划失败")
		return
	}
	response.Success(c, vp)
}

// CreatorUpdateVisitorPlanStatus handles PUT /creator/visitor-plans/:id/status
func (h *Handler) CreatorUpdateVisitorPlanStatus(c *gin.Context) {
	t, ok := h.getTenant(c)
	if !ok {
		return
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.BadRequest(c, "无效的计划 ID")
		return
	}

	var req struct {
		Status string `json:"status" binding:"required,oneof=active inactive archived"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	result := h.db.Model(&plangate.VisitorPlan{}).
		Where("id = ? AND tenant_id = ?", id, t.ID).
		Update("status", req.Status)
	if result.Error != nil {
		response.InternalError(c, "更新计划状态失败")
		return
	}
	if result.RowsAffected == 0 {
		response.NotFound(c, "访客计划不存在")
		return
	}
	response.Success(c, nil)
}

// CreatorDeleteVisitorPlan handles DELETE /creator/visitor-plans/:id
func (h *Handler) CreatorDeleteVisitorPlan(c *gin.Context) {
	t, ok := h.getTenant(c)
	if !ok {
		return
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.BadRequest(c, "无效的计划 ID")
		return
	}

	// Check for active subscribers
	var activeCount int64
	h.db.Model(&plangate.VisitorSubscription{}).
		Where("plan_id = ? AND tenant_id = ? AND status IN ('active','trialing','grace_period','past_due')", id, t.ID).
		Count(&activeCount)
	if activeCount > 0 {
		response.BadRequest(c, "该计划仍有活跃订阅者，无法删除")
		return
	}

	result := h.db.Where("id = ? AND tenant_id = ?", id, t.ID).Delete(&plangate.VisitorPlan{})
	if result.Error != nil {
		response.InternalError(c, "删除访客计划失败")
		return
	}
	if result.RowsAffected == 0 {
		response.NotFound(c, "访客计划不存在")
		return
	}
	response.Success(c, nil)
}

// ═══════════════════════════ Public: Plans ═══════════════════════════

// PublicListCreatorPlans handles GET /creator-plans (public pricing page)
func (h *Handler) PublicListCreatorPlans(c *gin.Context) {
	var plans []plangate.CreatorPlan
	if err := h.db.Where("status = ?", "active").
		Order("sort_order ASC, id ASC").Find(&plans).Error; err != nil {
		response.InternalError(c, "查询计划失败")
		return
	}
	response.Success(c, plans)
}

// AdminListTenantVisitorPlans handles GET /admin/tenants/:id/visitor-plans
// Returns all active visitor plans for a specific tenant (used by editor paid-content tags).
func (h *Handler) AdminListTenantVisitorPlans(c *gin.Context) {
	tenantID := c.Param("id")
	var plans []plangate.VisitorPlan
	if err := h.db.Where("tenant_id = ? AND status = ?", tenantID, "active").
		Order("sort_order ASC, id ASC").Find(&plans).Error; err != nil {
		response.InternalError(c, "查询访客计划失败")
		return
	}
	response.Success(c, plans)
}

// PublicListVisitorPlans handles GET /site/:slug/plans
func (h *Handler) PublicListVisitorPlans(c *gin.Context) {
	t := h.resolveTenant(c)
	if t == nil {
		response.NotFound(c, "站点不存在")
		return
	}

	var plans []plangate.VisitorPlan
	if err := h.db.Where("tenant_id = ? AND status = ?", t.ID, "active").
		Order("sort_order ASC, id ASC").Find(&plans).Error; err != nil {
		response.InternalError(c, "查询访客计划失败")
		return
	}
	response.Success(c, plans)
}

// ═══════════════════════════ Visitor: Subscriptions ═══════════════════════════

func (h *Handler) visitorPlanName(planID uint) string {
	if planID == 0 {
		return ""
	}
	var name string
	h.db.Table("visitor_plans").Select("name").Where("id = ?", planID).Scan(&name)
	return name
}

// VisitorSubscribe handles POST /site/:slug/subscribe
// Creates a visitor subscription (free plans activate immediately; paid plans create order).
func (h *Handler) VisitorSubscribe(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "请先登录")
		return
	}

	slug := c.Param("slug")
	var t Tenant
	if err := h.db.Where("slug = ? AND deleted_at IS NULL", slug).First(&t).Error; err != nil {
		response.NotFound(c, "站点不存在")
		return
	}

	if t.Status == "suspended" || t.Status == "closed" {
		response.BadRequest(c, "该站点已暂停服务")
		return
	}

	var req struct {
		PlanID   uint   `json:"plan_id" binding:"required"`
		ReturnTo string `json:"return_to"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	// Verify plan exists, belongs to this tenant, and is active
	var vp plangate.VisitorPlan
	if err := h.db.Where("id = ? AND tenant_id = ? AND status = ?", req.PlanID, t.ID, "active").First(&vp).Error; err != nil {
		response.NotFound(c, "订阅计划不存在或已停用")
		return
	}

	// Check if user already has active subscription for this tenant
	var existingCount int64
	h.db.Model(&plangate.VisitorSubscription{}).
		Where("user_id = ? AND tenant_id = ? AND status IN ('active','trialing','grace_period','past_due')", userID, t.ID).
		Count(&existingCount)
	if existingCount > 0 {
		response.BadRequest(c, "你已订阅该站点，如需更换计划请先取消当前订阅")
		return
	}

	now := time.Now()

	// Free plans activate immediately
	if vp.Price == 0 || vp.BillingCycle == "free" {
		sub := plangate.VisitorSubscription{
			TenantID:  t.ID,
			UserID:    userID,
			PlanID:    vp.ID,
			Status:    "active",
			StartedAt: now,
			Source:    "free",
		}
		if err := h.db.Create(&sub).Error; err != nil {
			response.InternalError(c, "创建订阅失败")
			return
		}
		if h.memberNotifier != nil {
			h.memberNotifier.SubscriptionActivated(c.Request.Context(), userID, t.ID, vp.Name, nil)
		}
		if h.memberEvents != nil {
			h.memberEvents.Emit(t.ID, "member.subscribed", map[string]interface{}{"user_id": userID, "plan_id": vp.ID})
		}
		response.Success(c, gin.H{
			"subscription": sub,
			"message":      "订阅成功",
		})
		return
	}

	// Free trial: grant one trial per member per site (no charge), access until
	// trial_ends_at; the scheduler expires leftover trials.
	if vp.TrialDays > 0 {
		// Only first-time members (no prior subscription history on this site)
		// qualify for a trial.
		var usedTrials int64
		h.db.Model(&plangate.VisitorSubscription{}).
			Where("tenant_id = ? AND user_id = ?", t.ID, userID).
			Count(&usedTrials)
		if usedTrials == 0 {
			trialEnd := now.AddDate(0, 0, int(vp.TrialDays))
			sub := plangate.VisitorSubscription{
				TenantID:    t.ID,
				UserID:      userID,
				PlanID:      vp.ID,
				Status:      "trialing",
				StartedAt:   now,
				TrialEndsAt: &trialEnd,
				ExpiresAt:   &trialEnd,
				Source:      "trial",
			}
			if err := h.db.Create(&sub).Error; err != nil {
				response.InternalError(c, "创建试用订阅失败")
				return
			}
			if h.memberNotifier != nil {
				h.memberNotifier.TrialStarted(c.Request.Context(), userID, t.ID, vp.Name, &trialEnd)
			}
			if h.memberEvents != nil {
				h.memberEvents.Emit(t.ID, "member.trial_started", map[string]interface{}{"user_id": userID, "plan_id": vp.ID, "trial_ends_at": trialEnd})
			}
			response.Success(c, gin.H{
				"subscription": sub,
				"trial":        true,
				"message":      "已开始免费试用",
			})
			return
		}
	}

	// ── Ling payment path ─────────────────────────────────────────────────────
	// Attempt ling deduction when: walletSvc is set, global flag is on,
	// and this tenant has NOT opted out.
	if wsvc, ok := h.walletSvc.(*wallet.Service); ok {
		cfg := wallet.LoadConfig(h.db)
		if cfg.VisitorPayWithLing && !wallet.IsLingDisabledForTenant(h.db, t.ID) {
			lingCost := cfg.FiatToLing(vp.Price)
			if lingCost < 1 {
				lingCost = 1
			}
			feeRate := wallet.ResolveCreatorFeeRate(h.db, t.ID, cfg.CreatorFeeRate)

			// Insert visitor_subscription in pending state (gives us RefID for idempotency).
			pendingSub := plangate.VisitorSubscription{
				TenantID:  t.ID,
				UserID:    userID,
				PlanID:    vp.ID,
				Status:    "pending_payment",
				StartedAt: now,
				Source:    "ling",
			}
			if err := h.db.Create(&pendingSub).Error; err != nil {
				response.InternalError(c, "创建订阅记录失败")
				return
			}

			_, spendErr := wsvc.SpendForCreator(c.Request.Context(), wallet.SpendForCreatorInput{
				PayerUserID: userID,
				TenantID:    t.ID,
				CreatorID:   t.CreatorID,
				Gross:       lingCost,
				FeeRate:     feeRate,
				RefType:     wallet.RefTypeVisitorSubscription,
				RefID:       pendingSub.ID,
			})
			if spendErr != nil {
				// Roll back the pending subscription on payment failure.
				h.db.Delete(&pendingSub)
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

			// Calculate expiry (mirrors activateVisitorSubscription logic).
			var expiresAt *time.Time
			switch vp.BillingCycle {
			case "monthly":
				t2 := now.AddDate(0, 1, 0)
				expiresAt = &t2
			case "quarterly":
				t2 := now.AddDate(0, 3, 0)
				expiresAt = &t2
			case "yearly":
				t2 := now.AddDate(1, 0, 0)
				expiresAt = &t2
			}

			h.db.Model(&pendingSub).Updates(map[string]interface{}{
				"status":     "active",
				"expires_at": expiresAt,
			})

			if h.memberNotifier != nil {
				h.memberNotifier.SubscriptionActivated(c.Request.Context(), userID, t.ID, vp.Name, expiresAt)
			}
			if h.memberEvents != nil {
				h.memberEvents.Emit(t.ID, "member.subscribed", map[string]interface{}{"user_id": userID, "plan_id": vp.ID})
			}
			response.Success(c, gin.H{
				"subscription": pendingSub,
				"ling_amount":  lingCost,
				"message":      "订阅成功（灵扣款）",
			})
			return
		}
	}

	// ── Gateway payment path (fallback / ling disabled) ────────────────────────
	orderNo := fmt.Sprintf("VSO-%s", strings.ReplaceAll(time.Now().Format("20060102150405.000"), ".", ""))

	// Pick the checkout gateway by permission: the creator's own gateway if their plan
	// grants custom_payment and they've configured one (scope=creator → they're paid
	// directly, no Ling earnings credit), otherwise the platform gateway (scope=platform →
	// platform holds funds, earnings credited). The scope is recorded on the order so the
	// webhook credits earnings and verifies the signature against the correct gateway.
	if h.paymentReg == nil {
		response.BadRequest(c, "支付网关未配置")
		return
	}
	allowCustom := false
	if res, err := h.gate.CanUseFeature(c.Request.Context(), t.ID, "custom_payment"); err == nil && res != nil && res.Allowed {
		allowCustom = true
	}
	channel, gw, scope, gwErr := h.paymentReg.ResolveSalesGateway(t.ID, allowCustom)
	if gwErr != nil || gw == nil {
		response.BadRequest(c, "支付网关未配置")
		return
	}

	// Stripe supports true recurring subscriptions; other gateways fall back to a
	// fixed-term one-time checkout.
	subscriptionMode := strings.EqualFold(channel, "stripe") && isRecurringBillingCycle(vp.BillingCycle)
	interval, intervalCount := billingInterval(vp.BillingCycle)
	customerEmail := ""
	h.db.Table("users").Select("email").Where("id = ?", userID).Scan(&customerEmail)

	extraMap := map[string]interface{}{
		"source":        "visitor_plan",
		"plan_id":       vp.ID,
		"tenant_id":     t.ID,
		"plan_name":     vp.Name,
		"gateway_scope": scope,
	}
	if subscriptionMode {
		extraMap["billing_mode"] = "subscription"
		extraMap["billing_interval"] = interval
		extraMap["billing_interval_count"] = intervalCount
	}
	extraJSON, _ := json.Marshal(extraMap)
	extraStr := string(extraJSON)

	// Insert order via raw SQL to match existing orders table.
	h.db.Exec(
		`INSERT INTO orders (order_no, user_id, product_id, tenant_id, amount, currency, status, payment_channel, source, extra, created_at, updated_at)
		 VALUES (?, ?, 0, ?, ?, ?, 'pending', ?, 'creator', ?, NOW(), NOW())`,
		orderNo, userID, t.ID, vp.Price, vp.Currency, channel, extraStr,
	)

	successURL := visitorSubscribeReturnURL(c, orderNo, req.ReturnTo)
	checkoutParams := &payment.CheckoutParams{
		OrderNo:       orderNo,
		Amount:        vp.Price,
		Currency:      vp.Currency,
		ProductName:   vp.Name,
		SuccessURL:    successURL,
		CancelURL:     successURL,
		CustomerEmail: customerEmail,
		Metadata: map[string]string{
			"source":    "visitor_plan",
			"tenant_id": fmt.Sprintf("%d", t.ID),
			"plan_id":   fmt.Sprintf("%d", vp.ID),
		},
	}
	if subscriptionMode {
		checkoutParams.Mode = "subscription"
		checkoutParams.Interval = interval
		checkoutParams.IntervalCount = intervalCount
		checkoutParams.Metadata["billing_mode"] = "subscription"
	}
	checkout, checkoutErr := gw.CreateCheckoutSession(checkoutParams)
	if checkoutErr != nil || checkout == nil {
		response.InternalError(c, "创建支付会话失败")
		return
	}
	if checkout.ProviderRef != "" {
		var extra map[string]interface{}
		if err := json.Unmarshal([]byte(extraStr), &extra); err == nil {
			extra["provider_ref"] = checkout.ProviderRef
			if raw, mErr := json.Marshal(extra); mErr == nil {
				extraStr = string(raw)
				h.db.Exec(`UPDATE orders SET extra = ? WHERE order_no = ?`, extraStr, orderNo)
			}
		}
	}
	response.Success(c, gin.H{
		"order_no":        orderNo,
		"amount":          vp.Price,
		"currency":        vp.Currency,
		"plan":            vp,
		"message":         "订单已创建，请完成支付",
		"checkout_url":    checkout.RedirectURL,
		"payment_channel": channel,
	})
}

func isRecurringBillingCycle(cycle string) bool {
	switch strings.ToLower(strings.TrimSpace(cycle)) {
	case "monthly", "quarterly", "yearly":
		return true
	}
	return false
}

func billingInterval(cycle string) (string, int64) {
	switch strings.ToLower(strings.TrimSpace(cycle)) {
	case "quarterly":
		return "month", 3
	case "yearly":
		return "year", 1
	default:
		return "month", 1
	}
}

func visitorSubscribeReturnURL(c *gin.Context, orderNo, rawReturnTo string) string {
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
		Path:   "/_cms/subscribe",
	}
	q := u.Query()
	q.Set("order_no", orderNo)
	if strings.TrimSpace(rawReturnTo) != "" {
		q.Set("return_to", rawReturnTo)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// VisitorMySubscriptions handles GET /my-subscriptions
func (h *Handler) VisitorMySubscriptions(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "请先登录")
		return
	}

	var subs []plangate.VisitorSubscription
	if err := h.db.Where("user_id = ?", userID).
		Preload("Plan").
		Order("created_at DESC").Find(&subs).Error; err != nil {
		response.InternalError(c, "查询订阅失败")
		return
	}

	type orderSummary struct {
		ID             uint64     `json:"id"`
		OrderNo        string     `json:"order_no"`
		Status         string     `json:"status"`
		PaymentChannel *string    `json:"payment_channel,omitempty"`
		Amount         int64      `json:"amount"`
		Currency       string     `json:"currency"`
		PaidAt         *time.Time `json:"paid_at,omitempty"`
		CreatedAt      time.Time  `json:"created_at"`
		UpdatedAt      time.Time  `json:"updated_at"`
	}
	orderByID := map[uint64]orderSummary{}
	orderIDs := make([]uint64, 0, len(subs))
	for _, sub := range subs {
		if sub.OrderID != nil && *sub.OrderID > 0 {
			orderIDs = append(orderIDs, *sub.OrderID)
		}
	}
	if len(orderIDs) > 0 {
		var rows []orderSummary
		if err := h.db.Table("orders").
			Select("id", "order_no", "status", "payment_channel", "amount", "currency", "paid_at", "created_at", "updated_at").
			Where("id IN ?", orderIDs).
			Find(&rows).Error; err == nil {
			for _, row := range rows {
				orderByID[row.ID] = row
			}
		}
	}

	type subscriptionResponse struct {
		plangate.VisitorSubscription
		Order *orderSummary `json:"order,omitempty"`
	}
	resp := make([]subscriptionResponse, 0, len(subs))
	for _, sub := range subs {
		item := subscriptionResponse{VisitorSubscription: sub}
		if sub.OrderID != nil {
			if order, ok := orderByID[*sub.OrderID]; ok {
				orderCopy := order
				item.Order = &orderCopy
			}
		}
		resp = append(resp, item)
	}

	response.Success(c, resp)
}

// gatewaySubscriptionManager resolves the provider subscription manager for a local
// visitor subscription (Stripe recurring). Returns false when not a gateway sub.
func (h *Handler) gatewaySubscriptionManager(subID, tenantID uint64) (payment.SubscriptionManager, string, bool) {
	if h.paymentReg == nil {
		return nil, "", false
	}
	var row struct {
		Provider       string `gorm:"column:provider"`
		SubscriptionID string `gorm:"column:subscription_id"`
		GatewayScope   string `gorm:"column:gateway_scope"`
	}
	h.db.Raw(`SELECT provider, subscription_id, gateway_scope FROM gateway_subscriptions
		WHERE visitor_subscription_id = ? LIMIT 1`, subID).Scan(&row)
	if strings.TrimSpace(row.SubscriptionID) == "" {
		return nil, "", false
	}
	var gw payment.Gateway
	var err error
	if row.GatewayScope == "creator" {
		gw, err = h.paymentReg.GetCreatorGateway(tenantID, row.Provider)
	} else {
		gw, err = h.paymentReg.GetPlatformGateway(row.Provider)
	}
	if err != nil || gw == nil {
		return nil, "", false
	}
	mgr, ok := gw.(payment.SubscriptionManager)
	return mgr, row.SubscriptionID, ok
}

// VisitorCancelSubscription handles POST /my-subscriptions/:id/cancel
func (h *Handler) VisitorCancelSubscription(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "请先登录")
		return
	}

	subID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的订阅 ID")
		return
	}

	var sub plangate.VisitorSubscription
	if err := h.db.Where("id = ? AND user_id = ?", subID, userID).First(&sub).Error; err != nil {
		response.NotFound(c, "订阅不存在")
		return
	}

	if sub.Status != "active" && sub.Status != "trialing" && sub.Status != "grace_period" && sub.Status != "past_due" {
		response.BadRequest(c, "当前订阅状态无法取消")
		return
	}

	now := time.Now()
	// Ghost-like cancellation: keep access until the paid period ends. Only when
	// there is no remaining paid time (free/lifetime or already elapsed) cancel
	// immediately.
	if sub.ExpiresAt == nil || !sub.ExpiresAt.After(now) {
		h.db.Model(&sub).Updates(map[string]interface{}{
			"status":               "canceled",
			"cancel_at_period_end": false,
			"canceled_at":          now,
		})
		if h.memberNotifier != nil {
			h.memberNotifier.SubscriptionCanceled(c.Request.Context(), userID, sub.TenantID, h.visitorPlanName(sub.PlanID), nil)
		}
		if h.memberEvents != nil {
			h.memberEvents.Emit(sub.TenantID, "member.canceled", map[string]interface{}{"user_id": userID})
		}
		response.Success(c, gin.H{"message": "订阅已取消"})
		return
	}

	if mgr, providerSubID, ok := h.gatewaySubscriptionManager(sub.ID, sub.TenantID); ok {
		if err := mgr.SetSubscriptionCancelAtPeriodEnd(providerSubID, true); err != nil {
			response.InternalError(c, "更新支付订阅失败: "+err.Error())
			return
		}
	}

	h.db.Model(&sub).Updates(map[string]interface{}{
		"cancel_at_period_end": true,
	})
	if h.memberNotifier != nil {
		h.memberNotifier.SubscriptionCanceled(c.Request.Context(), userID, sub.TenantID, h.visitorPlanName(sub.PlanID), sub.ExpiresAt)
	}
	if h.memberEvents != nil {
		h.memberEvents.Emit(sub.TenantID, "member.canceled", map[string]interface{}{"user_id": userID, "access_until": sub.ExpiresAt})
	}
	response.Success(c, gin.H{
		"message":              "已设置在当前周期结束后取消，到期前仍可正常访问",
		"cancel_at_period_end": true,
		"expires_at":           sub.ExpiresAt,
	})
}

// VisitorResumeSubscription reverses a pending period-end cancellation.
func (h *Handler) VisitorResumeSubscription(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "请先登录")
		return
	}
	subID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的订阅 ID")
		return
	}
	var sub plangate.VisitorSubscription
	if err := h.db.Where("id = ? AND user_id = ?", subID, userID).First(&sub).Error; err != nil {
		response.NotFound(c, "订阅不存在")
		return
	}
	if !sub.CancelAtPeriodEnd {
		response.BadRequest(c, "该订阅未设置到期取消")
		return
	}
	if sub.Status != "active" && sub.Status != "trialing" && sub.Status != "grace_period" && sub.Status != "past_due" {
		response.BadRequest(c, "当前订阅状态无法恢复")
		return
	}
	if sub.ExpiresAt != nil && !sub.ExpiresAt.After(time.Now()) {
		response.BadRequest(c, "订阅已到期，请重新订阅")
		return
	}
	if mgr, providerSubID, ok := h.gatewaySubscriptionManager(sub.ID, sub.TenantID); ok {
		if err := mgr.SetSubscriptionCancelAtPeriodEnd(providerSubID, false); err != nil {
			response.InternalError(c, "更新支付订阅失败: "+err.Error())
			return
		}
	}

	h.db.Model(&sub).Update("cancel_at_period_end", false)
	if h.memberNotifier != nil {
		h.memberNotifier.SubscriptionResumed(c.Request.Context(), userID, sub.TenantID, h.visitorPlanName(sub.PlanID), sub.ExpiresAt)
	}
	if h.memberEvents != nil {
		h.memberEvents.Emit(sub.TenantID, "member.resumed", map[string]interface{}{"user_id": userID})
	}
	response.Success(c, gin.H{"message": "已恢复订阅自动续期（到期前有效）", "cancel_at_period_end": false})
}

// VisitorSetAutoRenew toggles opt-in automatic renewal (Ling) for a subscription.
func (h *Handler) VisitorSetAutoRenew(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "请先登录")
		return
	}
	subID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的订阅 ID")
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效")
		return
	}
	var sub plangate.VisitorSubscription
	if err := h.db.Where("id = ? AND user_id = ?", subID, userID).First(&sub).Error; err != nil {
		response.NotFound(c, "订阅不存在")
		return
	}
	if sub.Status != "active" && sub.Status != "trialing" && sub.Status != "grace_period" && sub.Status != "past_due" {
		response.BadRequest(c, "当前订阅状态无法修改自动续费")
		return
	}
	var gatewaySubs int64
	h.db.Table("gateway_subscriptions").Where("visitor_subscription_id = ?", sub.ID).Count(&gatewaySubs)
	if gatewaySubs > 0 {
		response.BadRequest(c, "该订阅通过支付网关自动续费，请在账单门户中管理")
		return
	}
	if req.Enabled {
		cfg := wallet.LoadConfig(h.db)
		if !cfg.VisitorPayWithLing || wallet.IsLingDisabledForTenant(h.db, sub.TenantID) {
			response.BadRequest(c, "该站点未开通灵自动续费")
			return
		}
	}
	updates := map[string]interface{}{"auto_renew": req.Enabled}
	// Enabling auto-renew cancels a pending period-end cancellation.
	if req.Enabled {
		updates["cancel_at_period_end"] = false
	}
	if err := h.db.Model(&sub).Updates(updates).Error; err != nil {
		response.InternalError(c, "更新自动续费失败")
		return
	}
	response.Success(c, gin.H{"auto_renew": req.Enabled})
}

// VisitorBillingPortal opens the gateway's hosted billing portal (invoices,
// payment method update, cancellation) for a member who paid online.
func (h *Handler) VisitorBillingPortal(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "请先登录")
		return
	}
	slug := c.Param("slug")
	var t Tenant
	if err := h.db.Where("slug = ? AND deleted_at IS NULL", slug).First(&t).Error; err != nil {
		response.NotFound(c, "站点不存在")
		return
	}
	if t.Status == "suspended" || t.Status == "closed" {
		response.BadRequest(c, "该站点已暂停服务")
		return
	}
	if h.paymentReg == nil {
		response.BadRequest(c, "支付网关未配置")
		return
	}
	allowCustom := false
	if h.gate != nil {
		if res, err := h.gate.CanUseFeature(c.Request.Context(), t.ID, "custom_payment"); err == nil && res != nil && res.Allowed {
			allowCustom = true
		}
	}
	channel, gw, _, gwErr := h.paymentReg.ResolveSalesGateway(t.ID, allowCustom)
	if gwErr != nil || gw == nil {
		response.BadRequest(c, "支付网关未配置")
		return
	}
	portal, ok := gw.(payment.BillingPortalProvider)
	if !ok {
		response.BadRequest(c, "该支付渠道不支持账单门户")
		return
	}
	var customerID string
	h.db.Raw(
		`SELECT customer_id FROM member_billing_customers WHERE tenant_id = ? AND user_id = ? AND provider = ?`,
		t.ID, userID, channel,
	).Scan(&customerID)
	if strings.TrimSpace(customerID) == "" {
		response.BadRequest(c, "没有可管理的在线账单（例如使用灵支付的订阅没有发票）")
		return
	}

	scheme := "https"
	if p := c.GetHeader("X-Forwarded-Proto"); p != "" {
		scheme = p
	} else if c.Request.TLS == nil {
		scheme = "http"
	}
	host := c.GetHeader("X-Forwarded-Host")
	if host == "" {
		host = c.Request.Host
	}
	returnURL := scheme + "://" + host + "/_cms/account/subscriptions"

	url, err := portal.CreateBillingPortalSession(customerID, returnURL)
	if err != nil {
		response.InternalError(c, "打开账单门户失败: "+err.Error())
		return
	}
	response.Success(c, gin.H{"url": url})
}

// ═══════════════════════════ Creator: Payment Settings ═══════════════════════════

// PaymentGatewayConfig represents the payment gateway settings stored in tenant settings JSON.
type PaymentGatewayConfig struct {
	Provider        string `json:"provider"`          // "stripe", "paypal", or "x402"
	SecretKey       string `json:"secret_key"`        // Stripe secret key
	WebhookSecret   string `json:"webhook_secret"`    // Stripe webhook secret
	PublishableKey  string `json:"publishable_key"`   // Stripe publishable key (for frontend)
	ClientID        string `json:"client_id"`         // PayPal client ID
	ClientSecret    string `json:"client_secret"`     // PayPal client secret
	Sandbox         bool   `json:"sandbox"`           // PayPal sandbox mode
	PayPalWebhookID string `json:"paypal_webhook_id"` // PayPal webhook ID (signature verification)
	// x402 fields
	X402Address     string `json:"x402_address"`         // wallet address
	X402Chain       string `json:"x402_chain"`           // "base", "ethereum", etc.
	X402Facilitator string `json:"x402_facilitator_url"` // optional facilitator URL
}

type TenantSettings struct {
	PaymentGateway *PaymentGatewayConfig `json:"payment_gateway,omitempty"`
	// Other settings preserved as-is
}

// CreatorGetPaymentSettings handles GET /creator/payment-settings
func (h *Handler) CreatorGetPaymentSettings(c *gin.Context) {
	t, ok := h.getTenant(c)
	if !ok {
		return
	}

	// Plan gate: check custom_payment (fail closed on lookup errors).
	result, gerr := h.gate.CanUseFeature(c.Request.Context(), t.ID, "custom_payment")
	if gerr != nil || result == nil {
		response.InternalError(c, "读取套餐能力失败")
		return
	}
	if !result.Allowed {
		gateError(c, result)
		return
	}

	var settings map[string]interface{}
	if t.Settings != nil && *t.Settings != "" {
		json.Unmarshal([]byte(*t.Settings), &settings)
	}

	pg, _ := settings["payment_gateway"]
	if pg == nil {
		response.Success(c, gin.H{"configured": false, "tenant_id": t.ID})
		return
	}

	// Mask sensitive keys for display
	pgMap, ok := pg.(map[string]interface{})
	if !ok {
		response.Success(c, gin.H{"configured": false, "tenant_id": t.ID})
		return
	}

	masked := make(map[string]interface{})
	for k, v := range pgMap {
		str, isStr := v.(string)
		if isStr && (strings.Contains(k, "secret") || strings.Contains(k, "key")) && len(str) > 8 {
			masked[k] = str[:4] + "****" + str[len(str)-4:]
		} else {
			masked[k] = v
		}
	}
	response.Success(c, gin.H{"configured": true, "payment_gateway": masked, "tenant_id": t.ID})
}

// CreatorUpdatePaymentSettings handles PUT /creator/payment-settings
func (h *Handler) CreatorUpdatePaymentSettings(c *gin.Context) {
	t, ok := h.getTenant(c)
	if !ok {
		return
	}

	// Plan gate: check custom_payment (fail closed on lookup errors).
	result, gerr := h.gate.CanUseFeature(c.Request.Context(), t.ID, "custom_payment")
	if gerr != nil || result == nil {
		response.InternalError(c, "读取套餐能力失败")
		return
	}
	if !result.Allowed {
		gateError(c, result)
		return
	}

	var req PaymentGatewayConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	if req.Provider != "stripe" && req.Provider != "paypal" && req.Provider != "x402" {
		response.BadRequest(c, "不支持的支付网关，仅支持 stripe、paypal 或 x402")
		return
	}

	// Read existing settings
	var settings map[string]interface{}
	if t.Settings != nil && *t.Settings != "" {
		json.Unmarshal([]byte(*t.Settings), &settings)
	}
	if settings == nil {
		settings = make(map[string]interface{})
	}

	settings["payment_gateway"] = req
	settingsJSON, _ := json.Marshal(settings)
	settingsStr := string(settingsJSON)

	h.db.Model(&Tenant{}).Where("id = ?", t.ID).Update("settings", settingsStr)
	response.Success(c, gin.H{"message": "支付网关配置已更新"})
}

// ═══════════════════════════ Helpers ═══════════════════════════

func isDuplicateError(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "Duplicate entry") || strings.Contains(s, "UNIQUE constraint")
}
