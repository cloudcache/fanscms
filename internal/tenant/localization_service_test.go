package tenant

import (
	"context"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupLocalizationService(t *testing.T) (*Service, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&testTenant{}, &testTenantDomain{}, &testContent{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	tenant := &testTenant{
		ID:        1,
		UUID:      "tenant-loc-1",
		CreatorID: 1,
		Slug:      "platform",
		Name:      "Platform",
		Plan:      "free",
		Language:  "zh",
		Status:    "active",
	}
	if err := db.Create(tenant).Error; err != nil {
		t.Fatalf("create tenant: %v", err)
	}
	db.Create(&testContent{TenantID: 1, Type: "page", Slug: "home-zh", Status: "published"})
	db.Create(&testContent{TenantID: 1, Type: "page", Slug: "home-en", Status: "published"})
	return NewService(db), db
}

func TestGetLocalization_DefaultFallback(t *testing.T) {
	svc, _ := setupLocalizationService(t)
	loc, err := svc.GetLocalization(context.Background(), 1)
	if err != nil {
		t.Fatalf("GetLocalization: %v", err)
	}
	if loc.DefaultLanguage != "zh" {
		t.Fatalf("expected default_language zh, got %s", loc.DefaultLanguage)
	}
	if len(loc.SupportedLanguages) != 1 || loc.SupportedLanguages[0] != "zh" {
		t.Fatalf("unexpected supported_languages: %#v", loc.SupportedLanguages)
	}
}

func TestUpdateLocalization_DefaultLanguageValidation(t *testing.T) {
	svc, _ := setupLocalizationService(t)
	_, err := svc.UpdateLocalization(context.Background(), 1, &UpdateLocalizationRequest{
		Enabled:            ptrBool(true),
		SupportedLanguages: []string{"zh", "en"},
		DefaultLanguage:    "fr",
		AutoDetect:         ptrBool(true),
		HomeSlugs: map[string]string{
			"zh": "home-zh",
			"en": "home-en",
		},
	}, true)
	if err == nil {
		t.Fatalf("expected validation error")
	}
}

func TestUpdateLocalization_PlanDisabledAllowsSingleLanguage(t *testing.T) {
	svc, _ := setupLocalizationService(t)
	tenant, err := svc.UpdateLocalization(context.Background(), 1, &UpdateLocalizationRequest{
		Enabled:            ptrBool(true),
		SupportedLanguages: []string{"zh"},
		DefaultLanguage:    "zh",
		AutoDetect:         ptrBool(false),
		HomeSlugs: map[string]string{
			"zh": "home-zh",
		},
	}, false)
	if err != nil {
		t.Fatalf("UpdateLocalization: %v", err)
	}
	if tenant == nil || tenant.ID != 1 {
		t.Fatalf("unexpected tenant response: %#v", tenant)
	}
}

func ptrBool(v bool) *bool { return &v }
