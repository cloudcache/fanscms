package scheduler

import (
	"context"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newSubsDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	db.Exec(`CREATE TABLE visitor_subscriptions (id INTEGER PRIMARY KEY, status TEXT, expires_at DATETIME)`)
	db.Exec(`CREATE TABLE orders (id INTEGER PRIMARY KEY, status TEXT, created_at DATETIME)`)
	db.Exec(`CREATE TABLE content_purchases (id INTEGER PRIMARY KEY, status TEXT, order_id INTEGER)`)
	return db
}

func TestExpireVisitorSubscriptions(t *testing.T) {
	db := newSubsDB(t)
	recent := time.Now().Add(-time.Hour)       // inside the grace window
	old := time.Now().Add(-5 * 24 * time.Hour) // past grace → expired
	future := time.Now().Add(time.Hour)
	db.Exec(`INSERT INTO visitor_subscriptions (id,status,expires_at) VALUES (1,'active',?),(2,'active',?),(3,'active',NULL),(4,'trialing',?)`,
		recent, old, old, future)

	n, err := ExpireVisitorSubscriptions(db)(context.Background())
	if err != nil || n != 3 { // recent → grace_period; old + old trial → expired
		t.Fatalf("want 3 affected, got %d err=%v", n, err)
	}
	var s1, s2, s3, s4 string
	db.Raw(`SELECT status FROM visitor_subscriptions WHERE id=1`).Scan(&s1)
	db.Raw(`SELECT status FROM visitor_subscriptions WHERE id=2`).Scan(&s2)
	db.Raw(`SELECT status FROM visitor_subscriptions WHERE id=3`).Scan(&s3)
	db.Raw(`SELECT status FROM visitor_subscriptions WHERE id=4`).Scan(&s4)
	if s1 != "grace_period" || s2 != "expired" || s3 != "active" || s4 != "expired" {
		t.Fatalf("statuses wrong: %s %s %s %s", s1, s2, s3, s4)
	}
}

func TestCleanupAbandonedOrders(t *testing.T) {
	db := newSubsDB(t)
	old := time.Now().Add(-48 * time.Hour)
	recent := time.Now().Add(-time.Hour)
	db.Exec(`INSERT INTO orders (id,status,created_at) VALUES (1,'pending',?),(2,'pending',?),(3,'paid',?)`, old, recent, old)
	db.Exec(`INSERT INTO content_purchases (id,status,order_id) VALUES (10,'pending_payment',1),(11,'pending_payment',2)`)

	n, err := CleanupAbandonedOrders(db, 24*time.Hour)(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("want 1 expired order, got %d err=%v", n, err)
	}
	var o1, o2, o3 string
	db.Raw(`SELECT status FROM orders WHERE id=1`).Scan(&o1)
	db.Raw(`SELECT status FROM orders WHERE id=2`).Scan(&o2)
	db.Raw(`SELECT status FROM orders WHERE id=3`).Scan(&o3)
	if o1 != "expired" || o2 != "pending" || o3 != "paid" {
		t.Fatalf("order statuses wrong: %s %s %s", o1, o2, o3)
	}
	var p10, p11 string
	db.Raw(`SELECT status FROM content_purchases WHERE id=10`).Scan(&p10)
	db.Raw(`SELECT status FROM content_purchases WHERE id=11`).Scan(&p11)
	if p10 != "expired" || p11 != "pending_payment" {
		t.Fatalf("purchase statuses wrong: %s %s", p10, p11)
	}
}
