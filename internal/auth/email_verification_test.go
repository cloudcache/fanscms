package auth

import (
	"context"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newVerifySvc(t *testing.T) (*AuthService, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&User{}, &EmailVerificationToken{}); err != nil {
		t.Fatal(err)
	}
	return &AuthService{db: db}, db
}

func TestVerifyEmail_Flow(t *testing.T) {
	s, db := newVerifySvc(t)
	db.Create(&User{ID: 1, Username: "a", Email: "a@x.com", Status: "active"})

	// capture the token via the log mailer path (mailer nil → logMailer); we read it
	// back from the DB instead (hash stored), so issue then fetch raw is not possible.
	// Instead issue directly and verify via the stored row using a known token.
	if err := s.SendVerificationEmail(context.Background(), 1, "a@x.com", "https://app/verify"); err != nil {
		t.Fatalf("send: %v", err)
	}
	var vt EmailVerificationToken
	if err := db.First(&vt).Error; err != nil {
		t.Fatalf("token not stored: %v", err)
	}
	// Forge the raw token that hashes to the stored hash is not feasible; instead
	// re-issue with a controlled token by inserting a known one.
	known := "deadbeef"
	db.Model(&EmailVerificationToken{}).Where("id = ?", vt.ID).Update("token_hash", hashResetToken(known))

	if err := s.VerifyEmail(context.Background(), known); err != nil {
		t.Fatalf("verify: %v", err)
	}
	var u User
	db.First(&u, 1)
	if u.EmailVerifiedAt == nil {
		t.Fatal("email_verified_at should be set")
	}
	// Re-use of the same token must fail (single-use).
	if err := s.VerifyEmail(context.Background(), known); err != ErrVerificationInvalid {
		t.Fatalf("reuse should fail, got %v", err)
	}
}

func TestVerifyEmail_InvalidAndExpired(t *testing.T) {
	s, db := newVerifySvc(t)
	db.Create(&User{ID: 1, Email: "a@x.com", Status: "active"})

	if err := s.VerifyEmail(context.Background(), "nope"); err != ErrVerificationInvalid {
		t.Fatalf("unknown token: want invalid, got %v", err)
	}
	// expired
	db.Create(&EmailVerificationToken{UserID: 1, TokenHash: hashResetToken("exp"), ExpiresAt: time.Now().Add(-time.Hour)})
	if err := s.VerifyEmail(context.Background(), "exp"); err != ErrVerificationInvalid {
		t.Fatalf("expired token: want invalid, got %v", err)
	}
}
