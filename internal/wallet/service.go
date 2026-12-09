package wallet

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Sentinel errors surfaced to HTTP handlers.
var (
	ErrInsufficientBalance  = errors.New("wallet: insufficient balance")
	ErrInsufficientFreeze   = errors.New("wallet: insufficient frozen balance")
	ErrInsufficientEarnings = errors.New("wallet: insufficient earnings")
	ErrWalletNotFound       = errors.New("wallet: not found")
	ErrDuplicateOperation   = errors.New("wallet: duplicate operation")
)

// Service owns all wallet + earnings mutations. All write paths use a DB
// transaction and SELECT ... FOR UPDATE to avoid races under concurrent load.
type Service struct {
	db              *gorm.DB
	renewalNotifier VisitorRenewalNotifier
}

// VisitorRenewalNotifier sends renewal/activation/failure emails. Implemented by
// internal/notify.Notifier (wired in main).
type VisitorRenewalNotifier interface {
	SubscriptionActivated(ctx context.Context, userID, tenantID uint64, planName string, expiresAt *time.Time)
	PaymentFailed(ctx context.Context, userID uint64, orderNo string)
	RenewalReminder(ctx context.Context, userID, tenantID uint64, planName string, expiresAt time.Time)
}

// NewService creates a new wallet Service bound to the given DB.
func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

// DB exposes the underlying *gorm.DB for callers that need to piggyback on the
// same connection (e.g. webhook handlers that want a single outer transaction).
func (s *Service) DB() *gorm.DB { return s.db }

// SetVisitorRenewalNotifier installs the member renewal email sender.
func (s *Service) SetVisitorRenewalNotifier(n VisitorRenewalNotifier) { s.renewalNotifier = n }

// ─────────────────────────────────────────────────────────────────────────────
// Wallet read helpers
// ─────────────────────────────────────────────────────────────────────────────

// GetOrCreate returns the wallet for a user, creating an empty one on first call.
func (s *Service) GetOrCreate(ctx context.Context, userID uint64) (*Wallet, error) {
	if userID == 0 {
		return nil, fmt.Errorf("wallet: zero user_id")
	}
	var w Wallet
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).First(&w).Error
	if err == nil {
		return &w, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	w = Wallet{UserID: userID}
	if err := s.db.WithContext(ctx).Create(&w).Error; err != nil {
		// Concurrent insert — re-read.
		if re := s.db.WithContext(ctx).Where("user_id = ?", userID).First(&w).Error; re == nil {
			return &w, nil
		}
		return nil, err
	}
	return &w, nil
}

// ListTransactions returns a paged slice of a user's transactions, newest first.
func (s *Service) ListTransactions(ctx context.Context, userID uint64, txType string, page, perPage int) ([]Transaction, int64, error) {
	if perPage <= 0 || perPage > 100 {
		perPage = 20
	}
	if page <= 0 {
		page = 1
	}

	q := s.db.WithContext(ctx).Model(&Transaction{}).Where("user_id = ?", userID)
	if txType != "" {
		q = q.Where("type = ?", txType)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Transaction
	err := q.Order("id DESC").Offset((page - 1) * perPage).Limit(perPage).Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// ─────────────────────────────────────────────────────────────────────────────
// Balance mutation primitives (all transactional)
// ─────────────────────────────────────────────────────────────────────────────

// CreditRequest is the payload for crediting ling to a user's wallet.
type CreditRequest struct {
	UserID  uint64
	Amount  uint64 // ling units; must be > 0
	Type    string // TxTypeRecharge | TxTypeReward | TxTypeRefund
	RefType string // e.g. RefTypeRechargeOrder
	RefID   uint64 // linked row id
	Remark  string
}

// Credit increases the wallet balance and writes a ledger entry. Idempotent by
// (ref_type, ref_id, type): a duplicate call is a no-op returning (wallet, nil).
func (s *Service) Credit(ctx context.Context, req CreditRequest) (*Wallet, error) {
	if req.UserID == 0 || req.Amount == 0 || req.Type == "" {
		return nil, fmt.Errorf("wallet.Credit: invalid args")
	}
	var out Wallet
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Idempotency: skip if ledger already has this reference.
		if req.RefType != "" && req.RefID != 0 {
			var count int64
			if err := tx.Model(&Transaction{}).
				Where("ref_type = ? AND ref_id = ? AND type = ?", req.RefType, req.RefID, req.Type).
				Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				// Already applied — return current wallet snapshot.
				return tx.Where("user_id = ?", req.UserID).First(&out).Error
			}
		}

		// Lock or create wallet.
		var w Wallet
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ?", req.UserID).First(&w).Error; err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			w = Wallet{UserID: req.UserID}
			if err := tx.Create(&w).Error; err != nil {
				return err
			}
			// Re-lock after insert.
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("user_id = ?", req.UserID).First(&w).Error; err != nil {
				return err
			}
		}

		w.Balance += req.Amount
		if req.Type == TxTypeRecharge || req.Type == TxTypeReward {
			w.TotalRecharged += req.Amount
		}
		w.UpdatedAt = time.Now()
		if err := tx.Save(&w).Error; err != nil {
			return err
		}

		entry := Transaction{
			UserID:       req.UserID,
			Type:         req.Type,
			Amount:       int64(req.Amount),
			BalanceAfter: w.Balance,
		}
		if req.RefType != "" {
			rt := req.RefType
			entry.RefType = &rt
		}
		if req.RefID != 0 {
			id := req.RefID
			entry.RefID = &id
		}
		if req.Remark != "" {
			r := req.Remark
			entry.Remark = &r
		}
		if err := tx.Create(&entry).Error; err != nil {
			return err
		}
		out = w
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// DebitRequest is the payload for deducting ling from a user's wallet.
type DebitRequest struct {
	UserID  uint64
	Amount  uint64
	Type    string // TxTypeSpend
	RefType string
	RefID   uint64
	Remark  string
}

// Debit deducts ling and writes a ledger entry. Returns ErrInsufficientBalance
// when the wallet cannot cover the amount. Idempotent like Credit.
func (s *Service) Debit(ctx context.Context, req DebitRequest) (*Wallet, *Transaction, error) {
	if req.UserID == 0 || req.Amount == 0 || req.Type == "" {
		return nil, nil, fmt.Errorf("wallet.Debit: invalid args")
	}

	var out Wallet
	var entry Transaction
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Idempotency guard.
		if req.RefType != "" && req.RefID != 0 {
			var existing Transaction
			err := tx.Where("ref_type = ? AND ref_id = ? AND type = ?", req.RefType, req.RefID, req.Type).
				First(&existing).Error
			if err == nil {
				// Already debited — return snapshot (do not double-charge).
				if err := tx.Where("user_id = ?", req.UserID).First(&out).Error; err != nil {
					return err
				}
				entry = existing
				return nil
			}
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}

		var w Wallet
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ?", req.UserID).First(&w).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrInsufficientBalance
			}
			return err
		}
		if w.Balance < req.Amount {
			return ErrInsufficientBalance
		}
		w.Balance -= req.Amount
		w.TotalSpent += req.Amount
		w.UpdatedAt = time.Now()
		if err := tx.Save(&w).Error; err != nil {
			return err
		}

		entry = Transaction{
			UserID:       req.UserID,
			Type:         req.Type,
			Amount:       -int64(req.Amount),
			BalanceAfter: w.Balance,
		}
		if req.RefType != "" {
			rt := req.RefType
			entry.RefType = &rt
		}
		if req.RefID != 0 {
			id := req.RefID
			entry.RefID = &id
		}
		if req.Remark != "" {
			r := req.Remark
			entry.Remark = &r
		}
		if err := tx.Create(&entry).Error; err != nil {
			return err
		}
		out = w
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return &out, &entry, nil
}

// ─────────────────────────────────────────────────────────────────────────────
// Spend + earning in one atomic transaction (visitor → creator)
// ─────────────────────────────────────────────────────────────────────────────

// SpendForCreatorInput combines a visitor's ling debit with a creator's
// earning credit inside a single DB transaction. Idempotent by (refType, refID).
type SpendForCreatorInput struct {
	PayerUserID uint64
	TenantID    uint64
	CreatorID   uint64
	Gross       uint64  // ling before fees
	FeeRate     float64 // snapshot of the fee rate at this moment (0~1)
	RefType     string  // RefTypeVisitorSubscription | RefTypeContentPurchase
	RefID       uint64
	Remark      string
}

// SpendResult describes the outcome of a spend-for-creator call.
type SpendResult struct {
	Wallet       *Wallet
	Transaction  *Transaction
	Earnings     *CreatorEarnings
	Record       *EarningRecord
	PlatformFee  uint64
	NetToCreator uint64
}

// SpendForCreator deducts ling from a visitor's wallet and routes net ling to
// the creator's earnings (after platform fee), all in one atomic transaction.
func (s *Service) SpendForCreator(ctx context.Context, in SpendForCreatorInput) (*SpendResult, error) {
	if in.PayerUserID == 0 || in.TenantID == 0 || in.CreatorID == 0 || in.Gross == 0 {
		return nil, fmt.Errorf("wallet.SpendForCreator: invalid args")
	}
	if in.FeeRate < 0 {
		in.FeeRate = 0
	}
	if in.FeeRate > 1 {
		in.FeeRate = 1
	}

	res := &SpendResult{}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Idempotency guard — same ref already recorded on earnings side.
		if in.RefType != "" && in.RefID != 0 {
			var existingEarn EarningRecord
			err := tx.Where("ref_type = ? AND ref_id = ?", in.RefType, in.RefID).
				First(&existingEarn).Error
			if err == nil {
				// Already applied; load current snapshots.
				var existingTx Transaction
				_ = tx.Where("ref_type = ? AND ref_id = ? AND type = ?", in.RefType, in.RefID, TxTypeSpend).
					First(&existingTx).Error
				var w Wallet
				_ = tx.Where("user_id = ?", in.PayerUserID).First(&w).Error
				var earn CreatorEarnings
				_ = tx.Where("tenant_id = ?", in.TenantID).First(&earn).Error
				res.Wallet = &w
				res.Transaction = &existingTx
				res.Earnings = &earn
				res.Record = &existingEarn
				res.PlatformFee = existingEarn.FeeLing
				res.NetToCreator = existingEarn.NetLing
				return nil
			}
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}

		// 1. Debit visitor wallet (with lock).
		var w Wallet
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ?", in.PayerUserID).First(&w).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrInsufficientBalance
			}
			return err
		}
		if w.Balance < in.Gross {
			return ErrInsufficientBalance
		}
		w.Balance -= in.Gross
		w.TotalSpent += in.Gross
		w.UpdatedAt = time.Now()
		if err := tx.Save(&w).Error; err != nil {
			return err
		}

		rt, rid, remark := in.RefType, in.RefID, in.Remark
		entry := Transaction{
			UserID:       in.PayerUserID,
			Type:         TxTypeSpend,
			Amount:       -int64(in.Gross),
			BalanceAfter: w.Balance,
		}
		if rt != "" {
			entry.RefType = &rt
		}
		if rid != 0 {
			entry.RefID = &rid
		}
		if remark != "" {
			entry.Remark = &remark
		}
		if err := tx.Create(&entry).Error; err != nil {
			return err
		}

		// 2. Compute fee split.
		fee := uint64(float64(in.Gross) * in.FeeRate)
		if fee > in.Gross {
			fee = in.Gross
		}
		net := in.Gross - fee

		// 3. Credit creator earnings (lock-or-create).
		var earn CreatorEarnings
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("tenant_id = ?", in.TenantID).First(&earn).Error; err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			earn = CreatorEarnings{TenantID: in.TenantID, CreatorID: in.CreatorID}
			if err := tx.Create(&earn).Error; err != nil {
				return err
			}
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("tenant_id = ?", in.TenantID).First(&earn).Error; err != nil {
				return err
			}
		}
		earn.AvailableLing += net
		earn.TotalEarnedLing += net
		earn.TotalPlatformFee += fee
		earn.UpdatedAt = time.Now()
		if err := tx.Save(&earn).Error; err != nil {
			return err
		}

		// 4. Record the earning line item.
		earnRec := EarningRecord{
			TenantID:    in.TenantID,
			CreatorID:   in.CreatorID,
			Type:        earningTypeFromRef(in.RefType),
			GrossLing:   in.Gross,
			FeeLing:     fee,
			FeeRate:     in.FeeRate,
			NetLing:     net,
			PayerUserID: &in.PayerUserID,
		}
		if rt != "" {
			earnRec.RefType = &rt
		}
		if rid != 0 {
			earnRec.RefID = &rid
		}
		if err := tx.Create(&earnRec).Error; err != nil {
			return err
		}

		res.Wallet = &w
		res.Transaction = &entry
		res.Earnings = &earn
		res.Record = &earnRec
		res.PlatformFee = fee
		res.NetToCreator = net
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// CreditOrderEarnings credits a creator's earnings for a paid FIAT (gateway) order,
// inside the provided tx so it is atomic with the order's activation. The fiat amount
// is converted to Ling at the configured rate, the platform fee is applied, and an
// EarningRecord is written. Unlike SpendForCreator there is no visitor wallet debit
// (the visitor paid via the gateway, not Ling). Idempotent by (RefTypeFiatOrder, orderID):
// a re-delivered webhook will not double-credit. A zero/free order is a no-op.
//
// `source` is used as the EarningRecord.Type for reporting (e.g. visitor_subscription,
// content_purchase).
func (s *Service) CreditOrderEarnings(tx *gorm.DB, tenantID, creatorID uint64, fiatCents int64, source string, orderID, payerUserID uint64) error {
	if tenantID == 0 || creatorID == 0 || orderID == 0 || fiatCents <= 0 {
		return nil
	}

	cfg := LoadConfig(tx)
	gross := cfg.FiatToLing(fiatCents)
	if gross == 0 {
		return nil
	}
	feeRate := ResolveCreatorFeeRate(tx, tenantID, cfg.CreatorFeeRate)
	if feeRate < 0 {
		feeRate = 0
	}
	if feeRate > 1 {
		feeRate = 1
	}

	// Idempotency: skip if this order already produced an earning record.
	var existing EarningRecord
	err := tx.Where("ref_type = ? AND ref_id = ?", RefTypeFiatOrder, orderID).First(&existing).Error
	if err == nil {
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	fee := uint64(float64(gross) * feeRate)
	if fee > gross {
		fee = gross
	}
	net := gross - fee

	// Lock-or-create the creator_earnings row.
	var earn CreatorEarnings
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("tenant_id = ?", tenantID).First(&earn).Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		earn = CreatorEarnings{TenantID: tenantID, CreatorID: creatorID}
		if err := tx.Create(&earn).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("tenant_id = ?", tenantID).First(&earn).Error; err != nil {
			return err
		}
	}
	earn.AvailableLing += net
	earn.TotalEarnedLing += net
	earn.TotalPlatformFee += fee
	earn.UpdatedAt = time.Now()
	if err := tx.Save(&earn).Error; err != nil {
		return err
	}

	rt := RefTypeFiatOrder
	rid := orderID
	etype := source
	if etype == "" {
		etype = earningTypeFromRef(source)
	}
	rec := EarningRecord{
		TenantID:  tenantID,
		CreatorID: creatorID,
		Type:      etype,
		GrossLing: gross,
		FeeLing:   fee,
		FeeRate:   feeRate,
		NetLing:   net,
		RefType:   &rt,
		RefID:     &rid,
	}
	if payerUserID != 0 {
		p := payerUserID
		rec.PayerUserID = &p
	}
	return tx.Create(&rec).Error
}

func earningTypeFromRef(refType string) string {
	switch refType {
	case RefTypeVisitorSubscription:
		return EarningTypeVisitorSubscription
	case RefTypeContentPurchase:
		return EarningTypeContentPurchase
	default:
		return refType
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// Withdrawal support primitives (freeze / unfreeze / finalize)
// ─────────────────────────────────────────────────────────────────────────────

// FreezeEarnings moves ling from available_ling → frozen_ling on withdrawal apply.
func (s *Service) FreezeEarnings(ctx context.Context, tenantID, amount uint64) (*CreatorEarnings, error) {
	var out *CreatorEarnings
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		e, err := s.FreezeEarningsTx(tx, tenantID, amount)
		if err != nil {
			return err
		}
		out = e
		return nil
	})
	return out, err
}

// FreezeEarningsTx moves ling from available_ling → frozen_ling inside the
// caller's transaction so a withdrawal row and its freeze commit atomically.
func (s *Service) FreezeEarningsTx(tx *gorm.DB, tenantID, amount uint64) (*CreatorEarnings, error) {
	if tx == nil || tenantID == 0 || amount == 0 {
		return nil, fmt.Errorf("wallet.FreezeEarningsTx: invalid args")
	}
	var e CreatorEarnings
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("tenant_id = ?", tenantID).First(&e).Error; err != nil {
		return nil, err
	}
	if e.AvailableLing < amount {
		return nil, ErrInsufficientEarnings
	}
	e.AvailableLing -= amount
	e.FrozenLing += amount
	e.UpdatedAt = time.Now()
	if err := tx.Save(&e).Error; err != nil {
		return nil, err
	}
	return &e, nil
}

// UnfreezeEarnings returns frozen ling back to available (e.g. withdrawal rejected).
func (s *Service) UnfreezeEarnings(ctx context.Context, tenantID, amount uint64) (*CreatorEarnings, error) {
	var out *CreatorEarnings
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		e, err := s.UnfreezeEarningsTx(tx, tenantID, amount)
		if err != nil {
			return err
		}
		out = e
		return nil
	})
	return out, err
}

// UnfreezeEarningsTx returns frozen ling to available inside the caller's tx.
func (s *Service) UnfreezeEarningsTx(tx *gorm.DB, tenantID, amount uint64) (*CreatorEarnings, error) {
	if tx == nil || tenantID == 0 || amount == 0 {
		return nil, fmt.Errorf("wallet.UnfreezeEarningsTx: invalid args")
	}
	var e CreatorEarnings
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("tenant_id = ?", tenantID).First(&e).Error; err != nil {
		return nil, err
	}
	if e.FrozenLing < amount {
		return nil, ErrInsufficientFreeze
	}
	e.FrozenLing -= amount
	e.AvailableLing += amount
	e.UpdatedAt = time.Now()
	if err := tx.Save(&e).Error; err != nil {
		return nil, err
	}
	return &e, nil
}

// FinalizeWithdrawal consumes frozen ling on successful payout.
func (s *Service) FinalizeWithdrawal(ctx context.Context, tenantID, amount uint64) (*CreatorEarnings, error) {
	var out *CreatorEarnings
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		e, err := s.FinalizeWithdrawalTx(tx, tenantID, amount)
		if err != nil {
			return err
		}
		out = e
		return nil
	})
	return out, err
}

// FinalizeWithdrawalTx consumes frozen ling inside the caller's transaction so a
// withdrawal status transition and its balance mutation commit atomically.
func (s *Service) FinalizeWithdrawalTx(tx *gorm.DB, tenantID, amount uint64) (*CreatorEarnings, error) {
	if tx == nil || tenantID == 0 || amount == 0 {
		return nil, fmt.Errorf("wallet.FinalizeWithdrawalTx: invalid args")
	}
	var e CreatorEarnings
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("tenant_id = ?", tenantID).First(&e).Error; err != nil {
		return nil, err
	}
	if e.FrozenLing < amount {
		return nil, ErrInsufficientFreeze
	}
	e.FrozenLing -= amount
	e.TotalWithdrawnLing += amount
	e.UpdatedAt = time.Now()
	if err := tx.Save(&e).Error; err != nil {
		return nil, err
	}
	return &e, nil
}

// RecordCreatorLedgerTx appends a wallet-ledger entry for a creator withdrawal
// movement (freeze/unfreeze/withdraw) inside the caller's transaction, so the
// funds flow is auditable alongside the earnings mutation. balanceAfter is the
// creator's available ling after the change.
func (s *Service) RecordCreatorLedgerTx(tx *gorm.DB, creatorID uint64, txType string, amount int64, balanceAfter uint64, withdrawalID uint64, remark string) error {
	if tx == nil || creatorID == 0 || txType == "" || withdrawalID == 0 {
		return fmt.Errorf("wallet.RecordCreatorLedgerTx: invalid args")
	}
	rt := RefTypeWithdrawalRequest
	rid := withdrawalID
	entry := Transaction{
		UserID:       creatorID,
		Type:         txType,
		Amount:       amount,
		BalanceAfter: balanceAfter,
		RefType:      &rt,
		RefID:        &rid,
	}
	if remark != "" {
		r := remark
		entry.Remark = &r
	}
	return tx.Create(&entry).Error
}

// GetOrCreateEarnings ensures a creator_earnings row exists for a tenant.
func (s *Service) GetOrCreateEarnings(ctx context.Context, tenantID, creatorID uint64) (*CreatorEarnings, error) {
	var e CreatorEarnings
	err := s.db.WithContext(ctx).Where("tenant_id = ?", tenantID).First(&e).Error
	if err == nil {
		return &e, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	e = CreatorEarnings{TenantID: tenantID, CreatorID: creatorID}
	if err := s.db.WithContext(ctx).Create(&e).Error; err != nil {
		if re := s.db.WithContext(ctx).Where("tenant_id = ?", tenantID).First(&e).Error; re == nil {
			return &e, nil
		}
		return nil, err
	}
	return &e, nil
}

// ReverseOrderEarnings claws back creator earnings when a fiat order is refunded
// or charged back. Idempotent by (type=refund, ref_type=order_refund, ref_id=orderID).
func (s *Service) ReverseOrderEarnings(tx *gorm.DB, orderID uint64) error {
	if tx == nil || orderID == 0 {
		return nil
	}
	const refundRefType = "order_refund"
	var already int64
	if err := tx.Model(&EarningRecord{}).
		Where("type = ? AND ref_type = ? AND ref_id = ?", EarningTypeRefund, refundRefType, orderID).
		Count(&already).Error; err != nil {
		return err
	}
	if already > 0 {
		return nil
	}

	var rec EarningRecord
	if err := tx.Where("ref_type = ? AND ref_id = ?", RefTypeFiatOrder, orderID).Order("id DESC").First(&rec).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil // no earnings to reverse
		}
		return err
	}

	var earn CreatorEarnings
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("tenant_id = ?", rec.TenantID).First(&earn).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	// Claw back up to the available balance. The shortfall (earnings already
	// withdrawn) is recorded as the actual reversed amount rather than dropping
	// the ledger to zero, so the audit trail reflects what was truly recovered.
	reversed := rec.NetLing
	if earn.AvailableLing < rec.NetLing {
		reversed = earn.AvailableLing
	}
	earn.AvailableLing -= reversed
	if earn.TotalEarnedLing >= rec.NetLing {
		earn.TotalEarnedLing -= rec.NetLing
	} else {
		earn.TotalEarnedLing = 0
	}
	earn.UpdatedAt = time.Now()
	if err := tx.Save(&earn).Error; err != nil {
		return err
	}

	rt := refundRefType
	rid := orderID
	return tx.Create(&EarningRecord{
		TenantID:  rec.TenantID,
		CreatorID: rec.CreatorID,
		Type:      EarningTypeRefund,
		GrossLing: reversed,
		FeeLing:   0,
		NetLing:   reversed,
		RefType:   &rt,
		RefID:     &rid,
	}).Error
}
