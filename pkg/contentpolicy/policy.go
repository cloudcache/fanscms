// Package contentpolicy centralizes the definition of "publicly visible" content
// so the REST API, static builder, sitemap and RSS all agree. Keeping this in one
// place prevents a single surface from leaking hidden/scheduled/expired articles.
package contentpolicy

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// SQLPredicate returns an alias-prefixed SQL boolean expression for public
// visibility. It uses exactly two `?` placeholders, both bound to "now"
// (scheduled_at <= now, expired_at > now).
//
// Pass alias "c" (or "contents"); pass "" for an unqualified predicate.
func SQLPredicate(alias string) string {
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}
	return fmt.Sprintf(
		"%[1]sstatus = 'published' AND %[1]sdeleted_at IS NULL AND (%[1]svisibility IS NULL OR %[1]svisibility <> 'hidden') AND (%[1]sscheduled_at IS NULL OR %[1]sscheduled_at <= ?) AND (%[1]sexpired_at IS NULL OR %[1]sexpired_at > ?)",
		prefix,
	)
}

// Visible applies the same policy to an in-memory record.
func Visible(status, visibility string, deleted bool, scheduledAt, expiredAt *time.Time, now time.Time) bool {
	if status != "published" || deleted {
		return false
	}
	if visibility == "hidden" {
		return false
	}
	if scheduledAt != nil && scheduledAt.After(now) {
		return false
	}
	if expiredAt != nil && !expiredAt.After(now) {
		return false
	}
	return true
}

// Protection is the unified access classification for a content visibility.
// It is shared by the Go SSG, the Hugo contract builder and the router so every
// engine gates the same way.
type Protection struct {
	Protected        bool
	Mode             string // public | login_required | paid_once | subscription_required | tier_required
	RequiresLogin    bool
	SupportsPaidOnce bool
}

// ProtectionFor maps a page-level visibility to its access mode.
func ProtectionFor(visibility string) Protection {
	switch strings.ToLower(strings.TrimSpace(visibility)) {
	case "", "public":
		return Protection{Mode: "public"}
	case "login_required":
		return Protection{Protected: true, Mode: "login_required", RequiresLogin: true}
	case "subscribed", "subscribers_only", "subscription_required":
		return Protection{Protected: true, Mode: "subscription_required"}
	case "tier_required":
		return Protection{Protected: true, Mode: "tier_required"}
	case "purchased":
		return Protection{Protected: true, Mode: "paid_once", SupportsPaidOnce: true}
	default:
		// hidden/unknown: not emitted by builds (hidden is excluded upstream).
		return Protection{Mode: "public"}
	}
}

// Requirement is the page-level access requirement parsed from a content's
// access_policy / pricing_rule JSON. It is used by every gate (REST, markdown,
// router) so tier/plan checks cannot drift between surfaces.
type Requirement struct {
	TierSlug  string
	PlanSlugs []string
}

type requirementJSON struct {
	RequiredTier string   `json:"required_tier"`
	PlanIDs      []string `json:"plan_ids"`
}

// ParseRequirement extracts the required tier slug and plan slugs. The registry
// stores required_tier on access_policy (falling back to pricing_rule) and
// plan_ids on pricing_rule (falling back to access_policy).
func ParseRequirement(accessPolicy, pricingRule string) Requirement {
	var ap, pr requirementJSON
	if strings.TrimSpace(accessPolicy) != "" {
		_ = json.Unmarshal([]byte(accessPolicy), &ap)
	}
	if strings.TrimSpace(pricingRule) != "" {
		_ = json.Unmarshal([]byte(pricingRule), &pr)
	}

	req := Requirement{TierSlug: strings.TrimSpace(ap.RequiredTier)}
	if req.TierSlug == "" {
		req.TierSlug = strings.TrimSpace(pr.RequiredTier)
	}
	slugs := pr.PlanIDs
	if len(slugs) == 0 {
		slugs = ap.PlanIDs
	}
	seen := make(map[string]struct{}, len(slugs))
	for _, slug := range slugs {
		slug = strings.TrimSpace(slug)
		if slug == "" {
			continue
		}
		if _, ok := seen[slug]; ok {
			continue
		}
		seen[slug] = struct{}{}
		req.PlanSlugs = append(req.PlanSlugs, slug)
	}
	return req
}
