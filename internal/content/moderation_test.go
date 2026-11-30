package content

import (
	"errors"
	"testing"
)

func TestUpdateStatus_NonAdminCannotPublishReviewHiddenArchived(t *testing.T) {
	for _, from := range []string{"review", "hidden", "archived"} {
		t.Run(from, func(t *testing.T) {
			db := setupVersionDB(t)
			c := Content{UUID: "33333333-3333-3333-3333-333333333333", TenantID: 1, Title: "t", Slug: "s-" + from, Status: from, Version: 1}
			if err := db.Create(&c).Error; err != nil {
				t.Fatalf("create: %v", err)
			}
			var loaded Content
			db.First(&loaded, c.ID)
			svc := NewContentService(db)
			err := svc.UpdateStatus(&loaded, UpdateStatusRequest{Status: "published"}, false)
			if !errors.Is(err, ErrPublishRequiresApproval) {
				t.Fatalf("non-admin %s->published: want ErrPublishRequiresApproval, got %v", from, err)
			}
		})
	}
}

func TestUpdateStatus_AdminCanPublishReview(t *testing.T) {
	db := setupVersionDB(t)
	c := Content{UUID: "44444444-4444-4444-4444-444444444444", TenantID: 1, Title: "t", Slug: "reviewed", Status: "review", Version: 1}
	db.Create(&c)
	var loaded Content
	db.First(&loaded, c.ID)
	svc := NewContentService(db)
	if err := svc.UpdateStatus(&loaded, UpdateStatusRequest{Status: "published"}, true); err != nil {
		t.Fatalf("admin review->published: %v", err)
	}
	var stored Content
	db.First(&stored, c.ID)
	if stored.Status != "published" {
		t.Fatalf("status = %q, want published", stored.Status)
	}
}
