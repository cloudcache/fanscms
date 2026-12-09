package workspace

import (
	"context"
	"encoding/json"
	"strings"
)

type CapabilityProfile struct {
	WorkspaceID         uint64  `json:"workspace_id"`
	TenantID            uint64  `json:"tenant_id"`
	Mode                string  `json:"mode"`
	SourceType          string  `json:"source_type"`
	WorkspaceStatus     string  `json:"workspace_status"`
	TargetMode          string  `json:"target_mode"`
	ManagedEditable     bool    `json:"managed_editable"`
	CompatibleWorkspace bool    `json:"compatible_workspace"`
	SiteLockedWorkspace bool    `json:"site_locked_workspace"`
	ImportArtifactID    *uint64 `json:"import_artifact_id,omitempty"`
	CapabilitiesJSON    *string `json:"capabilities_json,omitempty"`
}

func (p *CapabilityProfile) AllowsContentEditing() bool {
	if p == nil {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(p.WorkspaceStatus), WorkspaceStatusLocked) {
		return false
	}
	if p.SiteLockedWorkspace || strings.EqualFold(strings.TrimSpace(p.TargetMode), "site_locked_workspace") {
		return false
	}
	return true
}

func (p *CapabilityProfile) AllowsPlatformContentEditing() bool {
	return p.AllowsContentEditing()
}

func (s *Service) LoadWorkspaceCapabilityProfile(ctx context.Context, tenantID uint64) (*CapabilityProfile, error) {
	if s == nil || s.db == nil || tenantID == 0 {
		return nil, nil
	}
	var profile CapabilityProfile
	err := s.db.WithContext(ctx).
		Table("tenant_site_workspaces").
		Select("id AS workspace_id", "tenant_id", "mode", "source_type", "workspace_status", "import_artifact_id", "capabilities_json").
		Where("tenant_id = ?", tenantID).
		Limit(1).
		Scan(&profile).Error
	if err != nil {
		if isMissingWorkspaceTableErr(err) {
			return nil, nil
		}
		return nil, err
	}
	if profile.WorkspaceID == 0 {
		return nil, nil
	}
	applyCapabilityDefaults(&profile)
	return &profile, nil
}

func applyCapabilityDefaults(profile *CapabilityProfile) {
	if profile == nil {
		return
	}
	if profile.CapabilitiesJSON != nil && strings.TrimSpace(*profile.CapabilitiesJSON) != "" {
		var doc map[string]interface{}
		if err := json.Unmarshal([]byte(*profile.CapabilitiesJSON), &doc); err == nil {
			profile.TargetMode = firstCapabilityString(
				profile.TargetMode,
				interfaceString(doc["target_mode"]),
			)
			profile.ManagedEditable = profile.ManagedEditable || interfaceBool(doc["managed_editable"])
			profile.CompatibleWorkspace = profile.CompatibleWorkspace || interfaceBool(doc["compatible_workspace"])
			profile.SiteLockedWorkspace = profile.SiteLockedWorkspace || interfaceBool(doc["site_locked_workspace"])
		}
	}
	if strings.TrimSpace(profile.TargetMode) == "" {
		switch {
		case profile.SiteLockedWorkspace:
			profile.TargetMode = "site_locked_workspace"
		case profile.CompatibleWorkspace:
			profile.TargetMode = "compatible_workspace"
		case profile.ManagedEditable:
			profile.TargetMode = "managed_editable"
		case strings.EqualFold(strings.TrimSpace(profile.Mode), ModeManagedTheme):
			profile.TargetMode = "managed_editable"
			profile.ManagedEditable = true
		}
	}
	switch strings.TrimSpace(profile.TargetMode) {
	case "site_locked_workspace":
		profile.SiteLockedWorkspace = true
	case "compatible_workspace":
		profile.CompatibleWorkspace = true
	case "managed_editable":
		profile.ManagedEditable = true
	}
}

func firstCapabilityString(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func interfaceBool(v interface{}) bool {
	b, ok := v.(bool)
	return ok && b
}

func interfaceString(v interface{}) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}
