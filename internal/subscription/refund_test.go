package subscription

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type fakeReverser struct{ calledOrderID uint64 }

func (f *fakeReverser) ReverseOrderEarnings(tx *gorm.DB, orderID uint64) error {
	f.calledOrderID = orderID
	return nil
}

func TestApplyRefund_ReversesVisitorSubscription(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&Order{}); err != nil {
		t.Fatal(err)
	}
	db.Exec(`CREATE TABLE visitor_subscriptions (id INTEGER PRIMARY KEY, tenant_id INTEGER, user_id INTEGER, order_id INTEGER, status TEXT, expires_at DATETIME, canceled_at DATETIME, cancel_at_period_end INTEGER)`)
	db.Exec(`CREATE TABLE content_purchases (id INTEGER PRIMARY KEY, tenant_id INTEGER, content_id INTEGER, user_id INTEGER, order_id INTEGER, status TEXT)`)

	tenantID := uint64(1)
	extra := `{"source":"visitor_plan","tenant_id":1,"plan_id":5}`
	order := Order{OrderNo: "O-refund", UserID: 9, TenantID: &tenantID, Amount: 1000, Currency: "CNY", Status: "paid", Extra: &extra, Source: "creator"}
	if err := db.Create(&order).Error; err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(24 * time.Hour)
	db.Exec(`INSERT INTO visitor_subscriptions (id,tenant_id,user_id,order_id,status,expires_at) VALUES (1,1,9,?, 'active', ?)`, order.ID, future)

	rev := &fakeReverser{}
	svc := NewService(db, "", nil)
	svc.SetEarningsReverser(rev)
	if err := svc.ApplyRefund(context.Background(), order.OrderNo); err != nil {
		t.Fatalf("ApplyRefund: %v", err)
	}

	var reloaded Order
	db.First(&reloaded, order.ID)
	if reloaded.Status != "refunded" || reloaded.RefundedAt == nil {
		t.Fatalf("order status = %q refunded_at=%v", reloaded.Status, reloaded.RefundedAt)
	}
	var subStatus string
	db.Raw(`SELECT status FROM visitor_subscriptions WHERE order_id = ?`, order.ID).Scan(&subStatus)
	if subStatus != "canceled" {
		t.Fatalf("subscription status = %q, want canceled", subStatus)
	}
	if rev.calledOrderID != order.ID {
		t.Fatalf("earnings reversal not called for order %d", order.ID)
	}

	// Idempotent: a second call must not error or change state.
	if err := svc.ApplyRefund(context.Background(), order.OrderNo); err != nil {
		t.Fatalf("second ApplyRefund: %v", err)
	}
}

func TestApplyRefund_ReversesContentPurchase(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	db.AutoMigrate(&Order{})
	db.Exec(`CREATE TABLE content_purchases (id INTEGER PRIMARY KEY, tenant_id INTEGER, content_id INTEGER, user_id INTEGER, order_id INTEGER, status TEXT)`)

	tenantID := uint64(2)
	extra := `{"source":"content_purchase","tenant_id":2,"content_id":42,"purchase_id":7}`
	order := Order{OrderNo: "O-cp", UserID: 9, TenantID: &tenantID, Amount: 500, Currency: "CNY", Status: "paid", Extra: &extra}
	db.Create(&order)
	db.Exec(`INSERT INTO content_purchases (id,tenant_id,content_id,user_id,order_id,status) VALUES (7,2,42,9,?,'completed')`, order.ID)

	svc := NewService(db, "", nil)
	if err := svc.ApplyRefund(context.Background(), order.OrderNo); err != nil {
		t.Fatalf("ApplyRefund: %v", err)
	}
	var status string
	db.Raw(`SELECT status FROM content_purchases WHERE id = 7`).Scan(&status)
	if status != "refunded" {
		t.Fatalf("purchase status = %q, want refunded", status)
	}
	_ = json.Valid([]byte(extra))
}
