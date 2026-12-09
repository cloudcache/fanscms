package content

import (
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestListPublished_PublicVisibilityPredicate(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := db.AutoMigrate(&Content{}, &ContentVersion{}, &ContentCategory{}, &ContentTag{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	now := time.Now()
	future := now.Add(24 * time.Hour)
	past := now.Add(-24 * time.Hour)

	rows := []Content{
		{UUID: "a", TenantID: 1, Slug: "public", Title: "Public", Status: "published", Visibility: "public", Version: 1},
		{UUID: "b", TenantID: 1, Slug: "hidden", Title: "Hidden", Status: "published", Visibility: "hidden", Version: 1},
		{UUID: "c", TenantID: 1, Slug: "future", Title: "Future", Status: "published", Visibility: "public", ScheduledAt: &future, Version: 1},
		{UUID: "d", TenantID: 1, Slug: "expired", Title: "Expired", Status: "published", Visibility: "public", ExpiredAt: &past, Version: 1},
		{UUID: "e", TenantID: 1, Slug: "paid", Title: "Paid", Status: "published", Visibility: "subscribed", Version: 1},
	}
	for i := range rows {
		if err := db.Create(&rows[i]).Error; err != nil {
			t.Fatalf("create: %v", err)
		}
	}

	repo := NewContentRepository(db)
	list, total, err := repo.ListPublished(PublishedContentListParams{TenantID: 1, Page: 1, PerPage: 50})
	if err != nil {
		t.Fatalf("ListPublished: %v", err)
	}
	slugs := map[string]bool{}
	for _, c := range list {
		slugs[c.Slug] = true
	}
	if !slugs["public"] || !slugs["paid"] {
		t.Fatalf("expected public and paid in list, got %v", slugs)
	}
	for _, bad := range []string{"hidden", "future", "expired"} {
		if slugs[bad] {
			t.Fatalf("%s must not be listed (got %v)", bad, slugs)
		}
	}
	if total != 2 {
		t.Fatalf("total = %d, want 2", total)
	}
}
