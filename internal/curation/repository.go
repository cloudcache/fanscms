package curation

import (
	"context"

	"gorm.io/gorm"
)

// Repository handles data access for content curations.
type Repository struct {
	db *gorm.DB
}

// NewRepository creates a new curation Repository.
func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// WithContext returns a copy whose queries run under ctx (for tenant-isolation scoping).
func (r *Repository) WithContext(ctx context.Context) *Repository {
	return &Repository{db: r.db.WithContext(ctx)}
}

// ResolveContentID maps a content UUID to its numeric id. When tenantID>0 the
// lookup is constrained to that tenant (enforces creator ownership). Raw-table
// query, so the gormtenant plugin does not auto-scope it — hence the explicit filter.
func (r *Repository) ResolveContentID(uuid string, tenantID uint64) (uint64, error) {
	var id uint64
	q := r.db.Table("contents").Select("id").Where("uuid = ? AND deleted_at IS NULL", uuid)
	if tenantID > 0 {
		q = q.Where("tenant_id = ?", tenantID)
	}
	err := q.Take(&id).Error
	return id, err
}

// ListByContent returns all curations for a content item under a given owner/tenant.
func (r *Repository) ListByContent(ownerType string, tenantID, contentID uint64) ([]ContentCuration, error) {
	var out []ContentCuration
	err := r.db.Where("owner_type = ? AND tenant_id = ? AND content_id = ?", ownerType, tenantID, contentID).
		Order("kind, scope_type, scope_id, sort_order").
		Find(&out).Error
	return out, err
}

// ReplaceForContent atomically replaces the full curation set for one content item
// under (ownerType, tenantID): deletes existing rows, inserts the provided ones.
func (r *Repository) ReplaceForContent(ownerType string, tenantID, contentID uint64, rows []ContentCuration) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("owner_type = ? AND tenant_id = ? AND content_id = ?", ownerType, tenantID, contentID).
			Delete(&ContentCuration{}).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		return tx.Create(&rows).Error
	})
}

// ListByScope returns curations in one (owner, tenant, kind, scope) bucket, ordered.
func (r *Repository) ListByScope(ownerType string, tenantID uint64, kind, scopeType string, scopeID uint, scopeKey string) ([]ContentCuration, error) {
	var out []ContentCuration
	q := r.db.Where("owner_type = ? AND tenant_id = ? AND kind = ? AND scope_type = ?", ownerType, tenantID, kind, scopeType)
	if scopeType != ScopeGlobal {
		if ownerType == OwnerPlatform {
			q = q.Where("scope_key = ?", scopeKey)
		} else {
			q = q.Where("scope_id = ?", scopeID)
		}
	}
	err := q.Order("sort_order, id").Find(&out).Error
	return out, err
}

// UpdateSortOrder sets sort_order for one content item within a bucket.
func (r *Repository) UpdateSortOrder(ownerType string, tenantID, contentID uint64, kind, scopeType string, scopeID uint, scopeKey string, order int) error {
	q := r.db.Model(&ContentCuration{}).
		Where("owner_type = ? AND tenant_id = ? AND content_id = ? AND kind = ? AND scope_type = ?",
			ownerType, tenantID, contentID, kind, scopeType)
	if scopeType != ScopeGlobal {
		if ownerType == OwnerPlatform {
			q = q.Where("scope_key = ?", scopeKey)
		} else {
			q = q.Where("scope_id = ?", scopeID)
		}
	}
	return q.Update("sort_order", order).Error
}

// ListForTenantBuild returns all active creator curations for a tenant, for the
// build pipeline to inject front matter. tenantID>0.
func (r *Repository) ListForTenantBuild(tenantID uint64) ([]ContentCuration, error) {
	var out []ContentCuration
	err := r.db.Where("owner_type = ? AND tenant_id = ?", OwnerCreator, tenantID).
		Order("kind, scope_type, scope_id, sort_order").
		Find(&out).Error
	return out, err
}

// ListPlatformBuild returns all platform curations (cross-tenant), for the
// platform aggregate build.
func (r *Repository) ListPlatformBuild() ([]ContentCuration, error) {
	var out []ContentCuration
	err := r.db.Where("owner_type = ?", OwnerPlatform).
		Order("kind, scope_type, scope_key, sort_order").
		Find(&out).Error
	return out, err
}
