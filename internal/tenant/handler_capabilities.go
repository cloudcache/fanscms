package tenant

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"cms/internal/plangate"
	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var capabilityCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_.]{2,127}$`)

// RequireCapability enforces creator-domain capability checks before handler logic.
func (h *Handler) RequireCapability(code string) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := h.getTenant(c)
		if !ok {
			c.Abort()
			return
		}
		if !h.authorizeCapability(c, tenant.ID, code) {
			c.Abort()
			return
		}
		c.Next()
	}
}

func (h *Handler) authorizeCapability(c *gin.Context, tenantID uint64, code string) bool {
	role := middleware.GetRole(c)
	decision, err := h.evaluateCapability(c.Request.Context(), tenantID, role, code)
	if err != nil {
		response.InternalError(c, "权限校验失败")
		return false
	}
	if !decision.Allowed {
		if decision.GateResult != nil {
			gateError(c, decision.GateResult)
		} else {
			response.Forbidden(c, decision.Message)
		}
		return false
	}
	return true
}

// AdminListCapabilities handles GET /admin/capabilities.
func (h *Handler) AdminListCapabilities(c *gin.Context) {
	role := middleware.GetRole(c)
	if !middleware.HasMinRole(role, "admin") {
		response.Forbidden(c, "权限不足")
		return
	}

	page, perPage := parsePagination(c)

	var items []CapabilityCatalog
	var total int64

	q := h.db.Model(&CapabilityCatalog{}).Order("id DESC")
	if layer := c.Query("layer"); layer != "" {
		q = q.Where("layer = ?", layer)
	}
	if resource := c.Query("resource"); resource != "" {
		q = q.Where("resource = ?", resource)
	}
	if status := c.Query("status"); status != "" {
		q = q.Where("status = ?", status)
	}

	if err := q.Count(&total).Error; err != nil {
		response.InternalError(c, "查询能力列表失败")
		return
	}
	if err := q.Offset((page - 1) * perPage).Limit(perPage).Find(&items).Error; err != nil {
		response.InternalError(c, "查询能力列表失败")
		return
	}
	response.SuccessWithMeta(c, items, &response.Meta{Page: page, PerPage: perPage, Total: total})
}

// AdminCreateCapability handles POST /admin/capabilities.
func (h *Handler) AdminCreateCapability(c *gin.Context) {
	role := middleware.GetRole(c)
	if !middleware.HasMinRole(role, "super_admin") {
		response.Forbidden(c, "仅 super_admin 可操作")
		return
	}

	var req CreateCapabilityRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	req.Code = strings.TrimSpace(req.Code)
	req.Name = strings.TrimSpace(req.Name)
	req.Resource = strings.TrimSpace(req.Resource)
	req.Operation = strings.TrimSpace(req.Operation)
	if req.Status == "" {
		req.Status = "active"
	}
	if !capabilityCodePattern.MatchString(req.Code) {
		response.BadRequest(c, "能力编码格式无效")
		return
	}

	item := CapabilityCatalog{
		Code:        req.Code,
		Name:        req.Name,
		Layer:       req.Layer,
		Resource:    req.Resource,
		Operation:   req.Operation,
		Scope:       req.Scope,
		QuotaKey:    req.QuotaKey,
		Description: req.Description,
		Status:      req.Status,
	}
	if err := h.db.Create(&item).Error; err != nil {
		if isDuplicateError(err) {
			response.BadRequest(c, "能力编码已存在")
			return
		}
		response.InternalError(c, "创建能力失败")
		return
	}
	response.Success(c, item)
}

// AdminUpdateCapability handles PUT /admin/capabilities/:code.
func (h *Handler) AdminUpdateCapability(c *gin.Context) {
	role := middleware.GetRole(c)
	if !middleware.HasMinRole(role, "super_admin") {
		response.Forbidden(c, "仅 super_admin 可操作")
		return
	}

	code := strings.TrimSpace(c.Param("code"))
	if code == "" {
		response.BadRequest(c, "能力编码不能为空")
		return
	}

	var item CapabilityCatalog
	if err := h.db.Where("code = ?", code).First(&item).Error; err != nil {
		response.NotFound(c, "能力不存在")
		return
	}

	var req UpdateCapabilityRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	updates := map[string]interface{}{}
	if req.Name != nil {
		updates["name"] = strings.TrimSpace(*req.Name)
	}
	if req.Scope != nil {
		updates["scope"] = *req.Scope
	}
	if req.QuotaKey != nil {
		updates["quota_key"] = strings.TrimSpace(*req.QuotaKey)
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if req.Status != nil {
		updates["status"] = *req.Status
	}
	if len(updates) == 0 {
		response.BadRequest(c, "没有可更新字段")
		return
	}

	if err := h.db.Model(&CapabilityCatalog{}).Where("id = ?", item.ID).Updates(updates).Error; err != nil {
		response.InternalError(c, "更新能力失败")
		return
	}
	if err := h.db.Where("id = ?", item.ID).First(&item).Error; err != nil {
		response.InternalError(c, "查询能力失败")
		return
	}
	response.Success(c, item)
}

// AdminGetRoleCapabilities handles GET /admin/roles/:role/capabilities.
func (h *Handler) AdminGetRoleCapabilities(c *gin.Context) {
	role := middleware.GetRole(c)
	if !middleware.HasMinRole(role, "admin") {
		response.Forbidden(c, "权限不足")
		return
	}

	targetRole := strings.TrimSpace(c.Param("role"))
	if !isKnownRole(targetRole) {
		response.BadRequest(c, "未知角色")
		return
	}

	var rows []RoleCapability
	if err := h.db.Where("role_name = ?", targetRole).Find(&rows).Error; err != nil {
		response.InternalError(c, "查询角色能力失败")
		return
	}

	allows := make([]string, 0, len(rows))
	denies := make([]string, 0)
	for _, row := range rows {
		if row.Effect == "deny" {
			denies = append(denies, row.CapabilityCode)
		} else {
			allows = append(allows, row.CapabilityCode)
		}
	}
	response.Success(c, gin.H{"role": targetRole, "allows": allows, "denies": denies})
}

// AdminUpdateRoleCapabilities handles PUT /admin/roles/:role/capabilities.
func (h *Handler) AdminUpdateRoleCapabilities(c *gin.Context) {
	role := middleware.GetRole(c)
	if !middleware.HasMinRole(role, "super_admin") {
		response.Forbidden(c, "仅 super_admin 可操作")
		return
	}

	targetRole := strings.TrimSpace(c.Param("role"))
	if !isKnownRole(targetRole) {
		response.BadRequest(c, "未知角色")
		return
	}

	var req UpdateCapabilitiesEffectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}
	if hasOverlap(req.Allows, req.Denies) {
		response.BadRequest(c, "allows 与 denies 存在重复能力")
		return
	}

	uniqueCodes := uniqueStrings(append(append([]string{}, req.Allows...), req.Denies...))
	if err := h.ensureCapabilitiesExist(uniqueCodes); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("role_name = ?", targetRole).Delete(&RoleCapability{}).Error; err != nil {
			return err
		}
		for _, code := range uniqueStrings(req.Allows) {
			row := RoleCapability{RoleName: targetRole, CapabilityCode: code, Effect: "allow"}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		for _, code := range uniqueStrings(req.Denies) {
			row := RoleCapability{RoleName: targetRole, CapabilityCode: code, Effect: "deny"}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		response.InternalError(c, "更新角色能力失败")
		return
	}
	response.Success(c, gin.H{"role": targetRole, "allows": uniqueStrings(req.Allows), "denies": uniqueStrings(req.Denies)})
}

// AdminGetCreatorPlanCapabilities handles GET /admin/creator-plans/:id/capabilities.
func (h *Handler) AdminGetCreatorPlanCapabilities(c *gin.Context) {
	role := middleware.GetRole(c)
	if !middleware.HasMinRole(role, "admin") {
		response.Forbidden(c, "权限不足")
		return
	}

	planID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.BadRequest(c, "无效的计划 ID")
		return
	}
	var plan plangate.CreatorPlan
	if err := h.db.First(&plan, planID).Error; err != nil {
		response.NotFound(c, "计划不存在")
		return
	}

	var rows []CreatorPlanCapability
	if err := h.db.Where("plan_id = ?", planID).Find(&rows).Error; err != nil {
		response.InternalError(c, "查询计划能力失败")
		return
	}

	allows := make([]string, 0, len(rows))
	denies := make([]string, 0)
	for _, row := range rows {
		if row.Effect == "deny" {
			denies = append(denies, row.CapabilityCode)
		} else {
			allows = append(allows, row.CapabilityCode)
		}
	}
	response.Success(c, gin.H{"plan_id": plan.ID, "plan_slug": plan.Slug, "allows": allows, "denies": denies})
}

// AdminUpdateCreatorPlanCapabilities handles PUT /admin/creator-plans/:id/capabilities.
func (h *Handler) AdminUpdateCreatorPlanCapabilities(c *gin.Context) {
	role := middleware.GetRole(c)
	if !middleware.HasMinRole(role, "super_admin") {
		response.Forbidden(c, "仅 super_admin 可操作")
		return
	}

	planID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.BadRequest(c, "无效的计划 ID")
		return
	}
	var plan plangate.CreatorPlan
	if err := h.db.First(&plan, planID).Error; err != nil {
		response.NotFound(c, "计划不存在")
		return
	}

	var req UpdateCapabilitiesEffectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}
	if hasOverlap(req.Allows, req.Denies) {
		response.BadRequest(c, "allows 与 denies 存在重复能力")
		return
	}

	uniqueCodes := uniqueStrings(append(append([]string{}, req.Allows...), req.Denies...))
	if err := h.ensureCapabilitiesExist(uniqueCodes); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	err = h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("plan_id = ?", planID).Delete(&CreatorPlanCapability{}).Error; err != nil {
			return err
		}
		for _, code := range uniqueStrings(req.Allows) {
			row := CreatorPlanCapability{PlanID: uint(planID), CapabilityCode: code, Effect: "allow"}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		for _, code := range uniqueStrings(req.Denies) {
			row := CreatorPlanCapability{PlanID: uint(planID), CapabilityCode: code, Effect: "deny"}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		response.InternalError(c, "更新计划能力失败")
		return
	}

	response.Success(c, gin.H{
		"plan_id": uint(planID),
		"allows":  uniqueStrings(req.Allows),
		"denies":  uniqueStrings(req.Denies),
	})
}

// CreatorGetPermissions handles GET /creator/permissions.
func (h *Handler) CreatorGetPermissions(c *gin.Context) {
	tenant, ok := h.getTenant(c)
	if !ok {
		return
	}

	includeQuota := parseBoolQuery(c.Query("include_quota"), true)
	includeDenied := parseBoolQuery(c.Query("include_denied"), false)
	role := middleware.GetRole(c)

	plan, err := h.gate.GetTenantPlan(c.Request.Context(), tenant.ID)
	if err != nil {
		response.InternalError(c, "查询当前计划失败")
		return
	}

	var capabilities []CapabilityCatalog
	if err := h.db.Where("status = ?", "active").Find(&capabilities).Error; err != nil {
		response.InternalError(c, "查询能力字典失败")
		return
	}
	var roleCaps []RoleCapability
	if err := h.db.Where("role_name = ?", role).Find(&roleCaps).Error; err != nil {
		response.InternalError(c, "查询角色能力失败")
		return
	}
	var planCaps []CreatorPlanCapability
	if err := h.db.Where("plan_id = ?", plan.ID).Find(&planCaps).Error; err != nil {
		response.InternalError(c, "查询计划能力失败")
		return
	}

	features, err := plangate.ParseFeatures(plan.Features)
	if err != nil {
		response.InternalError(c, "解析计划能力失败")
		return
	}

	roleEffects := map[string]string{}
	for _, rc := range roleCaps {
		roleEffects[rc.CapabilityCode] = rc.Effect
	}
	planEffects := map[string]string{}
	for _, pc := range planCaps {
		planEffects[pc.CapabilityCode] = pc.Effect
	}

	menuSet := map[string]struct{}{}
	actionSet := map[string]struct{}{}
	dataScopes := map[string]string{}
	denied := []string{}

	for _, cap := range capabilities {
		if !isCreatorDomainCapability(cap.Code, cap.Layer) {
			continue
		}
		effect, ok := roleEffects[cap.Code]
		if ok && effect == "deny" {
			denied = append(denied, cap.Code)
			continue
		}
		if !ok {
			if !middleware.HasMinRole(role, "admin") {
				denied = append(denied, cap.Code)
				continue
			}
			effect = "allow"
		}
		if effect != "allow" {
			denied = append(denied, cap.Code)
			continue
		}

		planEffect, hasPlanEffect := planEffects[cap.Code]
		if hasPlanEffect {
			if planEffect == "deny" {
				denied = append(denied, cap.Code)
				continue
			}
		} else if cap.QuotaKey != nil && isBooleanFeatureKey(*cap.QuotaKey) {
			if !getPlanBoolFeature(features, *cap.QuotaKey) {
				denied = append(denied, cap.Code)
				continue
			}
		}
		switch cap.Layer {
		case "menu":
			menuSet[cap.Code] = struct{}{}
		case "action":
			actionSet[cap.Code] = struct{}{}
		case "data":
			if cap.Scope != nil && *cap.Scope != "" {
				dataScopes[cap.Resource] = *cap.Scope
			}
		}
	}

	menus := setToSortedSlice(menuSet)
	actions := setToSortedSlice(actionSet)

	resp := gin.H{
		"plan": gin.H{
			"id":   plan.ID,
			"name": plan.Name,
			"slug": plan.Slug,
		},
		"menus":       menus,
		"actions":     actions,
		"data_scopes": dataScopes,
	}
	if includeDenied {
		resp["denied"] = denied
	}

	if includeQuota {
		usage, err := h.gate.GetUsageSummary(c.Request.Context(), tenant.ID)
		if err != nil {
			response.InternalError(c, "查询配额使用量失败")
			return
		}
		quota := make(map[string]gin.H)
		for _, key := range []string{"storage_mb", "custom_domains", "visitor_plans", "custom_pages", "collaborators"} {
			current := usage[key]
			limit := getPlanQuotaLimit(features, key)
			allowed := limit == -1 || (limit > 0 && current < limit)
			if limit == 0 {
				allowed = false
			}
			quota[key] = gin.H{"current": current, "limit": limit, "allowed": allowed}
		}
		resp["quota"] = quota
	}

	response.Success(c, resp)
}

type capabilityDecision struct {
	Allowed    bool
	Message    string
	GateResult *plangate.GateResult
}

func (h *Handler) evaluateCapability(ctx context.Context, tenantID uint64, role, code string) (*capabilityDecision, error) {
	var cap CapabilityCatalog
	txCap := h.db.WithContext(ctx).Where("code = ? AND status = ?", code, "active").Limit(1).Find(&cap)
	if txCap.Error != nil {
		return nil, txCap.Error
	}
	if txCap.RowsAffected == 0 {
		return &capabilityDecision{Allowed: false, Message: "当前角色不支持此操作"}, nil
	}

	var rc RoleCapability
	roleAllowed := false
	txRole := h.db.WithContext(ctx).Where("role_name = ? AND capability_code = ?", role, code).Limit(1).Find(&rc)
	switch {
	case txRole.Error != nil:
		return nil, txRole.Error
	case txRole.RowsAffected > 0:
		if rc.Effect == "deny" {
			return &capabilityDecision{Allowed: false, Message: "当前角色不支持此操作"}, nil
		}
		roleAllowed = true
	case txRole.RowsAffected == 0:
		if middleware.HasMinRole(role, "admin") {
			roleAllowed = true
		}
	}
	if !roleAllowed {
		return &capabilityDecision{Allowed: false, Message: "当前角色不支持此操作"}, nil
	}

	plan, err := h.gate.GetTenantPlan(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	var pc CreatorPlanCapability
	txPlan := h.db.WithContext(ctx).Where("plan_id = ? AND capability_code = ?", plan.ID, code).Limit(1).Find(&pc)
	switch {
	case txPlan.Error != nil:
		return nil, txPlan.Error
	case txPlan.RowsAffected > 0:
		if pc.Effect == "deny" {
			return &capabilityDecision{
				Allowed: false,
				Message: fmt.Sprintf("当前计划「%s」不支持此操作，请升级计划", plan.Name),
			}, nil
		}
		return &capabilityDecision{Allowed: true}, nil
	}

	if cap.QuotaKey != nil && isBooleanFeatureKey(*cap.QuotaKey) {
		result, err := h.gate.CanUseFeature(ctx, tenantID, *cap.QuotaKey)
		if err != nil || result == nil {
			return nil, fmt.Errorf("检查能力配额失败: %v", err)
		}
		if !result.Allowed {
			return &capabilityDecision{Allowed: false, Message: result.Message, GateResult: result}, nil
		}
	}
	return &capabilityDecision{Allowed: true}, nil
}

func (h *Handler) ensureCapabilitiesExist(codes []string) error {
	if len(codes) == 0 {
		return nil
	}
	var count int64
	if err := h.db.Model(&CapabilityCatalog{}).Where("code IN ?", codes).Count(&count).Error; err != nil {
		return fmt.Errorf("校验能力字典失败: %w", err)
	}
	if count != int64(len(codes)) {
		return fmt.Errorf("请求中存在未定义的能力编码")
	}
	return nil
}

func isKnownRole(role string) bool {
	switch role {
	case "guest", "member", "creator", "author", "editor", "admin", "super_admin":
		return true
	default:
		return false
	}
}

func hasOverlap(a, b []string) bool {
	set := make(map[string]struct{}, len(a))
	for _, s := range a {
		set[s] = struct{}{}
	}
	for _, s := range b {
		if _, ok := set[s]; ok {
			return true
		}
	}
	return false
}

func uniqueStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

func setToSortedSlice(set map[string]struct{}) []string {
	out := make([]string, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	if len(out) > 1 {
		sort.Strings(out)
	}
	return out
}

func isCreatorDomainCapability(code, layer string) bool {
	switch layer {
	case "menu":
		return strings.HasPrefix(code, "menu.creator.")
	case "action", "data":
		return true
	default:
		return false
	}
}

func parseBoolQuery(raw string, def bool) bool {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" {
		return def
	}
	switch raw {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return def
	}
}

func getPlanQuotaLimit(f plangate.PlanFeatures, key string) int {
	switch key {
	case "storage_mb":
		return f.StorageMB
	case "custom_domains":
		return f.CustomDomains
	case "visitor_plans":
		return f.VisitorPlans
	case "custom_pages":
		return f.CustomPages
	case "collaborators":
		return f.Collaborators
	default:
		return 0
	}
}

func isBooleanFeatureKey(key string) bool {
	switch key {
	case "custom_payment", "custom_ads", "custom_branding", "paid_themes", "api_access", "priority_build", "multi_language":
		return true
	default:
		return false
	}
}

func getPlanBoolFeature(f plangate.PlanFeatures, key string) bool {
	switch key {
	case "custom_payment":
		return f.CustomPayment
	case "custom_ads":
		return f.CustomAds
	case "custom_branding":
		return f.CustomBranding
	case "paid_themes":
		return f.PaidThemes
	case "api_access":
		return f.APIAccess
	case "priority_build":
		return f.PriorityBuild
	case "multi_language":
		return f.MultiLanguage
	default:
		return false
	}
}
