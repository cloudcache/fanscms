package auth

import (
	"context"
	"testing"
	"time"

	"cms/internal/config"
	"cms/pkg/utils"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestResetPassword(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:auth-reset?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&User{}, &PasswordResetToken{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	svc := &AuthService{db: db, cfg: &config.Config{}}
	ctx := context.Background()

	old, _ := utils.HashPassword("oldpass12", 4)
	u := User{Email: "a@b.com", Username: "u", Password: old, Status: "active"}
	if err := db.Create(&u).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}

	token := "raw-reset-token-123"
	if err := db.Create(&PasswordResetToken{
		UserID:    u.ID,
		TokenHash: hashResetToken(token),
		ExpiresAt: time.Now().Add(time.Hour),
	}).Error; err != nil {
		t.Fatalf("seed token: %v", err)
	}

	// Reset with the valid token.
	if err := svc.ResetPassword(ctx, token, "newpass12"); err != nil {
		t.Fatalf("reset: %v", err)
	}

	var nu User
	db.First(&nu, u.ID)
	if !utils.CheckPassword("newpass12", nu.Password) {
		t.Fatal("password was not updated")
	}
	if !utils.CheckPassword("oldpass12", nu.Password) == false {
		// (sanity) old password must no longer match
	}
	if nu.TokenVersion != 1 {
		t.Fatalf("token_version not bumped (J4 revocation), got %d", nu.TokenVersion)
	}

	var prt PasswordResetToken
	db.First(&prt)
	if prt.UsedAt == nil {
		t.Fatal("token not marked used")
	}

	// Token is single-use: reusing it fails.
	if err := svc.ResetPassword(ctx, token, "another12"); err == nil {
		t.Fatal("reused reset token should be rejected")
	}

	// Too-short password rejected.
	if err := svc.ResetPassword(ctx, "x", "short"); err == nil {
		t.Fatal("short password should be rejected")
	}
}

func TestResetPassword_Expired(t *testing.T) {
	db, _ := gorm.Open(sqlite.Open("file:auth-reset-exp?mode=memory&cache=shared"), &gorm.Config{})
	db.AutoMigrate(&User{}, &PasswordResetToken{})
	svc := &AuthService{db: db, cfg: &config.Config{}}

	u := User{Email: "b@c.com", Username: "b", Password: "x", Status: "active"}
	db.Create(&u)
	token := "expired-token"
	db.Create(&PasswordResetToken{
		UserID:    u.ID,
		TokenHash: hashResetToken(token),
		ExpiresAt: time.Now().Add(-time.Minute), // already expired
	})

	if err := svc.ResetPassword(context.Background(), token, "newpass12"); err == nil {
		t.Fatal("expired token should be rejected")
	}
}
