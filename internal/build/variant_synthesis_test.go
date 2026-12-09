package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildVariantPlanDetectsModesFromContractsAndHTML(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	for path, body := range map[string]string{
		filepath.Join(root, "posts", "public", "index.html"):    "<html><body>public</body></html>",
		filepath.Join(root, "posts", "members", "index.html"):   "<html><body>members</body></html>",
		filepath.Join(root, "posts", "mixed", "index.html"):     "<html><body>free<cms-paid-start></cms-paid-start>paid<cms-paid-end></cms-paid-end></body></html>",
		filepath.Join(root, "static", "app.css"):                "body{}",
		filepath.Join(root, "posts", "broken", "index.html"):    "<html><body>broken",
		filepath.Join(root, "posts", "commented", "index.html"): "<html><body><!-- paid -->secret<!-- /paid --></body></html>",
		filepath.Join(root, "posts", "neutral", "details.html"): "<html><body>details</body></html>",
		filepath.Join(root, "posts", "neutral", "details.txt"):  "skip",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", path, err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	routesDoc := routesDocument{
		Routes: []routeEntry{
			{
				RouteID:    "members",
				RoutePath:  "/posts/members/",
				RouteKind:  "content",
				PublicPath: filepath.ToSlash(filepath.Join("public", "posts", "members", "index.html")),
			},
			{
				RouteID:    "mixed",
				RoutePath:  "/posts/mixed/",
				RouteKind:  "content",
				PublicPath: filepath.ToSlash(filepath.Join("public", "posts", "mixed", "index.html")),
			},
		},
	}
	accessDoc := accessRulesDocument{
		Rules: []accessRuleRecord{
			{
				RuleID:    "members",
				RoutePath: "/posts/members/",
				PageAccess: pageAccessRule{
					Mode: "login_required",
				},
			},
			{
				RuleID:    "mixed",
				RoutePath: "/posts/mixed/",
				PageAccess: pageAccessRule{
					Mode: "mixed_blocks",
				},
				Blocks: []blockAccessRule{{BlockID: "b1"}},
			},
		},
	}
	plan, err := buildVariantPlan(root, routesDoc, accessDoc)
	if err != nil {
		t.Fatalf("buildVariantPlan: %v", err)
	}

	if got := plan["posts/public/index.html"].Mode; got != variantModePublicOnly {
		t.Fatalf("public mode = %q, want %q", got, variantModePublicOnly)
	}
	if got := plan["posts/members/index.html"].Mode; got != variantModeFullPageBlur {
		t.Fatalf("members mode = %q, want %q", got, variantModeFullPageBlur)
	}
	if got := plan["posts/members/index.html"].AccessMode; got != "login_required" {
		t.Fatalf("members access mode = %q, want login_required", got)
	}
	if got := plan["posts/mixed/index.html"].Mode; got != variantModeMixedBlocks {
		t.Fatalf("mixed mode = %q, want %q", got, variantModeMixedBlocks)
	}
	if !plan["posts/mixed/index.html"].ExpectedBlockGating {
		t.Fatalf("mixed route should keep expected block gating")
	}
	if got := plan["posts/commented/index.html"].Mode; got != variantModeMixedBlocks {
		t.Fatalf("commented mode = %q, want %q", got, variantModeMixedBlocks)
	}
	if _, ok := plan["static/app.css"]; ok {
		t.Fatalf("non-html assets should not appear in variant plan")
	}
}

func TestSynthesizeVariantPlanBlursWholePageWhenMixedBlocksLoseMarkers(t *testing.T) {
	t.Parallel()

	srcDir := t.TempDir()
	dstDir := t.TempDir()
	rel := filepath.Join("posts", "mixed", "index.html")
	original := "<html><body><h1>Guide</h1><p>paid secret content</p></body></html>"
	path := filepath.Join(srcDir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}

	framework := NewBuildFramework(FrameworkConfig{})
	paidPages, err := framework.synthesizeVariantPlan(srcDir, dstDir, map[string]variantRoutePlan{
		filepath.ToSlash(rel): {
			RelPath:             filepath.ToSlash(rel),
			Mode:                variantModeMixedBlocks,
			ExpectedMode:        variantModeMixedBlocks,
			AccessMode:          "mixed_blocks",
			HasInlineMarkers:    false,
			ExpectedBlockGating: true,
		},
	})
	if err != nil {
		t.Fatalf("synthesizeVariantPlan: %v", err)
	}
	if !paidPages[filepath.ToSlash(rel)] {
		t.Fatalf("expected mixed page to be tracked as paid")
	}

	publicBody, err := os.ReadFile(filepath.Join(dstDir, "public", rel))
	if err != nil {
		t.Fatalf("read public output: %v", err)
	}
	publicText := string(publicBody)
	if strings.Contains(publicText, "paid secret content") {
		t.Fatalf("public variant leaked original paid content:\n%s", publicText)
	}
	if !strings.Contains(publicText, "██") && !strings.Contains(publicText, "••") {
		t.Fatalf("public variant should be blurred when markers are missing:\n%s", publicText)
	}
}
