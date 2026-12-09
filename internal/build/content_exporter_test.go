package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cms/internal/render"
)

func TestExportContentPrefersLogicalPathAndBundleKind(t *testing.T) {
	t.Parallel()

	wd := t.TempDir()
	contentBase := t.TempDir()
	blockPath := filepath.Join(contentBase, "blocks", "post.md")
	if err := os.MkdirAll(filepath.Dir(blockPath), 0o755); err != nil {
		t.Fatalf("mkdir block dir: %v", err)
	}
	if err := os.WriteFile(blockPath, []byte("hello world"), 0o644); err != nil {
		t.Fatalf("write block: %v", err)
	}

	record := render.ContentRecord{
		ID:            42,
		Title:         "Hello",
		Slug:          "hello",
		Type:          "post",
		Status:        "published",
		Language:      "en",
		BlockFilePath: filepath.Join("blocks", "post.md"),
		LogicalPath:   "posts/hello.md",
		BundleKind:    "regular",
		SectionPath:   "posts",
	}

	if err := exportContent(wd, contentBase, record); err != nil {
		t.Fatalf("exportContent: %v", err)
	}

	target := filepath.Join(wd, "content", "posts", "hello.md")
	body, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read exported file: %v", err)
	}
	text := string(body)
	if !strings.Contains(text, "title: Hello") || !strings.Contains(text, "hello world") {
		t.Fatalf("unexpected exported markdown:\n%s", text)
	}
	if strings.Contains(text, "slug: hello") {
		t.Fatalf("unexpected exported markdown:\n%s", text)
	}
	if !strings.Contains(text, "aliases:") || !strings.Contains(text, "- /hello/") {
		t.Fatalf("sectioned post should keep legacy root alias:\n%s", text)
	}
}

func TestExportContentOmitsFrontMatterSlugWhenLogicalPathDiffers(t *testing.T) {
	t.Parallel()

	wd := t.TempDir()
	contentBase := t.TempDir()
	blockPath := filepath.Join(contentBase, "blocks", "paid.md")
	if err := os.MkdirAll(filepath.Dir(blockPath), 0o755); err != nil {
		t.Fatalf("mkdir block dir: %v", err)
	}
	if err := os.WriteFile(blockPath, []byte("paid body"), 0o644); err != nil {
		t.Fatalf("write block: %v", err)
	}

	record := render.ContentRecord{
		ID:            129,
		Title:         "Paid status",
		Slug:          "untitled-2",
		Type:          "post",
		Status:        "published",
		Language:      "zh",
		BlockFilePath: filepath.Join("blocks", "paid.md"),
		LogicalPath:   "status/untitled-13/index.md",
		BundleKind:    "leaf",
		SectionPath:   "status",
	}

	if err := exportContent(wd, contentBase, record); err != nil {
		t.Fatalf("exportContent: %v", err)
	}

	target := filepath.Join(wd, "content", "status", "untitled-13", "index.md")
	body, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read exported file: %v", err)
	}
	text := string(body)
	if strings.Contains(text, "slug: untitled-2") {
		t.Fatalf("logical-path export should not retain legacy slug override:\n%s", text)
	}
	if strings.Contains(text, "aliases:") {
		t.Fatalf("mismatched logical-path export should not get legacy root alias:\n%s", text)
	}
}

func TestExportContentWritesRequiredPlanIDsFrontMatter(t *testing.T) {
	t.Parallel()

	wd := t.TempDir()
	contentBase := t.TempDir()
	blockPath := filepath.Join(contentBase, "blocks", "members.md")
	if err := os.MkdirAll(filepath.Dir(blockPath), 0o755); err != nil {
		t.Fatalf("mkdir block dir: %v", err)
	}
	if err := os.WriteFile(blockPath, []byte("members only"), 0o644); err != nil {
		t.Fatalf("write block: %v", err)
	}

	record := render.ContentRecord{
		ID:                99,
		Title:             "Members",
		Slug:              "members",
		Type:              "post",
		Status:            "published",
		Visibility:        "subscription_required",
		RequiredPlanSlugs: []string{"starter", "pro-monthly"},
		Language:          "zh",
		BlockFilePath:     filepath.Join("blocks", "members.md"),
		LogicalPath:       "posts/members/index.md",
		BundleKind:        "leaf",
		SectionPath:       "posts",
	}

	if err := exportContent(wd, contentBase, record); err != nil {
		t.Fatalf("exportContent: %v", err)
	}

	target := filepath.Join(wd, "content", "posts", "members", "index.md")
	body, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read exported file: %v", err)
	}
	text := string(body)
	if !strings.Contains(text, "plan_ids:") || !strings.Contains(text, "- starter") || !strings.Contains(text, "- pro-monthly") {
		t.Fatalf("expected plan_ids front matter, got:\n%s", text)
	}
}

func TestExportContentNormalizesWrappedMarkdownTableHeader(t *testing.T) {
	t.Parallel()

	wd := t.TempDir()
	contentBase := t.TempDir()
	blockPath := filepath.Join(contentBase, "blocks", "table.md")
	if err := os.MkdirAll(filepath.Dir(blockPath), 0o755); err != nil {
		t.Fatalf("mkdir block dir: %v", err)
	}
	body := "**| 列 1 | 列 2 |**\n| --- | --- |\n| 内容 1 | 内容 2 |"
	if err := os.WriteFile(blockPath, []byte(body), 0o644); err != nil {
		t.Fatalf("write block: %v", err)
	}

	record := render.ContentRecord{
		ID:            77,
		Title:         "Table",
		Slug:          "table",
		Type:          "post",
		Status:        "published",
		Language:      "zh",
		BlockFilePath: filepath.Join("blocks", "table.md"),
		LogicalPath:   "posts/table/index.md",
		BundleKind:    "leaf",
		SectionPath:   "posts",
	}

	if err := exportContent(wd, contentBase, record); err != nil {
		t.Fatalf("exportContent: %v", err)
	}

	target := filepath.Join(wd, "content", "posts", "table", "index.md")
	exported, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read exported file: %v", err)
	}
	text := string(exported)
	if strings.Contains(text, "**| 列 1 | 列 2 |**") {
		t.Fatalf("expected malformed wrapped table line to be normalized:\n%s", text)
	}
	if !strings.Contains(text, "| 列 1 | 列 2 |") {
		t.Fatalf("expected normalized table header to remain:\n%s", text)
	}
}

func TestExportContentWritesAuthorCompatibilityFields(t *testing.T) {
	t.Parallel()

	wd := t.TempDir()
	record := render.ContentRecord{
		ID:           88,
		Title:        "Author",
		Slug:         "author-post",
		Type:         "post",
		Status:       "published",
		AuthorName:   "Alice",
		AuthorAvatar: "/avatars/alice.png",
	}

	if err := ExportSingleContentWithBody(wd, record, "body"); err != nil {
		t.Fatalf("ExportSingleContentWithBody: %v", err)
	}

	target := filepath.Join(wd, "content", "posts", "author-post", "index.md")
	body, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read exported file: %v", err)
	}
	text := string(body)
	for _, want := range []string{
		"author: Alice",
		"author_name: Alice",
		"author_avatar: /avatars/alice.png",
		"authors:",
		"name: Alice",
		"avatar: /avatars/alice.png",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("exported author front matter missing %q:\n%s", want, text)
		}
	}
}

func TestExportToHugoSkipsDuplicatingBaseContentDuringImportExecute(t *testing.T) {
	t.Parallel()

	wd := t.TempDir()
	contentBase := t.TempDir()
	baseContentDir := t.TempDir()
	blockPath := filepath.Join(contentBase, "blocks", "post.md")
	if err := os.MkdirAll(filepath.Dir(blockPath), 0o755); err != nil {
		t.Fatalf("mkdir block dir: %v", err)
	}
	if err := os.WriteFile(blockPath, []byte("hello world"), 0o644); err != nil {
		t.Fatalf("write block: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(baseContentDir, "posts"), 0o755); err != nil {
		t.Fatalf("mkdir base content dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(baseContentDir, "posts", "hello.md"), []byte("---\ntitle: Hello\n---\nbase\n"), 0o644); err != nil {
		t.Fatalf("write base content: %v", err)
	}

	revisionID := uint64(88)
	record := render.ContentRecord{
		ID:                  42,
		Title:               "Hello",
		Slug:                "hello",
		Type:                "post",
		Status:              "published",
		Language:            "en",
		BlockFilePath:       filepath.Join("blocks", "post.md"),
		LogicalPath:         "posts/hello.md",
		BundleKind:          "regular",
		SectionPath:         "posts",
		WorkspaceRevisionID: &revisionID,
	}

	if err := ExportToHugo(ExportOptions{
		WorkDir:                    wd,
		ContentBase:                contentBase,
		Contents:                   []render.ContentRecord{record},
		BuildReason:                "import_execute",
		CurrentWorkspaceRevisionID: &revisionID,
		BaseContentDir:             baseContentDir,
	}); err != nil {
		t.Fatalf("ExportToHugo: %v", err)
	}

	target := filepath.Join(wd, "content", "posts", "hello.md")
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("expected overlay export to skip duplicate base content, stat err=%v", err)
	}
}

func TestExportToHugoSkipsConfigAndHomeDuringImportExecuteWhenBaseExists(t *testing.T) {
	t.Parallel()

	wd := t.TempDir()
	baseContentDir := t.TempDir()
	baseConfigDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(baseConfigDir, "hugo.yaml"), []byte("baseURL: https://example.com/\n"), 0o644); err != nil {
		t.Fatalf("write base config: %v", err)
	}
	if err := os.WriteFile(filepath.Join(baseContentDir, "_index.md"), []byte("---\ntitle: Base Home\n---\n"), 0o644); err != nil {
		t.Fatalf("write base home: %v", err)
	}

	if err := ExportToHugo(ExportOptions{
		WorkDir:        wd,
		BuildReason:    "import_execute",
		BaseContentDir: baseContentDir,
		BaseConfigDir:  baseConfigDir,
	}); err != nil {
		t.Fatalf("ExportToHugo: %v", err)
	}

	if _, err := os.Stat(filepath.Join(wd, "config.yaml")); !os.IsNotExist(err) {
		t.Fatalf("expected generated config to be skipped when base config exists, stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(wd, "content", "_index.md")); !os.IsNotExist(err) {
		t.Fatalf("expected synthetic home to be skipped when base home exists, stat err=%v", err)
	}
}

func TestExportToHugoSkipsConfigSynthesisWhenBaseRootConfigExists(t *testing.T) {
	t.Parallel()

	wd := t.TempDir()
	baseRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(baseRoot, "config.toml"), []byte("baseURL = \"https://imported.example.com/\"\n"), 0o644); err != nil {
		t.Fatalf("write root config: %v", err)
	}

	if err := ExportToHugo(ExportOptions{
		WorkDir:        wd,
		BuildReason:    "import_execute",
		BaseSourceDir:  baseRoot,
		BaseContentDir: filepath.Join(baseRoot, "content"),
		BaseConfigDir:  filepath.Join(baseRoot, "config"),
	}); err != nil {
		t.Fatalf("ExportToHugo: %v", err)
	}

	if _, err := os.Stat(filepath.Join(wd, "config.yaml")); !os.IsNotExist(err) {
		t.Fatalf("expected generated root config to be skipped when base root config exists, stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(wd, "config", "_default", "hugo.yaml")); !os.IsNotExist(err) {
		t.Fatalf("expected config/_default synthesis to be skipped when base root config exists, stat err=%v", err)
	}
}
