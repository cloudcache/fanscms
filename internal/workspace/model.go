package workspace

import "time"

// SiteWorkspace is the top-level record for a tenant-controlled Hugo workspace.
type SiteWorkspace struct {
	ID               uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
	TenantID         uint64    `json:"tenant_id" gorm:"uniqueIndex;not null"`
	Mode             string    `json:"mode" gorm:"type:varchar(32);default:'managed_theme'"`
	SourceType       string    `json:"source_type" gorm:"type:varchar(32);default:'platform_theme'"`
	ActiveRevisionID *uint64   `json:"active_revision_id,omitempty"`
	BaseThemeID      *uint64   `json:"base_theme_id,omitempty"`
	BaseThemeName    *string   `json:"base_theme_name,omitempty" gorm:"type:varchar(128)"`
	ImportArtifactID *uint64   `json:"import_artifact_id,omitempty"`
	RepoURL          *string   `json:"repo_url,omitempty" gorm:"type:varchar(512)"`
	RepoBranch       *string   `json:"repo_branch,omitempty" gorm:"type:varchar(128)"`
	WorkspaceStatus  string    `json:"workspace_status" gorm:"type:varchar(32);default:'active'"`
	CapabilitiesJSON *string   `json:"capabilities_json,omitempty" gorm:"type:json"`
	SettingsJSON     *string   `json:"settings_json,omitempty" gorm:"type:json"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func (SiteWorkspace) TableName() string { return "tenant_site_workspaces" }

// WorkspaceRevision captures a materializable snapshot of the tenant workspace.
type WorkspaceRevision struct {
	ID               uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
	WorkspaceID      uint64    `json:"workspace_id" gorm:"not null;uniqueIndex:uk_workspace_revision_no,priority:1"`
	TenantID         uint64    `json:"tenant_id" gorm:"not null;index:idx_revision_tenant_status,priority:1"`
	RevisionNo       uint64    `json:"revision_no" gorm:"not null;uniqueIndex:uk_workspace_revision_no,priority:2"`
	ParentRevisionID *uint64   `json:"parent_revision_id,omitempty" gorm:"index"`
	Source           string    `json:"source" gorm:"type:varchar(32);default:'bootstrap'"`
	StoragePath      string    `json:"storage_path" gorm:"type:varchar(1024);not null"`
	WorkspaceHash    *string   `json:"workspace_hash,omitempty" gorm:"type:varchar(128)"`
	SummaryJSON      *string   `json:"summary_json,omitempty" gorm:"type:json"`
	ManifestJSON     *string   `json:"manifest_json,omitempty" gorm:"type:json"`
	Status           string    `json:"status" gorm:"type:varchar(32);default:'draft';index:idx_revision_tenant_status,priority:2"`
	CreatedBy        *uint64   `json:"created_by,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
}

func (WorkspaceRevision) TableName() string { return "tenant_workspace_revisions" }

// WorkspaceLayer declares how a revision is assembled from multiple sources.
type WorkspaceLayer struct {
	ID          uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
	RevisionID  uint64    `json:"revision_id" gorm:"not null;index:idx_layer_revision_priority,priority:1"`
	TenantID    uint64    `json:"tenant_id" gorm:"not null;index:idx_layer_tenant_type,priority:1"`
	LayerType   string    `json:"layer_type" gorm:"type:varchar(32);not null;index:idx_layer_tenant_type,priority:2"`
	SourceRef   *string   `json:"source_ref,omitempty" gorm:"type:varchar(512)"`
	MountTarget string    `json:"mount_target" gorm:"type:varchar(255);default:'/'"`
	Priority    int       `json:"priority" gorm:"not null;index:idx_layer_revision_priority,priority:2"`
	ReadOnly    bool      `json:"read_only" gorm:"default:false"`
	Checksum    *string   `json:"checksum,omitempty" gorm:"type:varchar(128)"`
	MetaJSON    *string   `json:"meta_json,omitempty" gorm:"type:json"`
	CreatedAt   time.Time `json:"created_at"`
}

func (WorkspaceLayer) TableName() string { return "tenant_workspace_layers" }

const (
	ModeManagedTheme = "managed_theme"
	ModeHugoTheme    = "hugo_theme"
	ModeImportedSite = "imported_site"
	ModeGitSynced    = "git_synced"

	SourcePlatformTheme = "platform_theme"
	SourceMarketplace   = "marketplace_theme"
	SourceCustomZip     = "custom_zip"
	SourceFullSiteZip   = "full_site_zip"
	SourceGitRepo       = "git_repo"

	WorkspaceStatusActive    = "active"
	WorkspaceStatusLocked    = "locked"
	WorkspaceStatusMigrating = "migrating"
	WorkspaceStatusBroken    = "broken"

	RevisionSourceBootstrap = "bootstrap"
	RevisionSourceImport    = "import"
	RevisionSourceEditor    = "editor"
	RevisionSourceTheme     = "theme_switch"
	RevisionSourceGitSync   = "git_sync"
	RevisionSourceSystem    = "system"

	RevisionStatusDraft        = "draft"
	RevisionStatusReady        = "ready"
	RevisionStatusBuilding     = "building"
	RevisionStatusMaterialized = "materialized"
	RevisionStatusBuilt        = "built"
	RevisionStatusVerified     = "verified"
	RevisionStatusPreviewed    = "previewed"
	RevisionStatusPublished    = "published"
	RevisionStatusFailed       = "failed"
	RevisionStatusArchived     = "archived"

	LayerTypeBaseTheme     = "base_theme"
	LayerTypeImportSite    = "import_site"
	LayerTypeTenantOverlay = "tenant_overlay"
	LayerTypeCMSRuntime    = "cms_runtime"
)
