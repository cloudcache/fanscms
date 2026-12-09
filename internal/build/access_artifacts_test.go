package build

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"cms/internal/render"
)

func TestWriteAccessArtifactsWritesContracts(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	contentBase := filepath.Join(root, "content-files")
	if err := os.MkdirAll(contentBase, 0o755); err != nil {
		t.Fatalf("mkdir content base: %v", err)
	}
	if err := os.WriteFile(filepath.Join(contentBase, "mixed.md"), []byte("intro\n<!-- paid_once -->secret<!-- /paid_once -->\n<!-- paid tier=pro -->pro<!-- /paid -->"), 0o644); err != nil {
		t.Fatalf("write mixed.md: %v", err)
	}
	revisionID := uint64(12)
	plan := &BuildWorkspacePlan{
		TenantID:            3,
		TenantSlug:          "bruce",
		WorkspaceRevisionID: &revisionID,
		BuildInputMode:      BuildInputModeOverlay,
		BaseSourceDir:       filepath.Join(root, "source", "base"),
		OverlaySourceDir:    filepath.Join(root, "source", "overlay"),
		MaterializedDir:     filepath.Join(root, "materialized"),
		FinalOutputDir:      filepath.Join(root, "final"),
		ManifestDir:         filepath.Join(root, "manifest"),
	}
	if err := os.MkdirAll(plan.FinalOutputDir, 0o755); err != nil {
		t.Fatalf("mkdir final: %v", err)
	}
	if err := os.MkdirAll(plan.ManifestDir, 0o755); err != nil {
		t.Fatalf("mkdir manifest: %v", err)
	}
	for _, dir := range []string{
		filepath.Join(plan.MaterializedDir, "themes", "active", "layouts", "_default"),
		filepath.Join(plan.MaterializedDir, "themes", "cms-runtime", "layouts"),
		filepath.Join(plan.FinalOutputDir, "public", "posts", "hello"),
		filepath.Join(plan.FinalOutputDir, "public", "posts", "members-only"),
		filepath.Join(plan.FinalOutputDir, "public", "posts", "mixed-access"),
		filepath.Join(plan.FinalOutputDir, "protected", "blur", "posts", "members-only"),
		filepath.Join(plan.FinalOutputDir, "protected", "blur", "posts", "mixed-access"),
		filepath.Join(plan.FinalOutputDir, "protected", "full", "posts", "members-only"),
		filepath.Join(plan.FinalOutputDir, "protected", "full", "posts", "mixed-access"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	for path, body := range map[string]string{
		filepath.Join(plan.MaterializedDir, "themes", "active", "layouts", "_default", "single.html"):  "single",
		filepath.Join(plan.MaterializedDir, "themes", "cms-runtime", "layouts", "index.html"):          "home",
		filepath.Join(plan.FinalOutputDir, "public", "index.html"):                                     "home",
		filepath.Join(plan.FinalOutputDir, "public", "posts", "hello", "index.html"):                   "hello",
		filepath.Join(plan.FinalOutputDir, "public", "posts", "members-only", "index.html"):            "members",
		filepath.Join(plan.FinalOutputDir, "public", "posts", "mixed-access", "index.html"):            "mixed",
		filepath.Join(plan.FinalOutputDir, "protected", "blur", "posts", "members-only", "index.html"): "members-blur",
		filepath.Join(plan.FinalOutputDir, "protected", "blur", "posts", "mixed-access", "index.html"): "mixed-blur",
		filepath.Join(plan.FinalOutputDir, "protected", "full", "posts", "members-only", "index.html"): "members-full",
		filepath.Join(plan.FinalOutputDir, "protected", "full", "posts", "mixed-access", "index.html"): "mixed-full",
	} {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	if err := os.WriteFile(filepath.Join(plan.MaterializedDir, "go.mod"), []byte("module demo\n"), 0o644); err != nil {
		t.Fatalf("write materialized go.mod: %v", err)
	}
	if err := os.WriteFile(filepath.Join(plan.MaterializedDir, "package.json"), []byte(`{"name":"demo"}`), 0o644); err != nil {
		t.Fatalf("write materialized package.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(plan.MaterializedDir, "package-lock.json"), []byte(`{"lockfileVersion":3}`), 0o644); err != nil {
		t.Fatalf("write materialized package-lock.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(plan.MaterializedDir, "postcss.config.js"), []byte("module.exports = {};"), 0o644); err != nil {
		t.Fatalf("write materialized postcss config: %v", err)
	}
	if err := os.WriteFile(filepath.Join(plan.MaterializedDir, "tailwind.config.js"), []byte("module.exports = {};"), 0o644); err != nil {
		t.Fatalf("write materialized tailwind config: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(plan.MaterializedDir, ".hugo-mod", "gopath", "pkg", "mod"), 0o755); err != nil {
		t.Fatalf("mkdir module cache dir: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(plan.MaterializedDir, ".frontend-cache", "npm"), 0o755); err != nil {
		t.Fatalf("mkdir frontend cache dir: %v", err)
	}
	for _, binary := range []string{"node", "npm", "postcss", "tailwindcss"} {
		path := filepath.Join(plan.MaterializedDir, "node_modules", ".bin", binary)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", path, err)
		}
		if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	now := time.Now()
	contents := []render.ContentRecord{
		{
			ID:          1,
			Title:       "Hello",
			Slug:        "hello",
			Type:        "post",
			Visibility:  "public",
			Status:      "published",
			Language:    "zh",
			PublishedAt: &now,
		},
		{
			ID:          2,
			Title:       "Members",
			Slug:        "members-only",
			Type:        "post",
			Visibility:  "login_required",
			Status:      "published",
			Language:    "zh",
			PublishedAt: &now,
		},
		{
			ID:            3,
			Title:         "Mixed",
			Slug:          "mixed-access",
			Type:          "post",
			Visibility:    "public",
			Status:        "published",
			Language:      "zh",
			PublishedAt:   &now,
			BlockFilePath: "mixed.md",
		},
	}
	req := FrameworkBuildRequest{
		TenantID:   3,
		TenantSlug: "bruce",
		TenantCfg: &render.TenantBuildConfig{
			TenantID:  3,
			Slug:      "bruce",
			Language:  "zh",
			ThemeName: "PaperMod",
		},
		PreFetched: &render.PreFetchedData{
			TierLevels: map[string]uint{"pro": 2},
			VisitorPlans: []render.VisitorPlanRecord{
				{ID: 21, Slug: "starter", TierLevel: 0},
				{ID: 22, Slug: "pro", TierLevel: 2},
			},
		},
	}

	framework := NewBuildFramework(FrameworkConfig{
		ContentBase: contentBase,
		HugoCfg: HugoConfig{
			GoProxy:     "https://goproxy.cn,direct",
			NPMRegistry: "https://registry.npmmirror.com",
		},
	})
	templateHits := []TemplateMetric{
		{Template: "layouts/_default/single.html", TotalCount: 3, CachedCount: 0, CachePotential: 0, PercentCached: 0},
		{Template: "layouts/index.html", TotalCount: 1, CachedCount: 0, CachePotential: 0, PercentCached: 0},
	}
	for _, file := range []struct {
		path string
		fm   map[string]interface{}
		body string
	}{
		{
			path: filepath.Join(plan.OverlaySourceDir, "content", "posts", "hello", "index.md"),
			fm: map[string]interface{}{
				"title":         "Hello",
				"slug":          "hello",
				"content_id":    1,
				"language":      "zh",
				"access_policy": "public",
			},
			body: "hello",
		},
		{
			path: filepath.Join(plan.OverlaySourceDir, "content", "posts", "members-only", "index.md"),
			fm: map[string]interface{}{
				"title":         "Members",
				"slug":          "members-only",
				"content_id":    2,
				"language":      "zh",
				"access_policy": "login_required",
			},
			body: "members",
		},
		{
			path: filepath.Join(plan.OverlaySourceDir, "content", "posts", "mixed-access", "index.md"),
			fm: map[string]interface{}{
				"title":         "Mixed",
				"slug":          "mixed-access",
				"content_id":    3,
				"language":      "zh",
				"access_policy": "public",
			},
			body: convertPaidMarkers("intro\n<!-- paid_once -->secret<!-- /paid_once -->\n<!-- paid tier=pro -->pro<!-- /paid -->"),
		},
	} {
		if err := writeFrontMatter(file.path, file.fm, file.body); err != nil {
			t.Fatalf("writeFrontMatter %s: %v", file.path, err)
		}
	}
	routesDoc, accessDoc, err := framework.buildContractDocuments(req, plan, contents)
	if err != nil {
		t.Fatalf("buildContractDocuments: %v", err)
	}
	if err := framework.writeAccessArtifacts(req, plan, routesDoc, accessDoc, "PaperMod", "hugo-test", templateHits); err != nil {
		t.Fatalf("writeAccessArtifacts: %v", err)
	}

	type manifestCheck struct {
		ManifestVersion int `json:"manifest_version"`
		Entries         []struct {
			RoutePath     string `json:"route_path"`
			Visibility    string `json:"visibility"`
			ReservedRoute bool   `json:"reserved_route"`
		} `json:"entries"`
		ReservedRoutes []struct {
			RoutePath string `json:"route_path"`
		} `json:"reserved_routes"`
	}
	type routesCheck struct {
		Routes []struct {
			RoutePath     string `json:"route_path"`
			Protected     bool   `json:"protected"`
			ReservedRoute bool   `json:"reserved_route"`
		} `json:"routes"`
	}
	type accessCheck struct {
		Rules []struct {
			RoutePath  string `json:"route_path"`
			PageAccess struct {
				Mode              string   `json:"mode"`
				RequiresLogin     bool     `json:"requires_login"`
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
	type metadataCheck struct {
		Routes []struct {
			RoutePath              string   `json:"route_path"`
			LogicalPath            string   `json:"logical_path"`
			SourcePath             string   `json:"source_path"`
			SourceLayer            string   `json:"source_layer"`
			ContractSource         string   `json:"contract_source"`
			TemplateOrigin         string   `json:"template_origin"`
			TemplateHitPath        string   `json:"template_hit_path"`
			TemplateCandidates     []string `json:"template_candidates"`
			ResolvedLayout         string   `json:"resolved_layout"`
			TemplateResolutionMode string   `json:"template_resolution_mode"`
			TemplateMetricMatched  bool     `json:"template_metric_matched"`
			TemplateMetricKey      string   `json:"template_metric_key"`
			TemplateConfidence     string   `json:"template_confidence"`
			TemplateRenderCount    int      `json:"template_render_count"`
			TemplateCachedCount    int      `json:"template_cached_count"`
			PublicExists           bool     `json:"public_exists"`
			BlurExists             bool     `json:"blur_exists"`
			FullExists             bool     `json:"full_exists"`
		} `json:"routes"`
	}
	type summaryCheck struct {
		RequiresHugoModules         bool   `json:"requires_hugo_modules"`
		RequiresModuleMounts        bool   `json:"requires_module_mounts"`
		RequiresCustomOutputs       bool   `json:"requires_custom_outputs"`
		ModuleEnvironmentPrepared   bool   `json:"module_environment_prepared"`
		GoProxyConfigured           bool   `json:"go_proxy_configured"`
		NPMRegistryConfigured       bool   `json:"npm_registry_configured"`
		RequiresNode                bool   `json:"requires_node"`
		RequiresPostCSS             bool   `json:"requires_postcss"`
		RequiresTailwind            bool   `json:"requires_tailwind"`
		FrontendInstallRequired     bool   `json:"frontend_install_required"`
		FrontendInstallStrategy     string `json:"frontend_install_strategy"`
		FrontendEnvironmentPrepared bool   `json:"frontend_environment_prepared"`
		NodeBinaryAvailable         bool   `json:"node_binary_available"`
		NPMBinaryAvailable          bool   `json:"npm_binary_available"`
		PostCSSBinaryAvailable      bool   `json:"postcss_binary_available"`
		TailwindBinaryAvailable     bool   `json:"tailwind_binary_available"`
		ActiveThemeTemplatesUsed    int    `json:"active_theme_templates_used"`
		CMSRuntimeTemplatesUsed     int    `json:"cms_runtime_templates_used"`
		FallbackHits                int    `json:"fallback_hits"`
		MaterializedHash            string `json:"materialized_hash"`
	}
	type templateHitsCheck struct {
		Templates []struct {
			Template   string `json:"template"`
			TotalCount int    `json:"total_count"`
		} `json:"templates"`
	}

	readJSON := func(path string, target any) {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if err := json.Unmarshal(data, target); err != nil {
			t.Fatalf("unmarshal %s: %v", path, err)
		}
	}

	var manifestDoc manifestCheck
	readJSON(filepath.Join(plan.FinalOutputDir, "manifest.v2.json"), &manifestDoc)
	if manifestDoc.ManifestVersion != 2 {
		t.Fatalf("manifest version = %d, want 2", manifestDoc.ManifestVersion)
	}
	if len(manifestDoc.Entries) != 4 {
		t.Fatalf("manifest entries = %d, want 4", len(manifestDoc.Entries))
	}
	if len(manifestDoc.ReservedRoutes) == 0 {
		t.Fatalf("expected reserved routes in manifest")
	}
	foundAccountSubsReserved := false
	foundAccountPurchasesReserved := false
	for _, route := range manifestDoc.ReservedRoutes {
		switch route.RoutePath {
		case "/_cms/account/subscriptions":
			foundAccountSubsReserved = true
		case "/_cms/account/purchases":
			foundAccountPurchasesReserved = true
		}
	}
	if !foundAccountSubsReserved || !foundAccountPurchasesReserved {
		t.Fatalf("expected account reserved routes in manifest, got %#v", manifestDoc.ReservedRoutes)
	}

	var routeDoc routesCheck
	readJSON(filepath.Join(plan.FinalOutputDir, "routes.json"), &routeDoc)
	foundProtected := false
	foundReserved := false
	for _, route := range routeDoc.Routes {
		if route.RoutePath == "/posts/members-only/" && route.Protected {
			foundProtected = true
		}
		if route.ReservedRoute {
			foundReserved = true
		}
	}
	if !foundProtected {
		t.Fatalf("expected protected members route in routes.json")
	}
	if !foundReserved {
		t.Fatalf("expected reserved platform route in routes.json")
	}

	var accessDocJSON accessCheck
	readJSON(filepath.Join(plan.FinalOutputDir, "access-rules.json"), &accessDocJSON)
	foundHomeRule := false
	foundLoginRule := false
	foundMixedRule := false
	for _, rule := range accessDocJSON.Rules {
		if rule.RoutePath == "/" && rule.PageAccess.Mode == "public" {
			foundHomeRule = true
		}
		if rule.RoutePath == "/posts/members-only/" && rule.PageAccess.Mode == "login_required" && rule.PageAccess.RequiresLogin {
			foundLoginRule = true
		}
		if rule.RoutePath == "/posts/mixed-access/" &&
			rule.PageAccess.Mode == "mixed_blocks" &&
			rule.PageAccess.RequiredTierLevel == 2 &&
			len(rule.PageAccess.RequiredPlanIDs) == 1 &&
			rule.PageAccess.RequiredPlanIDs[0] == 22 &&
			rule.PageAccess.SupportsPaidOnce &&
			len(rule.Blocks) == 2 &&
			rule.Blocks[0].SupportsPaidOnce &&
			rule.Blocks[1].Mode == "tier_required" &&
			len(rule.Blocks[1].RequiredPlanIDs) == 1 &&
			rule.Blocks[1].RequiredPlanIDs[0] == 22 &&
			rule.Blocks[1].RequiredTierLevel == 2 {
			foundMixedRule = true
		}
	}
	if !foundLoginRule {
		t.Fatalf("expected login_required rule in access-rules.json")
	}
	if !foundHomeRule {
		t.Fatalf("expected home public rule in access-rules.json")
	}
	if !foundMixedRule {
		t.Fatalf("expected mixed_blocks rule with block contracts in access-rules.json")
	}

	if _, err := os.Stat(filepath.Join(plan.ManifestDir, "manifest.v2.json")); err != nil {
		t.Fatalf("revision manifest copy missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(plan.FinalOutputDir, "manifest.json")); err != nil {
		t.Fatalf("legacy manifest missing: %v", err)
	}

	var metadataDoc metadataCheck
	readJSON(filepath.Join(plan.FinalOutputDir, "route-metadata.json"), &metadataDoc)
	foundMixedMetadata := false
	foundHomeMetadata := false
	for _, route := range metadataDoc.Routes {
		if route.RoutePath == "/posts/mixed-access/" &&
			route.LogicalPath == "posts/mixed-access" &&
			route.SourcePath == "content/posts/mixed-access/index.md" &&
			route.SourceLayer == "overlay" &&
			route.ContractSource == "workspace_content_scan" &&
			route.TemplateOrigin == "active_theme" &&
			route.TemplateHitPath == "_default/single.html" &&
			route.ResolvedLayout == "_default/single.html" &&
			route.TemplateResolutionMode == "lookup_and_metric_exact" &&
			route.TemplateMetricMatched &&
			route.TemplateMetricKey == "_default/single.html" &&
			route.TemplateConfidence == "high" &&
			route.TemplateRenderCount == 3 &&
			route.TemplateCachedCount == 0 &&
			len(route.TemplateCandidates) > 0 &&
			route.PublicExists &&
			route.BlurExists &&
			route.FullExists {
			foundMixedMetadata = true
		}
		if route.RoutePath == "/" &&
			route.SourceLayer == "generated" &&
			route.ContractSource == "generated_system_route" &&
			route.TemplateOrigin == "cms_runtime" &&
			route.TemplateHitPath == "index.html" &&
			route.TemplateResolutionMode == "lookup_and_metric_exact" &&
			route.TemplateMetricMatched &&
			route.TemplateMetricKey == "index.html" &&
			route.TemplateConfidence == "high" &&
			route.TemplateRenderCount == 1 &&
			route.PublicExists {
			foundHomeMetadata = true
		}
	}
	if !foundMixedMetadata {
		t.Fatalf("expected mixed-access route metadata with active_theme origin and variant files")
	}
	if !foundHomeMetadata {
		t.Fatalf("expected home route metadata with cms_runtime origin")
	}

	var templateHitsDoc templateHitsCheck
	readJSON(filepath.Join(plan.FinalOutputDir, "template-hits.json"), &templateHitsDoc)
	if len(templateHitsDoc.Templates) != 2 || templateHitsDoc.Templates[0].Template == "" {
		t.Fatalf("expected template-hits.json to contain Hugo template metrics")
	}

	var summaryDoc summaryCheck
	readJSON(filepath.Join(plan.FinalOutputDir, "build-summary.json"), &summaryDoc)
	if summaryDoc.ActiveThemeTemplatesUsed != 3 {
		t.Fatalf("active_theme_templates_used = %d, want 3", summaryDoc.ActiveThemeTemplatesUsed)
	}
	if summaryDoc.CMSRuntimeTemplatesUsed != len(defaultReservedRoutes)+1 {
		t.Fatalf("cms_runtime_templates_used = %d, want %d", summaryDoc.CMSRuntimeTemplatesUsed, len(defaultReservedRoutes)+1)
	}
	if summaryDoc.FallbackHits != 1 {
		t.Fatalf("fallback_hits = %d, want 1", summaryDoc.FallbackHits)
	}
	if !summaryDoc.RequiresHugoModules {
		t.Fatalf("expected requires_hugo_modules in build-summary.json")
	}
	if summaryDoc.RequiresModuleMounts {
		t.Fatalf("requires_module_mounts should be false for this fixture")
	}
	if summaryDoc.RequiresCustomOutputs {
		t.Fatalf("requires_custom_outputs should be false for this fixture")
	}
	if !summaryDoc.ModuleEnvironmentPrepared {
		t.Fatalf("expected module_environment_prepared in build-summary.json")
	}
	if !summaryDoc.GoProxyConfigured || !summaryDoc.NPMRegistryConfigured {
		t.Fatalf("expected dependency mirror flags in build-summary.json: %+v", summaryDoc)
	}
	if !summaryDoc.RequiresNode || !summaryDoc.RequiresPostCSS || !summaryDoc.RequiresTailwind {
		t.Fatalf("expected frontend pipeline flags in build-summary.json: %+v", summaryDoc)
	}
	if summaryDoc.FrontendInstallRequired {
		t.Fatalf("frontend_install_required should be false when node_modules is already present: %+v", summaryDoc)
	}
	if summaryDoc.FrontendInstallStrategy != "npm_ci" {
		t.Fatalf("frontend_install_strategy = %q, want npm_ci", summaryDoc.FrontendInstallStrategy)
	}
	if !summaryDoc.FrontendEnvironmentPrepared {
		t.Fatalf("expected frontend_environment_prepared in build-summary.json")
	}
	if !summaryDoc.NodeBinaryAvailable || !summaryDoc.NPMBinaryAvailable || !summaryDoc.PostCSSBinaryAvailable || !summaryDoc.TailwindBinaryAvailable {
		t.Fatalf("expected frontend binary availability flags in build-summary.json: %+v", summaryDoc)
	}
	if summaryDoc.MaterializedHash == "" {
		t.Fatalf("expected materialized_hash in build-summary.json")
	}
}

func TestPruneMissingContentRoutesDropsUnbuiltPages(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "public", "built"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "public", "built", "index.html"), []byte("<html></html>"), 0o644); err != nil {
		t.Fatalf("write built page: %v", err)
	}

	routes := []routeEntry{
		{RoutePath: "/built/", RouteKind: "content", PublicPath: "public/built/index.html"},
		{RoutePath: "/quarantined/", RouteKind: "content", PublicPath: "public/quarantined/index.html"},
		{RoutePath: "/", RouteKind: "system"},
	}
	got := pruneMissingContentRoutes(root, routes)
	if len(got) != 2 {
		t.Fatalf("kept %d routes, want 2: %#v", len(got), got)
	}
	for _, route := range got {
		if route.RoutePath == "/quarantined/" {
			t.Fatalf("quarantined content route must be pruned")
		}
	}
}
