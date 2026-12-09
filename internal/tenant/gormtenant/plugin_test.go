package gormtenant

import (
	"context"
	"testing"

	"cms/pkg/tenantctx"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// scopedModel opts into tenant isolation.
type scopedModel struct {
	ID       uint64 `gorm:"primaryKey"`
	TenantID uint64
	Name     string
}

func (scopedModel) TenantScopedModel() {}

// plainModel does not opt in.
type plainModel struct {
	ID       uint64 `gorm:"primaryKey"`
	TenantID uint64
	Name     string
}

func setup(t *testing.T, mode Mode) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.Use(New(mode)); err != nil {
		t.Fatalf("use plugin: %v", err)
	}
	if err := db.AutoMigrate(&scopedModel{}, &plainModel{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	// tenant 1 + tenant 2 rows in both tables
	db.Create(&scopedModel{ID: 1, TenantID: 1, Name: "a1"})
	db.Create(&scopedModel{ID: 2, TenantID: 2, Name: "a2"})
	db.Create(&plainModel{ID: 1, TenantID: 1, Name: "p1"})
	db.Create(&plainModel{ID: 2, TenantID: 2, Name: "p2"})
	return db
}

func TestEnforce_ScopesMarkedModel(t *testing.T) {
	db := setup(t, ModeEnforce)
	ctx := tenantctx.With(context.Background(), 1)

	var rows []scopedModel
	if err := db.WithContext(ctx).Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].TenantID != 1 {
		t.Fatalf("expected only tenant-1 rows, got %+v", rows)
	}
}

func TestEnforce_DoesNotScopeUnmarkedModel(t *testing.T) {
	db := setup(t, ModeEnforce)
	ctx := tenantctx.With(context.Background(), 1)

	var rows []plainModel
	if err := db.WithContext(ctx).Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("unmarked model should not be scoped, got %d rows", len(rows))
	}
}

func TestEnforce_IDOR_FirstByIDOtherTenant(t *testing.T) {
	db := setup(t, ModeEnforce)
	ctx := tenantctx.With(context.Background(), 1)

	// Tenant 1 tries to fetch tenant 2's row by primary key -> not found.
	var got scopedModel
	err := db.WithContext(ctx).First(&got, 2).Error
	if err == nil {
		t.Fatalf("expected record-not-found for cross-tenant fetch, got %+v", got)
	}
}

func TestEnforce_Bypass(t *testing.T) {
	db := setup(t, ModeEnforce)
	ctx := tenantctx.WithBypass(tenantctx.With(context.Background(), 1))

	var rows []scopedModel
	if err := db.WithContext(ctx).Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("bypass should return all tenants, got %d rows", len(rows))
	}
}

func TestEnforce_NoTenantContext_FailsOpen(t *testing.T) {
	db := setup(t, ModeEnforce)
	// No tenant in context (v1 fail-open): returns all rows, does not error.
	var rows []scopedModel
	if err := db.WithContext(context.Background()).Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("no-tenant context should be unscoped in v1, got %d rows", len(rows))
	}
}

func TestEnforce_Update_IsScoped(t *testing.T) {
	db := setup(t, ModeEnforce)
	ctx := tenantctx.With(context.Background(), 1)

	// Update all scopedModel names; only tenant-1 rows should change.
	if err := db.WithContext(ctx).Model(&scopedModel{}).Where("1 = 1").Update("name", "x").Error; err != nil {
		t.Fatal(err)
	}
	var t2 scopedModel
	db.First(&t2, 2) // bare db, no scoping
	if t2.Name != "a2" {
		t.Fatalf("tenant-2 row must be untouched by tenant-1 update, got name=%q", t2.Name)
	}
}

func TestObserve_DoesNotScope(t *testing.T) {
	db := setup(t, ModeObserve)
	ctx := tenantctx.With(context.Background(), 1)

	var rows []scopedModel
	if err := db.WithContext(ctx).Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("observe mode must not change results, got %d rows", len(rows))
	}
}

func TestParseMode(t *testing.T) {
	cases := map[string]Mode{"off": ModeOff, "enforce": ModeEnforce, "observe": ModeObserve, "": ModeObserve, "garbage": ModeObserve}
	for in, want := range cases {
		if got := ParseMode(in); got != want {
			t.Errorf("ParseMode(%q) = %q, want %q", in, got, want)
		}
	}
}
