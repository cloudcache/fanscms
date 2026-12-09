# 04 — API / Interface

**Date:** 2026-06-08 · **Dimension:** REST consistency, contract drift, auth at the boundary, error handling, validation.

> **修复状态（2026-12-09）**：API1 ✅ 已修复（admin 敏感路由逐条能力门控 + `RequireActiveUser` + 审计）；API5 ✅ 已修复（`CORS_ALLOWED_ORIGINS` 白名单）；API6 🟡 部分修复（认证端点已限流，仍为单机内存）。API2/API3/API4/API7/API8/API9/API10/API11 仍未闭环，尤其 **API4 内部错误泄露**。

## Overall assessment

A path-versioned (`/api/v1`) Gin REST service with a clean, consistent response envelope (`{code, message, data, meta, errors}` in `pkg/response/response.go`) consumed uniformly by the TS client (`frontend/src/lib/api.ts`) — field naming is consistently snake_case on both sides, a real strength. Pagination is mostly consistent (`page`/`per_page`, bounded to 100).

However, the API has a **systemic authorization hole**: the `/admin` route group enforces authentication but not an admin role, and several sensitive handler families (subscription products/orders, wallets, audit logs, creator-plans) forgot per-route `RequireRole`, so any logged-in member can reach them. There is also significant **contract drift** — docs cover ~14 modules but the backend exposes roughly twice that, and documented `sort`/`order` params are unimplemented. Secondary: wildcard CORS, no rate limiting wired, internal error strings leaked.

> **B1** in the executive summary. Cross-referenced with Security C1/C2.

## Findings

### API1 — [Critical] `/admin` route group enforces auth but not admin role
- **Evidence:** `cmd/server/main.go:445-446` — `adminGroup.Use(middleware.Auth(...))` with no `RequireRole`. Handlers that never add it:
  - `internal/subscription/handler.go:35-39` — `POST/PUT /admin/subscription-products`, `GET /admin/orders` (all orders + revenue).
  - `internal/wallet/handler.go:38-42` — `/admin/wallets`, `/admin/wallets/:user_id`, `/admin/creator-earnings`, `/admin/recharge-orders`.
  - `internal/audit/handler.go:20-21` — `GET /admin/audit-logs`.
  - `internal/tenant/handler.go:159-166` — `/admin/creator-plans` create/update/delete/subscribers.
- **Impact:** Any authenticated `member` can create/modify paid products, list every user's wallet, read all orders/revenue and the audit log, and manage creator plans. Full privilege escalation across billing/PII.
- **Recommendation:** Add `adminGroup.Use(middleware.RequireRole("admin"))` at the group level (`main.go:446`) for defense in depth, then audit each admin handler for its intended minimum role. `content`/`siteconfig`/`admin-dashboard` already gate correctly — make the pattern uniform.

### API2 — [High] Large contract drift: ~half the API surface is undocumented
- **Evidence:** `docs/api.md` covers auth, users, content, markdown, media, taxonomy, comments, reactions, subscription products, orders, site config, internal. The backend additionally exposes wallet, recharge, withdrawals, creator-plans & capabilities, workspace, builds, import, purchase, themes — essentially none documented.
- **Impact:** Consumers can't rely on the contract; auditors miss unprotected admin endpoints precisely because they're undocumented.
- **Recommendation:** Document the missing domains, or generate the spec from route registration to keep it in sync.

### API3 — [High] Documented `sort`/`order` pagination params are unimplemented
- **Evidence:** `docs/api.md:51-58` documents `sort`/`order`; no handler reads them. List handlers hardcode ordering (`internal/wallet/handler.go:171` `Order("id DESC")`, `internal/tenant/handler_plans.go:205` `Order("created_at DESC")`).
- **Recommendation:** Implement a shared sort/order parser or remove the params from the contract.

### API4 — [High] Internal error details leaked to clients
- **Evidence:** Many handlers append `err.Error()` to `InternalError`/`BadRequest`: `internal/build/handler.go:352,361,127,312`; `internal/template/handler.go:115,350,1311`; `tenant/handler.go` (~25 sites); `creator/handler.go` (~25 sites).
- **Impact:** Raw error strings (FS paths, git/gorm/SQL errors) aid reconnaissance.
- **Recommendation:** Return generic messages on 5xx, log details server-side; expose `err.Error()` only for validated 4xx binding errors.

### API5 — [Medium] Wildcard CORS with no origin allowlist
- **Evidence:** `pkg/middleware/cors.go:97` — `Access-Control-Allow-Origin: *`, applied globally (`main.go:424`).
- **Impact:** Any origin can call the API from a browser. Token is in `localStorage` (not cookies) so not a credentialed-CSRF vector, but `*` is over-permissive and blocks moving to cookie auth.
- **Recommendation:** Restrict to known tenant/platform domains; reflect against an allowlist.

### API6 — [Medium] No rate limiting on auth endpoints
- **Evidence:** `pkg/middleware/ratelimit.go` defines `IPRateLimit`/`UserRateLimit` but they're never applied; `/auth/login|register|refresh` have no limiter.
- **Recommendation:** Apply `IPRateLimit` to auth routes. (See Security M4.)

### API7 — [Medium] Inconsistent success status codes for creation
- **Evidence:** Some creates return 201 (`subscription` CreateProduct, `content`, `creator`, `comment`, `media`); others return 200 via `response.Success` (hardcoded `http.StatusOK`), e.g. `tenant/handler_plans.go` create-plan.
- **Recommendation:** Standardize (201 for creation, or document that the biz `code` is authoritative and always 200); add a `response.Created` helper.

### API8 — [Medium] Token stored in `localStorage` (XSS-exfiltratable)
- **Evidence:** `frontend/src/lib/api.ts:125` `localStorage.getItem('access_token')`; refresh token similarly persisted; sent as Bearer.
- **Impact:** Any XSS on a tenant site can exfiltrate tokens; combined with API1, a stolen member token already grants admin-data access.
- **Recommendation:** Prefer httpOnly secure cookies for the refresh token; if keeping Bearer, tighten CSP and shorten token lifetime. (See Security M3.)

### API9 — [Medium] `parsePagination` silently resets invalid `per_page` instead of clamping
- **Evidence:** `internal/tenant/handler.go:226-236`, `internal/wallet/handler.go:153` — `if perPage < 1 || perPage > 100 { perPage = 20 }`. `per_page=101` returns 20, not 100.
- **Recommendation:** Clamp to `[1,100]`; centralize the helper (currently duplicated across tenant/wallet/build/audit).

### API10 — [Low] Resource naming / verb inconsistencies
- **Evidence:** Mixed `PUT /:id/status` (status sub-resource) with action verbs `POST /:id/rollback`, `POST /:id/purchase`; idempotent reaction "toggle" via POST; purchase deeply nested (`/site/:slug/content/:content_id/purchase`) vs flat `/orders`.
- **Recommendation:** Document the action-endpoint convention explicitly; acceptable as-is.

### API11 — [Low] Role model in docs omits `creator`/`author` collision
- **Evidence:** `pkg/middleware/rbac.go:10-18` gives `creator` and `author` both weight 2; docs role table lists `author` but not `creator`.
- **Recommendation:** Reconcile the documented role ladder with `roleWeight`.

### API12 — [Info] Versioning adequate; 404 envelope consistent
- Path-based `/api/v1`; `r.NoRoute` returns the standard envelope (`{code:40401}`). No deprecation policy documented — fine for now.

**Most urgent:** API1 (broken admin authorization) is exploitable today and compounds with API8. Fix API1 first (group-level guard), then close the doc drift (API2/API3) so the real surface is reviewable.
