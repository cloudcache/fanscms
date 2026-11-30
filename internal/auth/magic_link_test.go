package auth

import (
	"context"
	"testing"
	"time"

	"cms/internal/config"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupMagicLink(t *testing.T) (*AuthService, *gorm.DB, *User) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&User{}, &MagicLinkToken{}, &Role{}, &UserRole{}); err != nil {
		t.Fatal(err)
	}
	u := &User{Username: "alice", Email: "alice@example.com", Password: "x", Status: "active", TokenVersion: 1}
	if err := db.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{JWT: config.JWTConfig{
		Secret:          "test-secret-please-change-1234567890",
		AccessTokenTTL:  time.Hour,
		RefreshTokenTTL: 24 * time.Hour,
	}}
	return NewAuthService(db, cfg), db, u
}

func TestVerifyMagicLink_SingleUse(t *testing.T) {
	svc, db, u := setupMagicLink(t)
	if err := db.Create(&MagicLinkToken{
		UserID:    u.ID,
		TokenHash: hashResetToken("tok-1"),
		ExpiresAt: time.Now().Add(10 * time.Minute),
	}).Error; err != nil {
		t.Fatal(err)
	}

	resp, err := svc.VerifyMagicLink(context.Background(), "tok-1")
	if err != nil {
		t.Fatalf("first verify: %v", err)
	}
	if resp.AccessToken == "" || resp.RefreshToken == "" {
		t.Fatal("expected tokens")
	}
	if _, err := svc.VerifyMagicLink(context.Background(), "tok-1"); err == nil {
		t.Fatal("second verify must fail (single use)")
	}
}

func TestVerifyMagicLink_RejectsExpired(t *testing.T) {
	svc, db, u := setupMagicLink(t)
	db.Create(&MagicLinkToken{UserID: u.ID, TokenHash: hashResetToken("old"), ExpiresAt: time.Now().Add(-time.Minute)})
	if _, err := svc.VerifyMagicLink(context.Background(), "old"); err == nil {
		t.Fatal("expired token must fail")
	}
}
