package content

import (
	"context"
	"testing"

	"cms/internal/tenant/gormtenant"
	"cms/pkg/tenantctx"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// TestTenantIsolation_ContentService proves the gormtenant plugin + WithContext provide
// real cross-tenant isolation end-to-end through the production ContentService (not just
// the plugin in isolation): a request scoped to tenant 1 cannot read tenant 2's content.
func TestTenantIsolation_ContentService(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:content-iso?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.Use(gormtenant.New(gormtenant.ModeEnforce)); err != nil {
		t.Fatalf("use plugin: %v", err)
	}
	if err := db.AutoMigrate(&Content{}, &ContentVersion{}, &ContentCategory{}, &ContentTag{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	seed := func(uuid string, tenantID uint64, slug string) {
		c := &Content{
			UUID: uuid, TenantID: tenantID, Title: uuid, Slug: slug, AuthorID: 1,
			Type: "post", Status: "draft", RenderMode: "static", Language: "zh",
			Visibility: "public", Version: 1,
		}
		if err := db.Create(c).Error; err != nil {
			t.Fatalf("seed %s: %v", uuid, err)
		}
	}
	seed("t1-doc", 1, "a")
	seed("t2-doc", 2, "b")

	svc := NewContentService(db)
	ctx1 := tenantctx.With(context.Background(), 1)

	// Cross-tenant read is blocked.
	if _, err := svc.WithContext(ctx1).GetByUUID("t2-doc"); err == nil {
		t.Fatal("tenant 1 must NOT read tenant 2 content via GetByUUID")
	}
	// Own-tenant read works.
	got, err := svc.WithContext(ctx1).GetByUUID("t1-doc")
	if err != nil || got.UUID != "t1-doc" {
		t.Fatalf("tenant 1 should read its own content, got (%v, %v)", got, err)
	}
	// Backward-compat: without a tenant context the service is unscoped (v1 fail-open),
	// so existing non-context call sites keep working until they adopt WithContext.
	if _, err := svc.GetByUUID("t2-doc"); err != nil {
		t.Fatalf("bare service should remain unscoped for back-compat, got %v", err)
	}
}
