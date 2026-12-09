package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// EmailVerificationToken is a single-use token proving email ownership (report 12 §P1).
type EmailVerificationToken struct {
	ID        uint64 `gorm:"primaryKey;autoIncrement"`
	UserID    uint64 `gorm:"index"`
	TokenHash string `gorm:"type:char(64);uniqueIndex"`
	ExpiresAt time.Time
	UsedAt    *time.Time
	CreatedAt time.Time
}

// TableName pins the table name.
func (EmailVerificationToken) TableName() string { return "email_verification_tokens" }

const emailVerificationTTL = 24 * time.Hour

// ErrVerificationInvalid is returned for an unknown/expired/used token.
var ErrVerificationInvalid = errors.New("verification token invalid or expired")

// SendVerificationEmail issues a verification token for a user and delivers it.
// Best-effort: callers (e.g. registration) ignore the error so a mail outage does
// not fail signup; the user can resend.
func (s *AuthService) SendVerificationEmail(ctx context.Context, userID uint64, email, verifyBaseURL string) error {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	token := hex.EncodeToString(raw)

	if err := s.db.WithContext(ctx).
		Where("user_id = ? AND used_at IS NULL", userID).
		Delete(&EmailVerificationToken{}).Error; err != nil {
		return err
	}
	if err := s.db.WithContext(ctx).Create(&EmailVerificationToken{
		UserID:    userID,
		TokenHash: hashResetToken(token),
		ExpiresAt: time.Now().Add(emailVerificationTTL),
	}).Error; err != nil {
		return err
	}

	mailer := s.mailer
	if mailer == nil {
		mailer = logMailer{}
	}
	return mailer.SendEmailVerification(ctx, email, fmt.Sprintf("%s?token=%s", verifyBaseURL, token))
}

// VerifyEmail consumes a verification token and marks the user verified.
func (s *AuthService) VerifyEmail(ctx context.Context, token string) error {
	hash := hashResetToken(token)
	var vt EmailVerificationToken
	err := s.db.WithContext(ctx).Where("token_hash = ?", hash).First(&vt).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrVerificationInvalid
		}
		return err
	}
	if vt.UsedAt != nil || vt.ExpiresAt.Before(time.Now()) {
		return ErrVerificationInvalid
	}
	now := time.Now()
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := tx.Model(&EmailVerificationToken{}).Where("id = ?", vt.ID).
			Update("used_at", now).Error; e != nil {
			return e
		}
		return tx.Model(&User{}).Where("id = ?", vt.UserID).
			Update("email_verified_at", now).Error
	})
}

// ResendVerification re-issues a token for an unverified account. Always returns
// nil (no account enumeration); no-op if already verified or unknown.
func (s *AuthService) ResendVerification(ctx context.Context, email, verifyBaseURL string) error {
	var user User
	if err := s.db.WithContext(ctx).Where("email = ?", email).First(&user).Error; err != nil {
		return nil
	}
	if user.EmailVerifiedAt != nil {
		return nil
	}
	_ = s.SendVerificationEmail(ctx, user.ID, user.Email, verifyBaseURL)
	return nil
}
