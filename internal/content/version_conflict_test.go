package content

import (
	"context"
	"errors"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupVersionDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&Content{}, &ContentVersion{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

// A stale write must be rejected instead of silently overwriting a newer edit.
func TestUpdate_StaleVersionConflicts(t *testing.T) {
	db := setupVersionDB(t)
	c := Content{
		UUID:     "11111111-1111-1111-1111-111111111111",
		TenantID: 1,
		Title:    "original",
		Slug:     "post",
		Status:   "draft",
		Version:  1,
	}
	if err := db.Create(&c).Error; err != nil {
		t.Fatalf("create: %v", err)
	}

	// Two editors load the same version.
	var first, second Content
	db.First(&first, c.ID)
	db.First(&second, c.ID)

	svc := NewContentService(db)
	if err := svc.Update(&first, UpdateContentRequest{Title: "edit-a"}, 1); err != nil {
		t.Fatalf("first update should succeed: %v", err)
	}

	err := svc.Update(&second, UpdateContentRequest{Title: "edit-b"}, 2)
	if !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("stale update: want ErrVersionConflict, got %v", err)
	}

	var stored Content
	db.First(&stored, c.ID)
	if stored.Title != "edit-a" {
		t.Fatalf("title = %q, want edit-a (stale write must not win)", stored.Title)
	}
	if stored.Version != 2 {
		t.Fatalf("version = %d, want 2", stored.Version)
	}

	var count int64
	db.Model(&ContentVersion{}).Where("content_id = ?", c.ID).Count(&count)
	if count != 1 {
		t.Fatalf("content_versions = %d, want exactly 1 (no duplicate/conflict row)", count)
	}
}

// The version history row must be committed together with the content update.
func TestUpdate_CreatesVersionRow(t *testing.T) {
	db := setupVersionDB(t)
	c := Content{UUID: "22222222-2222-2222-2222-222222222222", TenantID: 1, Title: "t", Slug: "p", Status: "draft", Version: 1}
	db.Create(&c)

	svc := NewContentService(db)
	svc = svc.WithContext(context.Background())
	var loaded Content
	db.First(&loaded, c.ID)
	if err := svc.Update(&loaded, UpdateContentRequest{Title: "t2"}, 9); err != nil {
		t.Fatalf("update: %v", err)
	}
	var ver ContentVersion
	if err := db.Where("content_id = ? AND version = ?", c.ID, 2).First(&ver).Error; err != nil {
		t.Fatalf("version 2 row missing: %v", err)
	}
	if ver.Title != "t2" {
		t.Fatalf("version title = %q, want t2", ver.Title)
	}
}
