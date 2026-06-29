package build

import (
	"os"
	"path/filepath"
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

func TestAtomicSwapCleansExistingOldDir(t *testing.T) {
	root := t.TempDir()
	outputBase := filepath.Join(root, "public")
	buildRoot := filepath.Join(root, "build")
	newOutput := filepath.Join(buildRoot, "_output", "@admin")
	liveDir := filepath.Join(outputBase, "@admin")
	oldDir := liveDir + ".old"

	for _, dir := range []string{newOutput, liveDir, oldDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	if err := os.WriteFile(filepath.Join(newOutput, "index.html"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(liveDir, "index.html"), []byte("live"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldDir, "index.html"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	exec := &Executor{outputBase: outputBase}
	if err := exec.atomicSwap("admin", buildRoot); err != nil {
		t.Fatalf("atomicSwap: %v", err)
	}

	body, err := os.ReadFile(filepath.Join(liveDir, "index.html"))
	if err != nil {
		t.Fatalf("read live output: %v", err)
	}
	if string(body) != "new" {
		t.Fatalf("live output = %q, want new", body)
	}
	if _, err := os.Stat(oldDir); !os.IsNotExist(err) {
		t.Fatalf("old dir should be removed after swap, stat err=%v", err)
	}
}

func TestAtomicSwapAddsPublicVariantRootCompatibility(t *testing.T) {
	root := t.TempDir()
	outputBase := filepath.Join(root, "public")
	buildRoot := filepath.Join(root, "build")
	newOutput := filepath.Join(buildRoot, "_output", "@admin")
	liveDir := filepath.Join(outputBase, "@admin")

	for _, dir := range []string{
		filepath.Join(newOutput, "public", "posts", "hello"),
		filepath.Join(newOutput, "protected", "full", "posts", "premium"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	if err := os.WriteFile(filepath.Join(newOutput, "manifest.json"), []byte("manifest"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newOutput, "public", "index.html"), []byte("home"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newOutput, "public", "posts", "hello", "index.html"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newOutput, "protected", "full", "posts", "premium", "index.html"), []byte("premium"), 0o644); err != nil {
		t.Fatal(err)
	}

	exec := &Executor{outputBase: outputBase}
	if err := exec.atomicSwap("admin", buildRoot); err != nil {
		t.Fatalf("atomicSwap: %v", err)
	}

	for _, path := range []string{
		filepath.Join(liveDir, "public", "posts", "hello", "index.html"),
		filepath.Join(liveDir, "posts", "hello", "index.html"),
		filepath.Join(liveDir, "protected", "full", "posts", "premium", "index.html"),
		filepath.Join(liveDir, "manifest.json"),
	} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("expected published path %s: %v", path, err)
		}
	}
	if body, err := os.ReadFile(filepath.Join(liveDir, "manifest.json")); err != nil || string(body) != "manifest" {
		t.Fatalf("root manifest should remain intact, body=%q err=%v", body, err)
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
