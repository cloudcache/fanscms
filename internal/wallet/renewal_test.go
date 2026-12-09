package wallet

import (
	"context"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestNextRenewalExpiry(t *testing.T) {
	now := time.Date(2026, 1, 31, 12, 0, 0, 0, time.UTC)
	got, ok := nextRenewalExpiry(now, nil, "monthly")
	if !ok || !got.Equal(now.AddDate(0, 1, 0)) {
		t.Fatalf("monthly = %v ok=%v", got, ok)
	}
	if _, ok := nextRenewalExpiry(now, nil, "lifetime"); ok {
		t.Fatal("lifetime must not renew")
	}
	past := now.Add(-48 * time.Hour)
	got, ok = nextRenewalExpiry(now, &past, "yearly")
	if !ok || !got.Equal(now.AddDate(1, 0, 0)) {
		t.Fatalf("yearly base should be now, got %v", got)
	}
}

func setupRenewalDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`CREATE TABLE orders (id INTEGER PRIMARY KEY AUTOINCREMENT, order_no TEXT UNIQUE, user_id INTEGER, product_id INTEGER,
			tenant_id INTEGER, amount INTEGER, currency TEXT, status TEXT, payment_channel TEXT, source TEXT, extra TEXT,
			created_at DATETIME, updated_at DATETIME)`,
		`CREATE TABLE visitor_plans (id INTEGER PRIMARY KEY, name TEXT, price INTEGER, currency TEXT, billing_cycle TEXT)`,
		`CREATE TABLE visitor_subscriptions (id INTEGER PRIMARY KEY, tenant_id INTEGER, user_id INTEGER, plan_id INTEGER,
			status TEXT, expires_at DATETIME, auto_renew INTEGER, renewal_reminder_sent_at DATETIME, cancel_at_period_end INTEGER, canceled_at DATETIME)`,
		`CREATE TABLE tenants (id INTEGER PRIMARY KEY, creator_id INTEGER, name TEXT, deleted_at DATETIME)`,
		`CREATE TABLE site_configs (config_key TEXT PRIMARY KEY, config_value TEXT, value_type TEXT, description TEXT)`,
		`CREATE TABLE gateway_subscriptions (id INTEGER PRIMARY KEY, visitor_subscription_id INTEGER, status TEXT)`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("schema: %v", err)
		}
	}
	return db
}

func TestEnsureRenewalOrderIdempotent(t *testing.T) {
	db := setupRenewalDB(t)
	svc := NewService(db)
	r := dueRenewalRow{ID: 1, TenantID: 1, UserID: 9, PlanID: 2, Price: 1000, Currency: "CNY"}
	id1, status1, err := svc.ensureRenewalOrder(context.Background(), "VSR-1-100", r)
	if err != nil {
		t.Fatal(err)
	}
	id2, status2, err := svc.ensureRenewalOrder(context.Background(), "VSR-1-100", r)
	if err != nil {
		t.Fatal(err)
	}
	if id1 == 0 || id1 != id2 || status1 != "pending" || status2 != "pending" {
		t.Fatalf("ids=%d/%d status=%q/%q", id1, id2, status1, status2)
	}
}

type fakeReminder struct{ sent int }

func (f *fakeReminder) SubscriptionActivated(context.Context, uint64, uint64, string, *time.Time) {}
func (f *fakeReminder) PaymentFailed(context.Context, uint64, string)                             {}
func (f *fakeReminder) RenewalReminder(context.Context, uint64, uint64, string, time.Time)        { f.sent++ }

func TestSendVisitorRenewalReminders(t *testing.T) {
	db := setupRenewalDB(t)
	db.Exec(`INSERT INTO visitor_plans (id,name,price,currency,billing_cycle) VALUES (2,'Gold',1000,'CNY','monthly')`)
	db.Exec(`INSERT INTO visitor_subscriptions (id,tenant_id,user_id,plan_id,status,expires_at,auto_renew)
		VALUES (1,1,9,2,'active',?,0)`, time.Now().Add(24*time.Hour))
	svc := NewService(db)
	fake := &fakeReminder{}
	svc.renewalNotifier = fake

	n, err := svc.SendVisitorRenewalReminders(context.Background())
	if err != nil || n != 1 || fake.sent != 1 {
		t.Fatalf("first run n=%d sent=%d err=%v", n, fake.sent, err)
	}
	var sentAt *time.Time
	db.Raw(`SELECT renewal_reminder_sent_at FROM visitor_subscriptions WHERE id=1`).Scan(&sentAt)
	if sentAt == nil {
		t.Fatal("renewal_reminder_sent_at should be set")
	}
	n, err = svc.SendVisitorRenewalReminders(context.Background())
	if err != nil || n != 0 {
		t.Fatalf("second run n=%d err=%v", n, err)
	}
}

func TestRenewDueCanceledGatewayRowDoesNotBlockLingRenewal(t *testing.T) {
	db := setupRenewalDB(t)
	db.Exec(`INSERT INTO site_configs (config_key,config_value) VALUES ('platform.ling.visitor_pay_with_ling','true')`)
	db.Exec(`INSERT INTO tenants (id,creator_id,name) VALUES (1,8,'Site')`)
	db.Exec(`INSERT INTO visitor_plans (id,name,price,currency,billing_cycle) VALUES (2,'Gold',1000,'CNY','monthly')`)
	db.Exec(`INSERT INTO visitor_subscriptions (id,tenant_id,user_id,plan_id,status,expires_at,auto_renew,cancel_at_period_end)
		VALUES (1,1,9,2,'active',?,1,0)`, time.Now().Add(-time.Hour))
	db.Exec(`INSERT INTO gateway_subscriptions (id,visitor_subscription_id,status) VALUES (1,1,'canceled')`)

	svc := NewService(db)
	if _, err := svc.RenewDueVisitorSubscriptions(context.Background()); err != nil {
		t.Fatalf("renew err=%v", err)
	}
	var orders int64
	db.Table("orders").Count(&orders)
	if orders == 0 {
		t.Fatalf("a canceled gateway_subscriptions row must not block Ling renewal")
	}
}

func TestRenewDueActiveGatewayRowBlocksLingRenewal(t *testing.T) {
	db := setupRenewalDB(t)
	db.Exec(`INSERT INTO site_configs (config_key,config_value) VALUES ('platform.ling.visitor_pay_with_ling','true')`)
	db.Exec(`INSERT INTO tenants (id,creator_id,name) VALUES (1,8,'Site')`)
	db.Exec(`INSERT INTO visitor_plans (id,name,price,currency,billing_cycle) VALUES (2,'Gold',1000,'CNY','monthly')`)
	db.Exec(`INSERT INTO visitor_subscriptions (id,tenant_id,user_id,plan_id,status,expires_at,auto_renew,cancel_at_period_end)
		VALUES (1,1,9,2,'active',?,1,0)`, time.Now().Add(-time.Hour))
	db.Exec(`INSERT INTO gateway_subscriptions (id,visitor_subscription_id,status) VALUES (1,1,'active')`)

	svc := NewService(db)
	if _, err := svc.RenewDueVisitorSubscriptions(context.Background()); err != nil {
		t.Fatalf("renew err=%v", err)
	}
	var orders int64
	db.Table("orders").Count(&orders)
	if orders != 0 {
		t.Fatalf("an active gateway subscription must be left to the gateway, got %d Ling orders", orders)
	}
}

func TestRenewDueSkipsCancelAtPeriodEnd(t *testing.T) {
	db := setupRenewalDB(t)
	db.Exec(`INSERT INTO site_configs (config_key,config_value) VALUES ('platform.ling.visitor_pay_with_ling','true')`)
	db.Exec(`INSERT INTO tenants (id,creator_id,name) VALUES (1,8,'Site')`)
	db.Exec(`INSERT INTO visitor_plans (id,name,price,currency,billing_cycle) VALUES (2,'Gold',1000,'CNY','monthly')`)
	db.Exec(`INSERT INTO visitor_subscriptions (id,tenant_id,user_id,plan_id,status,expires_at,auto_renew,cancel_at_period_end)
		VALUES (1,1,9,2,'active',?,1,1)`, time.Now().Add(-time.Hour))
	svc := NewService(db)
	n, err := svc.RenewDueVisitorSubscriptions(context.Background())
	if err != nil || n != 0 {
		t.Fatalf("renew n=%d err=%v, want 0 (cancel-at-period-end)", n, err)
	}
	var orders int64
	db.Table("orders").Count(&orders)
	if orders != 0 {
		t.Fatalf("no renewal order should be created, got %d", orders)
	}
}
