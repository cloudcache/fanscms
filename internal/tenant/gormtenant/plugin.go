// Package gormtenant is a GORM plugin that enforces multi-tenant isolation by
// auto-injecting `WHERE tenant_id = ?` on reads/updates/deletes of tenant-scoped
// models, sourcing the tenant from the request context (see pkg/tenantctx).
//
// A model opts in by implementing the marker interface TenantScoped (a single no-op
// method) — this is deliberate: field-presence detection would wrongly scope tables
// where tenant_id is nullable/platform-level (e.g. orders). The marker is a structural
// interface, so models satisfy it without importing this package.
//
// PREREQUISITE: the plugin reads the tenant from db.Statement.Context, which is only
// populated when callers use db.WithContext(ctx). Queries issued on the bare global
// *gorm.DB carry no tenant and are left unscoped. Adopting WithContext at query sites
// is the rollout work tracked in docs/reviews/08-plan-tenant-isolation.md.
package gormtenant

import (
	"log"
	"reflect"

	"cms/pkg/tenantctx"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// TenantScoped is the opt-in marker for models that must be tenant-isolated.
// Implement it with an empty method: func (Content) TenantScopedModel() {}
type TenantScoped interface {
	TenantScopedModel()
}

// Mode controls plugin behavior.
type Mode string

const (
	ModeOff     Mode = "off"     // callbacks not registered
	ModeObserve Mode = "observe" // log would-be actions, change nothing (safe to ship)
	ModeEnforce Mode = "enforce" // inject the tenant_id clause
)

// ParseMode maps a config/env string to a Mode. Empty or unknown defaults to observe,
// which is non-destructive.
func ParseMode(s string) Mode {
	switch Mode(s) {
	case ModeOff:
		return ModeOff
	case ModeEnforce:
		return ModeEnforce
	default:
		return ModeObserve
	}
}

// Plugin implements gorm.Plugin.
type Plugin struct{ mode Mode }

// New creates the plugin with the given mode.
func New(mode Mode) *Plugin { return &Plugin{mode: mode} }

func (p *Plugin) Name() string { return "tenant:isolation" }

func (p *Plugin) Initialize(db *gorm.DB) error {
	if p.mode == ModeOff {
		return nil
	}
	if err := db.Callback().Query().Before("gorm:query").Register("tenant:query", p.scope); err != nil {
		return err
	}
	if err := db.Callback().Row().Before("gorm:row").Register("tenant:row", p.scope); err != nil {
		return err
	}
	if err := db.Callback().Update().Before("gorm:update").Register("tenant:update", p.scope); err != nil {
		return err
	}
	if err := db.Callback().Delete().Before("gorm:delete").Register("tenant:delete", p.scope); err != nil {
		return err
	}
	return nil
}

// isScoped reports whether the statement's model opts into tenant scoping.
func isScoped(db *gorm.DB) bool {
	if db.Statement == nil || db.Statement.Schema == nil || db.Statement.Schema.ModelType == nil {
		return false
	}
	_, ok := reflect.New(db.Statement.Schema.ModelType).Interface().(TenantScoped)
	return ok
}

func (p *Plugin) scope(db *gorm.DB) {
	if !isScoped(db) {
		return
	}
	ctx := db.Statement.Context
	if tenantctx.IsBypassed(ctx) {
		return
	}
	tid, ok := tenantctx.From(ctx)
	if !ok {
		// A tenant-scoped table is being accessed without a tenant in context. In v1 we
		// fail open (don't break tenant-absent paths like admin/builder that haven't been
		// converted to explicit bypass yet); observe mode surfaces these for the rollout.
		if p.mode == ModeObserve {
			log.Printf("[tenant:isolation] observe: %q accessed with no tenant context and no bypass (currently unscoped)", db.Statement.Table)
		}
		return
	}
	if p.mode == ModeObserve {
		log.Printf("[tenant:isolation] observe: would scope %q to tenant_id=%d", db.Statement.Table, tid)
		return
	}
	db.Statement.AddClause(clause.Where{Exprs: []clause.Expression{
		clause.Eq{
			Column: clause.Column{Table: clause.CurrentTable, Name: "tenant_id"},
			Value:  tid,
		},
	}})
}
