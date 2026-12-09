package content

import (
	"context"
	"strings"
	"testing"

	"cms/internal/media"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newComposeTestService(t *testing.T) (*ContentService, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&Content{}, &ContentVersion{}, &ContentCategory{}, &ContentTag{}, &ContentMedia{}, &media.Media{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return NewContentService(db), db
}

func seedComposeMedia(t *testing.T, db *gorm.DB, uuid string, mimeType string) {
	t.Helper()
	publicURL := "/api/v1/media/" + uuid + "/file"
	if err := db.Create(&media.Media{
		UUID:        uuid,
		TenantID:    1,
		UploaderID:  1,
		Filename:    uuid,
		StoragePath: uuid,
		PublicURL:   &publicURL,
		MimeType:    mimeType,
		FileSize:    123,
		AccessLevel: "public",
	}).Error; err != nil {
		t.Fatalf("seed media: %v", err)
	}
}

func TestComposeTextPostRejectsOverLimit(t *testing.T) {
	svc, _ := newComposeTestService(t)
	body := strings.Repeat("好", MaxTextPostRunes+1)
	if _, _, err := svc.Compose(context.Background(), ComposeContentRequest{
		Action: ContentKindTextPost,
		Body:   body,
	}, 1, 1); err == nil {
		t.Fatal("expected over-limit text post to fail")
	}
}

func TestComposeTextPostIgnoresMediaSyntaxForLimit(t *testing.T) {
	svc, _ := newComposeTestService(t)
	body := strings.Repeat("好", MaxTextPostRunes) +
		"\n\n![photo](https://example.com/" + strings.Repeat("very-long-path-", 40) + ".jpg)" +
		"\n{{< video src=\"https://example.com/" + strings.Repeat("video-path-", 40) + ".mp4\" title=\"demo\" >}}"
	if _, markdown, err := svc.Compose(context.Background(), ComposeContentRequest{
		Action: ContentKindTextPost,
		Body:   body,
	}, 1, 1); err != nil {
		t.Fatalf("expected media syntax not to count against text post limit: %v", err)
	} else if !strings.Contains(markdown, "![photo]") || !strings.Contains(markdown, "{{< video") {
		t.Fatalf("text post markdown should preserve media syntax: %q", markdown)
	}
}

func TestComposePhotoAndVideoBindMedia(t *testing.T) {
	svc, db := newComposeTestService(t)
	seedComposeMedia(t, db, "photo-1", "image/png")
	seedComposeMedia(t, db, "video-1", "video/mp4")

	photo, photoMarkdown, err := svc.Compose(context.Background(), ComposeContentRequest{
		Action:   ContentKindPhoto,
		Body:     "hello",
		MediaIDs: []string{"photo-1"},
	}, 1, 1)
	if err != nil {
		t.Fatalf("compose photo: %v", err)
	}
	if photo.ContentKind != ContentKindPhoto {
		t.Fatalf("photo content_kind = %q", photo.ContentKind)
	}
	if !strings.Contains(photoMarkdown, "![") {
		t.Fatalf("photo markdown should contain image markdown: %q", photoMarkdown)
	}
	photoMedia, err := svc.ListContentMedia(context.Background(), 1, photo.ID)
	if err != nil {
		t.Fatalf("list photo media: %v", err)
	}
	if len(photoMedia) != 1 || photoMedia[0].Role != "gallery" {
		t.Fatalf("photo media = %#v, want one gallery item", photoMedia)
	}

	video, videoMarkdown, err := svc.Compose(context.Background(), ComposeContentRequest{
		Action:   ContentKindVideo,
		MediaIDs: []string{"video-1"},
	}, 1, 1)
	if err != nil {
		t.Fatalf("compose video: %v", err)
	}
	if video.ContentKind != ContentKindVideo {
		t.Fatalf("video content_kind = %q", video.ContentKind)
	}
	if !strings.Contains(videoMarkdown, "{{< video") {
		t.Fatalf("video markdown should contain video shortcode: %q", videoMarkdown)
	}
	videoMedia, err := svc.ListContentMedia(context.Background(), 1, video.ID)
	if err != nil {
		t.Fatalf("list video media: %v", err)
	}
	if len(videoMedia) != 1 || videoMedia[0].Role != "video" {
		t.Fatalf("video media = %#v, want one video item", videoMedia)
	}
}

func TestListFiltersByContentKind(t *testing.T) {
	svc, _ := newComposeTestService(t)
	if _, err := svc.Create(CreateContentRequest{Title: "article", Type: "page", ContentKind: ContentKindArticle}, 1, 1); err != nil {
		t.Fatalf("create article: %v", err)
	}
	if _, err := svc.Create(CreateContentRequest{Title: "photo", Type: "post", ContentKind: ContentKindPhoto}, 1, 1); err != nil {
		t.Fatalf("create photo: %v", err)
	}
	items, total, err := svc.List(ContentListParams{TenantID: 1, ContentKind: ContentKindPhoto})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].ContentKind != ContentKindPhoto {
		t.Fatalf("list returned total=%d items=%#v, want one photo", total, items)
	}
}
