package audit

import "time"

// AuditLog represents a recorded audit event.
type AuditLog struct {
	ID           uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	OperatorID   *uint64   `json:"operator_id,omitempty"`
	Action       string    `gorm:"type:varchar(128)" json:"action"`
	ResourceType string    `gorm:"type:varchar(64)" json:"resource_type"`
	ResourceID   string    `gorm:"type:varchar(64)" json:"resource_id"`
	OldValue     *string   `gorm:"type:json" json:"old_value,omitempty"`
	NewValue     *string   `gorm:"type:json" json:"new_value,omitempty"`
	IPAddress    *string   `gorm:"type:varchar(64)" json:"ip_address,omitempty"`
	UserAgent    *string   `gorm:"type:varchar(512)" json:"user_agent,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}
