package block

import (
	"path/filepath"
	"testing"
)

func TestReadMarkdownFileRejectsTraversal(t *testing.T) {
	base := t.TempDir()
	if _, err := ReadMarkdownFile(base, filepath.Join("..", "secret.md")); err == nil {
		t.Fatal("expected traversal path to be rejected")
	}
}
