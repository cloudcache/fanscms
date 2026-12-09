# 02 — Architecture

**Date:** 2026-06-08 · **Dimension:** Module structure, multi-tenancy isolation, layering, coupling, pipeline coherence.

## Overall assessment

The system has a genuinely sound *macro* topology: a clean process split into `cms-server` (API control plane), `cms-builder` (RabbitMQ-driven Hugo SSG workers), and `cms-router` (a Go reverse proxy / access-control data plane) over a shared MySQL DB and an internal HTTP contract. The build→render→router pipeline is coherent in intent — content changes publish build jobs, workers emit static artifacts plus per-route access-rule JSON, and the router enforces paywalls via an internal access-check call. DI is explicit constructor injection (no framework — easy to trace).

However, the *micro* architecture has drifted from its own docs: the documented "GORM auto-injects `tenant_id`" isolation model does not exist, tenant context is resolved only on public routes, and `internal/tenant` (7.1k LOC) and `internal/build` (17k LOC) have become god packages. Layering is inconsistent (handlers hold `*gorm.DB` and run raw SQL; ~130 lines of access-control SQL live in `main.go`). The most serious risks are tenant-isolation enforcement gaps and an MQ "fallback" that doesn't exist.

## Findings

### A1 — [Critical] Documented per-query tenant isolation does not exist; isolation is ad hoc
- **Evidence:** Docs promise GORM Scope auto-injecting `WHERE tenant_id = ?`. In reality `internal/tenant/scope.go` `TenantScope()` is used only **3 times**, while there are **162** ad hoc `tenant_id = ?` / `TenantID:` filters scattered across repos/services/handlers. No global GORM callback enforces scoping.
- **Impact:** Cross-tenant leakage is a per-query discipline problem; any forgotten filter is a silent breach.
- **Recommendation:** Implement a GORM `Plugin`/query callback that injects `tenant_id` from context for all tenant-scoped models, with explicit opt-out for admin cross-tenant queries.

### A2 — [Critical] Tenant middleware runs only on public routes; privileged routes never resolve tenant
- **Evidence:** `cmd/server/main.go:436-451` — only `publicGroup` gets `tenant.Middleware`. `authedGroup`/`adminGroup`/`creatorGroup` do not. Handlers still read `c.Get("tenant_id")`; e.g. `internal/content/handler.go:163-168` falls back to `tid = 1` when absent.
- **Impact:** Admin/creator write paths operate without a trustworthy tenant context, silently defaulting to tenant 1 — likely mis-attributed or cross-tenant writes.
- **Recommendation:** Resolve tenant (from the authenticated user's owned tenant or a validated path param) in middleware on creator/admin groups; never default to tenant 1 on write.

### A3 — [Critical] Object lookups by UUID lack tenant ownership checks (IDOR)
- **Evidence:** `internal/content/handler.go:188-209` (`GetContent`) loads by UUID then checks only `AuthorID`/role — never that `content.TenantID` matches the caller's tenant. Update/delete key off the loaded row's `TenantID` rather than the request's.
- **Impact:** A creator/editor for tenant A can read/mutate tenant B's content given a UUID — cross-tenant IDOR.
- **Recommendation:** Every by-ID/UUID fetch on tenant-scoped models must filter by the caller's tenant_id (combine with A1).

### A4 — [High] Critical access-control logic embedded in `cmd/server/main.go`
- **Evidence:** `cmd/server/main.go:518-647` — the `/internal/router/access-check` handler contains ~130 lines of inline raw SQL deciding paywall/subscription/purchase/tier access, plus `access_rules.go` in package `main`.
- **Impact:** The security-defining endpoint of the paywall lives in the entrypoint, untestable in isolation, duplicating `internal/build/access_*.go` and `internal/router/access.go` — high divergence risk.
- **Recommendation:** Extract into `internal/access` (or `plangate`) with unit tests; `main.go` should only wire the route.

### A5 — [High] `internal/tenant` is a god package (7.1k LOC, ~93 handler methods)
- **Evidence:** `handler.go` (68KB) + `handler_plans.go` + `handler_capabilities.go`; `service.go` spans tenant CRUD, custom-domain DNS verification, theme marketplace, reviews/ratings, install/activate, localization, menus, SEO, plans, capabilities.
- **Impact:** Low cohesion, high blast radius, merge-conflict magnet; distinct bounded contexts crammed together.
- **Recommendation:** Split into `tenant` (core + resolution), `domain`, `theme`/`marketplace`; fold plan/capability into `plangate`.

### A6 — [High] `internal/build` (17k LOC) and `internal/render/ssg.go` (3.6k-line single file) over-concentrated
- **Evidence:** `internal/build` mixes MQ publishing, export, Hugo orchestration, i18n merge, menu/section synthesis, access-artifact generation, post-processing, theme compat, route metadata. `ssg.go` is one 3,617-line file.
- **Recommendation:** Introduce explicit pipeline stages/interfaces (export → synthesize → render → post-process → access-artifacts) as sub-packages; break up `ssg.go`.

### A7 — [High] "In-process build fallback" is documented/logged but not implemented
- **Evidence:** `cmd/server/main.go:292,308-309` log "builds will use in-process fallback"/no-op; but `internal/build/publisher.go:443-446` — when MQ off, `PublishBuild` creates a `build_jobs` row and returns, with no executor invocation. No in-process `Executor.Execute` path in the server.
- **Impact:** Running without RabbitMQ silently never builds sites; jobs accumulate unconsumed. The log message misleads operators.
- **Recommendation:** Implement a real in-process executor, or remove the "fallback" language and fail loudly when MQ is disabled.

### A8 — [High] Layering inconsistency: handlers hold `*gorm.DB` and run raw SQL
- **Evidence:** `content.NewContentHandler(db,…)`, `tenant.NewHandler(…,db,…)`, `purchase.NewHandler(db)`, `workspace.NewHandler(db,…)`, `admin.NewAdminHandler(db)` (`cmd/server/main.go:316,342,347,404`). The access-check handler runs raw SQL. Only some modules follow handler→service→repo.
- **Recommendation:** Standardize handler→service→repo; handlers depend on service interfaces, not `*gorm.DB`.

### A9 — [High] Committed config with DB credentials; empty internal_key disables auth-by-default
- **Evidence:** `config/router.yaml` and `config/builder.yaml` are git-tracked and contain `cms:cms_password@tcp(...)` and `amqp://cms:cms_password@...`. `router.yaml:16` has `internal_key: ""`. `cmd/server/main.go:520-526,489-490` skip the validation check entirely when the key is empty.
- **Impact:** Default credentials in VCS; the access-check + on-demand-TLS internal endpoints are unauthenticated when the key is left empty (paywall-bypass and cert-issuance exposed).
- **Recommendation:** Untrack `router.yaml`/`builder.yaml` (keep `.example` only); fail-closed on empty `internal_key` in non-dev mode; require secrets via env (`config.go:153` already supports `os.ExpandEnv`).

### A10 — [Medium] Tenant resolution fails open to tenant 1
- **Evidence:** `internal/tenant/middleware.go:99-102` — on resolve failure / no tenant, sets `tenant_id = 1`. An unrecognized/malformed host quietly maps to the platform's primary tenant.
- **Recommendation:** Distinguish "platform app host" (tenant 0) from "unresolved" (reject/404); never coerce to tenant 1.

### A11 — [Medium] Duplicated access-rule logic across builder, router, server
- **Evidence:** Access semantics appear in `internal/build/access_analysis.go`+`access_artifacts.go` (write), `internal/router/access.go`+`access_rules_cache.go` (proxy), and `main.go:548-646`+`access_rules.go` (decision). Mode strings (`paid_once`, `subscription_required`, `tier_required`, `mixed_blocks`, `login_required`) interpreted in multiple places.
- **Recommendation:** Define the access-rule schema + decision function once in a shared package (`pkg/accessrule`).

### A12 — [Medium] No graceful shutdown / lifecycle in `cms-server`
- **Evidence:** `cmd/server/main.go:657` uses `r.Run(addr)` — no `http.Server`, no timeouts, no signal handling. Contrast `cmd/router` and `cmd/builder` which handle lifecycle properly.
- **Impact:** Drops in-flight requests on termination; no socket timeouts (slowloris exposure).
- **Recommendation:** Use `http.Server` with timeouts + `signal.NotifyContext` graceful shutdown.

### A13 — [Medium] Heavy fan-in/fan-out coupling; many post-construction setters
- **Evidence:** `tenant` imports 8 internal deps; `build`/`workspace` imported by nearly everything. `main.go` compensates with many `SetX()` setters (`SetWorkspaceService`, `SetWalletService`, `SetPaymentRegistry`, `SetPublishBuildTrigger`, `SetModerator`…) and adapter shims.
- **Impact:** Setter injection signals cycles/coupling; allows nil-dependency runtime states; invariants implicit.
- **Recommendation:** Introduce small interface boundaries (e.g. a `BuildTrigger` interface owned by consumers); pass deps at construction.

### A14 — [Medium] Significant documented features absent / different (architecture drift)
- **Evidence:** `multi-tenant-platform-architecture.md` §1.1 diagrams Redis, S3/IPFS, blockchain/L2, WASM decryptor, and `/api/v1/asset|blockchain|ad/*` route groups. Code uses local storage, MySQL+RabbitMQ only, and none of those route groups exist.
- **Recommendation:** Reconcile the doc to as-built reality or mark aspirational sections clearly. (See Goals G1/G7.)

### A15 — [Low] Dead code retained in entrypoint
- **Evidence:** `cmd/server/main.go:52-123` — `collectCaddyDynamicBindings`/`syncCaddyWithFallback` are `DEPRECATED`/`nolint:unused` dead code; `tenant.NewHandler(… nil …)` passes nil caddy manager so caddy ops silently skip (`:402-404`).
- **Recommendation:** Remove dead functions; replace silent-skip caddy calls with an explicit no-op or remove the caddy dependency from the tenant handler.

### A16 — [Low] `residual-contents` defaults to wrong config path — ✅ RESOLVED (2026-12-09)
- **Evidence:** `tools/residual-contents/main.go:20` 默认 `--config` 原为 `"config.yaml"`，与其余命令（`config/config.yaml`）不一致。
- **Fix:** 已对齐为 `config/config.yaml`；同时该工具已从 `cmd/` 移至 `tools/`（全新安装不需要）。

## Done well (Info)
- Process separation (server/builder/router) with MQ decoupling — solid control-plane/data-plane design; builder/router have proper lifecycle.
- Explicit constructor-injection DI — no magic, traceable in `main.go`.
- Per-tenant FS isolation via `pkg/tenantfs`; workspace/revision/overlay model for draft-vs-published + rollback.
- Build payload prefetch lets workers run without DB access for content (`publisher.go:448-457`).
