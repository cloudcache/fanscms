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

func TestRegister_AutoPromotesCreatorAndCreatesTenant(t *testing.T) {
	svc, db := setupAuthTestService(t)

	user, err := svc.Register(context.Background(), &RegisterRequest{
		Username: "alice",
		Email:    "alice@example.com",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	role := svc.getUserRole(context.Background(), user.ID)
	if role != "creator" {
		t.Fatalf("expected creator role, got %s", role)
	}

	var roleCount int64
	if err := db.Table("user_roles ur").
		Joins("JOIN roles r ON r.id = ur.role_id").
		Where("ur.user_id = ? AND r.name = 'creator'", user.ID).
		Count(&roleCount).Error; err != nil {
		t.Fatalf("query creator role: %v", err)
	}
	if roleCount != 1 {
		t.Fatalf("expected creator role mapping count=1, got %d", roleCount)
	}

	var tenant testTenant
	if err := db.Where("creator_id = ?", user.ID).First(&tenant).Error; err != nil {
		t.Fatalf("creator tenant should exist: %v", err)
	}
	if tenant.Plan != "free" {
		t.Fatalf("expected free plan, got %s", tenant.Plan)
	}
	if tenant.Slug == "" {
		t.Fatalf("expected non-empty tenant slug")
	}
}

func TestRegister_SlugConflictFallsBackToUniqueSlug(t *testing.T) {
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

	var tenant testTenant
	if err := db.Where("creator_id = ?", user.ID).First(&tenant).Error; err != nil {
		t.Fatalf("creator tenant should exist: %v", err)
	}
	if tenant.Slug == "main" {
		t.Fatalf("expected conflict fallback slug, got %s", tenant.Slug)
	}
}

func TestLogin_BootstrapsLegacyMemberToCreator(t *testing.T) {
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
	// legacy account only has member role.
	memberRole := &Role{Name: "member", DisplayName: "Member", Description: "Default member role"}
	if err := db.Create(memberRole).Error; err != nil {
		t.Fatalf("create member role: %v", err)
	}
	if err := db.Create(&UserRole{UserID: legacyUser.ID, RoleID: memberRole.ID}).Error; err != nil {
		t.Fatalf("create member mapping: %v", err)
	}

	_, err = svc.Login(context.Background(), &LoginRequest{
		Email:    legacyUser.Email,
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("Login: %v", err)
	}

	role := svc.getUserRole(context.Background(), legacyUser.ID)
	if role != "creator" {
		t.Fatalf("expected creator role after login bootstrap, got %s", role)
	}

	var tenantCount int64
	if err := db.Model(&testTenant{}).Where("creator_id = ?", legacyUser.ID).Count(&tenantCount).Error; err != nil {
		t.Fatalf("count tenant: %v", err)
	}
	if tenantCount != 1 {
		t.Fatalf("expected tenant created for legacy user, got %d", tenantCount)
	}
}
