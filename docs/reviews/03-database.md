# 03 — Database Schema

**Date:** 2026-06-08 · **Dimension:** Schema design, integrity, indexing, tenant isolation, migrations, money correctness, SQL safety.

## Overall assessment

The schema is generally well-engineered: consistent InnoDB/utf8mb4_unicode_ci, sensible PKs, good index coverage on FK/filter columns, and a genuinely well-designed wallet/earnings ledger (integer "ling" units, `SELECT … FOR UPDATE` row locks, transactional mutations, app-level idempotency). Go data access is uniformly GORM with parameterized queries — **no SQL injection vectors** and no dynamic `ORDER BY` from user input.

The two biggest structural weaknesses: (1) financial and `tenant_id` columns have almost **no foreign keys**, leaving money and tenant data exposed to orphan rows; and (2) there are **three divergent schema dumps** at different versions, with `cms.sql` stale by ~6 tables. Tenant isolation is implemented well at the query layer but **not at the schema layer**. The installer uses `migrations/init.sql` as the baseline with no `schema_migrations` version table, so migration ordering/idempotency is informal.

## Findings

### D1 — [High] Financial tables have no foreign keys
- **Evidence:** `migrations/019_ling_wallet_system.sql` / `init.sql` — `user_wallets`, `wallet_transactions`, `recharge_orders`, `creator_earning_records`, `withdrawal_requests` carry id columns but define no FKs (only plain indexes). Only `creator_earnings.fk_ce_tenant` exists; `withdrawal_requests` has zero FKs.
- **Impact:** Deleting a user/tenant orphans wallet rows, ledger entries, withdrawal requests with no DB-level protection; money rows can reference non-existent accounts.
- **Recommendation:** Add FKs with `ON DELETE RESTRICT` for money tables (`user_wallets.user_id`, `wallet_transactions.user_id`, `recharge_orders.user_id`, `creator_earning_records.{tenant_id,creator_id}`, `withdrawal_requests.{tenant_id,creator_id,processed_by}`).

### D2 — [High] `users.id` is signed BIGINT but tenant/wallet keys are BIGINT UNSIGNED
- **Evidence:** `users.id BIGINT` (signed); `tenants.creator_id`, `user_wallets.user_id`, all `tenant_id` columns are `BIGINT UNSIGNED`. Migration 028 documents the workaround (`created_by` kept signed so its FK can be created).
- **Impact:** Type mismatch blocks FK creation (root cause of D1); Go models use `uint64` for user IDs mapping to a signed column — latent range/marshaling hazard.
- **Recommendation:** Standardize signedness for all PK/FK id columns (preferably `BIGINT UNSIGNED` everywhere, migrating `users.id`).

### D3 — [High] `tenant_id` columns lack FK and were added `DEFAULT 0`
- **Evidence:** `migrations/004_creator_subsite.sql` adds `tenant_id BIGINT UNSIGNED NOT NULL DEFAULT 0` to `contents`, `media`, `comments`, `categories`, `tags` with only an index, no FK.
- **Impact:** Rows can be written with `tenant_id = 0` (no such tenant) and silently escape every `tenant_id = ?` filter — a tenant-isolation hole.
- **Recommendation:** Drop the `DEFAULT 0`, backfill zero rows, add `FOREIGN KEY (tenant_id) REFERENCES tenants(id)`.

### D4 — [High] Schema drift across three dump files; `cms.sql` is stale
- **Evidence:** `cms.sql` = 51 tables, `migrations/full_dump.sql` = 51, `migrations/init.sql` = 57. `cms.sql`/`full_dump.sql` miss `tenant_site_workspaces`, `tenant_workspace_revisions`, `tenant_workspace_layers`, `tenant_git_config`, `tenant_theme_config`, `auto_generated_pages` (migrations 022 + 028). The installer bootstraps from `migrations/init.sql` only (`internal/install/service.go`, `cmd/server/main.go:141`).
- **Impact:** `cms.sql`/`full_dump.sql` are misleading dead snapshots.
- **Recommendation:** Delete or archive `cms.sql`/`full_dump.sql`; keep `init.sql` as the single baseline, regenerate it from migrations in CI.

### D5 — [Medium] Wallet idempotency is application-enforced, not DB-enforced
- **Evidence:** `internal/wallet/service.go` `Credit`/`Debit`/`SpendForCreator` guard duplicates via `COUNT`/`First` on `(ref_type, ref_id, type)`, but `wallet_transactions`/`creator_earning_records` only have a **non-unique** index `idx_wt_ref` (migration 019).
- **Impact:** Two concurrent webhook deliveries for the same ref can both pass the in-tx check before either commits (the `FOR UPDATE` locks the wallet row, not the ledger ref) → double credit/debit.
- **Recommendation:** Add `UNIQUE (ref_type, ref_id, type)` on `wallet_transactions` and `UNIQUE (ref_type, ref_id)` on `creator_earning_records`. (`recharge_orders` and `content_purchases` are already protected via `uk_content_user` + status check.)

### D6 — [Medium] Mixed money representations: integer ling vs DECIMAL/float64 fiat — ✅ RESOLVED (2026-06-08)

> Resolved: all fiat amount columns converted to `BIGINT` minor units (cents/分) and Go fields to `int64`, matching the Ling integer convention. No float money types remain. `init.sql` + `migrations/033_money_to_cents.sql` (widen→×100→narrow; **test on staging — not MySQL-verified here**); backend `pkg/money` helpers; frontend `lib/money.ts` (`centsToYuan`/`yuanToCents`) applied across all price/amount display+input sites (tsc clean). Rates (`exchange_rate`, `*_fee_rate`) intentionally stay DECIMAL. Original finding below.

- **Evidence:** Ling uses `BIGINT` integer units (good). But `orders.amount`, `content_purchases.amount`, `subscription_products.price`, `visitor_plans.price`, `recharge_orders.fiat_amount` are `DECIMAL(10,2)` mapped to Go `float64` (`internal/purchase/model.go`; `internal/wallet/recharge.go` does `math.Round(float64(...)/rate*100)/100`).
- **Impact:** DECIMAL↔float64 round-trips invite rounding errors in fiat/exchange-rate math.
- **Recommendation:** Scan DECIMAL into `shopspring/decimal` or store fiat as integer cents; avoid float arithmetic on money.

### D7 — [Medium] Migration 005 is not idempotent
- **Evidence:** `migrations/005_seed_and_fixes.sql:8-10` — `ALTER TABLE contents DROP INDEX uk_contents_slug, ADD UNIQUE KEY uk_tenant_slug…` with no existence guard (contrast 004's `information_schema` procedure). No `schema_migrations` table prevents re-application.
- **Recommendation:** Add a version-tracking table (or adopt golang-migrate/goose) and/or guard the index drops.

### D8 — [Medium] `orders.tenant_id` nullable with no FK; legacy `subscriptions` has no tenant_id
- **Evidence:** `orders.tenant_id bigint unsigned DEFAULT NULL`, indexed but no FK. The base `subscriptions` table (migration 001) has no `tenant_id` (platform-level), while `visitor_subscriptions`/`creator_plan_subscriptions` (008) are tenant-scoped with FKs.
- **Impact:** Orders can't be reliably attributed to a tenant; the dual subscription model is easy to confuse.
- **Recommendation:** Decide whether `orders` is platform-global (document it) or tenant-scoped (NOT NULL + FK); confirm legacy `subscriptions` is intentionally platform-only.

### D9 — [Medium] Financial/status columns use free-string VARCHAR instead of ENUM
- **Evidence:** `wallet_transactions.type`, `recharge_orders.status`, `withdrawal_requests.status` are VARCHAR (019); `content_purchases.status VARCHAR(20)` (017). Migration 001 uses tight ENUMs for `orders.status` etc.
- **Impact:** No DB validation; a typo'd status (`"complete"` vs `"completed"`) silently corrupts financial state and breaks idempotency checks.
- **Recommendation:** Convert to ENUM or add CHECK constraints.

### D10 — [Low] Tenant isolation enforced only in application code
- **Evidence:** `internal/tenant/scope.go` `TenantScope` + consistent `WHERE tenant_id = ?` (correct everywhere sampled), but no DB-level RLS or composite-FK guarantee.
- **Impact:** One missed `Scopes(TenantScope(...))` leaks data; blast radius enlarged by the `tenant_id=0` default (D3).
- **Recommendation:** Add a lint/test asserting tenant-scoped models always carry the scope; add the D3 FKs.

### D11 — [Low] `media`/`comments` not strictly tenant-isolated by content
- **Evidence:** `comments.content_id` FK ignores tenant; no composite constraint tying a comment to a same-tenant content row.
- **Recommendation:** Enforce same-tenant at the service layer and document the invariant.

### D12 — [Low] `tenants.creator_id` UNIQUE but no FK to `users`
- **Evidence:** `migrations/004` — `creator_id … NOT NULL UNIQUE`, no FK (blocked by D2).
- **Recommendation:** Add the FK once id signedness is unified.

### D13 — [Low] Timestamp type inconsistency (`DATETIME` vs `TIMESTAMP`)
- **Evidence:** `init.sql` has 81 `DATETIME` and 95 `TIMESTAMP`; mixed across migrations; no explicit timezone handling.
- **Impact:** `TIMESTAMP` is 2038-limited and session-tz-converted; mixing causes off-by-timezone bugs in expiry/scheduling comparisons.
- **Recommendation:** Standardize on `DATETIME`/`DATETIME(3)` stored in UTC.

### D14 — [Low] Migration 022 relies on `DROP COLUMN IF EXISTS` (MySQL 8.0.23+)
- **Evidence:** `migrations/022_split_tenant_theme_git.sql:82-95`; header claims "MySQL 8.0+".
- **Recommendation:** Document the real minimum (8.0.23) or guard with the `information_schema` procedure pattern.

### D15 — [Info] Wallet/earnings concurrency design is correct
- **Evidence:** `internal/wallet/service.go` — every mutation in `db.Transaction` with `clause.Locking{Strength:"UPDATE"}`; balances clamped (`fee > gross`, `balance < amount`); ledger records `balance_after`; fee math bounded to [0,1]. `recharge.go MarkPaid` re-checks status in-tx for idempotency.
- **Recommendation:** None beyond D5.

### D16 — [Info] No SQL injection / unsafe query construction found
- **Evidence:** No `fmt.Sprintf` into SQL; raw queries in `internal/purchase/handler.go` use `?` placeholders; all `Order(...)` clauses are hardcoded literals.
- **Recommendation:** Maintain GORM-parameterized discipline; never interpolate sort/filter params.
