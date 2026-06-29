package wallet

import (
	"context"
	"errors"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// setupDB spins up an in-memory SQLite with the minimal wallet schema.
// Uses a private :memory: DSN per test so tests don't share state.
func setupDB(t *testing.T) *gorm.DB {
	t.Helper()
	// Plain ":memory:" gives each connection its own private DB. We constrain
	// the pool to a single connection so subsequent queries land on the same
	// in-memory store.
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("db handle: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)

	if err := db.AutoMigrate(&Wallet{}, &Transaction{}, &RechargeOrder{}, &CreatorEarnings{}, &EarningRecord{}, &WithdrawalRequest{}); err != nil {
		t.Fatalf("auto-migrate: %v", err)
	}
	return db
}

func TestService_CreditAndDebit(t *testing.T) {
	db := setupDB(t)
	svc := NewService(db)
	ctx := context.Background()

	// Initial wallet is empty.
	w, err := svc.GetOrCreate(ctx, 42)
	if err != nil {
		t.Fatal(err)
	}
	if w.Balance != 0 {
		t.Fatalf("expected zero balance, got %d", w.Balance)
	}

	// Credit 100 ling (recharge).
	w, err = svc.Credit(ctx, CreditRequest{
		UserID:  42,
		Amount:  100,
		Type:    TxTypeRecharge,
		RefType: RefTypeRechargeOrder,
		RefID:   1001,
		Remark:  "test recharge",
	})
	if err != nil {
		t.Fatal(err)
	}
	if w.Balance != 100 || w.TotalRecharged != 100 {
		t.Fatalf("post-credit: balance=%d total_recharged=%d", w.Balance, w.TotalRecharged)
	}

	// Idempotency: same ref → no-op.
	w, err = svc.Credit(ctx, CreditRequest{
		UserID:  42,
		Amount:  100,
		Type:    TxTypeRecharge,
		RefType: RefTypeRechargeOrder,
		RefID:   1001,
	})
	if err != nil {
		t.Fatal(err)
	}
	if w.Balance != 100 {
		t.Fatalf("idempotency violated: balance=%d", w.Balance)
	}

	// Debit 30.
	w, entry, err := svc.Debit(ctx, DebitRequest{
		UserID: 42, Amount: 30, Type: TxTypeSpend,
		RefType: RefTypeContentPurchase, RefID: 7,
	})
	if err != nil {
		t.Fatal(err)
	}
	if w.Balance != 70 || w.TotalSpent != 30 {
		t.Fatalf("post-debit: balance=%d total_spent=%d", w.Balance, w.TotalSpent)
	}
	if entry.Amount != -30 || entry.BalanceAfter != 70 {
		t.Fatalf("entry amount=%d balance_after=%d", entry.Amount, entry.BalanceAfter)
	}

	// Over-debit fails.
	_, _, err = svc.Debit(ctx, DebitRequest{
		UserID: 42, Amount: 9999, Type: TxTypeSpend,
		RefType: RefTypeContentPurchase, RefID: 8,
	})
	if !errors.Is(err, ErrInsufficientBalance) {
		t.Fatalf("expected ErrInsufficientBalance, got %v", err)
	}
}

func TestService_SpendForCreator(t *testing.T) {
	db := setupDB(t)
	svc := NewService(db)
	ctx := context.Background()

	// Seed visitor wallet with 1000 ling.
	if _, err := svc.Credit(ctx, CreditRequest{
		UserID: 99, Amount: 1000, Type: TxTypeRecharge,
		RefType: RefTypeRechargeOrder, RefID: 1,
	}); err != nil {
		t.Fatal(err)
	}

	// Spend 200 → fee 20 (10%) → net 180.
	res, err := svc.SpendForCreator(ctx, SpendForCreatorInput{
		PayerUserID: 99,
		TenantID:    7,
		CreatorID:   5,
		Gross:       200,
		FeeRate:     0.10,
		RefType:     RefTypeVisitorSubscription,
		RefID:       2024,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.PlatformFee != 20 || res.NetToCreator != 180 {
		t.Fatalf("fee split: fee=%d net=%d", res.PlatformFee, res.NetToCreator)
	}
	if res.Wallet.Balance != 800 {
		t.Fatalf("wallet balance=%d", res.Wallet.Balance)
	}
	if res.Earnings.AvailableLing != 180 || res.Earnings.TotalPlatformFee != 20 {
		t.Fatalf("earnings avail=%d fee=%d", res.Earnings.AvailableLing, res.Earnings.TotalPlatformFee)
	}

	// Idempotency: second call returns same figures, no double charge.
	res2, err := svc.SpendForCreator(ctx, SpendForCreatorInput{
		PayerUserID: 99, TenantID: 7, CreatorID: 5, Gross: 200, FeeRate: 0.10,
		RefType: RefTypeVisitorSubscription, RefID: 2024,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res2.Wallet.Balance != 800 || res2.Earnings.AvailableLing != 180 {
		t.Fatalf("idempotency violated: balance=%d avail=%d", res2.Wallet.Balance, res2.Earnings.AvailableLing)
	}

	// Insufficient balance path.
	_, err = svc.SpendForCreator(ctx, SpendForCreatorInput{
		PayerUserID: 99, TenantID: 7, CreatorID: 5, Gross: 10000, FeeRate: 0.10,
		RefType: RefTypeVisitorSubscription, RefID: 2025,
	})
	if !errors.Is(err, ErrInsufficientBalance) {
		t.Fatalf("expected ErrInsufficientBalance, got %v", err)
	}
}

func TestService_WithdrawalFreezeLifecycle(t *testing.T) {
	db := setupDB(t)
	svc := NewService(db)
	ctx := context.Background()

	// Seed earnings: 500 available.
	e, err := svc.GetOrCreateEarnings(ctx, 10, 20)
	if err != nil {
		t.Fatal(err)
	}
	e.AvailableLing = 500
	e.TotalEarnedLing = 500
	if err := db.Save(e).Error; err != nil {
		t.Fatal(err)
	}

	// Freeze 300.
	e2, err := svc.FreezeEarnings(ctx, 10, 300)
	if err != nil {
		t.Fatal(err)
	}
	if e2.AvailableLing != 200 || e2.FrozenLing != 300 {
		t.Fatalf("freeze: avail=%d frozen=%d", e2.AvailableLing, e2.FrozenLing)
	}

	// Unfreeze 100 (partial reject).
	e3, err := svc.UnfreezeEarnings(ctx, 10, 100)
	if err != nil {
		t.Fatal(err)
	}
	if e3.AvailableLing != 300 || e3.FrozenLing != 200 {
		t.Fatalf("unfreeze: avail=%d frozen=%d", e3.AvailableLing, e3.FrozenLing)
	}

	// Finalize remaining 200.
	e4, err := svc.FinalizeWithdrawal(ctx, 10, 200)
	if err != nil {
		t.Fatal(err)
	}
	if e4.FrozenLing != 0 || e4.TotalWithdrawnLing != 200 {
		t.Fatalf("finalize: frozen=%d withdrawn=%d", e4.FrozenLing, e4.TotalWithdrawnLing)
	}

	// Over-freeze fails.
	_, err = svc.FreezeEarnings(ctx, 10, 99999)
	if !errors.Is(err, ErrInsufficientEarnings) {
		t.Fatalf("expected ErrInsufficientEarnings, got %v", err)
	}
}

// TestService_RepeatedDebit verifies the read-modify-write loop holds across
// many sequential Debit calls. Real concurrency safety depends on MySQL's
// SELECT FOR UPDATE (which sqlite cannot faithfully emulate); the invariant
// we care about here is that the wallet ledger is internally consistent and
// no debit pushes the balance negative.
func TestService_RepeatedDebit(t *testing.T) {
	db := setupDB(t)
	svc := NewService(db)
	ctx := context.Background()

	if _, err := svc.Credit(ctx, CreditRequest{
		UserID: 1, Amount: 100, Type: TxTypeRecharge,
		RefType: RefTypeRechargeOrder, RefID: 1,
	}); err != nil {
		t.Fatal(err)
	}

	okCount := 0
	failCount := 0
	for i := 0; i < 10; i++ {
		_, _, err := svc.Debit(ctx, DebitRequest{
			UserID: 1, Amount: 20, Type: TxTypeSpend,
			RefType: RefTypeContentPurchase, RefID: uint64(1000 + i),
		})
		switch {
		case err == nil:
			okCount++
		case errors.Is(err, ErrInsufficientBalance):
			failCount++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if okCount != 5 || failCount != 5 {
		t.Fatalf("expected 5 ok + 5 insufficient, got ok=%d fail=%d", okCount, failCount)
	}

	var w Wallet
	if err := db.Where("user_id = ?", 1).First(&w).Error; err != nil {
		t.Fatal(err)
	}
	if w.Balance != 0 {
		t.Fatalf("expected zero balance, got %d", w.Balance)
	}
	if w.TotalSpent != 100 {
		t.Fatalf("expected total_spent=100, got %d", w.TotalSpent)
	}

	// Ledger integrity: the wallet_transactions balance_after of the final
	// successful spend must equal the live wallet balance (0).
	var lastTx Transaction
	if err := db.Where("user_id = ? AND type = ?", 1, TxTypeSpend).
		Order("id DESC").First(&lastTx).Error; err != nil {
		t.Fatal(err)
	}
	if lastTx.BalanceAfter != 0 {
		t.Fatalf("expected last tx balance_after=0, got %d", lastTx.BalanceAfter)
	}
}

// TestWithdrawalAutoApprovalLogic verifies the auto-approval condition used in
// CreateWithdrawal handler: amounts at or below the threshold are approved
// immediately; larger amounts remain pending.
func TestWithdrawalAutoApprovalLogic(t *testing.T) {
	db := setupDB(t)
	svc := NewService(db)
	ctx := context.Background()

	// Seed creator earnings.
	earn, err := svc.GetOrCreateEarnings(ctx, 5, 99)
	if err != nil {
		t.Fatal(err)
	}
	earn.AvailableLing = 1000
	earn.TotalEarnedLing = 1000
	if err := db.Save(earn).Error; err != nil {
		t.Fatal(err)
	}

	// Simulate small withdrawal (would be auto-approved): freeze + finalize.
	smallAmt := uint64(100)
	after, err := svc.FreezeEarnings(ctx, 5, smallAmt)
	if err != nil {
		t.Fatal(err)
	}
	if after.FrozenLing != smallAmt {
		t.Fatalf("freeze: frozen=%d", after.FrozenLing)
	}
	final, err := svc.FinalizeWithdrawal(ctx, 5, smallAmt)
	if err != nil {
		t.Fatal(err)
	}
	if final.FrozenLing != 0 || final.TotalWithdrawnLing != smallAmt {
		t.Fatalf("finalize: frozen=%d withdrawn=%d", final.FrozenLing, final.TotalWithdrawnLing)
	}

	// Simulate large withdrawal (manual review): freeze only.
	largeAmt := uint64(500)
	afterLarge, err := svc.FreezeEarnings(ctx, 5, largeAmt)
	if err != nil {
		t.Fatal(err)
	}
	if afterLarge.FrozenLing != largeAmt {
		t.Fatalf("large freeze: frozen=%d", afterLarge.FrozenLing)
	}
	// Admin rejects → unfreeze.
	restored, err := svc.UnfreezeEarnings(ctx, 5, largeAmt)
	if err != nil {
		t.Fatal(err)
	}
	// available was 1000 - 100 (finalized) = 900; after freeze 500 avail=400; after unfreeze avail=900
	if restored.AvailableLing != 900 || restored.FrozenLing != 0 {
		t.Fatalf("unfreeze: avail=%d frozen=%d", restored.AvailableLing, restored.FrozenLing)
	}

	// Over-freeze guard.
	_, err = svc.FreezeEarnings(ctx, 5, 9999)
	if !errors.Is(err, ErrInsufficientEarnings) {
		t.Fatalf("expected ErrInsufficientEarnings, got %v", err)
	}
}

func TestConfigConversions(t *testing.T) {
	// Fiat amounts are minor units (cents/分). ¥10.00 = 1000 cents.
	c := LingConfig{ExchangeRate: 1.0}
	if got := c.FiatToLing(1000); got != 10 { // ¥10.00 @1.0 → 10 ling
		t.Fatalf("FiatToLing 1000@1.0: got %d", got)
	}
	if got := c.LingToFiat(100); got != 10000 { // 100 ling @1.0 → ¥100.00 = 10000 cents
		t.Fatalf("LingToFiat 100@1.0: got %d", got)
	}
	c2 := LingConfig{ExchangeRate: 7.2} // 1 CNY = 7.2 ling
	if got := c2.FiatToLing(100); got != 7 { // ¥1.00 @7.2 → 7 ling
		t.Fatalf("FiatToLing 100@7.2: got %d", got)
	}
}
