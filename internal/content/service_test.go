package content

import (
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestCreateSkipsSoftDeletedSlugReservations(t *testing.T) {
	t.Parallel()

	db, err := gorm.Open(sqlite.Open("file:content-slug-create?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&Content{}, &ContentVersion{}, &ContentCategory{}, &ContentTag{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	active := &Content{
		UUID:       "uuid-active",
		TenantID:   1,
		Title:      "active",
		Slug:       "untitled",
		AuthorID:   1,
		Type:       "post",
		Status:     "draft",
		RenderMode: "static",
		Language:   "zh",
		Visibility: "public",
		Version:    1,
	}
	if err := db.Create(active).Error; err != nil {
		t.Fatalf("create active: %v", err)
	}

	deleted := &Content{
		UUID:       "uuid-deleted",
		TenantID:   1,
		Title:      "deleted",
		Slug:       "untitled-1",
		AuthorID:   1,
		Type:       "post",
		Status:     "draft",
		RenderMode: "static",
		Language:   "zh",
		Visibility: "public",
		Version:    1,
	}
	if err := db.Create(deleted).Error; err != nil {
		t.Fatalf("create deleted seed: %v", err)
	}
	if err := db.Delete(&Content{}, deleted.ID).Error; err != nil {
		t.Fatalf("soft delete seed: %v", err)
	}

	svc := NewContentService(db)
	created, err := svc.Create(CreateContentRequest{
		Title: "!!!",
		Type:  "post",
	}, 1, 1)
	if err != nil {
		t.Fatalf("create content: %v", err)
	}
	if created.Slug != "untitled-2" {
		t.Fatalf("slug = %q, want untitled-2", created.Slug)
	}
}

func TestCreatePreservesChineseTitleInSlug(t *testing.T) {
	t.Parallel()

	db, err := gorm.Open(sqlite.Open("file:content-slug-zh?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&Content{}, &ContentVersion{}, &ContentCategory{}, &ContentTag{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	svc := NewContentService(db)
	created, err := svc.Create(CreateContentRequest{
		Title: "测试文章",
		Type:  "post",
	}, 1, 1)
	if err != nil {
		t.Fatalf("create content: %v", err)
	}
	if created.Title != "测试文章" {
		t.Fatalf("title = %q", created.Title)
	}
	if created.Slug != "测试文章" {
		t.Fatalf("slug = %q, want 测试文章", created.Slug)
	}
}
