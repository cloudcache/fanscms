package content

import (
	"fmt"
	"strings"
	"testing"
)

func TestBuildVisualEditorContentProfile(t *testing.T) {
	meta := `{"show_toc":true,"hero":"wide","hero_image":"/hero.png"}`
	access := `{"required_tier":"pro"}`
	logical := "docs/guide/index.md"
	bundle := "leaf"
	section := "docs"
	content := &Content{
		UUID:                "uuid-11",
		Slug:                "guide",
		Visibility:          "tier_required",
		AccessPolicy:        &access,
		MetaJSON:            &meta,
		LogicalPath:         &logical,
		BundleKind:          &bundle,
		SectionPath:         &section,
		Layout:              "landing",
		WorkspaceRevisionID: ptrUint64Content(91),
	}
	markdown := "## Guide\nintro\n<cms-paid-start type=\"paid\" tier=\"pro\"></cms-paid-start>\npaid\n<cms-paid-end type=\"paid\"></cms-paid-end>\n<!-- paid_once -->\nbuy\n<!-- /paid_once -->\n"

	profile := BuildVisualEditorContentProfile(content, markdown)
	if profile.ContentID != "uuid-11" {
		t.Fatalf("content id = %q", profile.ContentID)
	}
	if profile.RoutePath != "/docs/guide/" {
		t.Fatalf("route path = %q", profile.RoutePath)
	}
	if len(profile.Components) != 4 {
		t.Fatalf("components = %d", len(profile.Components))
	}
	if profile.Components[0].Kind != "hero" || !profile.Components[0].Enabled {
		t.Fatalf("hero component = %#v", profile.Components[0])
	}
	if profile.Components[1].Kind != "toc" || !profile.Components[1].Enabled {
		t.Fatalf("toc component = %#v", profile.Components[1])
	}
	if profile.Components[2].Kind != "article_blocks" || profile.Components[2].PaidBlockCount != 2 {
		t.Fatalf("article component = %#v", profile.Components[2])
	}
	if profile.Components[3].Kind != "cta" || !profile.Components[3].Enabled {
		t.Fatalf("gate component = %#v", profile.Components[3])
	}
	if len(profile.Blocks) != 4 {
		t.Fatalf("blocks = %#v", profile.Blocks)
	}
	if profile.Blocks[0].Kind != "heading" || profile.Blocks[0].Label != "Guide" {
		t.Fatalf("heading block = %#v", profile.Blocks[0])
	}
	if profile.Blocks[1].Kind != "paragraph" {
		t.Fatalf("paragraph block = %#v", profile.Blocks[1])
	}
	if mode := profile.Blocks[2].Metadata["mode"]; mode != "paid" {
		t.Fatalf("paid block mode = %#v", mode)
	}
	if mode := profile.Blocks[3].Metadata["mode"]; mode != "paid_once" {
		t.Fatalf("paid_once block mode = %#v", mode)
	}
}

func ptrUint64Content(v uint64) *uint64 { return &v }

func TestBuildVisualEditorUpdateRequestAccessGateWritesPricingRule(t *testing.T) {
	t.Parallel()

	req, err := BuildVisualEditorUpdateRequest(&Content{}, "access_gate", map[string]interface{}{
		"visibility":    "tier_required",
		"access_policy": map[string]interface{}{"required_tier": "pro"},
		"pricing_rule":  map[string]interface{}{"plan_ids": []string{"pro-monthly"}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if req.Visibility != "tier_required" {
		t.Fatalf("visibility = %q", req.Visibility)
	}
	if string(req.AccessPolicy) != `{"required_tier":"pro"}` {
		t.Fatalf("access policy = %s", string(req.AccessPolicy))
	}
	if string(req.PricingRule) != `{"plan_ids":["pro-monthly"]}` {
		t.Fatalf("pricing rule = %s", string(req.PricingRule))
	}
}

func TestExtractVisualEditorMarkdown(t *testing.T) {
	t.Parallel()

	markdown, editable, err := ExtractVisualEditorMarkdown("article_blocks", map[string]interface{}{
		"markdown": "# Hello\n\nworld",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !editable {
		t.Fatalf("expected editable markdown component")
	}
	if markdown != "# Hello\n\nworld" {
		t.Fatalf("markdown = %q", markdown)
	}
}

func TestBuildVisualEditorBlocks(t *testing.T) {
	t.Parallel()

	markdown := "## Intro\nbody\n{{< callout type=\"warning\" title=\"注意\" >}}\nwarn\n{{< /callout >}}\n<!-- paid -->\nsecret\n<!-- /paid -->\n### Pro\n<!-- paid tier=pro -->\npro\n<!-- /paid -->\n{{< embed url=\"https://example.com/demo\" title=\"Demo\" >}}\n<!-- paid_once -->\nbuy\n<!-- /paid_once -->"
	blocks := buildVisualEditorBlocks(markdown)
	if len(blocks) != 8 {
		t.Fatalf("blocks = %#v", blocks)
	}
	if blocks[0].Kind != "heading" || blocks[0].Label != "Intro" {
		t.Fatalf("first block = %#v", blocks[0])
	}
	if blocks[1].Kind != "paragraph" || blocks[1].Metadata["inner"] != "body" {
		t.Fatalf("second block = %#v", blocks[1])
	}
	if blocks[2].Kind != "callout" || blocks[2].Metadata["name"] != "callout" {
		t.Fatalf("third block = %#v", blocks[2])
	}
	if blocks[2].Metadata["has_inner"] != true || blocks[2].Metadata["inner"] != "warn" {
		t.Fatalf("callout inner metadata = %#v", blocks[2])
	}
	if blocks[3].Kind != "paid_block" || blocks[3].Metadata["mode"] != "paid" {
		t.Fatalf("fourth block = %#v", blocks[3])
	}
	if blocks[3].Metadata["has_inner"] != true || blocks[3].Metadata["inner"] != "secret" {
		t.Fatalf("paid block inner metadata = %#v", blocks[3])
	}
	if blocks[4].Kind != "heading" || blocks[4].Label != "Pro" {
		t.Fatalf("fifth block = %#v", blocks[4])
	}
	if blocks[5].Metadata["tier"] != "pro" {
		t.Fatalf("tier block = %#v", blocks[5])
	}
	if blocks[6].Kind != "embed" || blocks[6].Metadata["name"] != "embed" {
		t.Fatalf("embed block = %#v", blocks[6])
	}
	if blocks[7].Metadata["mode"] != "paid_once" {
		t.Fatalf("paid_once block = %#v", blocks[7])
	}
}

func TestBuildVisualEditorBlocks_Table(t *testing.T) {
	t.Parallel()

	markdown := "before\n\n| Name | Price |\n| --- | ---: |\n| Pro | 99 |\n| Plus | 199 |\n\nafter\n"
	blocks := buildVisualEditorBlocks(markdown)
	found := false
	for _, block := range blocks {
		if block.Kind == "table" {
			found = true
			if block.Metadata["has_inner"] != true {
				t.Fatalf("expected table block to expose has_inner, got %#v", block)
			}
			if !strings.Contains(fmt.Sprint(block.Metadata["inner"]), "| Name | Price |") {
				t.Fatalf("expected table inner metadata, got %#v", block)
			}
		}
	}
	if !found {
		t.Fatalf("expected table block in %#v", blocks)
	}
}

func TestBuildVisualEditorBlocks_Paragraph(t *testing.T) {
	t.Parallel()

	markdown := "## Intro\n\n这是一段普通正文。\n第二行正文。\n\n| Name | Price |\n| --- | --- |\n| Pro | 99 |\n"
	blocks := buildVisualEditorBlocks(markdown)
	found := false
	for _, block := range blocks {
		if block.Kind == "paragraph" {
			found = true
			if block.Metadata["has_inner"] != true {
				t.Fatalf("expected paragraph block to expose has_inner, got %#v", block)
			}
			if !strings.Contains(fmt.Sprint(block.Metadata["inner"]), "这是一段普通正文") {
				t.Fatalf("expected paragraph inner metadata, got %#v", block)
			}
		}
	}
	if !found {
		t.Fatalf("expected paragraph block in %#v", blocks)
	}
}

func TestApplyVisualEditorBlockOperationMovePaidBlock(t *testing.T) {
	t.Parallel()

	markdown := "before\n\n<!-- paid -->\nA\n<!-- /paid -->\n\nmiddle\n\n<!-- paid_once -->\nB\n<!-- /paid_once -->\n\nafter\n"
	next, handled, err := ApplyVisualEditorBlockOperation("article_blocks", markdown, map[string]interface{}{
		"block_operation": map[string]interface{}{
			"action":    "move",
			"block_id":  "paid-block-2",
			"direction": "up",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !handled {
		t.Fatalf("expected handled operation")
	}
	firstIdx := strings.Index(next, "<!-- paid_once -->")
	secondIdx := strings.Index(next, "<!-- paid -->")
	if firstIdx < 0 || secondIdx < 0 || firstIdx > secondIdx {
		t.Fatalf("expected paid_once block moved before paid block, got:\n%s", next)
	}
}

func TestApplyVisualEditorBlockOperationUpdatePaidBlock(t *testing.T) {
	t.Parallel()

	markdown := "before\n<!-- paid tier=pro -->\nsecret\n<!-- /paid -->\nafter\n"
	next, handled, err := ApplyVisualEditorBlockOperation("article_blocks", markdown, map[string]interface{}{
		"block_operation": map[string]interface{}{
			"action":   "update",
			"block_id": "paid-block-1",
			"fields": map[string]interface{}{
				"mode":  "paid_once",
				"inner": "updated body",
			},
		},
	})
	if err != nil {
		t.Fatalf("unexpected paid update error: %v", err)
	}
	if !handled {
		t.Fatalf("expected handled paid update")
	}
	if !strings.Contains(next, "<!-- paid_once -->") || strings.Contains(next, "tier=pro") {
		t.Fatalf("expected paid block mode switched to paid_once, got:\n%s", next)
	}
	if !strings.Contains(next, "\nupdated body\n<!-- /paid_once -->") {
		t.Fatalf("expected paid block inner updated, got:\n%s", next)
	}
}

func TestApplyVisualEditorBlockOperationMoveHeadingSection(t *testing.T) {
	t.Parallel()

	markdown := "## One\nalpha\n### Child\nnested\n## Two\nbeta\n## Three\ngamma\n"
	next, handled, err := ApplyVisualEditorBlockOperation("article_blocks", markdown, map[string]interface{}{
		"block_operation": map[string]interface{}{
			"action":    "move",
			"block_id":  "heading-3",
			"direction": "up",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !handled {
		t.Fatalf("expected handled operation")
	}
	firstIdx := strings.Index(next, "## Two")
	secondIdx := strings.Index(next, "## One")
	thirdIdx := strings.Index(next, "## Three")
	if !(firstIdx >= 0 && secondIdx > firstIdx && thirdIdx > secondIdx) {
		t.Fatalf("expected heading section moved before previous same-level heading, got:\n%s", next)
	}
	if !strings.Contains(next, "### Child\nnested") {
		t.Fatalf("expected child heading to stay with parent section, got:\n%s", next)
	}
}

func TestApplyVisualEditorBlockOperationUpdateHeading(t *testing.T) {
	t.Parallel()

	markdown := "## Old Title\nalpha\n### Child\nnested\n"
	next, handled, err := ApplyVisualEditorBlockOperation("article_blocks", markdown, map[string]interface{}{
		"block_operation": map[string]interface{}{
			"action":   "update",
			"block_id": "heading-1",
			"fields": map[string]interface{}{
				"title": "New Title",
			},
		},
	})
	if err != nil {
		t.Fatalf("unexpected heading update error: %v", err)
	}
	if !handled {
		t.Fatalf("expected handled heading update")
	}
	if !strings.Contains(next, "## New Title") {
		t.Fatalf("expected updated heading, got:\n%s", next)
	}
	if !strings.Contains(next, "### Child\nnested") {
		t.Fatalf("expected nested content preserved, got:\n%s", next)
	}
}

func TestApplyVisualEditorBlockOperationUpdateHeadingLevel(t *testing.T) {
	t.Parallel()

	markdown := "## Old Title\nalpha\n### Child\nnested\n"
	next, handled, err := ApplyVisualEditorBlockOperation("article_blocks", markdown, map[string]interface{}{
		"block_operation": map[string]interface{}{
			"action":   "update",
			"block_id": "heading-1",
			"fields": map[string]interface{}{
				"level": 3,
			},
		},
	})
	if err != nil {
		t.Fatalf("unexpected heading level update error: %v", err)
	}
	if !handled {
		t.Fatalf("expected handled heading level update")
	}
	if !strings.Contains(next, "### Old Title") {
		t.Fatalf("expected updated heading level, got:\n%s", next)
	}
	if !strings.Contains(next, "### Child\nnested") {
		t.Fatalf("expected nested content preserved, got:\n%s", next)
	}
}

func TestApplyVisualEditorBlockOperationUpdateHeadingLevelToH6(t *testing.T) {
	t.Parallel()

	markdown := "## Deep Title\nalpha\n"
	next, handled, err := ApplyVisualEditorBlockOperation("article_blocks", markdown, map[string]interface{}{
		"block_operation": map[string]interface{}{
			"action":   "update",
			"block_id": "heading-1",
			"fields": map[string]interface{}{
				"level": 6,
			},
		},
	})
	if err != nil {
		t.Fatalf("unexpected heading level update error: %v", err)
	}
	if !handled {
		t.Fatalf("expected handled heading level update")
	}
	if !strings.Contains(next, "###### Deep Title") {
		t.Fatalf("expected updated heading level to H6, got:\n%s", next)
	}
}

func TestApplyVisualEditorBlockOperationMoveShortcodeBlock(t *testing.T) {
	t.Parallel()

	markdown := "before\n\n{{< callout type=\"warning\" title=\"A\" >}}\nalpha\n{{< /callout >}}\n\nbetween\n\n{{< embed url=\"https://example.com/demo\" title=\"Demo\" >}}\n\nafter\n"
	next, handled, err := ApplyVisualEditorBlockOperation("article_blocks", markdown, map[string]interface{}{
		"block_operation": map[string]interface{}{
			"action":    "move",
			"block_id":  "shortcode-2",
			"direction": "up",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !handled {
		t.Fatalf("expected handled operation")
	}
	firstIdx := strings.Index(next, "{{< embed")
	secondIdx := strings.Index(next, "{{< callout")
	if firstIdx < 0 || secondIdx < 0 || firstIdx > secondIdx {
		t.Fatalf("expected embed shortcode moved before callout shortcode, got:\n%s", next)
	}
}

func TestApplyVisualEditorBlockOperationRemoveBlocks(t *testing.T) {
	t.Parallel()

	paidMarkdown := "before\n<!-- paid -->\nsecret\n<!-- /paid -->\nafter\n"
	next, handled, err := ApplyVisualEditorBlockOperation("article_blocks", paidMarkdown, map[string]interface{}{
		"block_operation": map[string]interface{}{
			"action":   "remove",
			"block_id": "paid-block-1",
		},
	})
	if err != nil {
		t.Fatalf("unexpected paid remove error: %v", err)
	}
	if !handled || strings.Contains(next, "<!-- paid -->") {
		t.Fatalf("expected paid block removed, got:\n%s", next)
	}

	headingMarkdown := "## One\nalpha\n## Two\nbeta\n"
	next, handled, err = ApplyVisualEditorBlockOperation("article_blocks", headingMarkdown, map[string]interface{}{
		"block_operation": map[string]interface{}{
			"action":   "remove",
			"block_id": "heading-1",
		},
	})
	if err != nil {
		t.Fatalf("unexpected heading remove error: %v", err)
	}
	if !handled || strings.Contains(next, "## One") {
		t.Fatalf("expected heading section removed, got:\n%s", next)
	}

	shortcodeMarkdown := "{{< callout type=\"warning\" title=\"A\" >}}\nalpha\n{{< /callout >}}\nbody\n"
	next, handled, err = ApplyVisualEditorBlockOperation("article_blocks", shortcodeMarkdown, map[string]interface{}{
		"block_operation": map[string]interface{}{
			"action":   "remove",
			"block_id": "shortcode-1",
		},
	})
	if err != nil {
		t.Fatalf("unexpected shortcode remove error: %v", err)
	}
	if !handled || strings.Contains(next, "{{< callout") {
		t.Fatalf("expected shortcode block removed, got:\n%s", next)
	}
}

func TestApplyVisualEditorBlockOperationUpdateShortcodeBlock(t *testing.T) {
	t.Parallel()

	markdown := "{{< callout type=\"warning\" title=\"Old\" >}}\nalpha\n{{< /callout >}}\n\n{{< embed url=\"https://example.com/demo\" title=\"Demo\" >}}\n"
	next, handled, err := ApplyVisualEditorBlockOperation("article_blocks", markdown, map[string]interface{}{
		"block_operation": map[string]interface{}{
			"action":   "update",
			"block_id": "shortcode-1",
			"fields": map[string]interface{}{
				"title": "New title",
				"type":  "info",
			},
		},
	})
	if err != nil {
		t.Fatalf("unexpected shortcode update error: %v", err)
	}
	if !handled {
		t.Fatalf("expected handled operation")
	}
	if !strings.Contains(next, `{{< callout title="New title" type="info" >}}`) {
		t.Fatalf("expected callout shortcode updated, got:\n%s", next)
	}
	if !strings.Contains(next, "\nalpha\n{{< /callout >}}") {
		t.Fatalf("expected shortcode inner content preserved, got:\n%s", next)
	}

	next, handled, err = ApplyVisualEditorBlockOperation("article_blocks", next, map[string]interface{}{
		"block_operation": map[string]interface{}{
			"action":   "update",
			"block_id": "shortcode-2",
			"fields": map[string]interface{}{
				"url":   "https://example.com/new",
				"title": "Updated Demo",
			},
		},
	})
	if err != nil {
		t.Fatalf("unexpected embed update error: %v", err)
	}
	if !handled {
		t.Fatalf("expected handled embed operation")
	}
	if !strings.Contains(next, `{{< embed title="Updated Demo" url="https://example.com/new" >}}`) {
		t.Fatalf("expected embed shortcode updated, got:\n%s", next)
	}

	next, handled, err = ApplyVisualEditorBlockOperation("article_blocks", markdown, map[string]interface{}{
		"block_operation": map[string]interface{}{
			"action":   "update",
			"block_id": "shortcode-1",
			"fields": map[string]interface{}{
				"inner": "updated body",
			},
		},
	})
	if err != nil {
		t.Fatalf("unexpected shortcode inner update error: %v", err)
	}
	if !handled {
		t.Fatalf("expected handled inner update")
	}
	if !strings.Contains(next, "\nupdated body\n{{< /callout >}}") {
		t.Fatalf("expected shortcode inner updated, got:\n%s", next)
	}
}

func TestApplyVisualEditorBlockOperationUpdateTableBlock(t *testing.T) {
	t.Parallel()

	markdown := "before\n\n| Name | Price |\n| --- | ---: |\n| Pro | 99 |\n\nafter\n"
	next, handled, err := ApplyVisualEditorBlockOperation("article_blocks", markdown, map[string]interface{}{
		"block_operation": map[string]interface{}{
			"action":   "update",
			"block_id": "table-1",
			"fields": map[string]interface{}{
				"inner": "| Name | Price |\n| --- | ---: |\n| Pro | 199 |\n| Plus | 299 |",
			},
		},
	})
	if err != nil {
		t.Fatalf("unexpected table update error: %v", err)
	}
	if !handled {
		t.Fatalf("expected handled table update")
	}
	if !strings.Contains(next, "| Pro | 199 |") || !strings.Contains(next, "| Plus | 299 |") {
		t.Fatalf("expected updated table content, got:\n%s", next)
	}
}

func TestApplyVisualEditorBlockOperationUpdateParagraphBlock(t *testing.T) {
	t.Parallel()

	markdown := "## Intro\n\n原始正文。\n第二行。\n\n结尾。\n"
	next, handled, err := ApplyVisualEditorBlockOperation("article_blocks", markdown, map[string]interface{}{
		"block_operation": map[string]interface{}{
			"action":   "update",
			"block_id": "paragraph-1",
			"fields": map[string]interface{}{
				"inner": "更新后的正文。\n仍然两行。",
			},
		},
	})
	if err != nil {
		t.Fatalf("unexpected paragraph update error: %v", err)
	}
	if !handled {
		t.Fatalf("expected handled paragraph update")
	}
	if !strings.Contains(next, "更新后的正文。\n仍然两行。") {
		t.Fatalf("expected updated paragraph content, got:\n%s", next)
	}
}
