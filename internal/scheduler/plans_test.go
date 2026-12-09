package scheduler

import (
	"context"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newPlansDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	db.Exec(`CREATE TABLE tenants (id INTEGER PRIMARY KEY, plan TEXT, plan_id INTEGER, plan_expires_at DATETIME, deleted_at DATETIME)`)
	db.Exec(`CREATE TABLE creator_plan_subscriptions (id INTEGER PRIMARY KEY, tenant_id INTEGER, plan_id INTEGER, status TEXT, expires_at DATETIME)`)
	return db
}

func TestDowngradeExpiredPlans(t *testing.T) {
	db := newPlansDB(t)
	past := time.Now().Add(-time.Hour)
	future := time.Now().Add(time.Hour)

	// t1: expired pro → should downgrade. t2: future pro → keep. t3: no expiry → keep.
	db.Exec(`INSERT INTO tenants (id,plan,plan_id,plan_expires_at) VALUES (1,'pro',2,?),(2,'pro',2,?),(3,'pro',3,NULL)`, past, future)
	db.Exec(`INSERT INTO creator_plan_subscriptions (id,tenant_id,plan_id,status,expires_at) VALUES (1,1,2,'active',?),(2,2,2,'active',?)`, past, future)

	n, err := DowngradeExpiredPlans(db)(context.Background())
	if err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected 1 tenant downgraded, got %d", n)
	}

	var t1 struct {
		Plan          string
		PlanID        *int
		PlanExpiresAt *time.Time
	}
	db.Raw(`SELECT plan, plan_id, plan_expires_at FROM tenants WHERE id=1`).Scan(&t1)
	if t1.Plan != "free" || t1.PlanID != nil || t1.PlanExpiresAt != nil {
		t.Fatalf("t1 not reset: %+v", t1)
	}
	// t2 (future) untouched
	var plan2 string
	db.Raw(`SELECT plan FROM tenants WHERE id=2`).Scan(&plan2)
	if plan2 != "pro" {
		t.Fatalf("t2 should stay pro, got %s", plan2)
	}
	// subscription 1 expired, 2 active
	var s1, s2 string
	db.Raw(`SELECT status FROM creator_plan_subscriptions WHERE id=1`).Scan(&s1)
	db.Raw(`SELECT status FROM creator_plan_subscriptions WHERE id=2`).Scan(&s2)
	if s1 != "expired" || s2 != "active" {
		t.Fatalf("sub statuses wrong: s1=%s s2=%s", s1, s2)
	}
}

func TestDowngradeExpiredPlans_NothingToDo(t *testing.T) {
	db := newPlansDB(t)
	n, err := DowngradeExpiredPlans(db)(context.Background())
	if err != nil || n != 0 {
		t.Fatalf("expected 0/nil, got %d/%v", n, err)
	}
}
