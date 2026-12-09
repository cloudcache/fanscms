package tenant

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"gorm.io/gorm"
)

// Git-sync configuration lives in tenant_git_config (1:1 with tenants, split out
// of tenants in migration 022). These are the first service methods to read/write
// it — see docs/reviews/11-... §Git binding.

// GetGitConfig returns the tenant's git config, or a zero-value default (branch
// "main") if no row exists yet.
func (s *Service) GetGitConfig(ctx context.Context, tenantID uint64) (*TenantGitConfig, error) {
	var cfg TenantGitConfig
	err := s.db.WithContext(ctx).Where("tenant_id = ?", tenantID).First(&cfg).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &TenantGitConfig{TenantID: tenantID, Branch: "main"}, nil
	}
	if err != nil {
		return nil, err
	}
	return &cfg, nil
}

// SaveGitConfig upserts repo_url / branch / sync_enabled. Enabling sync requires a
// repo URL and an existing webhook secret (generated via RotateGitWebhookSecret),
// so a push endpoint is never left unauthenticated.
func (s *Service) SaveGitConfig(ctx context.Context, tenantID uint64, repoURL, branch string, syncEnabled bool) error {
	var cfg TenantGitConfig
	err := s.db.WithContext(ctx).Where("tenant_id = ?", tenantID).First(&cfg).Error
	isNew := errors.Is(err, gorm.ErrRecordNotFound)
	if err != nil && !isNew {
		return err
	}
	if syncEnabled {
		if repoURL == "" {
			return errors.New("启用同步前必须填写仓库地址")
		}
		if cfg.WebhookSecret == nil || *cfg.WebhookSecret == "" {
			return errors.New("启用同步前必须先生成 Webhook 密钥")
		}
	}
	if branch == "" {
		branch = "main"
	}
	var repoPtr *string
	if repoURL != "" {
		repoPtr = &repoURL
	}

	if isNew {
		return s.db.WithContext(ctx).Create(&TenantGitConfig{
			TenantID:    tenantID,
			RepoURL:     repoPtr,
			Branch:      branch,
			SyncEnabled: syncEnabled,
		}).Error
	}
	return s.db.WithContext(ctx).Model(&TenantGitConfig{}).
		Where("tenant_id = ?", tenantID).
		Updates(map[string]interface{}{
			"repo_url":     repoPtr, // nil → NULL
			"branch":       branch,
			"sync_enabled": syncEnabled,
		}).Error
}

// RotateGitWebhookSecret generates a new webhook secret, stores it, and returns
// the raw value once (it is never returned again).
func (s *Service) RotateGitWebhookSecret(ctx context.Context, tenantID uint64) (string, error) {
	secret, err := genGitSecret()
	if err != nil {
		return "", err
	}
	var cfg TenantGitConfig
	err = s.db.WithContext(ctx).Where("tenant_id = ?", tenantID).First(&cfg).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if e := s.db.WithContext(ctx).Create(&TenantGitConfig{
			TenantID: tenantID, Branch: "main", WebhookSecret: &secret,
		}).Error; e != nil {
			return "", e
		}
		return secret, nil
	}
	if err != nil {
		return "", err
	}
	if e := s.db.WithContext(ctx).Model(&TenantGitConfig{}).
		Where("tenant_id = ?", tenantID).
		Update("webhook_secret", secret).Error; e != nil {
		return "", e
	}
	return secret, nil
}

// MarkGitSynced records a successful sync (called by the build pipeline).
func (s *Service) MarkGitSynced(ctx context.Context, tenantID uint64, commit string) error {
	now := time.Now()
	return s.db.WithContext(ctx).Model(&TenantGitConfig{}).
		Where("tenant_id = ?", tenantID).
		Updates(map[string]interface{}{"last_synced_at": now, "last_commit": commit}).Error
}

func genGitSecret() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "whsec_" + hex.EncodeToString(b), nil
}
