# Plan — Tenant-Isolation Enforcement (GORM)

**Status:** Phase 0–1.5 implemented — mechanism live in **observe** mode; `WithContext` adopted in content/comment/taxonomy/media + creator-group tenant resolution. Phase 2 (flip to `enforce`) pending a real-environment observe pass · **Date:** 2026-06-08 · **Addresses:** review findings A1, A2, A3, D3, D10.

## Implementation status (2026-06-08)

Shipped and tested:
- `pkg/tenantctx` — tenant id + bypass on `context.Context` (with tests).
- `internal/tenant/gormtenant` — the GORM plugin (off/observe/enforce), with sqlite tests proving
  enforce scopes reads/updates, blocks cross-tenant `First`-by-id (IDOR), honors bypass, and that
  observe changes nothing.
- Marker `TenantScopedModel()` added to the core models: `content.Content`, `media.Media`,
  `comment.Comment`, `taxonomy.Category`, `taxonomy.Tag`.
- Registered in `cmd/server/main.go` via `db.Use(...)`, mode from `TENANT_ISOLATION_MODE`
  (default **observe** — safe, logs only).
- `tenant.Middleware` now propagates the resolved tenant onto `c.Request`'s context.

⚠️ **Corrected finding (supersedes the optimistic note in §2.1):** the codebase issues queries on
the bare global `*gorm.DB` (e.g. `h.db.Where(...)`), **not** `db.WithContext(ctx)`. The plugin reads
the tenant from `db.Statement.Context`, so until query sites adopt `WithContext`, the plugin sees no
tenant and leaves queries unscoped. **`WithContext` adoption is therefore the real prerequisite for
enforcement** — a mechanical but broad change. The creator content path already scopes manually
(`getCreatorTenantID` + `GetByUUIDForTenant`), so the immediate isolation gap is narrower than first
assessed; the plugin becomes the durable backstop as `WithContext` is rolled out package by package.

**To turn enforcement on (after the rollout below):** set `TENANT_ISOLATION_MODE=enforce`.

## 1. Problem & goal

Today tenant isolation is **by-convention, not enforced**:
- `internal/tenant/scope.go` `TenantScope(tenantID)` exists but is used only ~3×, while there are ~162 hand-written `WHERE tenant_id = ?` filters scattered across repos/services/handlers (A1).
- `tenant.Middleware` runs only on the **public** route group; `authed`/`creator`/`admin` groups never resolve a tenant, and several write paths default to `tenant_id = 1` (A2).
- By-UUID/by-ID fetches authorize on author/role, not tenant → cross-tenant IDOR (A3).
- `tenant_id` columns were added `DEFAULT 0`, so rows can silently escape every filter (D3).

**Goal:** make "every query against a tenant-scoped table is automatically constrained to the caller's tenant" a property of the data layer, so a forgotten filter can't leak data. A missed scope should fail safe, not fail open.

## 2. Design overview

Three cooperating pieces:

1. **Tenant context propagation** — the resolved tenant id rides on the Go `context.Context`, not just the gin context, so it reaches GORM via `db.WithContext(ctx)`.
2. **A GORM plugin** that registers callbacks to auto-inject `tenant_id` on `Query`/`Row`/`Update`/`Delete` and to stamp `tenant_id` on `Create`, for models that are tenant-scoped.
3. **An explicit, auditable bypass** for legitimate cross-tenant/system queries (admin listings, platform jobs, the builder).

### 2.1 Tenant context

Add a tiny package `pkg/tenantctx` (no deps, avoids import cycles):

```go
package tenantctx

type ctxKey int
const tenantKey ctxKey = iota
const bypassKey ctxKey = iota + 1

func With(ctx context.Context, tenantID uint64) context.Context // attach tenant
func From(ctx context.Context) (uint64, bool)                   // read tenant
func WithBypass(ctx context.Context) context.Context            // opt out of scoping
func IsBypassed(ctx context.Context) bool
```

`tenant.Middleware` (and the new authed/creator/admin tenant resolution — see §2.4) calls
`c.Request = c.Request.WithContext(tenantctx.With(c.Request.Context(), tid))` in addition to the
existing `c.Set("tenant_id", tid)`. **This is done.** Handlers/services must then pass
`c.Request.Context()` into `db.WithContext(ctx)` — and per the corrected finding above, today they
mostly do **not** (they use the bare global `*gorm.DB`). Adopting `WithContext` at query sites is the
gating work for Phase 2 (see the rollout table).

### 2.2 The GORM plugin

`internal/tenant/gormtenant` registers callbacks on the shared `*gorm.DB` at startup
(`cmd/server/main.go`, after `gorm.Open`). Pseudocode of the query callback:

```go
func injectTenant(db *gorm.DB) {
    if db.Statement.Schema == nil { return }            // raw SQL: not handled (see §5)
    field := db.Statement.Schema.LookUpField("TenantID")
    if field == nil { return }                          // model is not tenant-scoped
    ctx := db.Statement.Context
    if tenantctx.IsBypassed(ctx) { return }
    tid, ok := tenantctx.From(ctx)
    if !ok { /* policy: fail-closed (see §2.5) */ return }
    db.Statement.AddClause(clause.Where{Exprs: []clause.Expression{
        clause.Eq{Column: clause.Column{Table: clause.CurrentTable, Name: "tenant_id"}, Value: tid},
    }})
}
// Register on: Query (before "gorm:query"), Row, Update (before "gorm:update"),
// Delete (before "gorm:delete"). Create callback stamps TenantID when zero.
```

- **Scope marker = presence of a `TenantID` field** on the model (simple, already true for
  tenant-scoped models). Optionally tighten later to an explicit `TenantScoped()` marker interface
  to avoid surprises on tables where `tenant_id` is intentionally nullable/platform-level
  (`orders`, legacy `subscriptions` — see D8).
- **Create**: set `TenantID = tid` when the field is zero, so inserts can't be mis-attributed
  (replaces the `tenant_id = 1` defaulting in handlers).
- Use `clause.CurrentTable` so joins don't get an ambiguous `tenant_id`.

### 2.3 Bypass for cross-tenant work

Admin listings (`AdminListTenants`, platform dashboards), the builder/worker, and migration
tools legitimately read across tenants. They opt out explicitly:

```go
ctx := tenantctx.WithBypass(c.Request.Context())
db.WithContext(ctx).Find(&allTenants)
```

Explicit bypass is greppable and reviewable — the opposite of today's silent "forgot the filter".

### 2.4 Close the middleware coverage gap (A2)

Add tenant resolution to the `authed`/`creator`/`admin` groups, sourced from the **authenticated
user's owned tenant** (or a validated path/param for admin acting on a specific tenant), not from
the Host header. Never default to `tenant_id = 1` on a write. This is a prerequisite — the plugin
can only scope if a tenant is in context.

### 2.5 Fail-closed policy

When a query hits a tenant-scoped model but the context has **no** tenant and **no** bypass:
- **Phase 2+ (enforce):** return an error (or inject `tenant_id = 0`, which matches nothing) rather
  than running unscoped. This is the safe default.
- Pair with fixing D3: drop `DEFAULT 0` on `tenant_id`, backfill, add the FKs (already drafted in
  `migrations/030`-style work) so `tenant_id = 0` is truly "no rows".

## 3. Rollout (incremental, low-risk)

| Phase | Action | Status | Risk |
|------|--------|--------|------|
| 0 | Add `pkg/tenantctx`; propagate tenant into `context.Context` in `tenant.Middleware`. | ✅ done | Low |
| 1 | Register the plugin (default **observe**) + mark core models. Run the app and collect the violation log. | ✅ shipped; log-collection pending a real run | None (read-only) |
| 1.5 | **Adopt `db.WithContext(c.Request.Context())` at query sites**, package by package. Without this the plugin sees no tenant. Extend tenant resolution to the creator group (§2.4). | ✅ done for **content, comment, taxonomy, media** (via a `WithContext`/`csvc(c)` pattern) + creator-group tenant resolution. Remaining: admin content handler, workspace, purchase, build, and other marked-model sites. | Medium (mechanical, broad) |
| 2 | Flip reads to **enforce** (`TENANT_ISOLATION_MODE=enforce`). Convert known cross-tenant reads to explicit bypass. Existing manual `tenant_id = ?` filters can stay — double-filtering is harmless. | ⏳ ready for the 4 wired packages once a real observe run is drained | Medium |
| 3 | Enforce on Update/Delete + stamp on Create; remove the `tenant_id = 1` write defaults. | ⏳ | Medium |
| 4 | (Optional) delete now-redundant manual `TenantScope`/filters opportunistically. | ⏳ | Low |
| — | Schema: drop `tenant_id DEFAULT 0`, backfill zero rows, add tenant FKs (D3). | ⏳ | Medium (needs MySQL validation) |

Observe-mode (Phase 1) is the key safety net: it surfaces every place that would change behavior
before anything does.

## 4. Testing

- **Unit (sqlite + AutoMigrate):** with a tenant in context, `Find`/`First`/`Updates`/`Delete` on a
  tenant-scoped model emit `WHERE tenant_id = ?`; with bypass, they don't; `Create` stamps tenant_id.
- **IDOR regression:** as tenant A, fetch/update a tenant B object by UUID → not found / forbidden
  (covers A3). Add for content, media, comments, visitor-plans, workspace revisions.
- **No-tenant fail-closed:** a tenant-scoped query with neither tenant nor bypass errors (or returns
  zero rows), never a full-table result.

## 5. Known limitations / non-goals

- **Raw SQL** (`db.Raw`, `db.Exec`, the inline access-check SQL in `cmd/server/main.go`) bypasses the
  schema and therefore the plugin. These must remain manually scoped; inventory them and add a lint
  note. (Reducing raw SQL is tracked separately — A4/A8.)
- Not a substitute for **DB-level** isolation (RLS); it's app-layer defense-in-depth. The FK + no-`DEFAULT 0`
  work (D3) is the complementary schema-level guard.
- Cross-tenant *aggregate* admin queries must use explicit bypass — by design.

## 6. Files touched (when implemented)

- new: `pkg/tenantctx/tenantctx.go`, `internal/tenant/gormtenant/plugin.go` (+ tests)
- edit: `internal/tenant/middleware.go` (context propagation), `cmd/server/main.go` (register plugin;
  add tenant resolution to authed/creator/admin groups), assorted admin handlers (explicit bypass),
  migration for D3.

## 7. Estimate

Phase 0–1: ~0.5–1 day. Phase 2–3: ~1–2 days incl. converting cross-tenant call sites and tests.
Schema D3 work: separate, needs a staging MySQL to validate.
