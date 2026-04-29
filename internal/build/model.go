package build

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"
)

// BuildJob is the GORM model for the build_jobs table.
type BuildJob struct {
	ID           uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID     uint64     `gorm:"not null" json:"tenant_id"`
	Status       string     `gorm:"type:varchar(20);default:'queued'" json:"status"`
	Priority     uint8      `gorm:"not null;default:5" json:"priority"`
	Reason       string     `gorm:"type:varchar(64);not null" json:"reason"`
	GitMode      string     `gorm:"type:varchar(10);default:'local'" json:"git_mode"`
	CommitHash   *string    `gorm:"type:varchar(40)" json:"commit_hash,omitempty"`
	GitRepoURL   *string    `gorm:"type:varchar(512)" json:"git_repo_url,omitempty"`
	GitBranch    *string    `gorm:"type:varchar(128)" json:"git_branch,omitempty"`
	ContentIDs   UintSlice  `gorm:"type:json" json:"content_ids"`
	FullRebuild  bool       `gorm:"default:false" json:"full_rebuild"`
	WorkerID     *string    `gorm:"type:varchar(128)" json:"worker_id,omitempty"`
	StartedAt    *time.Time `json:"started_at,omitempty"`
	FinishedAt   *time.Time `json:"finished_at,omitempty"`
	DurationMs   *uint      `json:"duration_ms,omitempty"`
	PagesBuilt   uint       `gorm:"default:0" json:"pages_built"`
	OutputCommit *string    `gorm:"type:varchar(40)" json:"output_commit,omitempty"`
	ErrorLog     *string    `gorm:"type:text" json:"error_log,omitempty"`
	ErrorFile    *string    `gorm:"type:varchar(255)" json:"error_file,omitempty"`
	ErrorLine    *uint      `json:"error_line,omitempty"`
	RetryCount   uint8      `gorm:"default:0" json:"retry_count"`
	MaxRetry     uint8      `gorm:"default:3" json:"max_retry"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

func (BuildJob) TableName() string { return "build_jobs" }

// BuildNotification is the GORM model for the build_notifications table.
type BuildNotification struct {
	ID        uint64             `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID  uint64             `gorm:"not null" json:"tenant_id"`
	BuildID   uint64             `gorm:"not null" json:"build_id"`
	Type      string             `gorm:"type:varchar(20)" json:"type"`
	Title     string             `gorm:"type:varchar(255);not null" json:"title"`
	Detail    *string            `gorm:"type:text" json:"detail,omitempty"`
	// ErrorDetail holds structured error information for failure notifications.
	// Stored as JSON in the DB; the frontend uses it to render actionable error
	// cards with file:line links into the template editor.
	ErrorDetail *BuildErrorDetail `gorm:"type:json" json:"error_detail,omitempty"`
	IsRead      bool              `gorm:"default:false" json:"is_read"`
	CreatedAt   time.Time         `json:"created_at"`
}

func (BuildNotification) TableName() string { return "build_notifications" }

// UintSlice is a JSON-serializable []uint64 for GORM.
type UintSlice []uint64

func (s UintSlice) Value() (driver.Value, error) {
	if s == nil {
		return nil, nil
	}
	return json.Marshal(s)
}

func (s *UintSlice) Scan(src interface{}) error {
	if src == nil {
		*s = nil
		return nil
	}
	var bytes []byte
	switch v := src.(type) {
	case []byte:
		bytes = v
	case string:
		bytes = []byte(v)
	default:
		return fmt.Errorf("unsupported type: %T", src)
	}
	return json.Unmarshal(bytes, s)
}

// Build status constants
const (
	StatusQueued    = "queued"
	StatusRunning   = "running"
	StatusSuccess   = "success"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
	StatusMQFailed  = "mq_failed"
)
