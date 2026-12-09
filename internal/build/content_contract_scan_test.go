package build

import (
	"path/filepath"
	"strings"
	"testing"

	"cms/internal/render"
)

func TestBuildContractDocumentsPrefersWorkspaceContentScan(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	plan := &BuildWorkspacePlan{
		BuildInputMode:   BuildInputModeOverlay,
		BaseSourceDir:    filepath.Join(root, "base"),
		OverlaySourceDir: filepath.Join(root, "overlay"),
	}
	contentPath := filepath.Join(plan.OverlaySourceDir, "content", "posts", "scanned", "index.md")
	body := convertPaidMarkers("intro\n<!-- paid tier=pro -->secret<!-- /paid -->\n")
	fm := map[string]interface{}{
		"title":         "Scanned",
		"slug":          "scanned",
		"content_id":    42,
		"language":      "zh",
		"layout":        "landing",
		"access_policy": "subscription_required",
		"plan_ids":      []string{"pro"},
	}
	if err := writeFrontMatter(contentPath, fm, body); err != nil {
		t.Fatalf("writeFrontMatter: %v", err)
	}

	framework := NewBuildFramework(FrameworkConfig{})
	req := FrameworkBuildRequest{
		PreFetched: &render.PreFetchedData{
			TierLevels: map[string]uint{"pro": 2},
			VisitorPlans: []render.VisitorPlanRecord{
				{ID: 22, Slug: "pro", TierLevel: 2},
			},
		},
	}

	routesDoc, accessDoc, err := framework.buildContractDocuments(req, plan, nil)
	if err != nil {
		t.Fatalf("buildContractDocuments: %v", err)
	}
	if len(routesDoc.Routes) == 0 {
		t.Fatalf("expected scanned routes")
	}
	if len(accessDoc.Rules) == 0 {
		t.Fatalf("expected scanned access rules")
	}

	var foundContent bool
	for _, route := range routesDoc.Routes {
		if route.RoutePath == "/posts/scanned/" {
			foundContent = true
			if route.ContentID != 42 {
				t.Fatalf("content_id = %d, want 42", route.ContentID)
			}
			if route.Layout != "landing" {
				t.Fatalf("layout = %q, want landing", route.Layout)
			}
			if !route.Protected {
				t.Fatalf("expected scanned route to be protected")
			}
		}
	}
	if !foundContent {
		t.Fatalf("expected scanned content route")
	}

	var foundRule bool
	for _, rule := range accessDoc.Rules {
		if rule.RoutePath == "/posts/scanned/" {
			foundRule = true
			if rule.PageAccess.Mode != "subscription_required" {
				t.Fatalf("mode = %q, want subscription_required", rule.PageAccess.Mode)
			}
			if rule.PageAccess.RequiredTierLevel != 2 {
				t.Fatalf("required_tier_level = %d, want 2", rule.PageAccess.RequiredTierLevel)
			}
			if len(rule.PageAccess.RequiredPlanIDs) != 1 || rule.PageAccess.RequiredPlanIDs[0] != 22 {
				t.Fatalf("required_plan_ids = %#v, want [22]", rule.PageAccess.RequiredPlanIDs)
			}
			if len(rule.Blocks) != 1 {
				t.Fatalf("blocks = %d, want 1", len(rule.Blocks))
			}
		}
	}
	if !foundRule {
		t.Fatalf("expected scanned access rule")
	}
}

func TestBuildContractDocumentsReadsWorkspaceHomeLayout(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	plan := &BuildWorkspacePlan{
		BuildInputMode:   BuildInputModeOverlay,
		BaseSourceDir:    filepath.Join(root, "base"),
		OverlaySourceDir: filepath.Join(root, "overlay"),
	}
	if err := writeFrontMatter(filepath.Join(plan.BaseSourceDir, "content", "_index.md"), map[string]interface{}{
		"title":  "Base Home",
		"layout": "base-home",
	}, "base"); err != nil {
		t.Fatalf("write base home: %v", err)
	}
	if err := writeFrontMatter(filepath.Join(plan.OverlaySourceDir, "content", "_index.md"), map[string]interface{}{
		"title":  "Overlay Home",
		"layout": "home",
	}, "overlay"); err != nil {
		t.Fatalf("write overlay home: %v", err)
	}

	framework := NewBuildFramework(FrameworkConfig{})
	routesDoc, _, err := framework.buildContractDocuments(FrameworkBuildRequest{}, plan, nil)
	if err != nil {
		t.Fatalf("buildContractDocuments: %v", err)
	}

	for _, route := range routesDoc.Routes {
		if route.RoutePath == "/" && route.RouteKind == "system" {
			if route.Layout != "home" {
				t.Fatalf("home route layout = %q, want home", route.Layout)
			}
			return
		}
	}
	t.Fatalf("home system route not found")
}

func TestBuildContractDocumentsScansBaseAndOverlaySources(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	plan := &BuildWorkspacePlan{
		BuildInputMode:   BuildInputModeOverlay,
		BaseSourceDir:    filepath.Join(root, "base"),
		OverlaySourceDir: filepath.Join(root, "overlay"),
	}

	baseBody := convertPaidMarkers("base\n<!-- paid -->secret<!-- /paid -->\n")
	if err := writeFrontMatter(filepath.Join(plan.BaseSourceDir, "content", "posts", "base-only", "index.md"), map[string]interface{}{
		"title":         "Base Only",
		"slug":          "base-only",
		"content_id":    11,
		"language":      "zh",
		"layout":        "single",
		"access_policy": "login_required",
	}, baseBody); err != nil {
		t.Fatalf("write base base-only: %v", err)
	}
	if err := writeFrontMatter(filepath.Join(plan.BaseSourceDir, "content", "posts", "shared", "index.md"), map[string]interface{}{
		"title":         "Base Shared",
		"slug":          "shared",
		"content_id":    12,
		"language":      "zh",
		"layout":        "base-layout",
		"access_policy": "public",
	}, "base"); err != nil {
		t.Fatalf("write base shared: %v", err)
	}
	if err := writeFrontMatter(filepath.Join(plan.OverlaySourceDir, "content", "posts", "shared", "index.md"), map[string]interface{}{
		"title":         "Overlay Shared",
		"slug":          "shared",
		"content_id":    13,
		"language":      "zh",
		"layout":        "overlay-layout",
		"access_policy": "public",
	}, "overlay"); err != nil {
		t.Fatalf("write overlay shared: %v", err)
	}

	framework := NewBuildFramework(FrameworkConfig{})
	routesDoc, accessDoc, err := framework.buildContractDocuments(FrameworkBuildRequest{}, plan, nil)
	if err != nil {
		t.Fatalf("buildContractDocuments: %v", err)
	}

	var foundBaseOnly bool
	var foundShared bool
	for _, route := range routesDoc.Routes {
		switch route.RoutePath {
		case "/posts/base-only/":
			foundBaseOnly = true
			if route.ContentID != 11 {
				t.Fatalf("base-only content_id = %d, want 11", route.ContentID)
			}
		case "/posts/shared/":
			foundShared = true
			if route.ContentID != 13 {
				t.Fatalf("shared content_id = %d, want overlay id 13", route.ContentID)
			}
			if route.Layout != "overlay-layout" {
				t.Fatalf("shared layout = %q, want overlay-layout", route.Layout)
			}
		}
	}
	if !foundBaseOnly {
		t.Fatalf("expected base-only route from source/base")
	}
	if !foundShared {
		t.Fatalf("expected shared route from overlay override")
	}

	ruleCount := 0
	for _, rule := range accessDoc.Rules {
		if rule.RoutePath == "/posts/base-only/" || rule.RoutePath == "/posts/shared/" {
			ruleCount++
		}
	}
	if ruleCount != 2 {
		t.Fatalf("route rules = %d, want 2", ruleCount)
	}
}

func TestBuildContractDocumentsScansStandaloneMarkdownPages(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	plan := &BuildWorkspacePlan{
		BuildInputMode:   BuildInputModeOverlay,
		BaseSourceDir:    filepath.Join(root, "base"),
		OverlaySourceDir: filepath.Join(root, "overlay"),
	}
	if err := writeFrontMatter(filepath.Join(plan.OverlaySourceDir, "content", "posts", "plain.md"), map[string]interface{}{
		"title":         "Plain Page",
		"slug":          "plain",
		"content_id":    77,
		"language":      "zh",
		"access_policy": "subscription_required",
	}, "secret body"); err != nil {
		t.Fatalf("write plain page: %v", err)
	}

	framework := NewBuildFramework(FrameworkConfig{})
	routesDoc, accessDoc, err := framework.buildContractDocuments(FrameworkBuildRequest{}, plan, nil)
	if err != nil {
		t.Fatalf("buildContractDocuments: %v", err)
	}

	var foundRoute bool
	for _, route := range routesDoc.Routes {
		if route.RoutePath == "/posts/plain/" {
			foundRoute = true
			if route.ContentID != 77 {
				t.Fatalf("content_id = %d, want 77", route.ContentID)
			}
			if !route.Protected {
				t.Fatalf("standalone protected page must be marked protected")
			}
		}
	}
	if !foundRoute {
		t.Fatalf("expected standalone .md page route /posts/plain/")
	}

	var foundRule bool
	for _, rule := range accessDoc.Rules {
		if rule.RoutePath == "/posts/plain/" {
			foundRule = true
			if rule.PageAccess.Mode != "subscription_required" {
				t.Fatalf("mode = %q, want subscription_required", rule.PageAccess.Mode)
			}
		}
	}
	if !foundRule {
		t.Fatalf("expected access rule for standalone .md page")
	}
}

func TestBuildContractDocumentsOverlayModeRequiresWorkspaceContentScan(t *testing.T) {
	t.Parallel()

	framework := NewBuildFramework(FrameworkConfig{})
	plan := &BuildWorkspacePlan{
		BuildInputMode:   BuildInputModeOverlay,
		BaseSourceDir:    filepath.Join(t.TempDir(), "base"),
		OverlaySourceDir: filepath.Join(t.TempDir(), "overlay"),
	}
	contents := []render.ContentRecord{
		{ID: 88, Slug: "legacy-only", Type: "post", Visibility: "public", Status: "published", Language: "zh"},
	}

	_, _, err := framework.buildContractDocuments(FrameworkBuildRequest{}, plan, contents)
	if err == nil {
		t.Fatalf("expected workspace overlay build to reject contents fallback")
	}
	if got := err.Error(); !strings.Contains(got, "workspace contract scan found no content files") {
		t.Fatalf("unexpected error: %v", err)
	}
}
