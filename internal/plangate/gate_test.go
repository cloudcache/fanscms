package plangate

import (
	"context"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// Test models for SQLite (mirrors MySQL schema)
type testTenant struct {
	ID            uint64         `gorm:"primaryKey;autoIncrement"`
	Plan          string         `gorm:"type:varchar(20);default:'free'"`
	PlanID        *uint          `gorm:""`
	PlanExpiresAt *time.Time     `gorm:""`
	CreatorID     uint64         `gorm:""`
	DeletedAt     gorm.DeletedAt `gorm:"index"`
}

func (testTenant) TableName() string { return "tenants" }

type testDomain struct {
	ID       uint64 `gorm:"primaryKey;autoIncrement"`
	TenantID uint64
	Domain   string
}

func (testDomain) TableName() string { return "tenant_domains" }

type testContent struct {
	ID        uint64 `gorm:"primaryKey;autoIncrement"`
	TenantID  uint64
	Type      string         `gorm:"default:'article'"`
	DeletedAt gorm.DeletedAt `gorm:"index"`
}

func (testContent) TableName() string { return "contents" }

type testMedia struct {
	ID       uint64 `gorm:"primaryKey;autoIncrement"`
	UserID   uint64
	FileSize int64
}

func (testMedia) TableName() string { return "media" }

type testSiteConfig struct {
	ID          uint   `gorm:"primaryKey;autoIncrement"`
	ConfigKey   string `gorm:"uniqueIndex"`
	ConfigValue string
	ValueType   string
}

func (testSiteConfig) TableName() string { return "site_configs" }

func setupTestDB(t *testing.T) *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open sqlite: %v", err)
	}

	db.AutoMigrate(
		&testTenant{},
		&CreatorPlan{},
		&testDomain{},
		&VisitorPlan{},
		&testContent{},
		&testMedia{},
		&testSiteConfig{},
	)

	// Seed default Free plan
	db.Create(&CreatorPlan{
		ID:        1,
		Name:      "Free",
		Slug:      "free",
		Features:  `{"storage_mb":500,"custom_domains":0,"visitor_plans":0,"custom_pages":0,"collaborators":0,"custom_payment":false,"custom_ads":false,"custom_branding":false,"paid_themes":false,"api_access":false,"priority_build":false}`,
		Status:    "active",
		IsDefault: true,
	})

	// Seed Pro plan
	db.Create(&CreatorPlan{
		ID:       2,
		Name:     "Pro",
		Slug:     "pro",
		Features: `{"storage_mb":5120,"custom_domains":1,"visitor_plans":3,"custom_pages":3,"collaborators":0,"custom_payment":false,"custom_ads":false,"custom_branding":true,"paid_themes":true,"api_access":false,"priority_build":false,"multi_language":true}`,
		Status:   "active",
	})

	// Seed Business plan
	db.Create(&CreatorPlan{
		ID:       3,
		Name:     "Business",
		Slug:     "business",
		Features: `{"storage_mb":51200,"custom_domains":3,"visitor_plans":10,"custom_pages":-1,"collaborators":3,"custom_payment":true,"custom_ads":true,"custom_branding":true,"paid_themes":true,"api_access":true,"priority_build":true}`,
		Status:   "active",
	})

	return db
}

func TestGetTenantPlan_NoPlanID_ReturnsFree(t *testing.T) {
	db := setupTestDB(t)
	db.Create(&testTenant{ID: 1, Plan: "free", CreatorID: 100})

	gate := NewGate(db)
	plan, err := gate.GetTenantPlan(context.Background(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if plan.Slug != "free" {
		t.Errorf("expected free plan, got %s", plan.Slug)
	}
}

func TestGetTenantPlan_WithPlanID_ReturnsPro(t *testing.T) {
	db := setupTestDB(t)
	proID := uint(2)
	db.Create(&testTenant{ID: 1, Plan: "pro", PlanID: &proID, CreatorID: 100})

	gate := NewGate(db)
	plan, err := gate.GetTenantPlan(context.Background(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if plan.Slug != "pro" {
		t.Errorf("expected pro plan, got %s", plan.Slug)
	}
}

func TestGetTenantPlan_ExpiredPlan_ReturnsFree(t *testing.T) {
	db := setupTestDB(t)
	proID := uint(2)
	past := time.Now().Add(-24 * time.Hour)
	db.Create(&testTenant{ID: 1, Plan: "pro", PlanID: &proID, PlanExpiresAt: &past, CreatorID: 100})

	gate := NewGate(db)
	plan, err := gate.GetTenantPlan(context.Background(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if plan.Slug != "free" {
		t.Errorf("expired pro plan should resolve to free, got %s", plan.Slug)
	}
}

func TestGetTenantPlan_FuturePlan_ReturnsPro(t *testing.T) {
	db := setupTestDB(t)
	proID := uint(2)
	future := time.Now().Add(24 * time.Hour)
	db.Create(&testTenant{ID: 1, Plan: "pro", PlanID: &proID, PlanExpiresAt: &future, CreatorID: 100})

	gate := NewGate(db)
	plan, err := gate.GetTenantPlan(context.Background(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if plan.Slug != "pro" {
		t.Errorf("non-expired pro plan should stay pro, got %s", plan.Slug)
	}
}

func TestCanUseFeature_FreeNoBranding(t *testing.T) {
	db := setupTestDB(t)
	db.Create(&testTenant{ID: 1, CreatorID: 100})

	gate := NewGate(db)
	result, err := gate.CanUseFeature(context.Background(), 1, "custom_branding")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Allowed {
		t.Error("free plan should not allow custom_branding")
	}
	if result.Message == "" {
		t.Error("expected non-empty message for denied feature")
	}
}

func TestCanUseFeature_ProAllowsBranding(t *testing.T) {
	db := setupTestDB(t)
	proID := uint(2)
	db.Create(&testTenant{ID: 1, PlanID: &proID, CreatorID: 100})

	gate := NewGate(db)
	result, err := gate.CanUseFeature(context.Background(), 1, "custom_branding")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.Allowed {
		t.Error("pro plan should allow custom_branding")
	}
}

func TestCheckQuota_FreeDomainDisabled(t *testing.T) {
	db := setupTestDB(t)
	db.Create(&testTenant{ID: 1, CreatorID: 100})

	gate := NewGate(db)
	result, err := gate.CheckQuota(context.Background(), 1, "custom_domains")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Allowed {
		t.Error("free plan should not allow custom_domains (limit=0)")
	}
	if result.Limit != 0 {
		t.Errorf("expected limit=0, got %d", result.Limit)
	}
}

func TestCheckQuota_ProDomainUnderLimit(t *testing.T) {
	db := setupTestDB(t)
	proID := uint(2)
	db.Create(&testTenant{ID: 1, PlanID: &proID, CreatorID: 100})

	gate := NewGate(db)
	result, err := gate.CheckQuota(context.Background(), 1, "custom_domains")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.Allowed {
		t.Error("pro plan with 0 domains should allow adding (limit=1)")
	}
	if result.Limit != 1 {
		t.Errorf("expected limit=1, got %d", result.Limit)
	}
}

func TestCheckQuota_ProDomainAtLimit(t *testing.T) {
	db := setupTestDB(t)
	proID := uint(2)
	db.Create(&testTenant{ID: 1, PlanID: &proID, CreatorID: 100})
	db.Create(&testDomain{TenantID: 1, Domain: "example.com"})

	gate := NewGate(db)
	result, err := gate.CheckQuota(context.Background(), 1, "custom_domains")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Allowed {
		t.Error("pro plan at domain limit (1/1) should deny")
	}
	if result.Current != 1 {
		t.Errorf("expected current=1, got %d", result.Current)
	}
}

func TestCheckQuota_BusinessUnlimitedPages(t *testing.T) {
	db := setupTestDB(t)
	bizID := uint(3)
	db.Create(&testTenant{ID: 1, PlanID: &bizID, CreatorID: 100})

	// Create many pages
	for i := 0; i < 50; i++ {
		db.Create(&testContent{TenantID: 1, Type: "page"})
	}

	gate := NewGate(db)
	result, err := gate.CheckQuota(context.Background(), 1, "custom_pages")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.Allowed {
		t.Error("business plan should have unlimited pages (limit=-1)")
	}
	if result.Limit != -1 {
		t.Errorf("expected limit=-1, got %d", result.Limit)
	}
	if result.Current != 50 {
		t.Errorf("expected current=50, got %d", result.Current)
	}
}

func TestCheckQuota_VisitorPlans_ProLimit3(t *testing.T) {
	db := setupTestDB(t)
	proID := uint(2)
	db.Create(&testTenant{ID: 1, PlanID: &proID, CreatorID: 100})

	// Create 3 visitor plans (at limit)
	for i := 0; i < 3; i++ {
		db.Create(&VisitorPlan{TenantID: 1, Name: "Plan", Slug: "plan", Status: "active"})
	}

	gate := NewGate(db)
	result, err := gate.CheckQuota(context.Background(), 1, "visitor_plans")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Allowed {
		t.Error("pro plan at visitor_plans limit (3/3) should deny")
	}
}

func TestGetUsageSummary(t *testing.T) {
	db := setupTestDB(t)
	db.Create(&testTenant{ID: 1, CreatorID: 100})
	db.Create(&testDomain{TenantID: 1, Domain: "a.com"})
	db.Create(&testDomain{TenantID: 1, Domain: "b.com"})

	gate := NewGate(db)
	usage, err := gate.GetUsageSummary(context.Background(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if usage["custom_domains"] != 2 {
		t.Errorf("expected 2 domains, got %d", usage["custom_domains"])
	}
}

func TestParseFeatures(t *testing.T) {
	featuresJSON := `{"storage_mb":5120,"custom_domains":1,"visitor_plans":3,"custom_pages":3,"collaborators":0,"custom_payment":false,"custom_ads":false,"custom_branding":true,"paid_themes":true,"api_access":false,"priority_build":false,"multi_language":true}`
	f, err := ParseFeatures(featuresJSON)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if f.StorageMB != 5120 {
		t.Errorf("expected storage_mb=5120, got %d", f.StorageMB)
	}
	if !f.CustomBranding {
		t.Error("expected custom_branding=true")
	}
	if f.CustomPayment {
		t.Error("expected custom_payment=false")
	}
	if !f.MultiLanguage {
		t.Error("expected multi_language=true")
	}
}

// ──────────────────── ResolveMediaSizeBytes tests ────────────────────

func TestResolveMediaSizeBytes_FallbackWhenNoPlanOrConfig(t *testing.T) {
	db := setupTestDB(t)
	// Tenant 1 on the free plan (no max_media_size_mb in features), no site_config row.
	db.Create(&testTenant{ID: 1, Plan: "free", CreatorID: 100})

	const fallback = 10 * 1024 * 1024
	got := ResolveMediaSizeBytes(context.Background(), db, 1, fallback)
	if got != fallback {
		t.Errorf("expected fallback %d, got %d", fallback, got)
	}
}

func TestResolveMediaSizeBytes_SiteConfigOverridesFallback(t *testing.T) {
	db := setupTestDB(t)
	db.Create(&testTenant{ID: 1, Plan: "free", CreatorID: 100})
	db.Create(&testSiteConfig{ConfigKey: "platform.media.max_upload_size_mb", ConfigValue: "20", ValueType: "int"})

	got := ResolveMediaSizeBytes(context.Background(), db, 1, 10*1024*1024)
	want := int64(20 * 1024 * 1024)
	if got != want {
		t.Errorf("expected %d (20 MB from site_config), got %d", want, got)
	}
}

func TestResolveMediaSizeBytes_PlanExplicitOverridesTakePriority(t *testing.T) {
	db := setupTestDB(t)
	// Plan with max_media_size_mb = 50 (overrides site_config of 20)
	planID := uint(10)
	db.Create(&CreatorPlan{
		ID:        planID,
		Name:      "Pro50",
		Slug:      "pro50",
		Features:  `{"storage_mb":5120,"custom_domains":1,"max_media_size_mb":50}`,
		Status:    "active",
		IsDefault: false,
	})
	db.Create(&testTenant{ID: 2, Plan: "pro50", PlanID: &planID, CreatorID: 200})
	db.Create(&testSiteConfig{ConfigKey: "platform.media.max_upload_size_mb", ConfigValue: "20", ValueType: "int"})

	got := ResolveMediaSizeBytes(context.Background(), db, 2, 10*1024*1024)
	want := int64(50 * 1024 * 1024)
	if got != want {
		t.Errorf("expected %d (50 MB from plan), got %d", want, got)
	}
}

func TestResolveMediaSizeBytes_PlanUnlimited(t *testing.T) {
	db := setupTestDB(t)
	planID := uint(11)
	db.Create(&CreatorPlan{
		ID:       planID,
		Name:     "Enterprise",
		Slug:     "enterprise",
		Features: `{"storage_mb":-1,"custom_domains":-1,"max_media_size_mb":-1}`,
		Status:   "active",
	})
	db.Create(&testTenant{ID: 3, Plan: "enterprise", PlanID: &planID, CreatorID: 300})

	got := ResolveMediaSizeBytes(context.Background(), db, 3, 10*1024*1024)
	if got != 0 {
		t.Errorf("expected 0 (unlimited), got %d", got)
	}
}

func TestResolveMediaSizeBytes_ZeroTenantIDUsesOnlySiteConfig(t *testing.T) {
	db := setupTestDB(t)
	db.Create(&testSiteConfig{ConfigKey: "platform.media.max_upload_size_mb", ConfigValue: "15", ValueType: "int"})

	// tenantID=0 skips plan lookup entirely
	got := ResolveMediaSizeBytes(context.Background(), db, 0, 10*1024*1024)
	want := int64(15 * 1024 * 1024)
	if got != want {
		t.Errorf("expected %d (15 MB from site_config), got %d", want, got)
	}
}
