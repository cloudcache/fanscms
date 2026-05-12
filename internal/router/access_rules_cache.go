package router

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type accessRulesCache struct {
	mu         sync.RWMutex
	entries    map[string]*accessRulesCacheEntry
	ttl        time.Duration
	publicRoot string
}

type accessRulesCacheEntry struct {
	rules     map[string]routeAccessRule
	expiresAt time.Time
}

type accessRulesDocument struct {
	Rules []routeAccessRule `json:"rules"`
}

type routeAccessRule struct {
	RuleID     string `json:"rule_id"`
	RoutePath  string `json:"route_path"`
	ContentID  uint64 `json:"content_id,omitempty"`
	PageAccess struct {
		Mode              string `json:"mode"`
		RequiresLogin     bool   `json:"requires_login"`
		RequiredTierLevel uint   `json:"required_tier_level"`
		SupportsPaidOnce  bool   `json:"supports_paid_once"`
	} `json:"page_access"`
}

func newAccessRulesCache(publicRoot string, ttl time.Duration) *accessRulesCache {
	return &accessRulesCache{
		entries:    make(map[string]*accessRulesCacheEntry),
		ttl:        ttl,
		publicRoot: publicRoot,
	}
}

func (c *accessRulesCache) getRule(slug, routePath string) *routeAccessRule {
	c.mu.RLock()
	e, ok := c.entries[slug]
	if ok && time.Now().Before(e.expiresAt) {
		c.mu.RUnlock()
		return lookupRouteRule(e.rules, routePath)
	}
	c.mu.RUnlock()

	rules := c.reload(slug)
	return lookupRouteRule(rules, routePath)
}

func (c *accessRulesCache) reload(slug string) map[string]routeAccessRule {
	path := filepath.Join(c.publicRoot, "@"+slug, "access-rules.json")
	body, err := os.ReadFile(path)
	if err != nil {
		log.Printf("[router] access rules load failed for %q: %v", slug, err)
		c.mu.Lock()
		c.entries[slug] = &accessRulesCacheEntry{
			rules:     nil,
			expiresAt: time.Now().Add(5 * time.Second),
		}
		c.mu.Unlock()
		return nil
	}

	var doc accessRulesDocument
	if err := json.Unmarshal(body, &doc); err != nil {
		log.Printf("[router] access rules decode failed for %q: %v", slug, err)
		c.mu.Lock()
		c.entries[slug] = &accessRulesCacheEntry{
			rules:     nil,
			expiresAt: time.Now().Add(5 * time.Second),
		}
		c.mu.Unlock()
		return nil
	}

	rules := make(map[string]routeAccessRule, len(doc.Rules))
	for _, rule := range doc.Rules {
		if route := normalizeRoutePath(rule.RoutePath); route != "" {
			rules[route] = rule
		}
	}

	c.mu.Lock()
	c.entries[slug] = &accessRulesCacheEntry{
		rules:     rules,
		expiresAt: time.Now().Add(c.ttl),
	}
	c.mu.Unlock()
	return rules
}

func lookupRouteRule(rules map[string]routeAccessRule, routePath string) *routeAccessRule {
	if len(rules) == 0 {
		return nil
	}
	routePath = normalizeRoutePath(routePath)
	if routePath == "" {
		return nil
	}
	if rule, ok := rules[routePath]; ok {
		cp := rule
		return &cp
	}
	return nil
}

func normalizeRoutePath(routePath string) string {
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
