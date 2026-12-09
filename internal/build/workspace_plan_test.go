package build

import (
	"os"
	"path/filepath"
	"testing"

	"cms/pkg/tenantfs"
)

func TestResolveWorkspacePlanUsesRevisionMaterializedDir(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	workDir := filepath.Join(root, "work")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatalf("mkdir workdir: %v", err)
	}

	manager := tenantfs.NewManager(filepath.Join(root, "tenants"), filepath.Join(root, "themes"))
	revisionID := uint64(7)
	framework := NewBuildFramework(FrameworkConfig{TenantFS: manager})

	plan, err := framework.resolveWorkspacePlan(FrameworkBuildRequest{
		WorkDir:             workDir,
		TenantID:            2,
		TenantSlug:          "alice",
		WorkspaceRevisionID: &revisionID,
		BuildInputMode:      BuildInputModeOverlay,
	})
	if err != nil {
		t.Fatalf("resolveWorkspacePlan: %v", err)
	}

	wantMaterialized := manager.WorkspaceMaterializedDir("alice", revisionID)
	if plan.MaterializedDir != wantMaterialized {
		t.Fatalf("materialized dir = %q, want %q", plan.MaterializedDir, wantMaterialized)
	}
	if plan.ManifestDir != manager.WorkspaceManifestDir("alice", revisionID) {
		t.Fatalf("manifest dir = %q, want %q", plan.ManifestDir, manager.WorkspaceManifestDir("alice", revisionID))
	}
	if !plan.UsesRevisionRoot {
		t.Fatalf("expected UsesRevisionRoot=true")
	}
	if _, err := os.Stat(plan.MaterializedDir); err != nil {
		t.Fatalf("materialized dir missing: %v", err)
	}
	if _, err := os.Stat(plan.SourceDir); err != nil {
		t.Fatalf("source dir missing: %v", err)
	}
	if _, err := os.Stat(plan.OverlaySourceDir); err != nil {
		t.Fatalf("overlay source dir missing: %v", err)
	}
	if _, err := os.Stat(plan.RuntimeSourceDir); err != nil {
		t.Fatalf("runtime source dir missing: %v", err)
	}
	if _, err := os.Stat(plan.HugoOutputDir); err != nil {
		t.Fatalf("hugo output dir missing: %v", err)
	}
	if _, err := os.Stat(plan.FinalOutputDir); err != nil {
		t.Fatalf("final output dir missing: %v", err)
	}
}

func TestResolveWorkspacePlanPreservesRevisionSourceTree(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	workDir := filepath.Join(root, "work")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatalf("mkdir workdir: %v", err)
	}

	manager := tenantfs.NewManager(filepath.Join(root, "tenants"), filepath.Join(root, "themes"))
	revisionID := uint64(8)
	sourceFile := filepath.Join(
		manager.WorkspaceSourceDir("alice", revisionID),
		"overlay",
		"layouts",
		"custom.html",
	)
	if err := os.MkdirAll(filepath.Dir(sourceFile), 0o755); err != nil {
		t.Fatalf("mkdir source file dir: %v", err)
	}
	if err := os.WriteFile(sourceFile, []byte("persist-me"), 0o644); err != nil {
		t.Fatalf("write source file: %v", err)
	}

	framework := NewBuildFramework(FrameworkConfig{TenantFS: manager})
	plan, err := framework.resolveWorkspacePlan(FrameworkBuildRequest{
		WorkDir:             workDir,
		TenantID:            2,
		TenantSlug:          "alice",
		WorkspaceRevisionID: &revisionID,
		BuildInputMode:      BuildInputModeOverlay,
	})
	if err != nil {
		t.Fatalf("resolveWorkspacePlan: %v", err)
	}

	body, err := os.ReadFile(filepath.Join(plan.OverlaySourceDir, "layouts", "custom.html"))
	if err != nil {
		t.Fatalf("read preserved source file: %v", err)
	}
	if string(body) != "persist-me" {
		t.Fatalf("source file body = %q, want persist-me", string(body))
	}
}

func TestResolveWorkspacePlanCarriesWorkspaceContext(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	workDir := filepath.Join(root, "work")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatalf("mkdir workdir: %v", err)
	}

	framework := NewBuildFramework(FrameworkConfig{})
	plan, err := framework.resolveWorkspacePlan(FrameworkBuildRequest{
		WorkDir:             workDir,
		TenantID:            2,
		TenantSlug:          "alice",
		WorkspaceRevisionID: nil,
		BuildInputMode:      BuildInputModeOverlay,
		WorkspaceMode:       "imported_site",
		WorkspaceSourceType: "full_site_zip",
	})
	if err != nil {
		t.Fatalf("resolveWorkspacePlan: %v", err)
	}
	if plan.WorkspaceMode != "imported_site" {
		t.Fatalf("workspace mode = %q, want imported_site", plan.WorkspaceMode)
	}
	if plan.WorkspaceSourceType != "full_site_zip" {
		t.Fatalf("workspace source type = %q, want full_site_zip", plan.WorkspaceSourceType)
	}
}
