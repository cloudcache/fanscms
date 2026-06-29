package wallet

import (
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// TestCreditOrderEarnings verifies the fiat-path creator earnings credit (J1):
// fiat→ling conversion, platform-fee split, and idempotency by (fiat_order, orderID).
func TestCreditOrderEarnings(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:earn-fiat?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&CreatorEarnings{}, &EarningRecord{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	svc := &Service{db: db}

	// No site_configs/creator_plans tables → defaults: rate=1.0, fee=0.10.
	// 100.00 fiat → 100 ling gross, fee 10, net 90.
	if err := svc.CreditOrderEarnings(db, 1, 2, 10000, "content_purchase", 555, 9); err != nil {
		t.Fatalf("credit: %v", err)
	}

	var earn CreatorEarnings
	if err := db.Where("tenant_id = ?", 1).First(&earn).Error; err != nil {
		t.Fatalf("load earnings: %v", err)
	}
	if earn.AvailableLing != 90 || earn.TotalEarnedLing != 90 || earn.TotalPlatformFee != 10 {
		t.Fatalf("earnings = available %d / earned %d / fee %d, want 90/90/10",
			earn.AvailableLing, earn.TotalEarnedLing, earn.TotalPlatformFee)
	}

	var recs []EarningRecord
	db.Find(&recs)
	if len(recs) != 1 {
		t.Fatalf("expected 1 earning record, got %d", len(recs))
	}
	if recs[0].GrossLing != 100 || recs[0].FeeLing != 10 || recs[0].NetLing != 90 {
		t.Fatalf("record = gross %d / fee %d / net %d, want 100/10/90",
			recs[0].GrossLing, recs[0].FeeLing, recs[0].NetLing)
	}

	// Idempotency: a re-delivered webhook for the same order must not double-credit.
	if err := svc.CreditOrderEarnings(db, 1, 2, 10000, "content_purchase", 555, 9); err != nil {
		t.Fatalf("credit (replay): %v", err)
	}
	db.Where("tenant_id = ?", 1).First(&earn)
	var n int64
	db.Model(&EarningRecord{}).Count(&n)
	if earn.AvailableLing != 90 || n != 1 {
		t.Fatalf("replay changed state: available=%d records=%d, want 90/1", earn.AvailableLing, n)
	}

	// Free/zero order is a no-op.
	if err := svc.CreditOrderEarnings(db, 1, 2, 0, "content_purchase", 777, 9); err != nil {
		t.Fatalf("zero credit: %v", err)
	}
	db.Model(&EarningRecord{}).Count(&n)
	if n != 1 {
		t.Fatalf("zero-amount order should not create a record, got %d", n)
	}
}
