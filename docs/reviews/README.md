# Project Review — CMS Multi-Tenant Creator Platform

**Date:** 2026-06-08 · **Last updated:** 2026-12-09
**Reviewed branch:** `codex/fixed`
**Scope:** Whole project — goals, architecture, database, API/interface, features, code correctness, security.
**Method:** 7 independent read-only review agents, one per dimension, findings synthesized below.
**Codebase:** ~80k LOC Go (30 `internal/` modules, 4 binaries) + Next.js frontend + Hugo SSG + Caddy/router control plane.

> ⚠️ This review was produced before the uncommitted billing-plans diff (`internal/tenant/handler_plans.go`, billing page, `api.ts`) was committed. See [06-code-correctness.md](06-code-correctness.md) for diff-specific bugs.

---

## Reports

| # | Dimension | Report | Headline |
|---|-----------|--------|----------|
| 1 | Goals & Requirements | [01-goals-requirements.md](01-goals-requirements.md) | Strong SRS, but docs misrepresent the security model |
| 2 | Architecture | [02-architecture.md](02-architecture.md) | Sound macro split; tenant isolation not structurally enforced |
| 3 | Database | [03-database.md](03-database.md) | Good wallet ledger; missing FKs on money tables, schema drift |
| 4 | API / Interface | [04-api-interface.md](04-api-interface.md) | Admin route group lacks role enforcement; ~half the API undocumented |
| 5 | Features | [05-features.md](05-features.md) | More complete than docs claim; few real gaps |
| 6 | Code Correctness | [06-code-correctness.md](06-code-correctness.md) | Plan-upgrade diff has a critical webhook/tenant bug |
| 7 | Security | [07-security.md](07-security.md) | Solid primitives; **release-blocking RBAC holes** |
| 8 | Tenant Isolation (plan) | [08-plan-tenant-isolation.md](08-plan-tenant-isolation.md) | gormtenant plugin + tenantctx enforcement plan |
| 9 | Journey Review | [09-journey-review.md](09-journey-review.md) | User & creator closed-loop audit (J1–J6) |
| 10 | Creator Center | [10-creator-center-review.md](10-creator-center-review.md) · [中文](10-创作者中心深度审查.md) | Content/monetization/payment/IA deep review |
| 11 | RBAC + Collab + Curation (design) | [11-rbac-collab-curation-design.md](11-rbac-collab-curation-design.md) | Finance role / tenant collaborators / featured-recommended-pinned — **design only** |

---

## 修复状态（2026-12-09 更新）

> 快照：`main` / `codex/fixed`（截至 `8ddcb45`）。状态以当前代码与迁移为准；未闭环项保留原建议。

### 放行阻断项

| ID | 状态 | 说明 |
|----|------|------|
| **B1** | ✅ 已修复 | `/admin` 各敏感路由已逐条加 `RequireAdminCapability` / `RequireRole`；组内另挂 `Auth` + `RequireActiveUser` + 审计中间件。建议后续补组级兜底。 |
| **B2** | ✅ 已修复 | 提现审批/拒绝要求 `admin.action.withdrawal.review` 能力，创作者不具备，职责分离成立。 |
| **B3** | ✅ 已修复 | 套餐升级 Webhook 改按订单 `extra.tenant_id` 解析租户，仅对旧订单回退 `creator_id`。 |
| **B4** | 🟡 部分修复 | 已加升级方向守卫（禁止同价/降价，避免损失剩余时长）；**proration/抵扣仍未实现**。 |
| **B5** | 🟡 部分修复 | `config/builder.yaml`、`config/router.yaml` 已 `git rm --cached` 取消跟踪；`config/config.yaml` 本就不在索引。仓库仅保留 `*.example.yaml`。历史提交中的 `builder/router` 仅见开发默认密码；**若生产环境沿用相同凭据，请轮换**。 |

### 高危项

| 项 | 状态 | 说明 |
|----|------|------|
| 租户隔离结构性强制 | 🟡 部分 | `pkg/tenantctx` + `internal/tenant/gormtenant` 已上线，默认 `observe`；`TENANT_ISOLATION_MODE=enforce` 尚未成为默认，仍有手写 `tenant_id` 过滤。 |
| 财务表外键 / 账本幂等 | ✅ 已修复 | 迁移 `029` 增加账本唯一键；`030` 对齐 `users.id` 符号并补财务表外键。**需在 MySQL staging 实跑验证**。 |
| 认证/支付端点限流 | 🟡 部分 | 认证端点已接 `IPRateLimit`；仍为单机内存计数，多实例需 Redis 限流。 |
| Refresh Token 持久化 | ✅ 已修复 | `internal/auth/tokenstore` 支持 Redis，多实例可共享；Redis 不可用时回退内存并告警。 |
| 内部错误泄露 | ❌ 未修复 | 多个 handler 仍直接返回 `err.Error()`。 |
| Webhook 金额复核 | ✅ 已修复 | 支付回调重新核对金额/币种；重复投递有唯一键与行锁幂等。 |
| CORS 通配 | ✅ 已修复 | 改为 `CORS_ALLOWED_ORIGINS` 白名单。 |
| 优雅停机 | ✅ 已修复 | `server` 使用 `signal.NotifyContext` + `http.Server.Shutdown`。 |
| Dockerfile / CI | ❌ 未修复 | 仓库仍无 Dockerfile 与 CI 工作流。 |
| x402 加固 | ❌ 未修复 | 仍未绑定订单/链上校验，也未 feature-flag 关闭。 |

### 文档与卫生

| 项 | 状态 | 说明 |
|----|------|------|
| 三份 schema dump 漂移 | ✅ 已修复 | 删除 `cms.sql`、`migrations/full_dump.sql`；`migrations/init.sql` 为唯一基线。 |
| 缺少文档索引 | ✅ 已修复 | 新增 `docs/README.md`，标注 Current / Design / Historical。 |
| 架构文档虚构加密章节 | ✅ 已修复 | `multi-tenant-platform-architecture.md` 文首已加 Caveat，说明 WASM/AES 章节从未实现；`docs/README.md` 同步标注。 |
| 差距分析低估模板函数 | 🟡 部分 | `cloudcannon-hugo-gap-analysis.md` 已加 Caveat；正文「~45 个函数」数字未逐一回填。 |
| 废弃目录/死代码 | ✅ 已修复 | 空的 `internal/platformsite/` 已移除。 |

---

## Executive Summary

This is a **substantially complete, production-oriented** multi-tenant CMS — not a prototype. The code is unusually clean for its size (≈5 real TODOs in non-test code, no `panic("not implemented")` stubs), the macro architecture (server / builder / router split over MySQL + RabbitMQ) is sound, the wallet/earnings ledger is genuinely well-engineered (integer units, row locks, idempotency), and SQL is uniformly parameterized (no injection found).

The risk is concentrated in **three places**: (1) authorization enforcement, (2) tenant-isolation enforcement, and (3) the uncommitted plan-upgrade diff. Several **release-blocking** issues were found independently by multiple agents.

### 🔴 Release-blocking (fix before deploy)

| ID | Issue | Where | Reports |
|----|-------|-------|---------|
| **B1** | `/admin` route group applies `Auth` but **no `RequireRole`** — any logged-in user can manage tenants, assign themselves plans, grant capabilities to roles, read all wallets/orders/audit logs. Every signup is auto-bootstrapped as a creator, so the attacker population is "anyone who can register." | `cmd/server/main.go:445-446`; `internal/tenant/handler.go:144-173`; `internal/wallet/handler.go:38-42` | API #1, Security C1/C2 |
| **B2** | A creator can submit **and self-approve their own withdrawal** (`PUT /admin/withdrawals/:id/approve` has no role guard). | `internal/wallet/withdrawal.go:49-51,246` | Security C2 |
| **B3** | Paid plan-upgrade **webhook resolves tenant by `creator_id = order.UserID`** but the new handler stores tenant in `extra.tenant_id` — money taken, plan never applied (or applied to the wrong tenant). | `internal/subscription/service.go:660-665` vs `internal/tenant/handler_plans.go:401-408` | Code #1 |
| **B4** | Plan upgrade has **no upgrade-vs-downgrade / proration check** — "upgrading" to a cheaper plan charges full price and forfeits remaining paid time. | `internal/tenant/handler_plans.go:334-344` | Code #2 |
| **B5** | DB credentials + AMQP creds committed in git (`router.yaml`, `builder.yaml`); JWT secret is a real value in `config.yaml`; empty `internal_key`/`on_demand_ask_token` **fail open** (auth skipped). | `config/*.yaml`; `cmd/server/main.go:489-526` | Arch #9, Security H1/M2 |

### 🟠 High priority

- **Tenant isolation is by-convention, not enforced.** The documented "GORM auto-injects `tenant_id`" model does not exist; isolation relies on 162 hand-written `tenant_id = ?` filters, and the tenant middleware runs only on *public* routes — privileged write paths default to `tenant_id = 1`. By-UUID fetches authorize on author/role, not tenant → cross-tenant IDOR. (Arch #1/#2/#3, DB #3/#10)
- **Money tables have almost no foreign keys** (caused by a signed/unsigned `users.id` mismatch), and `tenant_id` columns were added `DEFAULT 0` — rows with `tenant_id=0` silently escape every tenant filter. (DB #1/#2/#3)
- **Wallet idempotency is app-enforced, not DB-enforced** — no unique constraint on the ledger ref, so concurrent webhooks can double-credit. (DB #5)
- **No rate limiting** on auth/payment/webhook endpoints (the middleware exists but is never wired). (API #6, Security M4, Features #6)
- **In-memory refresh-token store** — breaks multi-instance, can't revoke sessions, mass-logout on restart. (Security M3)
- **Internal error strings leaked to clients** across many handlers. (API #4)
- **Webhook amount not re-verified** against the order on payment (x402 path especially). (Code #5, Security L1)

### 🟡 Documentation & hygiene

- The flagship architecture doc describes a **WASM/AES-256-GCM encrypted-content system that was never built** (the real model is server-gated blur substitution) — yet it's still cited as authoritative by the SRS, materially misrepresenting the security posture. (Goals #1, Arch #14, Features #2)
- ~~**Three divergent schema dumps** (`cms.sql`, `migrations/full_dump.sql`, `migrations/init.sql`); only `init.sql` is canonical.~~ ✅ **已修复**：已删除 `cms.sql` 与 `migrations/full_dump.sql`，仅保留 `init.sql`。（DB #4）
- The gap-analysis doc **understates the template engine ~3x** (claims ~45 funcs, actual 132). (Features #2)
- No `docs/README.md` index marking docs Current / Superseded / Historical; status fields are stale. (Goals #4/#8)
- Dead/empty `internal/platformsite/` directory; deprecated dead code retained in `main.go`. (Features #5, Arch #15)

### ✅ Strengths (verified)

- Monetization forms a **coherent end-to-end loop**: gateway registry (Stripe/PayPal/x402) → checkout → signed webhook → idempotent order processing branching into plans/purchases/recharge. (Features #1)
- **Wallet financial integrity is strong**: `SELECT … FOR UPDATE`, balance clamping, server-side pricing, fee bounded to [0,1]. (Security verified-good, DB #15)
- **JWT pins HS256** (algorithm-confusion safe); **bcrypt cost 12**; Stripe/PayPal webhooks verify signatures. (Security verified-good)
- **No SQL injection**; all queries GORM-parameterized; media uploads MIME-checked by magic bytes; zip import rejects path traversal. (DB #16, Security verified-good)
- Clean process separation with proper lifecycle in builder/router; real ops tooling (`cmd/builder`, `cmd/router`, backfill, residual-content scanners). (Arch info, Features #12)

---

## Recommended remediation order

1. **B1 + B2** — add `adminGroup.Use(RequireRole("admin"))` and `super_admin` on capability/withdrawal mutations. One-line group guard closes most of it; then audit each `adminGroup.*` route. *(highest impact, lowest effort)*
2. **B5** — rotate JWT secret + DB password; untrack `router.yaml`/`builder.yaml`; fail closed on empty internal keys in release mode.
3. **B3 + B4** — fix webhook tenant resolution (key off `extra.tenant_id`) and add upgrade/downgrade direction + proration logic before shipping the billing diff.
4. **Tenant isolation** — implement a GORM query callback that injects `tenant_id` from context; drop `DEFAULT 0`; add a lint/test asserting tenant-scoped models carry the scope.
5. **DB integrity** — unify `users.id` signedness, add FKs to money/tenant tables, add the unique ledger constraint, delete stale dumps.
6. **Hardening** — wire rate limiting on auth/payment, move refresh tokens to DB/Redis, stop leaking raw errors, restrict CORS.
7. **Docs** — banner the abandoned-encryption architecture doc, add a `docs/README.md` status index, re-baseline the gap-analysis doc.

---

*Each dimension report lists findings with severity, file:line evidence, impact, and a concrete recommendation. Line numbers reflect the repo state at review time and may shift after edits.*
