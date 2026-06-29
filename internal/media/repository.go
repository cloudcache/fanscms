package media

import (
	"context"

	"gorm.io/gorm"
)

// MediaRepository handles data access for media entities.
type MediaRepository struct {
	db *gorm.DB
}

// NewMediaRepository creates a new MediaRepository.
func NewMediaRepository(db *gorm.DB) *MediaRepository {
	return &MediaRepository{db: db}
}

// WithContext returns a copy whose queries run under ctx (for tenant-isolation scoping).
func (r *MediaRepository) WithContext(ctx context.Context) *MediaRepository {
	return &MediaRepository{db: r.db.WithContext(ctx)}
}

// Create inserts a new media record.
func (r *MediaRepository) Create(m *Media) error {
	return r.db.Create(m).Error
}

// FindByID retrieves a media record by internal numeric ID.
func (r *MediaRepository) FindByID(id uint64) (*Media, error) {
	var m Media
	if err := r.db.First(&m, id).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

// FindByUUID retrieves a media record by UUID.
func (r *MediaRepository) FindByUUID(uuid string) (*Media, error) {
	var m Media
	if err := r.db.Where("uuid = ?", uuid).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

// FindByUUIDAndTenant retrieves a media record by UUID within a tenant.
func (r *MediaRepository) FindByUUIDAndTenant(uuid string, tenantID uint64) (*Media, error) {
	var m Media
	if err := r.db.Where("tenant_id = ? AND uuid = ?", tenantID, uuid).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

// List retrieves a paginated list of media with optional filters.
func (r *MediaRepository) List(params ListParams) ([]Media, int64, error) {
	query := r.db.Model(&Media{})

	if params.TenantID > 0 {
		query = query.Where("tenant_id = ?", params.TenantID)
	}
	if params.MimeType != "" {
		query = query.Where("mime_type LIKE ?", params.MimeType+"%")
	}

	if params.Keyword != "" {
		like := "%" + params.Keyword + "%"
		query = query.Where("filename LIKE ? OR alt_text LIKE ?", like, like)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var items []Media
	offset := (params.Page - 1) * params.PerPage
	if err := query.Offset(offset).Limit(params.PerPage).Order("created_at DESC").Find(&items).Error; err != nil {
		return nil, 0, err
	}

	return items, total, nil
}

// Delete soft-deletes a media record.
func (r *MediaRepository) Delete(id uint64) error {
	return r.db.Delete(&Media{}, id).Error
}

// DeleteByUUID soft-deletes a media record by UUID.
func (r *MediaRepository) DeleteByUUID(uuid string) error {
	return r.db.Where("uuid = ?", uuid).Delete(&Media{}).Error
}
