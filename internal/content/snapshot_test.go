package content

import (
	"context"
	"testing"
)

func TestRollback_RestoresFullSnapshot(t *testing.T) {
	db := setupVersionDB(t)
	// taxonomy join tables used by Create/Update/rollback
	db.Exec(`CREATE TABLE content_categories (content_id INTEGER, category_id INTEGER)`)
	db.Exec(`CREATE TABLE content_tags (content_id INTEGER, tag_id INTEGER)`)
	svc := NewContentService(db)

	created, err := svc.Create(CreateContentRequest{
		Title:       "Original",
		Type:        "post",
		Visibility:  "public",
		CategoryIDs: []uint{1},
	}, 7, 1)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	loaded, err := svc.GetByUUID(created.UUID)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	excerpt := "changed excerpt"
	if err := svc.Update(loaded, UpdateContentRequest{
		Title:       "Changed",
		Excerpt:     &excerpt,
		Visibility:  "hidden",
		CategoryIDs: &[]uint{2},
	}, 7); err != nil {
		t.Fatalf("update: %v", err)
	}

	loaded, _ = svc.GetByUUID(created.UUID)
	if err := svc.RollbackVersion(loaded, 1, 7); err != nil {
		t.Fatalf("rollback: %v", err)
	}

	final, err := svc.GetByUUID(created.UUID)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if final.Title != "Original" {
		t.Fatalf("title = %q, want Original", final.Title)
	}
	if final.Visibility != "public" {
		t.Fatalf("visibility = %q, want public", final.Visibility)
	}
	if final.Excerpt != nil {
		t.Fatalf("excerpt = %v, want nil", *final.Excerpt)
	}
	svc.AttachTaxonomy(final)
	if len(final.CategoryIDs) != 1 || final.CategoryIDs[0] != 1 {
		t.Fatalf("categories = %v, want [1]", final.CategoryIDs)
	}
	_ = context.Background()
}
