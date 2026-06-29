// Package tenantctx carries the resolved tenant id (and an explicit cross-tenant
// bypass flag) on a request's context.Context, so the data layer can scope queries
// without every call site threading a tenant argument.
//
// It deliberately has no other dependencies to avoid import cycles — any package
// (middleware, the GORM plugin, services) can use it.
package tenantctx

import "context"

type ctxKey int

const (
	tenantKey ctxKey = iota
	bypassKey
)

// With returns a context carrying the given tenant id.
func With(ctx context.Context, tenantID uint64) context.Context {
	return context.WithValue(ctx, tenantKey, tenantID)
}

// From returns the tenant id on the context. ok is false when no tenant is present
// or the tenant id is 0 (which is treated as "no tenant" — see the tenant_id DEFAULT 0
// issue in docs/reviews/03-database.md D3).
func From(ctx context.Context) (tenantID uint64, ok bool) {
	if ctx == nil {
		return 0, false
	}
	v, present := ctx.Value(tenantKey).(uint64)
	if !present || v == 0 {
		return 0, false
	}
	return v, true
}

// WithBypass marks the context as exempt from tenant scoping. Use for legitimate
// cross-tenant work (admin listings, platform/background jobs, the builder). Bypass
// is explicit and greppable — the opposite of silently forgetting a filter.
func WithBypass(ctx context.Context) context.Context {
	return context.WithValue(ctx, bypassKey, true)
}

// IsBypassed reports whether the context opted out of tenant scoping.
func IsBypassed(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	b, _ := ctx.Value(bypassKey).(bool)
	return b
}
