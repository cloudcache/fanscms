package content

import (
	"context"
	"errors"
	"fmt"
	"time"

	"cms/pkg/contentpolicy"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ErrVersionConflict is returned when a concurrent edit has already advanced the
// content's version since the caller loaded it (optimistic concurrency control).
var ErrVersionConflict = errors.New("content was modified by another session")

// ContentRepository handles data access for content entities.
type ContentRepository struct {
	db *gorm.DB
}

// NewContentRepository creates a new ContentRepository.
func NewContentRepository(db *gorm.DB) *ContentRepository {
	return &ContentRepository{db: db}
}

// WithContext returns a copy of the repository whose queries run under ctx, so the
// tenant-isolation GORM plugin (gormtenant) can scope them to the request's tenant.
func (r *ContentRepository) WithContext(ctx context.Context) *ContentRepository {
	return &ContentRepository{db: r.db.WithContext(ctx)}
}

// Create inserts a new content record.
func (r *ContentRepository) Create(content *Content) error {
	return r.db.Create(content).Error
}

// FindByID retrieves a content by its internal ID (not soft-deleted).
func (r *ContentRepository) FindByID(id uint64) (*Content, error) {
	var content Content
	err := r.db.First(&content, id).Error
	if err != nil {
		return nil, err
	}
	return &content, nil
}

// FindByUUID retrieves a content by its UUID.
func (r *ContentRepository) FindByUUID(uuid string) (*Content, error) {
	var content Content
	err := r.db.Where("uuid = ?", uuid).First(&content).Error
	if err != nil {
		return nil, err
	}
	return &content, nil
}

// FindBySlug retrieves a content by its slug (not soft-deleted).
func (r *ContentRepository) FindBySlug(slug string) (*Content, error) {
	var content Content
	err := r.db.Where("slug = ?", slug).First(&content).Error
	if err != nil {
		return nil, err
	}
	return &content, nil
}

// FindPublishedBySlug searches for the first published content with the given
// slug across all tenants.  This is used by the platform-domain public endpoint
// (/contents/:slug) so that server-side metadata fetches (which carry a
// localhost Host header and therefore have no tenant context) can still resolve
// the correct article title.
func (r *ContentRepository) FindPublishedBySlug(slug string) (*Content, error) {
	now := time.Now()
	var content Content
	err := r.db.Where(contentpolicy.SQLPredicate(""), now, now).Where("slug = ?", slug).
		First(&content).Error
	if err != nil {
		return nil, err
	}
	return &content, nil
}

// FindBySlugAndTenant retrieves a content by slug within a tenant.
func (r *ContentRepository) FindBySlugAndTenant(slug string, tenantID uint64) (*Content, error) {
	var content Content
	err := r.db.Where("tenant_id = ? AND slug = ?", tenantID, slug).First(&content).Error
	if err != nil {
		return nil, err
	}
	return &content, nil
}

// FindByUUIDAndTenant retrieves a content by UUID within a tenant.
func (r *ContentRepository) FindByUUIDAndTenant(uuid string, tenantID uint64) (*Content, error) {
	var content Content
	err := r.db.Where("tenant_id = ? AND uuid = ?", tenantID, uuid).First(&content).Error
	if err != nil {
		return nil, err
	}
	return &content, nil
}

// Update saves changes to an existing content record.
//
// Deprecated: prefer UpdateWithVersion/UpdateAndCreateVersion, which guard against
// lost updates. Kept for any non-editor callers that intentionally overwrite.
func (r *ContentRepository) Update(content *Content) error {
	return r.db.Save(content).Error
}

// UpdateWithVersion writes content only if the stored version still equals
// expected. It locks the row on MySQL so two writers cannot both pass the check.
// Returns applied=false (no error) on a conflict.
func (r *ContentRepository) UpdateWithVersion(content *Content, expected uint) (bool, error) {
	applied := false
	err := r.db.Transaction(func(tx *gorm.DB) error {
		current, err := lockedContentVersion(tx, content.ID)
		if err != nil {
			return err
		}
		if current != expected {
			return nil
		}
		if err := tx.Save(content).Error; err != nil {
			return err
		}
		applied = true
		return nil
	})
	return applied, err
}

// UpdateAndCreateVersion atomically writes content and appends a version row when
// the stored version still equals expected. Returns applied=false on conflict.
func (r *ContentRepository) UpdateAndCreateVersion(content *Content, expected uint, ver *ContentVersion) (bool, error) {
	applied := false
	err := r.db.Transaction(func(tx *gorm.DB) error {
		current, err := lockedContentVersion(tx, content.ID)
		if err != nil {
			return err
		}
		if current != expected {
			return nil
		}
		if err := tx.Save(content).Error; err != nil {
			return err
		}
		if err := tx.Create(ver).Error; err != nil {
			return err
		}
		applied = true
		return nil
	})
	return applied, err
}

// lockedContentVersion reads contents.version under a row lock on MySQL. On other
// dialects (e.g. sqlite in tests) it reads without a lock; the version comparison
// still rejects stale writes.
func lockedContentVersion(tx *gorm.DB, id uint64) (uint, error) {
	q := tx.Model(&Content{}).Where("id = ?", id)
	if tx.Dialector.Name() == "mysql" {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var row struct{ Version uint }
	if err := q.Select("version").Take(&row).Error; err != nil {
		return 0, err
	}
	return row.Version, nil
}

// FindByUUIDUnscoped retrieves a content (including soft-deleted) by UUID.
func (r *ContentRepository) FindByUUIDUnscoped(uuid string) (*Content, error) {
	var content Content
	if err := r.db.Unscoped().Where("uuid = ?", uuid).First(&content).Error; err != nil {
		return nil, err
	}
	return &content, nil
}

// Restore clears deleted_at on a soft-deleted content record.
func (r *ContentRepository) Restore(id uint64) error {
	return r.db.Unscoped().Model(&Content{}).Where("id = ?", id).Update("deleted_at", nil).Error
}

// SoftDelete performs a soft delete on a content record.
func (r *ContentRepository) SoftDelete(id uint64) error {
	return r.db.Delete(&Content{}, id).Error
}

// SlugExists checks whether a slug is already taken within a tenant, optionally excluding a specific content ID.
func (r *ContentRepository) SlugExists(tenantID uint64, slug string, excludeID uint64) (bool, error) {
	var count int64
	// The DB unique key covers all rows regardless of deleted_at, so slug
	// reservation must match that behavior instead of GORM's default scope.
	q := r.db.Unscoped().Model(&Content{}).Where("tenant_id = ? AND slug = ?", tenantID, slug)
	if excludeID > 0 {
		q = q.Where("id != ?", excludeID)
	}
	err := q.Count(&count).Error
	return count > 0, err
}

// List returns a paginated and filtered list of contents.
func (r *ContentRepository) List(params ContentListParams) ([]Content, int64, error) {
	q := r.db.Model(&Content{})

	if params.TenantID > 0 {
		q = q.Where("tenant_id = ?", params.TenantID)
	}
	if params.Type != "" {
		q = q.Where("type = ?", params.Type)
	}
	if params.ContentKind != "" {
		q = q.Where("content_kind = ?", params.ContentKind)
	}
	if params.Status != "" {
		q = q.Where("status = ?", params.Status)
	}
	if params.AuthorID > 0 {
		q = q.Where("author_id = ?", params.AuthorID)
	}
	if params.CategoryID > 0 {
		q = q.Where("id IN (SELECT content_id FROM content_categories WHERE category_id = ?)", params.CategoryID)
	}
	if params.Keyword != "" {
		like := fmt.Sprintf("%%%s%%", params.Keyword)
		q = q.Where("title LIKE ? OR slug LIKE ?", like, like)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var contents []Content
	offset := (params.Page - 1) * params.PerPage
	err := q.Order("created_at DESC").Offset(offset).Limit(params.PerPage).Find(&contents).Error
	return contents, total, err
}

// ListPublished returns published and visible contents for public access.
// Branch bundles (_index / index used as Hugo section metadata) are excluded
// because they are structural records, not readable articles.
func (r *ContentRepository) ListPublished(params PublishedContentListParams) ([]Content, int64, error) {
	now := time.Now()
	q := r.db.Model(&Content{}).
		Where(contentpolicy.SQLPredicate("contents"), now, now).
		// Exclude Hugo branch bundles: root-level (_index / index) and
		// section-level (any/path/_index or any/path/index).
		Where("contents.slug NOT IN ? AND contents.slug NOT LIKE ? AND contents.slug NOT LIKE ?",
			[]string{"_index", "index", ""},
			"%/_index",
			"%/index")

	if params.TenantID > 0 {
		q = q.Where("tenant_id = ?", params.TenantID)
	}
	if params.Type != "" {
		q = q.Where("type = ?", params.Type)
	}
	if params.ContentKind != "" {
		q = q.Where("contents.content_kind = ?", params.ContentKind)
	}
	if params.CategorySlug != "" {
		q = q.Joins("JOIN content_categories cc_filter ON cc_filter.content_id = contents.id").
			Joins("JOIN categories cat_filter ON cat_filter.id = cc_filter.category_id AND cat_filter.slug = ?", params.CategorySlug)
	}
	if params.TagSlug != "" {
		q = q.Joins("JOIN content_tags ct_filter ON ct_filter.content_id = contents.id").
			Joins("JOIN tags tag_filter ON tag_filter.id = ct_filter.tag_id AND tag_filter.slug = ?", params.TagSlug)
	}

	pinScopeType, pinScopeKey := platformPinScope(params.CategorySlug, params.TagSlug)
	if params.TenantID == 0 {
		q = q.Joins(
			`LEFT JOIN content_curations platform_pin
				ON platform_pin.content_id = contents.id
				AND platform_pin.owner_type = 'platform'
				AND platform_pin.tenant_id = 0
				AND platform_pin.kind = 'pinned'
				AND platform_pin.scope_type = ?
				AND platform_pin.scope_key = ?`,
			pinScopeType,
			pinScopeKey,
		)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var contents []Content
	offset := (params.Page - 1) * params.PerPage
	if params.TenantID == 0 {
		q = q.Order("CASE WHEN platform_pin.id IS NULL THEN 1 ELSE 0 END ASC").
			Order("platform_pin.sort_order ASC")
	}
	err := q.Order("contents.published_at DESC").Offset(offset).Limit(params.PerPage).Find(&contents).Error
	return contents, total, err
}

func platformPinScope(categorySlug, tagSlug string) (string, string) {
	if tagSlug != "" {
		return "tag", tagSlug
	}
	if categorySlug != "" {
		return "category", categorySlug
	}
	return "global", ""
}

// --- Category / Tag relations ---

// SetCategories replaces the category associations for a content.
func (r *ContentRepository) SetCategories(contentID uint64, categoryIDs []uint) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("content_id = ?", contentID).Delete(&ContentCategory{}).Error; err != nil {
			return err
		}
		for _, catID := range categoryIDs {
			cc := ContentCategory{ContentID: contentID, CategoryID: catID}
			if err := tx.Create(&cc).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// SetTags replaces the tag associations for a content.
func (r *ContentRepository) SetTags(contentID uint64, tagIDs []uint) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("content_id = ?", contentID).Delete(&ContentTag{}).Error; err != nil {
			return err
		}
		for _, tagID := range tagIDs {
			ct := ContentTag{ContentID: contentID, TagID: tagID}
			if err := tx.Create(&ct).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// GetCategoryIDs returns the category IDs associated with a content.
func (r *ContentRepository) GetCategoryIDs(contentID uint64) ([]uint, error) {
	var relations []ContentCategory
	err := r.db.Where("content_id = ?", contentID).Find(&relations).Error
	if err != nil {
		return nil, err
	}
	ids := make([]uint, len(relations))
	for i, rel := range relations {
		ids[i] = rel.CategoryID
	}
	return ids, nil
}

// GetTagIDs returns the tag IDs associated with a content.
func (r *ContentRepository) GetTagIDs(contentID uint64) ([]uint, error) {
	var relations []ContentTag
	err := r.db.Where("content_id = ?", contentID).Find(&relations).Error
	if err != nil {
		return nil, err
	}
	ids := make([]uint, len(relations))
	for i, rel := range relations {
		ids[i] = rel.TagID
	}
	return ids, nil
}

// --- Version history ---

// CreateWithVersion inserts content, its taxonomy relations and the initial
// version in one transaction, so a mid-way failure does not leave orphan content.
func (r *ContentRepository) CreateWithVersion(content *Content, catIDs, tagIDs []uint, ver *ContentVersion, mediaIDs []uint64, mediaRole string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(content).Error; err != nil {
			return err
		}
		for _, id := range catIDs {
			if err := tx.Exec("INSERT INTO content_categories (content_id, category_id) VALUES (?, ?)", content.ID, id).Error; err != nil {
				return err
			}
		}
		for _, id := range tagIDs {
			if err := tx.Exec("INSERT INTO content_tags (content_id, tag_id) VALUES (?, ?)", content.ID, id).Error; err != nil {
				return err
			}
		}
		if len(mediaIDs) > 0 {
			role := mediaRole
			if role == "" {
				role = "body"
			}
			for i, mid := range mediaIDs {
				if err := tx.Exec("INSERT INTO content_media (tenant_id, content_id, media_id, role, sort_order) VALUES (?, ?, ?, ?, ?)",
					content.TenantID, content.ID, mid, role, i).Error; err != nil {
					return err
				}
			}
		}
		if ver != nil {
			ver.ContentID = content.ID
			if err := tx.Create(ver).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// CreateVersion inserts a new content version record.
func (r *ContentRepository) CreateVersion(version *ContentVersion) error {
	return r.db.Create(version).Error
}

// ListVersions returns all versions for a content, ordered by version descending.
func (r *ContentRepository) ListVersions(contentID uint64) ([]ContentVersion, error) {
	var versions []ContentVersion
	err := r.db.Where("content_id = ?", contentID).Order("version DESC").Find(&versions).Error
	return versions, err
}

// FindVersion retrieves a specific version record.
func (r *ContentRepository) FindVersion(contentID uint64, version uint) (*ContentVersion, error) {
	var v ContentVersion
	err := r.db.Where("content_id = ? AND version = ?", contentID, version).First(&v).Error
	if err != nil {
		return nil, err
	}
	return &v, nil
}
