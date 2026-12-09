package router

import (
	"path/filepath"
	"testing"
)

func TestTenantAbsPathRejectsTraversal(t *testing.T) {
	r := &Router{cfg: Config{PublicRoot: t.TempDir()}}
	if _, ok := r.tenantAbsPath("alice", "../evil"); ok {
		t.Fatal("relative escape should be rejected")
	}
	if _, ok := r.tenantAbsPath("alice", filepath.Join("..", "..", "etc", "passwd")); ok {
		t.Fatal("dot-dot escape should be rejected")
	}
	if _, ok := r.tenantAbsPath("alice", "posts/hello/index.html"); !ok {
		t.Fatal("normal path should be allowed")
	}
}
