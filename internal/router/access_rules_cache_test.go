package router

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAccessRulesCacheLoadsRuleByRoutePath(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	slugDir := filepath.Join(root, "@alice")
	if err := os.MkdirAll(slugDir, 0o755); err != nil {
		t.Fatalf("mkdir tenant dir: %v", err)
	}
	body := `{
  "rules": [
    {
      "rule_id": "route-123",
      "route_path": "/posts/hello/",
      "content_id": 12,
      "page_access": {
        "mode": "tier_required",
        "requires_login": true,
        "required_tier_level": 2,
        "supports_paid_once": false
      },
      "blocks": []
    }
  ]
}`
	if err := os.WriteFile(filepath.Join(slugDir, "access-rules.json"), []byte(body), 0o644); err != nil {
		t.Fatalf("write access-rules.json: %v", err)
	}

	cache := newAccessRulesCache(root, time.Minute)
	rule := cache.getRule("alice", "/posts/hello/")
	if rule == nil {
		t.Fatalf("expected route rule")
	}
	if rule.RuleID != "route-123" || rule.PageAccess.RequiredTierLevel != 2 {
		t.Fatalf("unexpected rule: %+v", *rule)
	}
}
