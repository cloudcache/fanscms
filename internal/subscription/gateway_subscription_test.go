package subscription

import (
	"context"
	"testing"
	"time"

	"cms/internal/payment"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupGatewaySubDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&Order{}, &GatewaySubscription{}); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`CREATE TABLE visitor_plans (id INTEGER PRIMARY KEY, name TEXT, billing_cycle TEXT)`,
		`CREATE TABLE visitor_subscriptions (id INTEGER PRIMARY KEY AUTOINCREMENT, tenant_id INTEGER, user_id INTEGER,
			plan_id INTEGER, order_id INTEGER, status TEXT, started_at DATETIME, expires_at DATETIME,
			cancel_at_period_end INTEGER DEFAULT 0, source TEXT, created_at DATETIME, updated_at DATETIME)`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("schema: %v", err)
		}
	}
	db.Exec(`INSERT INTO visitor_plans (id,name,billing_cycle) VALUES (2,'Gold','monthly')`)
	return db
}

func seedPendingPlanOrder(t *testing.T, db *gorm.DB) *Order {
	t.Helper()
	tenantID := uint64(1)
	extra := `{"source":"visitor_plan","tenant_id":1,"plan_id":2,"gateway_scope":"platform"}`
	o := &Order{OrderNo: "VSO-1", UserID: 9, TenantID: &tenantID, Amount: 1000, Currency: "CNY", Status: "pending", Extra: &extra}
	if err := db.Create(o).Error; err != nil {
		t.Fatal(err)
	}
	return o
}

func TestInvoicePaidActivatesAndRenewsSubscription(t *testing.T) {
	db := setupGatewaySubDB(t)
	order := seedPendingPlanOrder(t, db)
	svc := NewService(db, "", nil)
	ctx := context.Background()

	periodEnd := time.Now().Add(30 * 24 * time.Hour).Truncate(time.Second)
	first := &payment.WebhookEvent{
		Type: "invoice.paid", Status: "paid", OrderNo: "VSO-1", SubscriptionID: "sub_1",
		InvoiceID: "in_1", AmountMinor: 1000, Currency: "CNY", PeriodEnd: &periodEnd,
	}
	if err := svc.HandleGatewaySubscriptionEvent(ctx, "stripe", first); err != nil {
		t.Fatalf("first invoice: %v", err)
	}
	var reloaded Order
	db.First(&reloaded, order.ID)
	if reloaded.Status != "paid" {
		t.Fatalf("order status = %q, want paid", reloaded.Status)
	}
	var sub struct {
		ID        uint64     `gorm:"column:id"`
		Status    string     `gorm:"column:status"`
		ExpiresAt *time.Time `gorm:"column:expires_at"`
	}
	db.Raw(`SELECT id,status,expires_at FROM visitor_subscriptions WHERE order_id=?`, order.ID).Scan(&sub)
	if sub.ID == 0 || sub.Status != "active" || sub.ExpiresAt == nil {
		t.Fatalf("subscription not activated: %+v", sub)
	}
	var mapping GatewaySubscription
	db.Where("subscription_id = ?", "sub_1").First(&mapping)
	if mapping.VisitorSubscriptionID == nil || *mapping.VisitorSubscriptionID != sub.ID {
		t.Fatalf("mapping not linked: %+v", mapping)
	}

	// Renewal invoice extends access and records exactly one renewal order.
	newPeriodEnd := periodEnd.Add(30 * 24 * time.Hour)
	second := &payment.WebhookEvent{
		Type: "invoice.paid", Status: "paid", SubscriptionID: "sub_1",
		InvoiceID: "in_2", AmountMinor: 1000, Currency: "CNY", PeriodEnd: &newPeriodEnd,
	}
	if err := svc.HandleGatewaySubscriptionEvent(ctx, "stripe", second); err != nil {
		t.Fatalf("renewal invoice: %v", err)
	}
	var expires time.Time
	db.Raw(`SELECT expires_at FROM visitor_subscriptions WHERE id=?`, sub.ID).Scan(&expires)
	if !expires.Equal(newPeriodEnd) {
		t.Fatalf("expires = %v, want %v", expires, newPeriodEnd)
	}
	var renewalCount int64
	db.Model(&Order{}).Where("order_no = ?", "SIRS-in_2").Count(&renewalCount)
	if renewalCount != 1 {
		t.Fatalf("renewal order count = %d, want 1", renewalCount)
	}
	// Duplicate delivery is idempotent.
	if err := svc.HandleGatewaySubscriptionEvent(ctx, "stripe", second); err != nil {
		t.Fatalf("duplicate renewal: %v", err)
	}
	db.Model(&Order{}).Where("order_no = ?", "SIRS-in_2").Count(&renewalCount)
	if renewalCount != 1 {
		t.Fatalf("duplicate created extra renewal orders: %d", renewalCount)
	}
}

func TestInvoiceFailureAndDeletion(t *testing.T) {
	db := setupGatewaySubDB(t)
	order := seedPendingPlanOrder(t, db)
	svc := NewService(db, "", nil)
	ctx := context.Background()
	periodEnd := time.Now().Add(30 * 24 * time.Hour)
	if err := svc.HandleGatewaySubscriptionEvent(ctx, "stripe", &payment.WebhookEvent{
		Type: "invoice.paid", Status: "paid", OrderNo: "VSO-1", SubscriptionID: "sub_2",
		InvoiceID: "in_10", PeriodEnd: &periodEnd,
	}); err != nil {
		t.Fatal(err)
	}
	var localID uint64
	db.Raw(`SELECT id FROM visitor_subscriptions WHERE order_id=?`, order.ID).Scan(&localID)

	if err := svc.HandleGatewaySubscriptionEvent(ctx, "stripe", &payment.WebhookEvent{
		Type: "invoice.payment_failed", Status: "failed", SubscriptionID: "sub_2", InvoiceID: "in_11",
	}); err != nil {
		t.Fatal(err)
	}
	var status string
	db.Raw(`SELECT status FROM visitor_subscriptions WHERE id=?`, localID).Scan(&status)
	if status != "past_due" {
		t.Fatalf("status after failed invoice = %q, want past_due", status)
	}

	if err := svc.HandleGatewaySubscriptionEvent(ctx, "stripe", &payment.WebhookEvent{
		Type: "customer.subscription.deleted", Status: "deleted", SubscriptionID: "sub_2",
	}); err != nil {
		t.Fatal(err)
	}
	db.Raw(`SELECT status FROM visitor_subscriptions WHERE id=?`, localID).Scan(&status)
	if status != "canceled" {
		t.Fatalf("status after deletion = %q, want canceled", status)
	}
}
