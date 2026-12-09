# 06 — Code Correctness (incl. the uncommitted diff)

**Date:** 2026-06-08 · **Dimension:** Bugs in the billing plan-upgrade diff + payment/wallet/tenant correctness hotspots.

> **修复状态（2026-12-09）**：C#1 ✅ 已修复（Webhook 按 `extra.tenant_id` 解析租户）；C#2 🟡 部分修复（新增升级方向守卫，proration 未实现）；C#3 ✅ 已修复（方向守卫阻止免费/降价切换；免费路径亦会取消旧 active 订阅）；C#5 ✅ 已修复（回调复核金额/币种）；C#11 ✅ 已修复（`GetTenantPlan` 错误不再被吞）。其余条目（C#4、C#6–C#10、C#12–C#14）未逐项复核，保留原结论。

## Scope

The uncommitted diff under review (`git diff HEAD`):
- `internal/tenant/handler_plans.go` (new, ~198 lines — creator plan-upgrade flow)
- `internal/tenant/handler.go` (1 line)
- `frontend/src/app/creator/settings/billing/page.tsx`
- `frontend/src/lib/api.ts` (`getOrder`, `creatorUpgradePlan`)

## Overall assessment

The diff implements a creator plan-upgrade flow but contains one **Critical** bug that breaks the entire paid-upgrade path: the async webhook activation (`activateCreatorPlanSubscription`) resolves the tenant via `creator_id = order.UserID`, while the new handler stores tenant only in `extra.tenant_id` — so the `extra.tenant_id` written by the handler is silently ignored, and if the upgrading user is not the tenant's `creator_id`, the plan is applied to the wrong tenant or fails entirely. There is also **no upgrade-vs-downgrade / proration check**, so a paid user can "upgrade" to a cheaper plan and pay full price while forfeiting remaining paid time. Several smaller issues: ignored DB errors, duplicated frontend polling logic, and message-styling misclassification. The free-plan and gateway paths are otherwise structurally sound.

## Cross-file consistency (verified OK)
- `api.ts:creatorUpgradePlan` sends `{plan_id, return_url}`; handler binds `{PlanID, ReturnURL}`; response `checkout_url`/`message` consumed correctly by `handleUpgrade`.
- `getOrder` → `GET /orders/:order_no` is ownership-scoped (`order.UserID != userID` → not found), so polling works for the creating user — which reinforces #1 (activation keys off `creator_id`, not this `user_id`).
- Order status uses `'cancelled'` (matching the frontend polling).

## Findings (most severe first)

### C#1 — [Critical] Paid upgrade webhook resolves tenant by `creator_id`, ignoring `extra.tenant_id`
- **Where:** `internal/subscription/service.go:660-665` (`activateCreatorPlanSubscription`) vs `internal/tenant/handler_plans.go:401-408`.
- **Failure:** Order is created with `user_id = authenticated user` and `extra.tenant_id = t.ID`. After payment, the webhook runs `SELECT id FROM tenants WHERE creator_id = order.UserID`. If the paying user's id ≠ that tenant's `creator_id` (team member / delegated access / any model where they differ), `tenantID` resolves to 0 → error → the whole webhook transaction rolls back → **order stuck `pending` forever, money taken, plan never applied**. If the user owns a *different* tenant, **that other tenant gets upgraded instead**.
- **Fix:** Resolve the tenant from `order.extra.tenant_id` (the value the handler already stores), not from `creator_id`.

### C#2 — [Critical] No upgrade-vs-downgrade / proration check
- **Where:** `internal/tenant/handler_plans.go:334-344`.
- **Failure:** Tenant on yearly `pro` with 11 months left POSTs the monthly `basic` `plan_id`. Handler only checks `currentPlan.ID != plan.ID`, creates a basic order; on payment the webhook overwrites `tenant.plan = basic` and `plan_expires_at = now+1mo`, **destroying ~11 months of paid pro time with no refund/proration**, charging the basic price in full.
- **Fix:** Compute upgrade vs downgrade by price/tier; block or proration-credit downgrades; carry remaining time forward.

### C#3 — [High] Free-plan switch silently forfeits an active paid subscription
- **Where:** `handler_plans.go:346-384` (free path).
- **Failure:** Tenant on a paid plan with weeks remaining POSTs a `Price==0` plan → transaction cancels the active paid sub, creates a free sub, sets `plan_expires_at = NULL` — instant downgrade forfeiting paid time, no confirmation it's an intended downgrade.
- **Fix:** Treat free switch as a downgrade (confirm, schedule at period end).

### C#4 — [High] No idempotency / double-submit protection on order creation
- **Where:** `handler_plans.go:401-408`.
- **Failure:** User clicks 升级, goes to checkout, hits back, clicks again → two `CPS-` orders for the same plan. If both complete (duplicate provider sessions/retries), the webhook activates twice → two active subs, double charge.
- **Fix:** Idempotency key tying an order to a single intent; dedupe by `(tenant, plan, pending)`.

### C#5 — [High] Webhook never re-validates amount/currency against the order
- **Where:** `handler_plans.go:401-408` vs `subscription/service.go:740-743` (`processPayment`).
- **Failure:** `processPayment` sets order status but never compares `event.Amount` to `order.amount`. A tampered/cheaper completed checkout (or provider misconfig) still triggers full activation — pay less than `plan.Price`, get the plan.
- **Fix:** Assert `event.Amount`/currency equals the order's expected amount before activation. (See Security L1 for the x402-specific case.)

### C#6 — [Medium] CreateCheckoutSession failure orphans the pending order
- **Where:** `handler_plans.go:411-428`.
- **Failure:** Order INSERT succeeds, `gw.CreateCheckoutSession` errors → 500 returned but the pending order persists (no redirect, UI stuck on "订单处理中"); retries pile up more pending orders.
- **Fix:** Mark/delete the order on checkout-creation failure (or create it only after the session succeeds).

### C#7 — [Medium] `provider_ref` update is non-transactional and its result ignored
- **Where:** `handler_plans.go:430-437`.
- **Failure:** Second `UPDATE orders SET extra…` (provider_ref) result is unchecked; a DB blip / crash between INSERT and UPDATE leaves the order without `provider_ref`, so webhook-to-order reconciliation can't match it.
- **Fix:** Set `provider_ref` in the same insert/transaction; check the Exec error.

### C#8 — [Medium] `resolvePlatformCheckoutGateway` ignores the Scan error
- **Where:** `handler_plans.go:456-461`.
- **Failure:** If `site_configs` errors, `provider` stays `""` with no error, falling through to the candidate loop and picking the first configured of paypal/stripe/x402 — potentially the wrong gateway.
- **Fix:** Handle the Scan error; don't silently fall through.

### C#9 — [Medium] Frontend order-polling logic duplicated and racy
- **Where:** `billing/page.tsx:101-153`.
- **Failure:** On mount with `?order_no=`, the IIFE and the first interval tick both fetch/branch; both may see `paid`, both call `loadData()`/`clearInterval()` — wasteful, and duplicated code can drift.
- **Fix:** Extract one polling function; guard against concurrent runs.

### C#10 — [Medium] In-progress message styled as success
- **Where:** `billing/page.tsx:223-229,110-113`.
- **Failure:** "订单处理中…" is matched by substring styling and shown green/success, implying payment succeeded while still pending.
- **Fix:** Add an explicit `pending`/`info` severity instead of substring matching.

### C#11 — [Medium] `GetTenantPlan` error swallowed, bypassing the duplicate-plan guard
- **Where:** `handler_plans.go:340-344`.
- **Failure:** If `GetTenantPlan` errors, `err == nil && …` is false → the "already on this plan" check is skipped → user can re-purchase the plan they already have (double charge).
- **Fix:** Treat the error as fatal (don't proceed) rather than skipping the guard.

### C#12 — [Low] Free path triggers on `BillingCycle == "free"` regardless of price
- **Where:** `handler_plans.go:347,354-372`.
- **Failure:** A plan misconfigured `billing_cycle='free'`, `price=99` hits the free branch (the OR) → paid tier activated for free.
- **Fix:** Gate the free path on price only, or require both conditions.

### C#13 — [Low] Order numbers collide within the same millisecond
- **Where:** `handler_plans.go:392,905`.
- **Failure:** `CPS-`/`VSO-` order_no derived from `time.Now()` to ms; two requests in the same ms produce identical order_no → INSERT failure (500) or webhook matching the wrong order. Other code uses a UUID (`generateOrderNo()`).
- **Fix:** Use the UUID-based `generateOrderNo()` scheme.

### C#14 — [Low] Float rounding between gateway amount and stored decimal unreconciled
- **Where:** `handler_plans.go:413,933`.
- **Failure:** Gateway charged `int64(math.Round(plan.Price*100))` but the order stores `plan.Price` (decimal); for drift-prone values the minor-unit charge and stored decimal can disagree by a cent, undetected (no webhook amount check, see C#5).
- **Fix:** Store the integer minor-unit amount as the canonical order amount. (See DB D6.)

## Note (out of dimension, flag for Security)
`creatorPlanReturnURL` accepts an attacker-supplied absolute `return_url` (`u.IsAbs()`) as the gateway `SuccessURL` — limited but worth an open-redirect look.
