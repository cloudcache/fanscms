package tenant

import (
	"gorm.io/gorm"
)

// TenantScope returns a GORM scope function that filters by tenant_id.
// Use this in handlers/services to scope queries to the current tenant.
//
// Usage:
//
//	db.Scopes(tenant.TenantScope(tenantID)).Find(&contents)
func TenantScope(tenantID uint64) func(db *gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("tenant_id = ?", tenantID)
	}
}
