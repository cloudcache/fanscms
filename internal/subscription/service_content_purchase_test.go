package subscription

import (
	"context"
	"fmt"
	"testing"
	"time"

	"cms/internal/purchase"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestProcessVerifiedPaymentActivatesContentPurchase(t *testing.T) {
	t.Parallel()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&Order{}, &purchase.ContentPurchase{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	now := time.Now()
	purch := purchase.ContentPurchase{
		TenantID:    2,
		ContentID:   42,
		UserID:      9,
		Amount:      1990,
		Currency:    "CNY",
		Status:      "pending_payment",
		PurchasedAt: now,
		CreatedAt:   now,
	}
	if err := db.Create(&purch).Error; err != nil {
		t.Fatalf("create purchase: %v", err)
	}

	extra := fmt.Sprintf(`{"source":"content_purchase","purchase_id":%d,"tenant_id":2,"content_id":42}`, purch.ID)
	order := Order{
		OrderNo:   "CPO-test-1",
		UserID:    9,
		TenantID:  ptrUint64(2),
		ProductID: 0,
		Amount:    1990,
		Currency:  "CNY",
		Status:    "pending",
		Extra:     &extra,
		Source:    "creator",
	}
	if err := db.Create(&order).Error; err != nil {
		t.Fatalf("create order: %v", err)
	}
	if err := db.Model(&purch).Update("order_id", order.ID).Error; err != nil {
		t.Fatalf("attach order_id: %v", err)
	}

	svc := NewService(db, "", nil)
	if err := svc.ProcessVerifiedPayment(context.Background(), &PaymentWebhookPayload{
		OrderNo: "CPO-test-1",
		TradeNo: "trade-1",
		Status:  "paid",
		PaidAt:  now.Format(time.RFC3339),
	}); err != nil {
		t.Fatalf("ProcessVerifiedPayment: %v", err)
	}

	var gotPurchase purchase.ContentPurchase
	if err := db.First(&gotPurchase, purch.ID).Error; err != nil {
		t.Fatalf("reload purchase: %v", err)
	}
	if gotPurchase.Status != "completed" {
		t.Fatalf("purchase status = %q, want completed", gotPurchase.Status)
	}

	var gotOrder Order
	if err := db.First(&gotOrder, order.ID).Error; err != nil {
		t.Fatalf("reload order: %v", err)
	}
	if gotOrder.Status != "paid" {
		t.Fatalf("order status = %q, want paid", gotOrder.Status)
	}
	if gotOrder.PaidAt == nil {
		t.Fatalf("expected order paid_at to be set")
	}
}

// TestProcessVerifiedPayment_DoubleDeliveryIdempotent verifies a re-delivered paid
// webhook does not activate twice: the second call is rejected as already-handled
// and the purchase stays completed exactly once. (report 12 §P0-3)
func TestProcessVerifiedPayment_DoubleDeliveryIdempotent(t *testing.T) {
	t.Parallel()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&Order{}, &purchase.ContentPurchase{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	now := time.Now()
	purch := purchase.ContentPurchase{TenantID: 2, ContentID: 42, UserID: 9, Amount: 1990, Currency: "CNY", Status: "pending_payment", PurchasedAt: now, CreatedAt: now}
	db.Create(&purch)
	extra := fmt.Sprintf(`{"source":"content_purchase","purchase_id":%d,"tenant_id":2,"content_id":42}`, purch.ID)
	order := Order{OrderNo: "CPO-dup", UserID: 9, TenantID: ptrUint64(2), Amount: 1990, Currency: "CNY", Status: "pending", Extra: &extra, Source: "creator"}
	db.Create(&order)
	db.Model(&purch).Update("order_id", order.ID)

	svc := NewService(db, "", nil)
	payload := &PaymentWebhookPayload{OrderNo: "CPO-dup", TradeNo: "t1", Status: "paid", PaidAt: now.Format(time.RFC3339)}

	if err := svc.ProcessVerifiedPayment(context.Background(), payload); err != nil {
		t.Fatalf("first delivery: %v", err)
	}
	// Second delivery of the same paid event must be rejected as already handled.
	if err := svc.ProcessVerifiedPayment(context.Background(), payload); err != ErrOrderAlreadyHandled {
		t.Fatalf("second delivery: want ErrOrderAlreadyHandled, got %v", err)
	}

	var p purchase.ContentPurchase
	db.First(&p, purch.ID)
	if p.Status != "completed" {
		t.Fatalf("purchase status = %q, want completed (single activation)", p.Status)
	}
}

func TestProcessVerifiedPaymentMarksFailedContentPurchase(t *testing.T) {
	t.Parallel()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&Order{}, &purchase.ContentPurchase{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	now := time.Now()
	purch := purchase.ContentPurchase{
		TenantID:    2,
		ContentID:   42,
		UserID:      9,
		Amount:      1990,
		Currency:    "CNY",
		Status:      "pending_payment",
		PurchasedAt: now,
		CreatedAt:   now,
	}
	if err := db.Create(&purch).Error; err != nil {
		t.Fatalf("create purchase: %v", err)
	}

	extra := fmt.Sprintf(`{"source":"content_purchase","purchase_id":%d,"tenant_id":2,"content_id":42}`, purch.ID)
	order := Order{
		OrderNo:   "CPO-test-2",
		UserID:    9,
		TenantID:  ptrUint64(2),
		ProductID: 0,
		Amount:    1990,
		Currency:  "CNY",
		Status:    "pending",
		Extra:     &extra,
		Source:    "creator",
	}
	if err := db.Create(&order).Error; err != nil {
		t.Fatalf("create order: %v", err)
	}
	if err := db.Model(&purch).Update("order_id", order.ID).Error; err != nil {
		t.Fatalf("attach order_id: %v", err)
	}

	svc := NewService(db, "", nil)
	if err := svc.ProcessVerifiedPayment(context.Background(), &PaymentWebhookPayload{
		OrderNo: "CPO-test-2",
		TradeNo: "trade-2",
		Status:  "failed",
	}); err != nil {
		t.Fatalf("ProcessVerifiedPayment: %v", err)
	}

	var gotPurchase purchase.ContentPurchase
	if err := db.First(&gotPurchase, purch.ID).Error; err != nil {
		t.Fatalf("reload purchase: %v", err)
	}
	if gotPurchase.Status != "failed_payment" {
		t.Fatalf("purchase status = %q, want failed_payment", gotPurchase.Status)
	}
}

func ptrUint64(v uint64) *uint64 {
	return &v
}
