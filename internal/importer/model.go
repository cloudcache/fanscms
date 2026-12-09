package importer

import "time"

const (
	ImportModeContentOnly = "content_only"
	ImportModeFullSite    = "full_site"
	ImportModeHybrid      = "hybrid"
)

type ImportJob struct {
	ID                  uint64     `json:"id" gorm:"primaryKey;autoIncrement"`
	TenantID            uint64     `json:"tenant_id"`
	SourceType          string     `json:"source_type" gorm:"type:enum('hugo','ghost','wordpress')"`
	SourceMode          string     `json:"source_mode" gorm:"type:enum('upload_file','remote_url','api_pull')"`
	Status              string     `json:"status" gorm:"type:enum('draft','preflight_running','preflight_failed','ready','running','completed','failed','canceled','rolled_back')"`
	ArtifactID          *uint64    `json:"artifact_id,omitempty"`
	ImportMode          *string    `json:"import_mode,omitempty" gorm:"type:varchar(32)"`
	TargetMode          *string    `json:"target_mode,omitempty" gorm:"type:varchar(32)"`
	WorkspaceRevisionID *uint64    `json:"workspace_revision_id,omitempty"`
	OptionsJSON         *string    `json:"options_json,omitempty" gorm:"type:json"`
	SummaryJSON         *string    `json:"summary_json,omitempty" gorm:"type:json"`
	PreflightReportJSON *string    `json:"preflight_report_json,omitempty" gorm:"type:json"`
	ErrorMessage        *string    `json:"error_message,omitempty" gorm:"type:text"`
	CreatedBy           uint64     `json:"created_by"`
	StartedAt           *time.Time `json:"started_at,omitempty"`
	FinishedAt          *time.Time `json:"finished_at,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

func (ImportJob) TableName() string { return "import_jobs" }

type ImportArtifact struct {
	ID           uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
	JobID        *uint64   `json:"job_id,omitempty"`
	StoragePath  string    `json:"storage_path" gorm:"type:varchar(512)"`
	OriginalName string    `json:"original_name" gorm:"type:varchar(255)"`
	MimeType     *string   `json:"mime_type,omitempty" gorm:"type:varchar(128)"`
	SizeBytes    uint64    `json:"size_bytes"`
	SHA256       string    `json:"sha256" gorm:"type:char(64)"`
	DetectedType string    `json:"detected_type" gorm:"type:enum('hugo','ghost','wordpress','unknown')"`
	ArtifactRole *string   `json:"artifact_role,omitempty" gorm:"type:varchar(32)"`
	CreatedAt    time.Time `json:"created_at"`
}

func (ImportArtifact) TableName() string { return "import_artifacts" }

type ImportMapping struct {
	ID          uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
	JobID       uint64    `json:"job_id"`
	EntityType  string    `json:"entity_type" gorm:"type:enum('post','page','category','tag','menu','media','author','redirect')"`
	SourceID    *string   `json:"source_id,omitempty" gorm:"type:varchar(255)"`
	SourceSlug  *string   `json:"source_slug,omitempty" gorm:"type:varchar(255)"`
	SourcePath  *string   `json:"source_path,omitempty" gorm:"type:varchar(512)"`
	TargetTable string    `json:"target_table" gorm:"type:varchar(64)"`
	TargetID    *uint64   `json:"target_id,omitempty"`
	TargetSlug  *string   `json:"target_slug,omitempty" gorm:"type:varchar(255)"`
	Action      string    `json:"action" gorm:"type:enum('created','updated','skipped','failed')"`
	Message     *string   `json:"message,omitempty" gorm:"type:text"`
	CreatedAt   time.Time `json:"created_at"`
}

func (ImportMapping) TableName() string { return "import_mappings" }

type ImportCheckpoint struct {
	ID          uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
	JobID       uint64    `json:"job_id"`
	Stage       string    `json:"stage" gorm:"type:enum('preflight','taxonomy','media','content','navigation','finalize')"`
	Cursor      *string   `json:"cursor,omitempty" gorm:"column:checkpoint_cursor;type:varchar(255)"`
	PayloadJSON *string   `json:"payload_json,omitempty" gorm:"type:json"`
	CreatedAt   time.Time `json:"created_at"`
}

func (ImportCheckpoint) TableName() string { return "import_checkpoints" }

type ImportWarning struct {
	ID          uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
	JobID       uint64    `json:"job_id"`
	Severity    string    `json:"severity" gorm:"type:enum('info','warning','error')"`
	Code        string    `json:"code" gorm:"type:varchar(64)"`
	Message     string    `json:"message" gorm:"type:text"`
	EntityType  *string   `json:"entity_type,omitempty" gorm:"type:varchar(64)"`
	SourceRef   *string   `json:"source_ref,omitempty" gorm:"type:varchar(512)"`
	ContextJSON *string   `json:"context_json,omitempty" gorm:"type:json"`
	CreatedAt   time.Time `json:"created_at"`
}

func (ImportWarning) TableName() string { return "import_warnings" }

type CreateJobRequest struct {
	SourceType string                 `json:"source_type" binding:"required,oneof=hugo ghost wordpress"`
	SourceMode string                 `json:"source_mode" binding:"required,oneof=upload_file remote_url api_pull"`
	ArtifactID *uint64                `json:"artifact_id"`
	ImportMode string                 `json:"import_mode"`
	TargetMode string                 `json:"target_mode"`
	Options    map[string]interface{} `json:"options"`
}

type PreflightRequest struct {
	ScanNavigation bool `json:"scan_navigation"`
	ScanMediaLinks bool `json:"scan_media_links"`
	ScanShortcodes bool `json:"scan_shortcodes"`
}

type ExecuteRequest struct {
	ConfirmToken     string                 `json:"confirm_token"`
	ImportMode       string                 `json:"import_mode"`
	TargetMode       string                 `json:"target_mode"`
	NavigationMode   string                 `json:"navigation_mode"`
	SlugStrategy     string                 `json:"slug_strategy"`
	LanguageStrategy string                 `json:"language_strategy"`
	DefaultLanguage  string                 `json:"default_language"`
	LanguageMap      map[string]string      `json:"language_map"`
	ContentStatusMap map[string]string      `json:"content_status_map"`
	ImportComments   bool                   `json:"import_comments"`
	ImportAuthors    string                 `json:"import_authors"`
	DryRun           bool                   `json:"dry_run"`
	Extra            map[string]interface{} `json:"extra"`
}

type RollbackRequest struct {
	Mode   string `json:"mode" binding:"required,oneof=strict best_effort"`
	Reason string `json:"reason"`
}
