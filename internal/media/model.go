package media

import (
	"time"

	"gorm.io/gorm"
)

// Media represents an uploaded media file in the CMS.
type Media struct {
	ID           uint64         `gorm:"primaryKey;autoIncrement" json:"-"`
	UUID         string         `gorm:"type:varchar(36);uniqueIndex" json:"id"`
	TenantID     uint64         `gorm:"index;default:0" json:"tenant_id,omitempty"`
	UploaderID   uint64         `json:"-"`
	Filename     string         `gorm:"type:varchar(255)" json:"filename"`
	StoragePath  string         `gorm:"type:varchar(512)" json:"-"`
	PublicURL    *string        `gorm:"type:varchar(512)" json:"public_url,omitempty"`
	MimeType     string         `gorm:"type:varchar(128)" json:"mime_type"`
	FileSize     int64          `json:"file_size"`
	Width        *uint          `json:"width,omitempty"`
	Height       *uint          `json:"height,omitempty"`
	DurationMS   *int64         `json:"duration_ms,omitempty"`
	MetadataJSON *string        `gorm:"type:json" json:"metadata_json,omitempty"`
	AltText      *string        `gorm:"type:varchar(512)" json:"alt_text,omitempty"`
	AccessLevel  string         `gorm:"type:varchar(20);default:public" json:"access_level"`
	CreatedAt    time.Time      `json:"created_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`
}

// TableName overrides the default table name.
func (Media) TableName() string { return "media" }

// TenantScopedModel opts Media into automatic tenant isolation (gormtenant plugin).
func (Media) TenantScopedModel() {}

// ListParams holds query parameters for listing media.
type ListParams struct {
	TenantID uint64
	MimeType string
	Keyword  string
	Page     int
	PerPage  int
}
