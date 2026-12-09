package auth

import (
	"context"
	"testing"

	"cms/internal/config"
	"cms/pkg/utils"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type testTenant struct {
	ID        uint64         `gorm:"primaryKey;autoIncrement"`
	UUID      string         `gorm:"type:varchar(36)"`
	CreatorID uint64         `gorm:"uniqueIndex"`
	Slug      string         `gorm:"type:varchar(64);uniqueIndex"`
	Name      string         `gorm:"type:varchar(255)"`
	Plan      string         `gorm:"type:varchar(20)"`
	Status    string         `gorm:"type:varchar(20)"`
	Language  string         `gorm:"type:varchar(10)"`
	Timezone  string         `gorm:"type:varchar(64)"`
	Locale    string         `gorm:"type:varchar(10)"`
	DeletedAt gorm.DeletedAt `gorm:"index"`
}

func (testTenant) TableName() string { return "tenants" }

func setupAuthTestService(t *testing.T) (*AuthService, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&User{}, &Role{}, &UserRole{}, &testTenant{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	// creator bootstrap writes these fields when available in production schema.
	_ = db.Exec("ALTER TABLE users ADD COLUMN is_creator BOOLEAN NOT NULL DEFAULT 0")
	_ = db.Exec("ALTER TABLE users ADD COLUMN creator_verified_at DATETIME NULL")

	cfg := &config.Config{}
	cfg.Security.BcryptCost = 4
	cfg.JWT.Secret = "test-secret"
	cfg.JWT.AccessTokenTTL = 60
	cfg.JWT.RefreshTokenTTL = 3600
	return NewAuthService(db, cfg), db
}

func TestRegister_DoesNotAutoCreateCreatorOrTenant(t *testing.T) {
	svc, db := setupAuthTestService(t)

	user, err := svc.Register(context.Background(), &RegisterRequest{
		Username: "alice",
		Email:    "alice@example.com",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if role := svc.getUserRole(context.Background(), user.ID); role != "member" {
		t.Fatalf("registered user role = %s, want member", role)
	}
	var tenantCount int64
	db.Model(&testTenant{}).Where("creator_id = ?", user.ID).Count(&tenantCount)
	if tenantCount != 0 {
		t.Fatalf("register must not create a tenant, got %d", tenantCount)
	}

	// Explicit opt-in creates the creator role + site and returns fresh tokens.
	resp, err := svc.BecomeCreator(context.Background(), user.ID)
	if err != nil {
		t.Fatalf("BecomeCreator: %v", err)
	}
	if resp == nil || resp.AccessToken == "" {
		t.Fatal("expected tokens after BecomeCreator")
	}
	if role := svc.getUserRole(context.Background(), user.ID); role != "creator" {
		t.Fatalf("role after BecomeCreator = %s, want creator", role)
	}
	var tenant testTenant
	if err := db.Where("creator_id = ?", user.ID).First(&tenant).Error; err != nil {
		t.Fatalf("creator tenant should exist: %v", err)
	}
	if tenant.Plan != "free" || tenant.Slug == "" {
		t.Fatalf("unexpected tenant: %+v", tenant)
	}
}

func TestBecomeCreator_SlugConflictFallsBackToUniqueSlug(t *testing.T) {
	svc, db := setupAuthTestService(t)
	db.Create(&testTenant{
		UUID:      "existing-tenant",
		CreatorID: 999,
		Slug:      "main",
		Name:      "Main",
		Plan:      "free",
		Status:    "active",
		Language:  "zh",
		Timezone:  "Asia/Shanghai",
		Locale:    "zh-CN",
	})

	user, err := svc.Register(context.Background(), &RegisterRequest{
		Username: "main",
		Email:    "main-user@example.com",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if _, err := svc.BecomeCreator(context.Background(), user.ID); err != nil {
		t.Fatalf("BecomeCreator: %v", err)
	}
	var tenant testTenant
	if err := db.Where("creator_id = ?", user.ID).First(&tenant).Error; err != nil {
		t.Fatalf("creator tenant should exist: %v", err)
	}
	if tenant.Slug == "main" {
		t.Fatalf("expected conflict fallback slug, got %s", tenant.Slug)
	}
}

func TestLogin_DoesNotBootstrapLegacyMember(t *testing.T) {
	svc, db := setupAuthTestService(t)

	passwordHash, err := utils.HashPassword("password123", 4)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	legacyUser := &User{
		UUID:        "legacy-user",
		Username:    "legacy",
		Email:       "legacy@example.com",
		Password:    passwordHash,
		DisplayName: "Legacy User",
		Status:      "active",
	}
	if err := db.Create(legacyUser).Error; err != nil {
		t.Fatalf("create legacy user: %v", err)
	}
	memberRole := &Role{Name: "member", DisplayName: "Member", Description: "Default member role"}
	if err := db.Create(memberRole).Error; err != nil {
		t.Fatalf("create member role: %v", err)
	}
	if err := db.Create(&UserRole{UserID: legacyUser.ID, RoleID: memberRole.ID}).Error; err != nil {
		t.Fatalf("create member mapping: %v", err)
	}

	if _, err := svc.Login(context.Background(), &LoginRequest{
		Email:    legacyUser.Email,
		Password: "password123",
	}); err != nil {
		t.Fatalf("Login: %v", err)
	}
	if role := svc.getUserRole(context.Background(), legacyUser.ID); role != "member" {
		t.Fatalf("login must not promote to creator, got %s", role)
	}
	var tenantCount int64
	db.Model(&testTenant{}).Where("creator_id = ?", legacyUser.ID).Count(&tenantCount)
	if tenantCount != 0 {
		t.Fatalf("login must not create a tenant, got %d", tenantCount)
	}
}
