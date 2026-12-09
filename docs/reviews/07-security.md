# 07 — Security

**Date:** 2026-06-08 · **Dimension:** AuthN/AuthZ, tenant isolation, financial integrity, injection, secrets, input validation.

> **修复状态（2026-12-09）**
> - **C1 / C2** ✅ 已修复：admin 敏感端点逐条 `RequireAdminCapability` / `RequireRole`，提现审批要求财务能力。
> - **H1** ✅ 已修复：`builder.yaml`、`router.yaml` 已取消跟踪，仓库仅保留 `*.example.yaml`；`config/config.yaml` 从未被跟踪。历史提交仅含开发默认口令 `cms_password`，无生产密钥；若生产沿用请轮换。
> - **H2** ✅ 已修复：CORS 改为 `CORS_ALLOWED_ORIGINS` 白名单。
> - **M3** ✅ 已修复：`internal/auth/tokenstore` 支持 Redis；不可用时回退内存。
> - **M4** 🟡 部分修复：认证端点已接限流，但仍为单机内存计数，多实例需 Redis。
> - **L1** ❌ 未修复：x402 仍未绑定订单/链上金额校验。

## Overall posture

Solid security *primitives*: JWT validation pins HS256 (`pkg/utils/token.go:35`), passwords use bcrypt cost 12, wallet/earnings mutations are transactional with `SELECT … FOR UPDATE` + idempotency, payment amounts derive server-side from the DB (never client-supplied), Stripe/PayPal webhooks verify signatures, SQL is uniformly parameterized, and file-upload/archive paths guard against traversal.

But there is a **systemic, critical RBAC gap**: the convention is per-route `RequireRole`, and while most modules apply it, the entire **tenant admin route block** and several **wallet admin routes** omit it — leaving privilege-escalation and financial-control endpoints open to any authenticated user. Because every signup is auto-bootstrapped as a "creator" (`internal/auth/service.go:117`), the attacker population is "anyone who can register." Secondary: hardcoded JWT secret + committed DB creds, wide-open CORS, in-memory refresh-token store. **The RBAC gaps are release-blocking.**

## Critical

### C1 — Missing RBAC on tenant admin endpoints → full privilege escalation
- **Evidence:** `cmd/server/main.go:445-446` (`adminGroup` applies only `middleware.Auth`); `internal/tenant/handler.go:144-173` registers `AdminListTenants`, `AdminAssignPlan`, `AdminSuspendTenant`, `AdminCreateCreatorPlan`, `AdminUpdateCreatorPlanCapabilities`, `AdminUpdateRoleCapabilities`, `AdminCreateCapability` with **no `RequireRole`**; handler bodies do no internal role check (`handler.go:1957`, `handler_plans.go:219`).
- **Impact:** Any logged-in user can `PUT /api/v1/admin/roles/:role/capabilities` (grant any capability to any role), `POST /admin/tenants/:id/assign-plan` (free top-tier plan), `POST /admin/tenants/:id/suspend` (take competitors offline), `GET /admin/tenants` (enumerate all). Complete compromise of the authorization model.
- **Remediation:** `adminGroup.Use(middleware.RequireRole("admin"))` in `main.go`; add `super_admin` on capability/role-mapping mutations; audit every `adminGroup.*` route.

### C2 — Missing RBAC on wallet admin & withdrawal-approval endpoints → financial fraud
- **Evidence:** `internal/wallet/handler.go:38-42` (`/admin/wallets`, `/admin/wallets/:user_id`, `/admin/creator-earnings`, `/admin/recharge-orders`) and `internal/wallet/withdrawal.go:49-51,246` (`/admin/withdrawals`, `PUT …/:id/approve`, `…/reject`) have no `RequireRole`. (`wallet/admin_config.go:29` *does* add `RequireRole("super_admin")` — proving the omission is accidental.)
- **Impact:** A creator can `POST /creator/withdraw` then immediately self-approve via `PUT /api/v1/admin/withdrawals/:id/approve`, finalizing payout of frozen earnings with no oversight; can also read every user's wallet/transactions.
- **Remediation:** Add `RequireRole("admin")` (or `super_admin` for approvals); enforce separation of duty so a creator cannot approve their own withdrawal.

## High

### H1 — Hardcoded JWT secret and committed DB/AMQP credentials
- **Evidence:** `config/config.yaml:13` ships a concrete `jwt.secret` (real 32-byte hex, not a placeholder); `config/builder.yaml:2,7` and `config/router.yaml:6` are git-tracked and contain `cms:cms_password@…` DB and AMQP creds. Only `config.yaml` is gitignored.
- **Impact:** If the shipped secret is the deployed value, anyone with it can forge admin JWTs for any user/role; tracked `router.yaml`/`builder.yaml` leak DB creds to anyone with repo access.
- **Remediation:** Rotate JWT secret + DB password; untrack `builder.yaml`/`router.yaml` (keep `.example`); load secrets from env; assert at startup that `release` mode rejects the example/default secret.

### H2 — Wide-open CORS (`Access-Control-Allow-Origin: *`)
- **Evidence:** `pkg/middleware/cors.go:10-13` sets `*` with `Allow-Headers: Authorization` globally (`main.go:424`), including admin/financial routes.
- **Impact:** Any site can drive the full API with a bearer token (token is header-based, in `localStorage`). Broadens attack surface, especially combined with XSS token theft.
- **Remediation:** Restrict allowed origins to known platform/frontend domains from config; reflect only allow-listed origins.

## Medium

### M1 — `CreatorUpgradePlan` self-activates any zero-priced plan
- **Evidence:** `internal/tenant/handler_plans.go:347` — `if plan.Price == 0 || plan.BillingCycle == "free"` activates immediately, no payment.
- **Impact:** If an admin ever creates a feature-rich promo/internal plan priced 0, any creator can self-assign it.
- **Remediation:** Gate self-upgrade on an explicit `is_self_serviceable`/`is_public` flag, not `price == 0`. (See Code C#12.)

### M2 — `/internal/caddy/on-demand-check` skips token validation when token unset (default)
- **Evidence:** `cmd/server/main.go:489-494` checks the ask-token only `if … != ""`; default `config.yaml:83` ships `on_demand_ask_token: ""`. The `/api/v1/internal/*` group has no auth middleware. The sibling `router/access-check` (`main.go:521`) similarly skips its internal-key check when empty (but still validates the visitor JWT, lower impact).
- **Impact:** With default config the on-demand TLS authorization endpoint is unauthenticated → attacker can probe/abuse domain-allow logic to trigger cert issuance.
- **Remediation:** Fail closed — require a non-empty token/internal-key in `release` mode; reject when unset. (See Arch A9.)

### M3 — In-memory refresh-token store
- **Evidence:** `internal/auth/service.go:54-55,197-203` store refresh tokens + blacklist in process-local maps.
- **Impact:** (a) multi-instance: tokens from instance A unknown to B; (b) restart invalidates all refresh tokens *and* wipes the blacklist (a leaked-but-blacklisted token works again); (c) no per-user session revocation on password change; (d) unbounded memory growth.
- **Remediation:** Persist refresh tokens + blacklist in DB/Redis keyed by user, with TTL expiry and a per-user revocation path.

### M4 — No rate limiting on auth/payment endpoints
- **Evidence:** No limiter on `/auth/login|register|refresh`, `/wallet/recharge`, or webhooks (only per-account lockout after 5 failures, `service.go:152`).
- **Impact:** Credential stuffing across many accounts (lockout is per-account, not per-IP), refresh brute force, webhook flooding, registration/tenant spam.
- **Remediation:** IP-based rate limiting + backoff on auth and payment endpoints. (`pkg/middleware/ratelimit.go` exists but is unused — see API6.)

## Low

### L1 — x402 webhook doesn't verify on-chain amount matches the order
- **Evidence:** `internal/payment/x402.go:131-174` / `internal/subscription/handler.go:56-139` — `VerifyWebhook` checks only that the tx is "valid" via the facilitator, not amount-for-order. (Mitigated: with no facilitator configured it fails closed, `x402.go:191`.)
- **Impact:** With an attest-only facilitator, a payer could underpay and still get the order marked paid.
- **Remediation:** Pass expected amount/recipient into verification; assert the on-chain transfer matches. (See Code C#5.)

### L2 — Path-prefix containment check is substring-based
- **Evidence:** `internal/tenant/handler.go:1343,1364` — `strings.HasPrefix(Clean(absPath), Clean(root))`; would treat `/data/tenant1-evil` as inside `/data/tenant1`. Low real risk (paths built via `filepath.Join`, `..` collapsed by `Clean`) but fragile if reused.
- **Remediation:** Use `filepath.Rel` and reject `..`-leading results, or append a separator before the prefix check.

### L3 — Login user-enumeration timing side channel
- **Evidence:** `internal/auth/service.go:131-159` returns the same message for bad email/password (good), but a missing user skips bcrypt entirely → timing distinguishes registered emails.
- **Remediation:** Perform a dummy bcrypt compare on the not-found path.

## Informational / verified-good
- JWT algorithm-confusion prevented (`token.go:35` rejects non-HS256).
- Wallet integrity strong — row locks + idempotency on `(ref_type, ref_id, type)`, fee clamped [0,1], underflow checked, `uint64` amounts, DB-sourced prices.
- Recharge server-priced, credited only via webhook `MarkPaid`, idempotent.
- Stripe/PayPal webhooks verify signatures (`stripe.go:94`, `paypal.go:157`).
- Media uploads validate MIME by magic bytes, UUID filenames, server-generated paths; importer zip rejects `..`/absolute (`parser.go:991`).
- SQL parameterized throughout; no string-concatenated queries.
- MD5 reference (`go_engine.go:3145`) is a Hugo template helper for theme authors, not security.

**Top priority:** fix **C1** and **C2** (add the missing `RequireRole` guards, ideally at the `adminGroup` level) before any deployment — trivially exploitable by any registered user.
