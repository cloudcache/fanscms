package tenant

import (
	"context"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newGitSvc(t *testing.T) *Service {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := db.AutoMigrate(&TenantGitConfig{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return NewService(db)
}

func TestGitConfig_DefaultWhenMissing(t *testing.T) {
	s := newGitSvc(t)
	cfg, err := s.GetGitConfig(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Branch != "main" || cfg.SyncEnabled || cfg.RepoURL != nil {
		t.Fatalf("unexpected default: %+v", cfg)
	}
}

func TestGitConfig_EnableRequiresRepoAndSecret(t *testing.T) {
	s := newGitSvc(t)
	ctx := context.Background()

	// enable without repo → error
	if err := s.SaveGitConfig(ctx, 1, "", "main", true); err == nil {
		t.Fatal("expected error enabling without repo")
	}
	// enable with repo but no secret → error
	if err := s.SaveGitConfig(ctx, 1, "https://github.com/x/y.git", "main", true); err == nil {
		t.Fatal("expected error enabling without secret")
	}
	// save disabled config is fine
	if err := s.SaveGitConfig(ctx, 1, "https://github.com/x/y.git", "dev", false); err != nil {
		t.Fatalf("save disabled: %v", err)
	}
	cfg, _ := s.GetGitConfig(ctx, 1)
	if cfg.RepoURL == nil || *cfg.RepoURL != "https://github.com/x/y.git" || cfg.Branch != "dev" || cfg.SyncEnabled {
		t.Fatalf("bad saved config: %+v", cfg)
	}

	// generate secret, then enabling should succeed
	secret, err := s.RotateGitWebhookSecret(ctx, 1)
	if err != nil || secret == "" {
		t.Fatalf("rotate: %v", err)
	}
	if err := s.SaveGitConfig(ctx, 1, "https://github.com/x/y.git", "main", true); err != nil {
		t.Fatalf("enable after secret: %v", err)
	}
	cfg, _ = s.GetGitConfig(ctx, 1)
	if !cfg.SyncEnabled {
		t.Fatal("sync should be enabled")
	}
	if cfg.WebhookSecret == nil || *cfg.WebhookSecret != secret {
		t.Fatal("secret not persisted")
	}
}

func TestGitConfig_RotateSecretChanges(t *testing.T) {
	s := newGitSvc(t)
	ctx := context.Background()
	s1, _ := s.RotateGitWebhookSecret(ctx, 2)
	s2, _ := s.RotateGitWebhookSecret(ctx, 2)
	if s1 == "" || s2 == "" || s1 == s2 {
		t.Fatalf("rotate should change secret: %q vs %q", s1, s2)
	}
}

func TestGitConfig_ClearRepo(t *testing.T) {
	s := newGitSvc(t)
	ctx := context.Background()
	_ = s.SaveGitConfig(ctx, 3, "https://github.com/x/y.git", "main", false)
	_ = s.SaveGitConfig(ctx, 3, "", "main", false) // clear
	cfg, _ := s.GetGitConfig(ctx, 3)
	if cfg.RepoURL != nil {
		t.Fatalf("repo should be cleared, got %v", *cfg.RepoURL)
	}
}
