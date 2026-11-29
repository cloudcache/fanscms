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

// A rebuild rewrites access-rules.json; the router must pick it up on mtime change
// instead of waiting for the TTL to expire.
func TestAccessRulesCacheReloadsOnFileChange(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	slugDir := filepath.Join(root, "@alice")
	if err := os.MkdirAll(slugDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	path := filepath.Join(slugDir, "access-rules.json")
	write := func(ruleID string) {
		body := `{"rules":[{"rule_id":"` + ruleID + `","route_path":"/posts/hello/","page_access":{"mode":"public"}}]}`
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
	}

	write("rule-1")
	cache := newAccessRulesCache(root, time.Hour)
	if r := cache.getRule("alice", "/posts/hello/"); r == nil || r.RuleID != "rule-1" {
		t.Fatalf("initial rule = %+v, want rule-1", r)
	}

	write("rule-2")
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(path, future, future); err != nil {
		t.Fatalf("chtimes: %v", err)
	}
	if r := cache.getRule("alice", "/posts/hello/"); r == nil || r.RuleID != "rule-2" {
		t.Fatalf("after rewrite rule = %+v, want rule-2", r)
	}
}
