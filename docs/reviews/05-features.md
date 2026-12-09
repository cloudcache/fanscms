# 05 — Feature Completeness & Coherence

**Date:** 2026-06-08 · **Dimension:** Which features are complete/partial/stubbed, design-vs-code gaps, coherence, dead code.

## Overall assessment

This is a **substantially complete, production-oriented** multi-tenant creator CMS, not a prototype. The codebase is unusually clean for ~50k Go LOC: only ~5 real TODO markers in non-test code, no `panic("not implemented")` stubs, and every sampled module has real, tested behavior. The **monetization stack is the standout strength** and forms a coherent end-to-end loop. The **biggest gap is between perceived and actual state in the docs**: the headline gap-analysis doc understates the template engine ~3x and lists already-fixed bugs. Genuine gaps: missing collaborator/team system, no API rate limiting, an empty leftover module dir.

## Feature status

| Feature | Status | Evidence |
|---|---|---|
| Auth / JWT / RBAC capabilities | Complete | `internal/auth`, `internal/tenant/handler_capabilities.go`, `model_capability.go` |
| Content authoring | Complete | `internal/content` (3.3k LOC) |
| Template/Hugo engine | Complete (exceeds docs) | `internal/template/go_engine.go`, 132 funcMap entries |
| SSG render | Complete | `internal/render/ssg.go` (4.8k LOC) |
| Build/publish pipeline | Complete | `internal/build` (11.8k LOC), RabbitMQ + (claimed) in-process fallback¹ |
| Caddy control plane | Complete | `internal/caddy`, tested admin-API integration |
| Importer (Hugo/Ghost/WP/MD) | Complete | `internal/importer` (3.8k LOC) |
| Payment gateways | Complete | `internal/payment` (Stripe/PayPal/x402) |
| Subscriptions (visitor + creator plans) | Complete | `internal/subscription/service.go` |
| Wallet (recharge/withdrawal/admin approve) | Complete | `internal/wallet` (2.1k LOC) |
| Paid content gating | Complete | `plangate`, `funcPaidContent`/`funcTierCheck` |
| Comments + moderation | Complete (minimal) | `internal/comment` + `internal/moderation` (101 LOC) |
| Reactions | Complete | `internal/reaction/handler.go` |
| Audit log | Complete (admin view); coverage unverified | `internal/audit` |
| Collaborator / team membership | **Missing** | `plangate/gate.go:195` TODO; no membership table |
| `platformsite` module | **Dead/empty** | empty dir, 0 git files, 0 references |
| API rate limiting | **Missing** | no limiter wired |

> ¹ Note: Architecture review **A7** found the in-process build fallback is logged but **not actually implemented** — without RabbitMQ, jobs are queued as rows and never executed. Treat "Build pipeline" as complete *only with MQ running*.

## Findings

### F1 — [Complete] Monetization forms a coherent end-to-end loop
- **Evidence:** `internal/payment/registry.go` (per-tenant + platform gateways) → checkout creation (`purchase/handler.go:379`, `tenant/handler_plans.go:411/931`, `subscription/service.go:302`, `wallet/recharge.go:118`) → signed webhook dispatch (`subscription/service.go:376-455`) branching by order source with idempotency (`order.Status != "pending"` guard) and transactional access-granting.
- **Note:** The plan-upgrade branch of this loop has a critical webhook/tenant bug — see Code Correctness #1.

### F2 — [Stale-doc] Gap-analysis doc dramatically understates the template engine
- **Evidence:** `docs/cloudcannon-hugo-gap-analysis.md` (v1.2) claims "~45 functions, 2-3 known bugs, ~40 missing." Actual: `internal/template/go_engine.go` registers **132 functions**; the "buggy" `title`/`trim`/`where` are now `funcTitleCase`/`funcTrim`/`funcWhereV2` with full operator support; nearly all "missing" functions are present.
- **Recommendation:** Re-baseline or mark the doc superseded.

### F3 — [Stale-TODO] `purchase/handler.go:433` "TODO: integrate with payment gateway" is misleading
- **Evidence:** The gateway IS integrated above (lines 348-419). Line 433's empty `checkout_url` is only the no-gateway fallback.
- **Recommendation:** Reword to "fallback when tenant has no gateway."

### F4 — [Missing] Collaborator / multi-user team system not built
- **Evidence:** `internal/plangate/gate.go:195` — `case "collaborators": // TODO: implement when collaborator system is built`, returns `0, nil`. No tenant-membership table; roles are single-user per tenant.
- **Impact:** Any plan selling "N collaborators" is unenforceable/unsellable.
- **Recommendation:** Build membership, or remove `collaborators` from the capability catalog/plan UI.

### F5 — [Dead] `internal/platformsite/` is an empty, untracked leftover
- **Evidence:** Zero files; `git ls-files` empty; no references.
- **Recommendation:** Delete the empty dir. (See Arch A15 for other dead code.)

### F6 — [Missing] No API-level rate limiting
- **Evidence:** No limiter dependency; auth middleware does JWT only. Only `Caddy.OnDemandRateLimit` (TLS issuance) exists.
- **Impact:** Login/webhook/content endpoints exposed to brute-force/abuse.
- **Recommendation:** Add per-IP/per-user limiting on auth and public mutation endpoints. (API6, Security M4.)

### F7 — [Complete] Build pipeline is real and resilient (with MQ)
- **Evidence:** RabbitMQ worker pool, supersede logic, retry counting, Hugo plugin framework, error parsing, extensive tests. *Caveat:* in-process fallback is not implemented (A7).

### F8 — [Complete] Wallet lifecycle is closed-loop
- **Evidence:** Recharge (gateway-backed), withdrawal request + admin approve/reject, admin config. Webhook recharge handled first in dispatch (`subscription/service.go:379`).
- **Note:** Withdrawal approval lacks a role guard — see Security C2.

### F9 — [Partial] Comment moderation present but minimal
- **Evidence:** `internal/comment/service.go` integrates `moderation.Resolver`; `internal/moderation` is 101 LOC (keyword/rule). No spam ML, no comment-creation rate control.
- **Recommendation:** Acceptable for v1; revisit abuse controls.

### F10 — [Risk] Audit logging exists but coverage unverified
- **Evidence:** `internal/audit` provides `Log()` + admin `List`. Not verified how many mutation paths call `Log()`.
- **Recommendation:** Grep callers of `audit.*Log(` to confirm coverage of money-moving and RBAC actions specifically.

### F11 — [Note] x402 on-chain verification is a partial
- **Evidence:** `internal/payment/x402.go:190` — `// TODO: Add direct on-chain verification via eth_getTransactionReceipt`. Currently via facilitator/configured endpoint.
- **Recommendation:** Acceptable if facilitator is the chosen model; document the dependency. (See Security L1, Code #5.)

### F12 — [Complete] Operational tooling beyond the server
- **Evidence:** `cmd/builder`, `cmd/router` (2.5k LOC proxy/dispatch), `tools/residual-contents` (orphan scanner), `tools/workspace-backfill` (migration tool), `tools/import-taxonomy-backfill` (import repair). Legitimate utilities, not abandoned experiments; the `tools/` ones are maintenance-only and not needed for a fresh install.

### F13 — [Missing/Cross-cutting] No observability and no backup tooling
- **Evidence:** Only `/health`; no `/metrics`, Prometheus, OTel; no readiness/liveness split; no backup/restore command.
- **Impact:** For a paid money-handling platform, hinders incident response; backup absence is an operational risk.
- **Recommendation:** Add Prometheus metrics + `/readyz`; document/automate DB + workspace backups.

### F14 — [Note] i18n implemented at two layers
- **Evidence:** Render-time `i18n`/`T` template funcs, build-time i18n merge (`build/i18n_merge.go`), multilang Caddy subsite design+spec+tests. Genuine, tested feature.

## Summary of action items
- **Real gaps:** collaborator/team system (F4), API rate limiting (F6), observability + backups (F13).
- **Cleanup:** delete empty `platformsite` (F5), reword stale TODOs (F3), re-baseline gap-analysis doc (F2).
- **Verify:** audit-log coverage on money/RBAC paths (F10); confirm build fallback behavior (A7).

The dominant theme: **the code is more complete than the docs claim**, and the monetization core — the product's reason to exist — is coherent and fully wired (modulo the plan-upgrade bug in report 06).
