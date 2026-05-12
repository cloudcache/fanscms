package build

import (
	"time"

	"cms/internal/render"
	"cms/pkg/mq"
	"errors"
	"fmt"
	"testing"

	gittransport "github.com/go-git/go-git/v5/plumbing/transport"
)

func TestShouldBypassCheckout(t *testing.T) {
	tests := []struct {
		name string
		msg  mq.BuildMessage
		err  error
		want bool
	}{
		{
			name: "local empty repo no commit should bypass",
			msg: mq.BuildMessage{
				GitMode:    "local",
				CommitHash: "",
			},
			err:  fmt.Errorf("clone failed: %w", gittransport.ErrEmptyRemoteRepository),
			want: true,
		},
		{
			name: "local with commit should not bypass",
			msg: mq.BuildMessage{
				GitMode:    "local",
				CommitHash: "abc123",
			},
			err:  fmt.Errorf("clone failed: %w", gittransport.ErrEmptyRemoteRepository),
			want: false,
		},
		{
			name: "remote mode should not bypass",
			msg: mq.BuildMessage{
				GitMode:    "remote",
				CommitHash: "",
			},
			err:  fmt.Errorf("clone failed: %w", gittransport.ErrEmptyRemoteRepository),
			want: false,
		},
		{
			name: "other error should not bypass",
			msg: mq.BuildMessage{
				GitMode:    "local",
				CommitHash: "",
			},
			err:  errors.New("permission denied"),
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shouldBypassCheckout(tt.msg, tt.err)
			if got != tt.want {
				t.Fatalf("shouldBypassCheckout() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMQPayloadToPreFetchedPreservesSourceStructure(t *testing.T) {
	t.Parallel()

	now := time.Now()
	pf := mqPayloadToPreFetched(&mq.BuildPayload{
		Contents: []mq.ContentPayload{
			{
				ID:            12,
				Title:         "Hello",
				Slug:          "hello",
				Type:          "post",
				Status:        "published",
				Language:      "en",
				Layout:        "landing",
				MetaJSON:      `{"hero":"wide"}`,
				SourcePath:    "content/posts/hello.md",
				LogicalPath:   "posts/hello.md",
				BundleKind:    "regular",
				SectionPath:   "posts",
				SourceFormat:  "markdown",
				UpdatedAt:     now,
				PublishedAt:   &now,
				BlockFilePath: "blocks/hello.md",
			},
		},
	})

	if pf == nil || len(pf.Contents) != 1 {
		t.Fatalf("expected one prefetched content record, got %#v", pf)
	}
	got := pf.Contents[0]
	want := render.ContentRecord{
		ID:           12,
		Title:        "Hello",
		Slug:         "hello",
		Type:         "post",
		Status:       "published",
		Language:     "en",
		Layout:       "landing",
		MetaJSON:     `{"hero":"wide"}`,
		SourcePath:   "content/posts/hello.md",
		LogicalPath:  "posts/hello.md",
		BundleKind:   "regular",
		SectionPath:  "posts",
		SourceFormat: "markdown",
	}
	if got.ID != want.ID || got.Title != want.Title || got.Slug != want.Slug || got.Type != want.Type ||
		got.Status != want.Status || got.Language != want.Language || got.Layout != want.Layout ||
		got.MetaJSON != want.MetaJSON || got.SourcePath != want.SourcePath || got.LogicalPath != want.LogicalPath ||
		got.BundleKind != want.BundleKind || got.SectionPath != want.SectionPath || got.SourceFormat != want.SourceFormat {
		t.Fatalf("prefetched content mismatch:\n got: %#v\nwant: %#v", got, want)
	}
}
