package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"strings"
	"time"

	"gorm.io/gorm"
)

// MagicLinkToken is a single-use, short-lived passwordless login token.
type MagicLinkToken struct {
	ID        uint64 `gorm:"primaryKey;autoIncrement"`
	UserID    uint64 `gorm:"index"`
	TokenHash string `gorm:"type:char(64);uniqueIndex"`
	ExpiresAt time.Time
	UsedAt    *time.Time
	CreatedAt time.Time
}

func (MagicLinkToken) TableName() string { return "magic_link_tokens" }

const magicLinkTTL = 15 * time.Minute

// RequestMagicLink emails a one-time login link. Always returns nil for unknown or
// inactive accounts so callers cannot enumerate members.
func (s *AuthService) RequestMagicLink(ctx context.Context, email, loginURLBase string) error {
	email = strings.TrimSpace(strings.ToLower(email))
	if email == "" {
		return nil
	}
	var user User
	if err := s.db.WithContext(ctx).Where("email = ?", email).First(&user).Error; err != nil {
		return nil
	}
	if user.Status != "" && user.Status != "active" {
		return nil
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	token := hex.EncodeToString(raw)

	if err := s.db.WithContext(ctx).
		Where("user_id = ? AND used_at IS NULL", user.ID).
		Delete(&MagicLinkToken{}).Error; err != nil {
		return err
	}
	if err := s.db.WithContext(ctx).Create(&MagicLinkToken{
		UserID:    user.ID,
		TokenHash: hashResetToken(token),
		ExpiresAt: time.Now().Add(magicLinkTTL),
	}).Error; err != nil {
		return err
	}

	mailer := s.mailer
	if mailer == nil {
		mailer = logMailer{}
	}
	if err := mailer.SendMagicLink(ctx, user.Email, fmt.Sprintf("%s?token=%s", loginURLBase, token)); err != nil {
		log.Printf("[auth] magic link send failed for user %d: %v", user.ID, err)
	}
	return nil
}

// VerifyMagicLink consumes a magic-link token and issues a session.
func (s *AuthService) VerifyMagicLink(ctx context.Context, token string) (*TokenResponse, error) {
	if strings.TrimSpace(token) == "" {
		return nil, newServiceError(ErrCodeUnauthorized, "登录链接无效或已过期")
	}
	var mt MagicLinkToken
	if err := s.db.WithContext(ctx).Where("token_hash = ?", hashResetToken(token)).First(&mt).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, newServiceError(ErrCodeUnauthorized, "登录链接无效或已过期")
		}
		return nil, newServiceError(ErrCodeInternal, "数据库查询失败")
	}
	now := time.Now()
	if mt.UsedAt != nil || mt.ExpiresAt.Before(now) {
		return nil, newServiceError(ErrCodeUnauthorized, "登录链接无效或已过期")
	}

	// Atomic single-use: only the request that flips used_at wins.
	res := s.db.WithContext(ctx).Model(&MagicLinkToken{}).
		Where("id = ? AND used_at IS NULL", mt.ID).
		Update("used_at", now)
	if res.Error != nil {
		return nil, newServiceError(ErrCodeInternal, "登录失败")
	}
	if res.RowsAffected == 0 {
		return nil, newServiceError(ErrCodeUnauthorized, "登录链接无效或已过期")
	}

	var user User
	if err := s.db.WithContext(ctx).First(&user, mt.UserID).Error; err != nil {
		return nil, newServiceError(ErrCodeUnauthorized, "账号不存在")
	}
	if user.Status != "" && user.Status != "active" {
		return nil, newServiceError(ErrCodeLocked, "账户已被禁用，请联系管理员")
	}
	s.db.WithContext(ctx).Model(&user).Update("last_login_at", now)
	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return s.ensureCreatorBootstrapTx(tx, &user)
	}); err != nil {
		return nil, newServiceError(ErrCodeInternal, "初始化创作者身份失败")
	}
	return s.issueTokens(ctx, &user)
}
