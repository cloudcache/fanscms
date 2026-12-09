package tenantfs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstallThemeRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "theme.toml"), []byte("name='x'"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := NewManager(filepath.Join(root, "tenants"), filepath.Join(root, "themes"))
	if err := m.InstallTheme("alice", "../evil", src, false); err == nil {
		t.Fatal("expected traversal theme name to be rejected")
	}
	if got := m.ThemeDir("alice", "../evil"); got != "" {
		t.Fatalf("ThemeDir should reject traversal, got %q", got)
	}
	if got := m.PlatformThemeDir("../../etc"); got != "" {
		t.Fatalf("PlatformThemeDir should reject traversal, got %q", got)
	}
}
