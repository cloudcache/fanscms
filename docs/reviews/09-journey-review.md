# 09 — End-to-End Journey Review (User & Creator Closed Loops)

**Date:** 2026-06-08 · **Method:** 4 read-only agents tracing each journey through backend + frontend code · **Scope:** the two closed loops requested — (1) user / user-creator account loop, (2) creator content + monetization loop. Reflects current post-fix code.

---

## ✅ Resolution status (2026-06-08, this fix loop)

All six prioritized items are **fixed** (build green; new logic covered by unit tests; the two pre-existing failures — Hugo E2E + a render test-compile — are unrelated):

| ID | Fix | Key files / tests |
|----|-----|-------------------|
| **J1** | Fiat sales now credit creator earnings (fiat→ling, fee split, idempotent by `fiat_order`/orderID), atomic with activation via a new `EarningsCreditor` hook | `internal/wallet/service.go` (`CreditOrderEarnings`), `internal/subscription/service.go`, wired in `main.go`; `earnings_fiat_test.go` |
| **J5** | Recharge webhook verifies settled amount/currency before crediting | `internal/wallet/recharge.go`, `WebhookPayload`, `main.go` adapter |
| **J3** | Login rejects non-active (disabled/banned) accounts; refresh re-checks status | `internal/auth/service.go` |
| **J4** | Password change/reset bumps `users.token_version`; refresh validates it → all old sessions revoked | `internal/auth/{service,model}.go`, `internal/user/service.go`, migration `031` |
| **J6** | Dashboard `post_count`/`total_likes_received` computed live (revives auto-promotion); creator contents list enriched with per-content like/comment counts; stats "views" column no longer shows likes | `internal/creator/service.go`, `internal/content/{service,model}.go`, `frontend/.../creator/stats/page.tsx` |
| **J2** | Forgot-password flow: hashed single-use expiring tokens, `/auth/forgot-password` + `/auth/reset-password` (rate-limited, enumeration-safe), pluggable mailer (log fallback; SMTP pluggable), frontend pages | `internal/auth/password_reset.go` (+test), `handler.go`, migration `032`, `frontend/src/app/{forgot,reset}-password/page.tsx`, `api.ts` |

**Caveats:** the `031`/`032` migrations + `init.sql` schema changes are not MySQL-run-verified here (no MySQL; tests use sqlite); J2 email delivery uses a **log fallback** until an SMTP `Mailer` is wired; the frontend pages follow existing patterns but weren't run through `next build` in this environment.

---

## 🔴 Executive summary (original findings — now resolved above)

Both loops are **substantially built**, but each has a hole that breaks the "closed" property:

| # | Severity | Issue | Where |
|---|----------|-------|-------|
| J1 | **Critical** | **Fiat sales credit no creator earnings.** Stripe/PayPal/x402 webhooks only activate access — `activateVisitorSubscription`/`activateContentPurchase` never credit `creator_earnings`. Every non-Ling sale = zero revenue + zero platform-fee accounting. The earnings loop only closes on the Ling path. | `internal/subscription/service.go:627-750` |
| J2 | High | **Forgot-password does not exist** — no endpoint, no token/email mechanism, no frontend page. A locked-out / forgetful user has no recovery except an admin. | `internal/auth/handler.go:65-76` (absent) |
| J3 | High | **Login ignores account status** — `disabled`/`banned` users still authenticate and get tokens; admin ban is ineffective. | `internal/auth/service.go:125-206` |
| J4 | High | **Password change doesn't revoke tokens** — old refresh/access tokens survive a password change (up to 7 days). | `internal/user/service.go:248-263` |
| J5 | High | **Recharge webhook skips amount verification** — the recharge hook returns before the amount check, so an underpaid/replayed `paid` webhook credits full Ling. (The same bug was fixed for subscription orders but missed here.) | `internal/subscription/service.go:386-391` vs `414-422`; `internal/wallet/recharge.go:151-206` |
| J6 | High | **Creator stats are non-functional** — `post_count` and `total_likes_received` are never written (dashboard reads 0; auto-promotion thresholds dead); the stats page's "views" column renders the like count; per-content comment/reaction counts aren't wired into the list endpoint. | `internal/reaction/service.go`, `internal/creator/service.go`, `frontend/src/app/creator/stats/page.tsx:374` |
| J7 | Medium | **No in-CMS traffic analytics** — no view counting anywhere; `user_stats.total_views` is read but never written. Analytics is fully outsourced to a pasted GA/Umami snippet. | `frontend/src/app/creator/stats/page.tsx:31-158` |

---

## Loop 1 — User / user-creator account loop

### 1. Registration — ✅ Complete
Validation (username `alphanum_underscore` 3–64, email, password ≥8), duplicate handling, bcrypt, transactional creator bootstrap, IP rate-limit 5/min. `internal/auth/{handler,service}.go`, `frontend/src/app/register/page.tsx`.
- *Low:* concurrent duplicate insert surfaces as generic 500 not 409; registration messages distinguish username-vs-email (mild enumeration).

### 2. Login + wrong-password handling — ✅ Complete (with bugs)
Generic `邮箱或密码错误` (no enumeration via message), account lockout after 5 fails / 15 min, IP rate-limit 10/min. `internal/auth/service.go:125-206`.
- **J3 (High):** no `user.Status` check — banned/disabled users log in.
- *Medium:* timing side-channel (unknown email skips bcrypt → enumerable); lockout `LoginFailCount` never auto-resets after the window, so one fail after expiry re-locks.
- *Low:* lockout returns a distinct `40302` code, signaling a valid+locked email.

### 3. Forgot password / reset — ❌ Missing (J2, High)
No backend endpoint, no reset-token table, no SMTP/mailer anywhere, no frontend page/link. Only **admin-initiated** reset exists (`PUT /users/:id/password`). Recommend: request-reset → emailed single-use expiring hashed token → set-new-password, with its own rate-limit and a generic "if an account exists…" response.

### 4. Change password (logged in) — ⚠️ Partial
Old-password verified before update; wrong old → 403. `internal/user/service.go:248-263`.
- **J4 (High):** no token/session invalidation on change (or on admin reset) — the `TokenStore.Blacklist`/`DeleteRefresh` exist but aren't called. Add a per-user token epoch/version checked at refresh + in `Auth`.
- *Medium:* policy mismatch — register requires ≥8, change/admin-reset only ≥6 (downgrade possible).
- *Low:* endpoint not per-user rate-limited; undocumented.

### 5. Token issuance / refresh / logout — ✅ Complete
HS256 (alg pinned, confusion-safe), refresh **rotation** (blacklist old + issue new), logout blacklists refresh. Redis-or-memory store (from prior work).
- *Medium:* logout reads the access `jti` but doesn't blacklist it — access token valid up to 15 min post-logout (no jti check in `Auth`).
- *Low:* `UserRateLimit` key bug `string(rune(uid))` collides large IDs (`pkg/middleware/ratelimit.go:68`).

### 6. Profile maintenance — ✅ Complete
`GET/PUT /users/me` JWT-scoped (no IDOR); display name + avatar self-service; email/username admin-only (uniqueness checked there). `internal/user/`.
- *Low:* partial PUT to `/users/me` blanks omitted field (non-pointer request + unconditional `Updates` map) — `service.go:37-40`, `repository.go:113-119`.
- *Low:* no length/scheme validation on `avatar_url` (rendered into `<img src>`).

### 7. Recharge + balance + billing — ⚠️ Partial
- **Recharge:** server-priced (integer cents via `pkg/money`), idempotent credit with `FOR UPDATE` + DB unique ledger key. But **J5 (High):** webhook never verifies the settled amount.
- **Balance/transactions:** ✅ `GET /wallet/me` + `/wallet/me/transactions` correctly user-scoped, paginated; real `/wallet` UI in header nav.
- **Billing/history:** ⚠️ Medium — the page named `creator/settings/billing` is actually the **creator plan-upgrade** page, not a user order/recharge history. Recharge-order history is **admin-only** (`GET /admin/recharge-orders`); a user can't see their pending/failed recharges (only the single order they hold the `order_no` for). The ledger substitutes for completed entries, but there's no "my recharge orders" listing. Recommend `GET /wallet/me/recharge-orders`.
- **Spending debits:** ✅ content purchase + visitor subscription via `SpendForCreator` are atomic, idempotent, integer-only, and appear in the ledger.
  - *Low:* purchase `status='completed'` update error ignored after a successful debit (`internal/purchase/handler.go:310`).

---

## Loop 2 — Creator content + monetization loop

### 1. Post creation → publish → build → live — ✅ Complete
Draft/publish state machine, tenant/author scoping, markdown + visual editor, version history, moderation intercept. **Publishing triggers a build** (`PublishBuild`) → MQ worker → atomic swap into `@<slug>`. `internal/content/`, `internal/creator/handler.go`, `internal/build/{publisher,executor}.go`.
- *Low:* most `PublishBuild` calls ignore the returned error — a failed enqueue silently leaves the live site stale. Log at minimum.

### 2. Page vs Post — ⚠️ Partial (functional, semantics not enforced)
`type` is first-class (post/page/article/…) and pages render via `<type>/single.html` fallback. But:
- *Medium:* pages are **not excluded from the homepage/list feed** (`toPageSummaries`/`buildListPages` include all non-branch content) — a `page` (about/contact) shows up in the post stream.
- *Low:* flat slug space (no `/posts/` vs root section separation by type).

### 3. Themes — ✅ Complete
List/marketplace (FS + DB merge), zip upload (admin, descriptor-validated), install (CoW, paid-theme capability-gated), **activate triggers a full rebuild**. `internal/template/handler.go`, `internal/tenant/{handler,service}.go`.
- *Low:* install/activate file-copy failures are logged but non-fatal — a DB-installed theme whose files failed to copy silently renders the default theme.

### 4. Custom domains — ⚠️ Partial
Add (quota-gated) → TXT record `_cms-verify.<domain>` → real `LookupTXT` verify → `ssl_status=active` → on-demand TLS (ask endpoint validates against DB live). `internal/tenant/service.go:636-748`, `internal/caddy/ask.go`.
- *Medium:* `verifying`/`provisioning` SSL states are **defined and trusted by the ask validator but never set** — verification is single-shot/manual (creator must click Verify), no background poller; a `pending` domain isn't eligible for TLS.
- *Low:* nothing sets `is_primary`, so `site_url` (used for absolute permalinks/SEO) never switches to a verified custom domain.
- *Low:* domain activation doesn't trigger a rebuild → stale absolute URLs until next content build.

### 5. Monetization plans + access gating — ✅ Complete (1 medium bug)
Visitor plans CRUD (quota-gated), per-content pricing, paid-content modes (`paid_once`/`subscription_required`/`tier_required`/`mixed_blocks`); build emits `access-rules.json`/`manifest.v2.json` (blur/full variants); router + backend access-check enforce correctly, fail-safe to blur. `internal/tenant/handler_plans.go`, `internal/build/access_artifacts.go`, `cmd/server/main.go:559-688`.
- *Medium:* plan upgrade/downgrade guard compares raw prices ignoring billing cycle, so legitimate cycle changes (monthly↔yearly) can be wrongly rejected (`handler_plans.go:355`).

### 6. Earnings / revenue — ⚠️ Partial → **Critical hole**
- Ling path: ✅ `SpendForCreator` credits `creator_earnings` net of fee, atomically + idempotently; earnings view + withdrawal (with atomic freeze) work; UI present.
- **J1 (Critical):** **fiat path credits nothing** — see executive summary. This is the single most important fix.
- *Medium:* no revenue-over-time series/chart (only lifetime totals); add a `GROUP BY DATE(created_at)` aggregation over `earning_records`.

### 7. Traffic + interaction stats — ❌ Mostly broken
- **Followers:** ✅ maintained transactionally.
- **J6 (High):** `post_count` + `total_likes_received` never written (dashboard reads 0; `minLikes` auto-promotion dead); stats page **"views" column renders likes** (`stats/page.tsx:374`); per-content comment/reaction counts aren't on the `GET /creator/contents` list it consumes (render `0`).
- **J7 (Medium):** no first-party traffic analytics at all — view counting doesn't exist; `total_views` is read but never written; analytics is a pasted GA/Umami snippet only.

---

## Recommended fix order

1. **J1 (Critical)** — credit `creator_earnings` (net of fee, idempotent by order id) in `activateVisitorSubscription`/`activateContentPurchase` on the fiat path. Mirror `SpendForCreator`'s fee split. *Without this, the creator monetization loop is broken for every non-Ling sale.*
2. **J5 (High)** — thread `AmountMinor`/`Currency` into the recharge webhook payload and assert it matches the order before crediting (close the recharge underpayment hole).
3. **J3 + J4 (High)** — enforce `user.Status == active` on login; revoke tokens on password change/reset (per-user token epoch).
4. **J6 (High)** — write the stat counters (post_count on publish, likes in the reaction tx), enrich the contents list with comment/reaction counts, fix the views column (or hide views until J7).
5. **J2 (High)** — implement the forgot-password flow (endpoint + token + email + page).
6. **Medium batch** — user recharge-order history endpoint; domain verification poller + `is_primary` + rebuild-on-activation; exclude `page` type from list feeds; revenue-over-time aggregation; plan-cycle-aware upgrade guard; jti blacklist on logout; unify password policy.

### Strengths confirmed
Integer Ling money + DB-level ledger idempotency + `FOR UPDATE` locking; correct per-user/tenant scoping on profile, wallet, and content; publish→build→atomic-swap pipeline; access-gating (blur/full) enforced fail-safe; HS256 algorithm pinning; theme activate rebuilds; real user-facing wallet/recharge UI.
