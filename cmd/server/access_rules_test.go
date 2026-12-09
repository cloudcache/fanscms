package main

import "testing"

func TestFindAccessRuleMatchesRoutePathAndRuleID(t *testing.T) {
	t.Parallel()

	doc := &accessRulesDoc{
		Rules: []accessRule{
			{
				RuleID:    "route-1",
				RoutePath: "/posts/hello/",
				ContentID: 9,
			},
		},
	}
	doc.Rules[0].PageAccess.RequiredTierLevel = 2

	byRoute := findAccessRule(doc, "/posts/hello", "")
	if byRoute == nil || byRoute.RuleID != "route-1" || byRoute.ContentID != 9 {
		t.Fatalf("find by route failed: %+v", byRoute)
	}

	byID := findAccessRule(doc, "", "route-1")
	if byID == nil || byID.PageAccess.RequiredTierLevel != 2 {
		t.Fatalf("find by rule id failed: %+v", byID)
	}
}

func TestAccessRuleAllowsAnonymous(t *testing.T) {
	t.Parallel()

	publicRule := &accessRule{}
	publicRule.PageAccess.Mode = "public"
	if !accessRuleAllowsAnonymous(publicRule) {
		t.Fatalf("public rule should allow anonymous access")
	}

	loginRule := &accessRule{}
	loginRule.PageAccess.Mode = "login_required"
	if accessRuleAllowsAnonymous(loginRule) {
		t.Fatalf("login_required rule should not allow anonymous access")
	}
}

func TestDecideAccessFromRule(t *testing.T) {
	t.Parallel()

	publicRule := &accessRule{}
	publicRule.PageAccess.Mode = "public"
	if decision := decideAccessFromRule(publicRule, userAccessSnapshot{}); !decision.Handled || !decision.Allowed {
		t.Fatalf("public decision = %+v", decision)
	}

	paidRule := &accessRule{}
	paidRule.PageAccess.Mode = "paid_once"
	if decision := decideAccessFromRule(paidRule, userAccessSnapshot{}); !decision.Handled || decision.Allowed || decision.Reason != "purchase_required" {
		t.Fatalf("paid_once decision = %+v", decision)
	}

	tierRule := &accessRule{}
	tierRule.PageAccess.Mode = "tier_required"
	tierRule.PageAccess.RequiredTierLevel = 2
	if decision := decideAccessFromRule(tierRule, userAccessSnapshot{HasActiveSubscription: true, MaxTierLevel: 3}); !decision.Handled || !decision.Allowed {
		t.Fatalf("tier_required decision = %+v", decision)
	}
	tierRule.PageAccess.RequiredPlanIDs = []uint64{7}
	if decision := decideAccessFromRule(tierRule, userAccessSnapshot{ActivePlanIDs: map[uint64]struct{}{7: {}}}); !decision.Handled || !decision.Allowed || decision.Reason != "plan_qualified" {
		t.Fatalf("tier_required plan decision = %+v", decision)
	}
	if decision := decideAccessFromRule(tierRule, userAccessSnapshot{HasActiveSubscription: true, MaxTierLevel: 3}); !decision.Handled || decision.Allowed || decision.Reason != "tier_required" {
		t.Fatalf("tier_required missing plan decision = %+v", decision)
	}

	subRule := &accessRule{}
	subRule.PageAccess.Mode = "subscription_required"
	subRule.PageAccess.RequiredPlanIDs = []uint64{4}
	if decision := decideAccessFromRule(subRule, userAccessSnapshot{ActivePlanIDs: map[uint64]struct{}{4: {}}}); !decision.Handled || !decision.Allowed || decision.Reason != "plan_qualified" {
		t.Fatalf("subscription_required plan decision = %+v", decision)
	}
	if decision := decideAccessFromRule(subRule, userAccessSnapshot{HasActiveSubscription: true}); !decision.Handled || decision.Allowed || decision.Reason != "plan_required" {
		t.Fatalf("subscription_required missing plan decision = %+v", decision)
	}

	mixedRule := &accessRule{}
	mixedRule.PageAccess.Mode = "mixed_blocks"
	mixedRule.Blocks = []accessRuleBlock{
		{Mode: "paid_once", SupportsPaidOnce: true},
		{Mode: "tier_required", RequiredTierLevel: 2, RequiredPlanIDs: []uint64{8}},
	}
	if decision := decideAccessFromRule(mixedRule, userAccessSnapshot{HasPurchase: true, ActivePlanIDs: map[uint64]struct{}{8: {}}, HasActiveSubscription: true, MaxTierLevel: 2}); !decision.Handled || !decision.Allowed {
		t.Fatalf("mixed_blocks allow decision = %+v", decision)
	}
	if decision := decideAccessFromRule(mixedRule, userAccessSnapshot{HasPurchase: false, ActivePlanIDs: map[uint64]struct{}{8: {}}, HasActiveSubscription: true, MaxTierLevel: 2}); !decision.Handled || decision.Allowed || decision.Reason != "purchase_required" {
		t.Fatalf("mixed_blocks purchase decision = %+v", decision)
	}
	if decision := decideAccessFromRule(mixedRule, userAccessSnapshot{HasPurchase: true, HasActiveSubscription: true, MaxTierLevel: 2}); !decision.Handled || decision.Allowed || decision.Reason != "plan_required" {
		t.Fatalf("mixed_blocks missing plan decision = %+v", decision)
	}
}
