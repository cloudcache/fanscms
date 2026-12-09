package tenant

import (
	"context"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestCreateForCreatorInvokesWorkspaceBootstrapper(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	for _, ddl := range []string{
		`CREATE TABLE users (id INTEGER PRIMARY KEY, display_name TEXT, avatar_url TEXT);`,
		`CREATE TABLE tenants (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			uuid TEXT,
			creator_id INTEGER,
			slug TEXT,
			platform_subdomain TEXT,
			name TEXT,
			tagline TEXT,
			description TEXT,
			logo_url TEXT,
			favicon_url TEXT,
			cover_url TEXT,
			accent_color TEXT,
			plan TEXT,
			status TEXT,
			language TEXT,
			timezone TEXT,
			locale TEXT,
			per_page INTEGER,
			content_moderation TEXT,
			comment_moderation TEXT,
			suspend_reason TEXT,
			suspend_message TEXT,
			settings TEXT,
			created_at DATETIME,
			updated_at DATETIME,
			deleted_at DATETIME
		);`,
		`CREATE TABLE tenant_theme_config (
			tenant_id INTEGER PRIMARY KEY,
			theme_mode TEXT,
			theme_engine TEXT,
			theme_id INTEGER,
			theme_name TEXT,
			theme_params TEXT,
			custom_css TEXT,
			updated_at DATETIME
		);`,
	} {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatalf("create table failed: %v\nsql=%s", err, ddl)
		}
	}

	svc := NewService(db)
	called := false
	svc.SetWorkspaceBootstrapper(func(ctx context.Context, tx *gorm.DB, tenantID uint64, slug, themeMode, themeName string, themeID *uint64) error {
		called = true
		if tx == nil {
			t.Fatalf("expected workspace bootstrap transaction")
		}
		if tenantID == 0 {
			t.Fatalf("expected tenant id")
		}
		if slug != "alice" {
			t.Fatalf("slug = %q, want alice", slug)
		}
		if themeMode != "" {
			t.Fatalf("themeMode = %q, want empty legacy default", themeMode)
		}
		if themeName != "" {
			t.Fatalf("themeName = %q, want empty legacy default", themeName)
		}
		if themeID != nil {
			t.Fatalf("themeID = %v, want nil", *themeID)
		}
		return nil
	})

	tenant, err := svc.CreateForCreator(context.Background(), 11, "alice", "Alice")
	if err != nil {
		t.Fatalf("CreateForCreator: %v", err)
	}
	if tenant.ID == 0 {
		t.Fatalf("expected persisted tenant")
	}
	if !called {
		t.Fatalf("expected workspace bootstrapper to be invoked")
	}
}
