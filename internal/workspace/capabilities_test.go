package workspace

import (
	"context"
	"testing"
)

func TestLoadWorkspaceCapabilityProfileParsesTargetMode(t *testing.T) {
	t.Parallel()

	db := openLifecycleTestDB(t)
	svc := NewService(db, nil)
	mustLifecycleExec(t, db, `INSERT INTO tenant_site_workspaces (id, tenant_id, mode, source_type, workspace_status, capabilities_json) VALUES (11, 11, 'imported_site', 'full_site_zip', 'active', '{"target_mode":"site_locked_workspace","site_locked_workspace":true}')`)

	profile, err := svc.LoadWorkspaceCapabilityProfile(context.Background(), 11)
	if err != nil {
		t.Fatalf("LoadWorkspaceCapabilityProfile: %v", err)
	}
	if profile == nil {
		t.Fatalf("expected profile")
	}
	if profile.TargetMode != "site_locked_workspace" {
		t.Fatalf("target_mode = %q", profile.TargetMode)
	}
	if profile.AllowsContentEditing() {
		t.Fatalf("site-locked workspace should deny platform content editing")
	}
}

func TestLoadWorkspaceCapabilityProfileDefaultsManagedThemeEditable(t *testing.T) {
	t.Parallel()

	db := openLifecycleTestDB(t)
	svc := NewService(db, nil)
	mustLifecycleExec(t, db, `INSERT INTO tenant_site_workspaces (id, tenant_id, mode, source_type, workspace_status) VALUES (12, 12, 'managed_theme', 'platform_theme', 'active')`)

	profile, err := svc.LoadWorkspaceCapabilityProfile(context.Background(), 12)
	if err != nil {
		t.Fatalf("LoadWorkspaceCapabilityProfile: %v", err)
	}
	if profile == nil {
		t.Fatalf("expected profile")
	}
	if profile.TargetMode != "managed_editable" {
		t.Fatalf("target_mode = %q", profile.TargetMode)
	}
	if !profile.AllowsContentEditing() {
		t.Fatalf("managed theme workspace should allow platform content editing")
	}
}
