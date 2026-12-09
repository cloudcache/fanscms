package router

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
)

// accessCheckParams holds the parameters extracted from a manifest entry
// for the backend access-check call.
type accessCheckParams struct {
	TenantID  uint64
	RoutePath string
	RuleID    string
}

// checkAccess determines whether the current request has permission to view
// the full version of a protected page. It extracts the visitor's JWT token
// and calls the cms-server internal access-check API.
//
// On any error (timeout, network, bad response) it returns false,
// causing the router to serve the blur version (fail-safe).
func (r *Router) checkAccess(req *http.Request, params accessCheckParams) bool {
	token := extractToken(req)
	if token == "" {
		return false // anonymous → blur
	}

	ctx, cancel := context.WithTimeout(req.Context(), r.cfg.AccessCheckTimeout)
	defer cancel()

	query := url.Values{}
	query.Set("tenant_id", fmt.Sprintf("%d", params.TenantID))
	if strings.TrimSpace(params.RoutePath) != "" {
		query.Set("route_path", params.RoutePath)
	}
	if strings.TrimSpace(params.RuleID) != "" {
		query.Set("rule_id", params.RuleID)
	}
	checkURL := fmt.Sprintf("http://%s/api/v1/internal/router/access-check?%s", r.cfg.BackendAddr, query.Encode())

	checkReq, err := http.NewRequestWithContext(ctx, http.MethodGet, checkURL, nil)
	if err != nil {
		log.Printf("[router] access-check request build failed: %v", err)
		return false
	}
	checkReq.Header.Set("Authorization", "Bearer "+token)
	if r.cfg.InternalKey != "" {
		checkReq.Header.Set("X-Internal-Key", r.cfg.InternalKey)
	}

	resp, err := r.httpClient.Do(checkReq)
	if err != nil {
		log.Printf("[router] access-check call failed: %v", err)
		return false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return false
	}

	var result struct {
		Allowed bool   `json:"allowed"`
		Reason  string `json:"reason"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		log.Printf("[router] access-check decode failed: %v", err)
		return false
	}
	return result.Allowed
}

func accessRuleID(rule *routeAccessRule) string {
	if rule == nil {
		return ""
	}
	return strings.TrimSpace(rule.RuleID)
}

// extractToken gets the visitor's JWT from Cookie or Authorization header.
func extractToken(req *http.Request) string {
	// 1. Try Authorization header
	if auth := req.Header.Get("Authorization"); auth != "" {
		if strings.HasPrefix(auth, "Bearer ") {
			return strings.TrimPrefix(auth, "Bearer ")
		}
	}

	// 2. Try cookie (visitor_token or access_token)
	for _, name := range []string{"visitor_token", "access_token"} {
		if c, err := req.Cookie(name); err == nil && c.Value != "" {
			return c.Value
		}
	}

	return ""
}
