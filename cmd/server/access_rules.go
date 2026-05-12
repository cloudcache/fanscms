package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gorm.io/gorm"
)

type accessRulesDoc struct {
	Rules []accessRule `json:"rules"`
}

type accessRule struct {
	RuleID     string `json:"rule_id"`
	RoutePath  string `json:"route_path"`
	ContentID  uint64 `json:"content_id,omitempty"`
	PageAccess struct {
		Mode              string   `json:"mode"`
		RequiredTierLevel uint     `json:"required_tier_level"`
		RequiredPlanIDs   []uint64 `json:"required_plan_ids"`
		SupportsPaidOnce  bool     `json:"supports_paid_once"`
	} `json:"page_access"`
	Blocks []accessRuleBlock `json:"blocks"`
}

type accessRuleBlock struct {
	BlockID           string   `json:"block_id"`
	Mode              string   `json:"mode"`
	RequiredTierLevel uint     `json:"required_tier_level"`
	RequiredPlanIDs   []uint64 `json:"required_plan_ids"`
	SupportsPaidOnce  bool     `json:"supports_paid_once"`
}

type userAccessSnapshot struct {
	HasActiveSubscription bool
	MaxTierLevel          uint
	HasPurchase           bool
	ActivePlanIDs         map[uint64]struct{}
}

type accessDecision struct {
	Handled bool
	Allowed bool
	Reason  string
}

func resolveAccessRuleFromBuildOutput(db *gorm.DB, publicRoot string, tenantID uint64, routePath, ruleID string) (*accessRule, error) {
	if db == nil || tenantID == 0 || strings.TrimSpace(publicRoot) == "" {
		return nil, nil
	}
	if strings.TrimSpace(routePath) == "" && strings.TrimSpace(ruleID) == "" {
		return nil, nil
	}

	var slug string
	if err := db.Raw("SELECT slug FROM tenants WHERE id = ? AND deleted_at IS NULL LIMIT 1", tenantID).Scan(&slug).Error; err != nil {
		return nil, err
	}
	if strings.TrimSpace(slug) == "" {
		return nil, nil
	}

	doc, err := loadAccessRulesDoc(filepath.Join(publicRoot, "@"+slug, "access-rules.json"))
	if err != nil {
		return nil, err
	}
	return findAccessRule(doc, routePath, ruleID), nil
}

func loadAccessRulesDoc(path string) (*accessRulesDoc, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc accessRulesDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("decode access rules: %w", err)
	}
	return &doc, nil
}

func findAccessRule(doc *accessRulesDoc, routePath, ruleID string) *accessRule {
	if doc == nil {
		return nil
	}
	routePath = normalizeAccessRoute(routePath)
	ruleID = strings.TrimSpace(ruleID)
	for _, rule := range doc.Rules {
		if ruleID != "" && strings.TrimSpace(rule.RuleID) == ruleID {
			cp := rule
			return &cp
		}
		if routePath != "" && normalizeAccessRoute(rule.RoutePath) == routePath {
			cp := rule
			return &cp
		}
	}
	return nil
}

func accessRuleMode(rule *accessRule) string {
	if rule == nil {
		return ""
	}
	return strings.TrimSpace(rule.PageAccess.Mode)
}

func accessRuleAllowsAnonymous(rule *accessRule) bool {
	return accessRuleMode(rule) == "public"
}

func decideAccessFromRule(rule *accessRule, snap userAccessSnapshot) accessDecision {
	if rule == nil {
		return accessDecision{}
	}

	mode := accessRuleMode(rule)
	switch mode {
	case "public":
		return accessDecision{Handled: true, Allowed: true, Reason: "public_rule"}
	case "login_required":
		if len(rule.Blocks) == 0 {
			return accessDecision{Handled: true, Allowed: true, Reason: "login_required"}
		}
	case "paid_once":
		if snap.HasPurchase {
			return accessDecision{Handled: true, Allowed: true, Reason: "purchased"}
		}
		return accessDecision{Handled: true, Allowed: false, Reason: "purchase_required"}
	case "subscription_required":
		if len(rule.PageAccess.RequiredPlanIDs) > 0 {
			if hasAnyRequiredPlan(snap.ActivePlanIDs, rule.PageAccess.RequiredPlanIDs) {
				return accessDecision{Handled: true, Allowed: true, Reason: "plan_qualified"}
			}
			return accessDecision{Handled: true, Allowed: false, Reason: "plan_required"}
		}
		if snap.HasActiveSubscription {
			return accessDecision{Handled: true, Allowed: true, Reason: "active_subscription"}
		}
		return accessDecision{Handled: true, Allowed: false, Reason: "subscription_required"}
	case "tier_required":
		if len(rule.PageAccess.RequiredPlanIDs) > 0 {
			if hasAnyRequiredPlan(snap.ActivePlanIDs, rule.PageAccess.RequiredPlanIDs) {
				return accessDecision{Handled: true, Allowed: true, Reason: "plan_qualified"}
			}
			return accessDecision{Handled: true, Allowed: false, Reason: "tier_required"}
		}
		if snap.MaxTierLevel >= rule.PageAccess.RequiredTierLevel && rule.PageAccess.RequiredTierLevel > 0 {
			return accessDecision{Handled: true, Allowed: true, Reason: "tier_qualified"}
		}
		if rule.PageAccess.RequiredTierLevel == 0 && snap.HasActiveSubscription {
			return accessDecision{Handled: true, Allowed: true, Reason: "active_subscription"}
		}
		return accessDecision{Handled: true, Allowed: false, Reason: "tier_required"}
	}

	if len(rule.Blocks) == 0 {
		return accessDecision{}
	}

	needsSubscription := false
	requiredTierLevel := uint(0)
	needsPurchase := false
	needsPlan := false
	for _, block := range rule.Blocks {
		switch strings.TrimSpace(block.Mode) {
		case "paid_once":
			if !snap.HasPurchase {
				needsPurchase = true
			}
		case "tier_required":
			if len(block.RequiredPlanIDs) > 0 && !hasAnyRequiredPlan(snap.ActivePlanIDs, block.RequiredPlanIDs) {
				needsPlan = true
				continue
			}
			if block.RequiredTierLevel > requiredTierLevel {
				requiredTierLevel = block.RequiredTierLevel
			}
		case "subscription_required":
			if len(block.RequiredPlanIDs) > 0 && !hasAnyRequiredPlan(snap.ActivePlanIDs, block.RequiredPlanIDs) {
				needsPlan = true
				continue
			}
			needsSubscription = true
		}
	}

	if needsPlan {
		return accessDecision{Handled: true, Allowed: false, Reason: "plan_required"}
	}
	if requiredTierLevel > 0 && snap.MaxTierLevel < requiredTierLevel {
		return accessDecision{Handled: true, Allowed: false, Reason: "tier_required"}
	}
	if needsSubscription && !snap.HasActiveSubscription {
		return accessDecision{Handled: true, Allowed: false, Reason: "subscription_required"}
	}
	if needsPurchase {
		return accessDecision{Handled: true, Allowed: false, Reason: "purchase_required"}
	}
	return accessDecision{Handled: true, Allowed: true, Reason: "block_access"}
}

func hasAnyRequiredPlan(active map[uint64]struct{}, required []uint64) bool {
	if len(active) == 0 || len(required) == 0 {
		return false
	}
	for _, planID := range required {
		if _, ok := active[planID]; ok {
			return true
		}
	}
	return false
}

func normalizeAccessRoute(routePath string) string {
	routePath = strings.TrimSpace(routePath)
	if routePath == "" {
		return ""
	}
	if !strings.HasPrefix(routePath, "/") {
		routePath = "/" + routePath
	}
	if routePath != "/" && !strings.HasSuffix(routePath, "/") {
		routePath += "/"
	}
	return routePath
}
