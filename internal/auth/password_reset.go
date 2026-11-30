package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"time"

	"cms/pkg/utils"

	"gorm.io/gorm"
)

// PasswordResetToken is a single-use, expiring token for the forgot-password flow.
// Only the sha256 hash of the emailed token is stored.
type PasswordResetToken struct {
	ID        uint64 `gorm:"primaryKey;autoIncrement"`
	UserID    uint64 `gorm:"index"`
	TokenHash string `gorm:"type:char(64);uniqueIndex"`
	ExpiresAt time.Time
	UsedAt    *time.Time
	CreatedAt time.Time
}

// TableName pins the table name.
func (PasswordResetToken) TableName() string { return "password_reset_tokens" }

// Mailer delivers transactional emails. When unset on the service, a logging fallback
// is used so the reset flow is usable in dev/test without an email provider.
type Mailer interface {
	SendPasswordReset(ctx context.Context, toEmail, resetURL string) error
	SendEmailVerification(ctx context.Context, toEmail, verifyURL string) error
	SendMagicLink(ctx context.Context, toEmail, loginURL string) error
}

// logMailer is the no-SMTP fallback: it logs the link.
type logMailer struct{}

func (logMailer) SendPasswordReset(_ context.Context, toEmail, resetURL string) error {
	log.Printf("[mailer:log] password reset for %s → %s", toEmail, resetURL)
	return nil
}

func (logMailer) SendEmailVerification(_ context.Context, toEmail, verifyURL string) error {
	log.Printf("[mailer:log] email verification for %s → %s", toEmail, verifyURL)
	return nil
}

func (logMailer) SendMagicLink(_ context.Context, toEmail, loginURL string) error {
	log.Printf("[mailer:log] magic link for %s → %s", toEmail, loginURL)
	return nil
}

const passwordResetTTL = 30 * time.Minute

func hashResetToken(tok string) string {
	sum := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(sum[:])
}

// RequestPasswordReset issues a reset token for the given email and delivers it via the
// mailer. To prevent account enumeration it ALWAYS returns nil — the caller responds with
// a generic message whether or not the email exists.
func (s *AuthService) RequestPasswordReset(ctx context.Context, email, resetBaseURL string) error {
	var user User
	if err := s.db.WithContext(ctx).Where("email = ?", email).First(&user).Error; err != nil {
		return nil // unknown email → silent success
	}
	if user.Status != "" && user.Status != "active" {
		return nil // disabled/banned accounts cannot reset
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	token := hex.EncodeToString(raw)

	// Invalidate any prior outstanding tokens, then store the new one (hash only).
	if err := s.db.WithContext(ctx).
		Where("user_id = ? AND used_at IS NULL", user.ID).
		Delete(&PasswordResetToken{}).Error; err != nil {
		return err
	}
	if err := s.db.WithContext(ctx).Create(&PasswordResetToken{
		UserID:    user.ID,
		TokenHash: hashResetToken(token),
		ExpiresAt: time.Now().Add(passwordResetTTL),
	}).Error; err != nil {
		return err
	}

	mailer := s.mailer
	if mailer == nil {
		mailer = logMailer{}
	}
	return mailer.SendPasswordReset(ctx, user.Email, fmt.Sprintf("%s?token=%s", resetBaseURL, token))
}

// ResetPassword consumes a reset token, sets a new password, and revokes existing
// sessions (token_version bump) so old refresh tokens stop working.
func (s *AuthService) ResetPassword(ctx context.Context, token, newPassword string) error {
	if len(newPassword) < 8 {
		return newServiceError(ErrCodeUnauthorized, "密码至少 8 位")
	}

	var rec PasswordResetToken
	err := s.db.WithContext(ctx).
		Where("token_hash = ? AND used_at IS NULL", hashResetToken(token)).
		First(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return newServiceError(ErrCodeInvalidToken, "重置链接无效或已使用")
	}
	if err != nil {
		return newServiceError(ErrCodeInternal, "校验重置令牌失败")
	}
	if rec.ExpiresAt.Before(time.Now()) {
		return newServiceError(ErrCodeInvalidToken, "重置链接已过期")
	}

	hashed, err := utils.HashPassword(newPassword, s.cfg.Security.BcryptCost)
	if err != nil {
		return newServiceError(ErrCodeInternal, "密码加密失败")
	}

	now := time.Now()
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&User{}).Where("id = ?", rec.UserID).Updates(map[string]interface{}{
			"password":         hashed,
			"login_fail_count": 0,
			"locked_until":     nil,
			"token_version":    gorm.Expr("token_version + 1"),
		}).Error; err != nil {
			return err
		}
		return tx.Model(&PasswordResetToken{}).Where("id = ?", rec.ID).
			Update("used_at", now).Error
	})
}
