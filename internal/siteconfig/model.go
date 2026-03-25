package siteconfig

import "time"

// SiteConfig represents a key-value site configuration entry.
type SiteConfig struct {
	ID          uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	ConfigKey   string    `gorm:"type:varchar(128);uniqueIndex" json:"config_key"`
	ConfigValue string    `gorm:"type:text" json:"config_value"`
	ValueType   string    `gorm:"type:varchar(10);default:string" json:"value_type"` // string|int|bool|json
	Description *string   `gorm:"type:varchar(256)" json:"description,omitempty"`
	UpdatedBy   *uint64   `json:"updated_by,omitempty"`
	UpdatedAt   time.Time `json:"updated_at"`
}
