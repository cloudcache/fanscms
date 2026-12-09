package content

import (
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newSlugTestSvc(t *testing.T, dsn string) (*ContentService, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&Content{}, &ContentVersion{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return NewContentService(db), db
}

func mkContent(uuid, slug string, published bool) *Content {
	c := &Content{
		UUID: uuid, TenantID: 1, Title: "", Slug: slug, AuthorID: 1,
		Type: "post", Status: "draft", RenderMode: "static", Language: "zh",
		Visibility: "public", Version: 1,
	}
	if published {
		now := time.Now()
		c.Status = "published"
		c.PublishedAt = &now
	}
	return c
}

// Published content must NOT have its slug auto-mutated when a title is set later —
// the live URL is already in use (guard added in Update).
func TestUpdate_PublishedSlugNotAutoMutated(t *testing.T) {
	svc, db := newSlugTestSvc(t, "file:slug-pub?mode=memory&cache=shared")
	c := mkContent("p1", "untitled-1", true)
	if err := db.Create(c).Error; err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := svc.Update(c, UpdateContentRequest{Title: "Hello World"}, 1); err != nil {
		t.Fatalf("update: %v", err)
	}
	var got Content
	db.First(&got, c.ID)
	if got.Slug != "untitled-1" {
		t.Fatalf("published slug must stay 'untitled-1', got %q", got.Slug)
	}
	if got.Title != "Hello World" {
		t.Fatalf("title should still update, got %q", got.Title)
	}
}

// An unpublished (draft) untitled content DOES auto-upgrade its slug from the title.
func TestUpdate_DraftSlugAutoUpgrades(t *testing.T) {
	svc, db := newSlugTestSvc(t, "file:slug-draft?mode=memory&cache=shared")
	c := mkContent("d1", "untitled-2", false)
	if err := db.Create(c).Error; err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := svc.Update(c, UpdateContentRequest{Title: "Hello World"}, 1); err != nil {
		t.Fatalf("update: %v", err)
	}
	var got Content
	db.First(&got, c.ID)
	if got.Slug == "untitled-2" {
		t.Fatalf("draft slug should auto-upgrade from title, still %q", got.Slug)
	}
}
