package tenant

import "time"

// CapabilityCatalog defines a normalized capability entry.
type CapabilityCatalog struct {
	ID          uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
	Code        string    `json:"code" gorm:"type:varchar(128);uniqueIndex;not null"`
	Name        string    `json:"name" gorm:"type:varchar(128);not null"`
	Layer       string    `json:"layer" gorm:"type:enum('menu','data','action');not null"`
	Resource    string    `json:"resource" gorm:"type:varchar(64);not null"`
	Operation   string    `json:"operation" gorm:"type:varchar(64);not null"`
	Scope       *string   `json:"scope,omitempty" gorm:"type:enum('self','tenant','global','all')"`
	QuotaKey    *string   `json:"quota_key,omitempty" gorm:"type:varchar(64)"`
	Description *string   `json:"description,omitempty" gorm:"type:text"`
	Status      string    `json:"status" gorm:"type:enum('active','inactive');default:'active'"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (CapabilityCatalog) TableName() string { return "capability_catalog" }

// RoleCapability maps role baseline permissions.
type RoleCapability struct {
	ID             uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
	RoleName       string    `json:"role_name" gorm:"type:varchar(64);not null;index:idx_role_capabilities_role"`
	CapabilityCode string    `json:"capability_code" gorm:"type:varchar(128);not null"`
	Effect         string    `json:"effect" gorm:"type:enum('allow','deny');default:'allow'"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (RoleCapability) TableName() string { return "role_capabilities" }

// CreatorPlanCapability maps plan-level capability overrides.
type CreatorPlanCapability struct {
	ID             uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
	PlanID         uint      `json:"plan_id"`
	CapabilityCode string    `json:"capability_code" gorm:"type:varchar(128);not null"`
	Effect         string    `json:"effect" gorm:"type:enum('allow','deny');default:'allow'"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (CreatorPlanCapability) TableName() string { return "creator_plan_capabilities" }

// CreateCapabilityRequest is body for POST /admin/capabilities.
type CreateCapabilityRequest struct {
	Code        string  `json:"code" binding:"required,max=128"`
	Name        string  `json:"name" binding:"required,max=128"`
	Layer       string  `json:"layer" binding:"required,oneof=menu data action"`
	Resource    string  `json:"resource" binding:"required,max=64"`
	Operation   string  `json:"operation" binding:"required,max=64"`
	Scope       *string `json:"scope" binding:"omitempty,oneof=self tenant global all"`
	QuotaKey    *string `json:"quota_key" binding:"omitempty,max=64"`
	Description *string `json:"description"`
	Status      string  `json:"status" binding:"omitempty,oneof=active inactive"`
}

// UpdateCapabilityRequest is body for PUT /admin/capabilities/:code.
type UpdateCapabilityRequest struct {
	Name        *string `json:"name" binding:"omitempty,max=128"`
	Scope       *string `json:"scope" binding:"omitempty,oneof=self tenant global all"`
	QuotaKey    *string `json:"quota_key" binding:"omitempty,max=64"`
	Description *string `json:"description"`
	Status      *string `json:"status" binding:"omitempty,oneof=active inactive"`
}

// UpdateCapabilitiesEffectRequest updates allow/deny sets.
type UpdateCapabilitiesEffectRequest struct {
	Allows []string `json:"allows"`
	Denies []string `json:"denies"`
}
