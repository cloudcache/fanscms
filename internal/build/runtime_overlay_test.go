package build

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cms/internal/render"
)

func TestWriteRuntimeOverlayDataWritesCMSDataFiles(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	contentBase := filepath.Join(root, "content-files")
	if err := os.MkdirAll(contentBase, 0o755); err != nil {
		t.Fatalf("mkdir content base: %v", err)
	}
	if err := os.WriteFile(filepath.Join(contentBase, "mixed.md"), []byte("free\n<!-- paid_once -->buy<!-- /paid_once -->\n<!-- paid tier=pro -->pro<!-- /paid -->"), 0o644); err != nil {
		t.Fatalf("write mixed.md: %v", err)
	}
	revisionID := uint64(21)
	plan := &BuildWorkspacePlan{
		TenantID:            5,
		TenantSlug:          "dora",
		WorkspaceRevisionID: &revisionID,
		BuildInputMode:      BuildInputModeOverlay,
		BaseSourceDir:       filepath.Join(root, "source", "base"),
		OverlaySourceDir:    filepath.Join(root, "source", "overlay"),
		RuntimeSourceDir:    filepath.Join(root, "source", "runtime"),
		MaterializedDir:     filepath.Join(root, "materialized"),
	}
	if err := os.MkdirAll(plan.MaterializedDir, 0o755); err != nil {
		t.Fatalf("mkdir materialized: %v", err)
	}
	if err := writeFrontMatter(filepath.Join(plan.OverlaySourceDir, "content", "posts", "protected", "index.md"), map[string]interface{}{
		"title":         "Protected",
		"slug":          "protected",
		"content_id":    7,
		"language":      "zh",
		"access_policy": "subscription_required",
		"plan_ids":      []string{"pro"},
	}, "members"); err != nil {
		t.Fatalf("write protected content: %v", err)
	}
	if err := writeFrontMatter(filepath.Join(plan.OverlaySourceDir, "content", "posts", "mixed", "index.md"), map[string]interface{}{
		"title":         "Mixed",
		"slug":          "mixed",
		"content_id":    8,
		"language":      "zh",
		"access_policy": "public",
	}, convertPaidMarkers("free\n<!-- paid_once -->buy<!-- /paid_once -->\n<!-- paid tier=pro -->pro<!-- /paid -->")); err != nil {
		t.Fatalf("write mixed content: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(plan.OverlaySourceDir, "config", "_default"), 0o755); err != nil {
		t.Fatalf("mkdir overlay config: %v", err)
	}
	if err := os.WriteFile(filepath.Join(plan.OverlaySourceDir, "config", "_default", "module.yaml"), []byte("module:\n  imports:\n    - path: Doks\n"), 0o644); err != nil {
		t.Fatalf("seed module.yaml: %v", err)
	}

	now := time.Now()
	contents := []render.ContentRecord{
		{
			ID:                7,
			Title:             "Protected",
			Slug:              "protected",
			Type:              "post",
			Visibility:        "subscription_required",
			RequiredPlanSlugs: []string{"pro"},
			Status:            "published",
			Language:          "zh",
			PublishedAt:       &now,
		},
		{
			ID:            8,
			Title:         "Mixed",
			Slug:          "mixed",
			Type:          "post",
			Visibility:    "public",
			Status:        "published",
			Language:      "zh",
			PublishedAt:   &now,
			BlockFilePath: "mixed.md",
		},
	}

	req := FrameworkBuildRequest{
		TenantID:   5,
		TenantSlug: "dora",
		TenantCfg: &render.TenantBuildConfig{
			TenantID:  5,
			Slug:      "dora",
			Language:  "zh",
			ThemeName: "Doks",
			SiteURL:   "https://dora.example.com",
		},
		PlatformData: PlatformData{
			PlatformURL:  "https://app.example.com",
			CookieDomain: ".example.com",
			TenantSlug:   "dora",
		},
		PreFetched: &render.PreFetchedData{
			TierLevels: map[string]uint{"pro": 2},
			VisitorPlans: []render.VisitorPlanRecord{
				{ID: 11, Slug: "starter", TierLevel: 0},
				{ID: 12, Slug: "pro", TierLevel: 2},
			},
		},
	}

	framework := NewBuildFramework(FrameworkConfig{ContentBase: contentBase})
	routesDoc, accessDoc, err := framework.buildContractDocuments(req, plan, contents)
	if err != nil {
		t.Fatalf("buildContractDocuments: %v", err)
	}
	if err := framework.writeRuntimeOverlayData(req, plan, []TierMeta{{Slug: "pro", Name: "Pro", TierLevel: 2}}, routesDoc, accessDoc); err != nil {
		t.Fatalf("writeRuntimeOverlayData: %v", err)
	}
	if err := ensureCMSRuntimeModuleImport(plan.OverlaySourceDir); err != nil {
		t.Fatalf("ensureCMSRuntimeModuleImport: %v", err)
	}
	if err := materializeWorkspaceFromSources(plan); err != nil {
		t.Fatalf("materializeWorkspaceFromSources: %v", err)
	}
	loadedRoutesDoc, loadedAccessDoc, err := loadRuntimeContractDocs(plan)
	if err != nil {
		t.Fatalf("loadRuntimeContractDocs: %v", err)
	}
	if len(loadedRoutesDoc.Routes) != len(routesDoc.Routes) {
		t.Fatalf("loaded routes = %d, want %d", len(loadedRoutesDoc.Routes), len(routesDoc.Routes))
	}
	if len(loadedAccessDoc.Rules) != len(accessDoc.Rules) {
		t.Fatalf("loaded access rules = %d, want %d", len(loadedAccessDoc.Rules), len(accessDoc.Rules))
	}
	materializedRoutesDoc, materializedAccessDoc, err := loadMaterializedContractDocs(plan)
	if err != nil {
		t.Fatalf("loadMaterializedContractDocs: %v", err)
	}
	if len(materializedRoutesDoc.Routes) != len(routesDoc.Routes) {
		t.Fatalf("materialized routes = %d, want %d", len(materializedRoutesDoc.Routes), len(routesDoc.Routes))
	}
	if len(materializedAccessDoc.Rules) != len(accessDoc.Rules) {
		t.Fatalf("materialized access rules = %d, want %d", len(materializedAccessDoc.Rules), len(accessDoc.Rules))
	}

	cmsDir := filepath.Join(plan.MaterializedDir, "data", "cms")
	for _, name := range []string{"auth.json", "commerce.json", "workspace.json", "routes.json", "access-rules.json"} {
		if _, err := os.Stat(filepath.Join(cmsDir, name)); err != nil {
			t.Fatalf("%s missing: %v", name, err)
		}
	}
	for _, name := range []string{
		filepath.Join("layouts", "_default", "cms-login.html"),
		filepath.Join("layouts", "_default", "cms-register.html"),
		filepath.Join("layouts", "_default", "cms-subscribe.html"),
		filepath.Join("layouts", "_default", "cms-recharge.html"),
		filepath.Join("layouts", "_default", "cms-purchase.html"),
		filepath.Join("layouts", "_default", "cms-account.html"),
		filepath.Join("layouts", "_default", "cms-account-subscriptions.html"),
		filepath.Join("layouts", "_default", "cms-account-purchases.html"),
		filepath.Join("layouts", "partials", "cms", "auth_nav.html"),
		filepath.Join("layouts", "partials", "cms", "gate.html"),
		filepath.Join("layouts", "partials", "cms", "gate_page.html"),
		filepath.Join("layouts", "partials", "cms", "gate_block.html"),
		filepath.Join("layouts", "partials", "cms", "login_cta.html"),
		filepath.Join("layouts", "partials", "cms", "subscribe_cta.html"),
		filepath.Join("layouts", "partials", "cms", "purchase_cta.html"),
		filepath.Join("layouts", "partials", "cms", "account_links.html"),
		filepath.Join("layouts", "shortcodes", "cms_gate.html"),
		filepath.Join("layouts", "shortcodes", "cms_subscribe_cta.html"),
		filepath.Join("layouts", "shortcodes", "cms_purchase_cta.html"),
		filepath.Join("layouts", "shortcodes", "video.html"),
		filepath.Join("layouts", "shortcodes", "gallery.html"),
		filepath.Join("static", "_cms", "css", "runtime.css"),
		filepath.Join("static", "_cms", "js", "runtime.js"),
		filepath.Join("static", "assets", "blur-placeholder.svg"),
		filepath.Join("themes", "cms-runtime", "theme.toml"),
		filepath.Join("themes", "cms-runtime", "layouts", "index.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "_default", "baseof.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "_default", "single.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "_default", "list.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "_default", "taxonomy.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "_default", "term.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "_default", "404.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "_default", "cms-login.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "_default", "cms-register.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "_default", "cms-subscribe.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "_default", "cms-recharge.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "_default", "cms-purchase.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "_default", "cms-account.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "_default", "cms-account-subscriptions.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "_default", "cms-account-purchases.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "partials", "cms", "auth_nav.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "partials", "cms", "gate.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "partials", "cms", "gate_page.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "partials", "cms", "gate_block.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "partials", "cms", "login_cta.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "partials", "cms", "subscribe_cta.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "partials", "cms", "purchase_cta.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "partials", "cms", "account_links.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "partials", "cms-head.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "shortcodes", "cms_gate.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "shortcodes", "cms_subscribe_cta.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "shortcodes", "cms_purchase_cta.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "shortcodes", "video.html"),
		filepath.Join("themes", "cms-runtime", "layouts", "shortcodes", "gallery.html"),
		filepath.Join("themes", "cms-runtime", "data", "cms", "default-copies.yaml"),
		filepath.Join("themes", "cms-runtime", "i18n", "zh.yaml"),
		filepath.Join("themes", "cms-runtime", "i18n", "en.yaml"),
		filepath.Join("themes", "cms-runtime", "i18n", "zh.toml"),
		filepath.Join("themes", "cms-runtime", "i18n", "en.toml"),
		filepath.Join("themes", "cms-runtime", "static", "css", "cms-shell.css"),
		filepath.Join("themes", "cms-runtime", "static", "assets", "blur-placeholder.svg"),
		filepath.Join("themes", "cms-runtime", "static", "_cms", "css", "auth-shell.css"),
		filepath.Join("themes", "cms-runtime", "static", "_cms", "css", "paywall.css"),
		filepath.Join("themes", "cms-runtime", "static", "_cms", "js", "auth-bridge.js"),
		filepath.Join("themes", "cms-runtime", "static", "_cms", "js", "gate-actions.js"),
	} {
		if _, err := os.Stat(filepath.Join(plan.MaterializedDir, name)); err != nil {
			t.Fatalf("%s missing: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(plan.MaterializedDir, "layouts", "partials", "cms-head.html")); !os.IsNotExist(err) {
		t.Fatalf("project-root fallback partial should not be written, got err=%v", err)
	}

	var authDoc struct {
		LoginURL string `json:"login_url"`
	}
	readDoc(t, filepath.Join(cmsDir, "auth.json"), &authDoc)
	if authDoc.LoginURL != "/_cms/login" {
		t.Fatalf("login_url = %q, want /_cms/login", authDoc.LoginURL)
	}
	var authDocFull struct {
		RechargeURL    string            `json:"recharge_url"`
		AccountSubsURL string            `json:"account_subscriptions_url"`
		AccountBuysURL string            `json:"account_purchases_url"`
		ReservedRoutes map[string]string `json:"reserved_routes"`
	}
	readDoc(t, filepath.Join(cmsDir, "auth.json"), &authDocFull)
	if authDocFull.RechargeURL != "/_cms/recharge" {
		t.Fatalf("recharge_url = %q", authDocFull.RechargeURL)
	}
	if authDocFull.AccountSubsURL != "/_cms/account/subscriptions" {
		t.Fatalf("account_subscriptions_url = %q", authDocFull.AccountSubsURL)
	}
	if authDocFull.AccountBuysURL != "/_cms/account/purchases" {
		t.Fatalf("account_purchases_url = %q", authDocFull.AccountBuysURL)
	}
	if authDocFull.ReservedRoutes["account_subscriptions"] != "/_cms/account/subscriptions" {
		t.Fatalf("reserved_routes.account_subscriptions = %q", authDocFull.ReservedRoutes["account_subscriptions"])
	}
	if authDocFull.ReservedRoutes["account_purchases"] != "/_cms/account/purchases" {
		t.Fatalf("reserved_routes.account_purchases = %q", authDocFull.ReservedRoutes["account_purchases"])
	}
	if authDocFull.ReservedRoutes["recharge"] != "/_cms/recharge" {
		t.Fatalf("reserved_routes.recharge = %q", authDocFull.ReservedRoutes["recharge"])
	}

	var workspaceDoc struct {
		BuildInputMode string `json:"build_input_mode"`
		SiteURL        string `json:"site_url"`
	}
	readDoc(t, filepath.Join(cmsDir, "workspace.json"), &workspaceDoc)
	if workspaceDoc.BuildInputMode != BuildInputModeOverlay {
		t.Fatalf("build_input_mode = %q, want %q", workspaceDoc.BuildInputMode, BuildInputModeOverlay)
	}
	if workspaceDoc.SiteURL != "https://dora.example.com" {
		t.Fatalf("site_url = %q, want tenant site url", workspaceDoc.SiteURL)
	}

	var accessDocJSON struct {
		Rules []struct {
			RoutePath  string `json:"route_path"`
			PageAccess struct {
				Mode              string   `json:"mode"`
				RequiredTierLevel uint     `json:"required_tier_level"`
				RequiredPlanIDs   []uint64 `json:"required_plan_ids"`
				SupportsPaidOnce  bool     `json:"supports_paid_once"`
			} `json:"page_access"`
			Blocks []struct {
				Mode              string   `json:"mode"`
				RequiredTierLevel uint     `json:"required_tier_level"`
				RequiredPlanIDs   []uint64 `json:"required_plan_ids"`
				SupportsPaidOnce  bool     `json:"supports_paid_once"`
			} `json:"blocks"`
		} `json:"rules"`
	}
	readDoc(t, filepath.Join(cmsDir, "access-rules.json"), &accessDocJSON)
	if len(accessDocJSON.Rules) != 2+1+len(defaultReservedRoutes) {
		t.Fatalf("rules = %d, want %d", len(accessDocJSON.Rules), 2+1+len(defaultReservedRoutes))
	}
	foundHomeRule := false
	foundSubscriptionRule := false
	foundMixedRule := false
	for _, rule := range accessDocJSON.Rules {
		switch rule.RoutePath {
		case "/":
			if rule.PageAccess.Mode == "public" {
				foundHomeRule = true
			}
		case "/posts/protected/":
			if rule.PageAccess.Mode == "subscription_required" && rule.PageAccess.RequiredTierLevel == 0 && len(rule.PageAccess.RequiredPlanIDs) == 1 && rule.PageAccess.RequiredPlanIDs[0] == 12 {
				foundSubscriptionRule = true
			}
		case "/posts/mixed/":
			if rule.PageAccess.Mode == "mixed_blocks" &&
				rule.PageAccess.SupportsPaidOnce &&
				rule.PageAccess.RequiredTierLevel == 2 &&
				len(rule.PageAccess.RequiredPlanIDs) == 1 &&
				rule.PageAccess.RequiredPlanIDs[0] == 12 &&
				len(rule.Blocks) == 2 &&
				len(rule.Blocks[1].RequiredPlanIDs) == 1 &&
				rule.Blocks[1].RequiredPlanIDs[0] == 12 {
				foundMixedRule = true
			}
		}
	}
	if !foundHomeRule {
		t.Fatalf("expected home public rule in access-rules.json")
	}
	if !foundSubscriptionRule {
		t.Fatalf("expected subscription_required content rule in access-rules.json")
	}
	if !foundMixedRule {
		t.Fatalf("expected mixed_blocks content rule in access-rules.json")
	}

	moduleBody, err := os.ReadFile(filepath.Join(plan.MaterializedDir, "config", "_default", "module.yaml"))
	if err != nil {
		t.Fatalf("read module.yaml: %v", err)
	}
	if !strings.Contains(string(moduleBody), "path: cms-runtime") {
		t.Fatalf("module.yaml missing cms-runtime import:\n%s", string(moduleBody))
	}

	gateBody, err := os.ReadFile(filepath.Join(plan.MaterializedDir, "layouts", "partials", "cms", "subscribe_cta.html"))
	if err != nil {
		t.Fatalf("read subscribe_cta.html: %v", err)
	}
	if !strings.Contains(string(gateBody), ".Site.Data.cms.commerce") {
		t.Fatalf("subscribe_cta.html should consume runtime commerce data:\n%s", string(gateBody))
	}
	purchaseBody, err := os.ReadFile(filepath.Join(plan.MaterializedDir, "layouts", "partials", "cms", "purchase_cta.html"))
	if err != nil {
		t.Fatalf("read purchase_cta.html: %v", err)
	}
	if !strings.Contains(string(purchaseBody), "content_id={{ $contentID }}") || !strings.Contains(string(purchaseBody), "return_to={{ $returnTo | urlquery }}") {
		t.Fatalf("purchase_cta.html should pass content_id and return_to context:\n%s", string(purchaseBody))
	}
}

func TestWriteRuntimeOverlayDataPrefersRuntimeSourceDir(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	plan := &BuildWorkspacePlan{
		RuntimeSourceDir: filepath.Join(root, "runtime-source"),
		MaterializedDir:  filepath.Join(root, "materialized"),
	}
	if err := os.MkdirAll(plan.RuntimeSourceDir, 0o755); err != nil {
		t.Fatalf("mkdir runtime source: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(plan.MaterializedDir, "config", "_default"), 0o755); err != nil {
		t.Fatalf("mkdir materialized config: %v", err)
	}

	framework := NewBuildFramework(FrameworkConfig{})
	if err := framework.writeRuntimeOverlayData(FrameworkBuildRequest{}, plan, nil, routesDocument{}, accessRulesDocument{}); err != nil {
		t.Fatalf("writeRuntimeOverlayData: %v", err)
	}

	if _, err := os.Stat(filepath.Join(plan.RuntimeSourceDir, "data", "cms", "auth.json")); err != nil {
		t.Fatalf("runtime source auth.json missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(plan.RuntimeSourceDir, "themes", "cms-runtime", "theme.toml")); err != nil {
		t.Fatalf("runtime source theme.toml missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(plan.MaterializedDir, "data", "cms", "auth.json")); !os.IsNotExist(err) {
		t.Fatalf("materialized should not receive direct runtime write, got err=%v", err)
	}
}

func TestWriteRuntimeOverlayDataRejectsMaterializedWritesInOverlayMode(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	plan := &BuildWorkspacePlan{
		BuildInputMode:   BuildInputModeOverlay,
		BaseSourceDir:    filepath.Join(root, "base"),
		MaterializedDir:  filepath.Join(root, "materialized"),
		OverlaySourceDir: filepath.Join(root, "overlay"),
	}
	if err := os.MkdirAll(plan.MaterializedDir, 0o755); err != nil {
		t.Fatalf("mkdir materialized: %v", err)
	}

	framework := NewBuildFramework(FrameworkConfig{})
	err := framework.writeRuntimeOverlayData(FrameworkBuildRequest{}, plan, nil, routesDocument{}, accessRulesDocument{})
	if err == nil {
		t.Fatalf("expected workspace overlay runtime write to reject direct materialized fallback")
	}
	if !strings.Contains(err.Error(), "workspace overlay build requires runtime source dir") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func readDoc(t *testing.T, path string, target any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatalf("unmarshal %s: %v", path, err)
	}
}
