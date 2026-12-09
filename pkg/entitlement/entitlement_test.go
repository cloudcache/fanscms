package entitlement

import (
	"testing"
	"time"

	"cms/pkg/contentpolicy"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	for _, stmt := range []string{
		`CREATE TABLE visitor_subscriptions (id INTEGER PRIMARY KEY, user_id INTEGER, tenant_id INTEGER, plan_id INTEGER, status TEXT, expires_at DATETIME)`,
		`CREATE TABLE visitor_plans (id INTEGER PRIMARY KEY, tenant_id INTEGER, slug TEXT, tier_level INTEGER, status TEXT)`,
		`CREATE TABLE content_purchases (id INTEGER PRIMARY KEY, user_id INTEGER, content_id INTEGER, status TEXT)`,
		`CREATE TABLE subscriptions (id INTEGER PRIMARY KEY, user_id INTEGER, status TEXT, expires_at DATETIME)`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("create table: %v", err)
		}
	}
	return db
}

func TestTierRequiredEnforcesLevel(t *testing.T) {
	db := openDB(t)
	db.Exec(`INSERT INTO visitor_plans (id, tenant_id, slug, tier_level, status) VALUES (1, 10, 'basic', 1, 'active'), (2, 10, 'pro', 2, 'active')`)
	db.Exec(`INSERT INTO visitor_subscriptions (user_id, tenant_id, plan_id, status) VALUES (100, 10, 1, 'active')`)

	req := contentpolicy.Requirement{TierSlug: "pro"}
	if allowed, _ := CanAccessVisibility(db, "tier_required", 10, 50, 100, req); allowed {
		t.Fatalf("basic-tier subscriber must not access tier_required pro content")
	}

	db.Exec(`INSERT INTO visitor_subscriptions (user_id, tenant_id, plan_id, status) VALUES (200, 10, 2, 'active')`)
	if allowed, _ := CanAccessVisibility(db, "tier_required", 10, 50, 200, req); !allowed {
		t.Fatalf("pro-tier subscriber should access tier_required pro content")
	}
}

func TestPurchasedRequiresPurchaseOnly(t *testing.T) {
	db := openDB(t)
	db.Exec(`INSERT INTO visitor_subscriptions (user_id, tenant_id, plan_id, status) VALUES (300, 10, 1, 'active')`)
	db.Exec(`INSERT INTO content_purchases (user_id, content_id, status) VALUES (400, 50, 'completed')`)

	if allowed, _ := CanAccessVisibility(db, "purchased", 10, 50, 300, contentpolicy.Requirement{}); allowed {
		t.Fatalf("an active subscription alone must not unlock one-time purchased content")
	}
	if allowed, _ := CanAccessVisibility(db, "purchased", 10, 50, 400, contentpolicy.Requirement{}); !allowed {
		t.Fatalf("completed purchaser should be allowed")
	}
}

func TestPlanGatedSubscription(t *testing.T) {
	db := openDB(t)
	db.Exec(`INSERT INTO visitor_plans (id, tenant_id, slug, tier_level, status) VALUES (1, 10, 'basic', 1, 'active'), (2, 10, 'pro', 2, 'active')`)
	db.Exec(`INSERT INTO visitor_subscriptions (user_id, tenant_id, plan_id, status) VALUES (500, 10, 1, 'active')`)

	req := contentpolicy.Requirement{PlanSlugs: []string{"pro"}}
	if allowed, reason := CanAccessVisibility(db, "subscription_required", 10, 60, 500, req); allowed || reason != "plan_required" {
		t.Fatalf("basic plan must not satisfy pro plan requirement: allowed=%v reason=%s", allowed, reason)
	}
	db.Exec(`INSERT INTO visitor_subscriptions (user_id, tenant_id, plan_id, status) VALUES (600, 10, 2, 'active')`)
	if allowed, _ := CanAccessVisibility(db, "subscription_required", 10, 60, 600, req); !allowed {
		t.Fatalf("pro plan should satisfy pro plan requirement")
	}
}

func TestPlatformSubscriptionRequiredForTenantZero(t *testing.T) {
	db := openDB(t)
	if allowed, _ := CanAccessVisibility(db, "subscribed", 0, 70, 700, contentpolicy.Requirement{}); allowed {
		t.Fatalf("logged-in user without platform subscription must not read subscriber-only platform content")
	}
	db.Exec(`INSERT INTO subscriptions (user_id, status, expires_at) VALUES (700, 'active', ?)`, time.Now().Add(time.Hour))
	if allowed, _ := CanAccessVisibility(db, "subscribed", 0, 70, 700, contentpolicy.Requirement{}); !allowed {
		t.Fatalf("active platform subscriber should be allowed")
	}
}

func TestPastDueStillGrantsAccess(t *testing.T) {
	db := openDB(t)
	db.Exec(`INSERT INTO visitor_subscriptions (user_id, tenant_id, plan_id, status) VALUES (800, 10, 1, 'past_due')`)
	if allowed, _ := CanAccessVisibility(db, "subscribed", 10, 80, 800, contentpolicy.Requirement{}); !allowed {
		t.Fatalf("past_due subscriber should retain access")
	}
}
