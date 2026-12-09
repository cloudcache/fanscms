// Package entitlement centralises the "may this user read this page" decision so
// the REST API, the markdown endpoint and the static router all enforce the same
// policy (subscription / tier / one-time purchase / platform subscription).
package entitlement

import (
	"strings"
	"time"

	"cms/pkg/contentpolicy"

	"gorm.io/gorm"
)

// activeSubscriptionStatuses are the visitor-subscription states that grant
// access. past_due is included to match the rest of the platform.
const visitorActiveStatuses = "('active','trialing','grace_period','past_due')"

// VisitorEntitlement is a user's current standing with one creator site.
type VisitorEntitlement struct {
	UserID          uint64
	TenantID        uint64
	HasSubscription bool
	MaxTierLevel    uint
	PlanIDs         map[uint64]struct{}
}

// LoadVisitorEntitlement loads the visitor's active subscriptions for a tenant.
func LoadVisitorEntitlement(db *gorm.DB, userID, tenantID uint64) VisitorEntitlement {
	out := VisitorEntitlement{UserID: userID, TenantID: tenantID, PlanIDs: map[uint64]struct{}{}}
	if db == nil || userID == 0 || tenantID == 0 {
		return out
	}
	type row struct {
		PlanID    uint64 `gorm:"column:plan_id"`
		TierLevel uint   `gorm:"column:tier_level"`
	}
	var rows []row
	db.Raw(`
		SELECT vs.plan_id AS plan_id, COALESCE(vp.tier_level, 0) AS tier_level
		FROM visitor_subscriptions vs
		LEFT JOIN visitor_plans vp ON vp.id = vs.plan_id
		WHERE vs.user_id = ? AND vs.tenant_id = ?
		  AND vs.status IN `+visitorActiveStatuses+`
		  AND (vs.status IN ('grace_period','past_due') OR vs.expires_at IS NULL OR vs.expires_at > ?)
	`, userID, tenantID, time.Now()).Scan(&rows)
	for _, r := range rows {
		out.HasSubscription = true
		if r.PlanID > 0 {
			out.PlanIDs[r.PlanID] = struct{}{}
		}
		if r.TierLevel > out.MaxTierLevel {
			out.MaxTierLevel = r.TierLevel
		}
	}
	return out
}

// HasPlatformSubscription reports whether the user holds an active platform
// subscription (used for tenant-0 / platform content).
func HasPlatformSubscription(db *gorm.DB, userID uint64) bool {
	if db == nil || userID == 0 {
		return false
	}
	var count int64
	db.Raw(`
		SELECT COUNT(*) FROM subscriptions
		WHERE user_id = ? AND status IN ('active','trialing','grace_period','past_due')
		  AND (status IN ('grace_period','past_due') OR expires_at IS NULL OR expires_at > ?)
	`, userID, time.Now()).Scan(&count)
	return count > 0
}

// HasCompletedPurchase reports whether the user bought this content.
func HasCompletedPurchase(db *gorm.DB, userID, contentID uint64) bool {
	if db == nil || userID == 0 || contentID == 0 {
		return false
	}
	var count int64
	db.Raw(`SELECT COUNT(*) FROM content_purchases
		WHERE user_id = ? AND content_id = ? AND status = 'completed'`, userID, contentID).Scan(&count)
	return count > 0
}

// ResolveTierLevel maps a tier slug to its numeric level for a tenant.
func ResolveTierLevel(db *gorm.DB, tenantID uint64, slug string) uint {
	slug = strings.TrimSpace(slug)
	if db == nil || tenantID == 0 || slug == "" {
		return 0
	}
	var level uint
	db.Raw(`SELECT COALESCE(tier_level, 0) FROM visitor_plans
		WHERE tenant_id = ? AND slug = ? AND status = 'active' LIMIT 1`, tenantID, slug).Scan(&level)
	return level
}

// ResolvePlanIDs maps plan slugs to active visitor-plan IDs for a tenant.
func ResolvePlanIDs(db *gorm.DB, tenantID uint64, slugs []string) []uint64 {
	if db == nil || tenantID == 0 || len(slugs) == 0 {
		return nil
	}
	var ids []uint64
	db.Raw(`SELECT id FROM visitor_plans
		WHERE tenant_id = ? AND status = 'active' AND slug IN ?`, tenantID, slugs).Scan(&ids)
	return ids
}

func hasAnyPlan(active map[uint64]struct{}, required []uint64) bool {
	for _, id := range required {
		if _, ok := active[id]; ok {
			return true
		}
	}
	return false
}

// CanAccessVisibility is the single page-level access policy. It returns
// (allowed, reason). The reason is a stable short string used by handlers to
// decide between 404 and 403.
func CanAccessVisibility(db *gorm.DB, visibility string, tenantID, contentID, userID uint64, req contentpolicy.Requirement) (bool, string) {
	switch strings.ToLower(strings.TrimSpace(visibility)) {
	case "", "public":
		return true, ""
	case "hidden":
		return false, "hidden"
	case "login_required":
		if userID == 0 {
			return false, "login_required"
		}
		return true, ""
	case "subscribed", "subscribers_only", "subscription_required":
		if userID == 0 {
			return false, "subscription_required"
		}
		if len(req.PlanSlugs) > 0 {
			ent := LoadVisitorEntitlement(db, userID, tenantID)
			if hasAnyPlan(ent.PlanIDs, ResolvePlanIDs(db, tenantID, req.PlanSlugs)) {
				return true, ""
			}
			return false, "plan_required"
		}
		if tenantID == 0 {
			if HasPlatformSubscription(db, userID) {
				return true, ""
			}
			return false, "subscription_required"
		}
		if LoadVisitorEntitlement(db, userID, tenantID).HasSubscription {
			return true, ""
		}
		return false, "subscription_required"
	case "tier_required":
		if userID == 0 {
			return false, "tier_required"
		}
		if len(req.PlanSlugs) > 0 {
			ent := LoadVisitorEntitlement(db, userID, tenantID)
			if hasAnyPlan(ent.PlanIDs, ResolvePlanIDs(db, tenantID, req.PlanSlugs)) {
				return true, ""
			}
			return false, "plan_required"
		}
		level := ResolveTierLevel(db, tenantID, req.TierSlug)
		if level > 0 {
			if LoadVisitorEntitlement(db, userID, tenantID).MaxTierLevel >= level {
				return true, ""
			}
			return false, "tier_required"
		}
		// No tier mapping (e.g. platform content): any active subscription counts.
		if tenantID == 0 {
			if HasPlatformSubscription(db, userID) {
				return true, ""
			}
			return false, "tier_required"
		}
		if LoadVisitorEntitlement(db, userID, tenantID).HasSubscription {
			return true, ""
		}
		return false, "tier_required"
	case "purchased":
		if userID == 0 {
			return false, "purchase_required"
		}
		if HasCompletedPurchase(db, userID, contentID) {
			return true, ""
		}
		return false, "purchase_required"
	default:
		if userID == 0 {
			return false, "login_required"
		}
		return true, ""
	}
}
