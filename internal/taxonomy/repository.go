package taxonomy

import (
	"context"

	"gorm.io/gorm"
)

// CategoryRepository handles data access for categories.
type CategoryRepository struct {
	db *gorm.DB
}

// NewCategoryRepository creates a new CategoryRepository.
func NewCategoryRepository(db *gorm.DB) *CategoryRepository {
	return &CategoryRepository{db: db}
}

// WithContext returns a copy whose queries run under ctx (for tenant-isolation scoping).
func (r *CategoryRepository) WithContext(ctx context.Context) *CategoryRepository {
	return &CategoryRepository{db: r.db.WithContext(ctx)}
}

// FindAll returns categories for a tenant (tenantID=0 means all).
func (r *CategoryRepository) FindAll(tenantID uint64) ([]Category, error) {
	var categories []Category
	query := r.db.Model(&Category{})
	if tenantID > 0 {
		query = query.Where("tenant_id = ?", tenantID)
	} else {
		query = query.Select("categories.*, tenants.slug AS tenant_slug").
			Joins("LEFT JOIN tenants ON tenants.id = categories.tenant_id")
	}
	if err := query.Order("sort_order ASC, id ASC").Find(&categories).Error; err != nil {
		return nil, err
	}
	return categories, nil
}

// FindByID retrieves a category by ID.
func (r *CategoryRepository) FindByID(id uint) (*Category, error) {
	var cat Category
	if err := r.db.First(&cat, id).Error; err != nil {
		return nil, err
	}
	return &cat, nil
}

// FindBySlug retrieves a category by slug within a tenant.
func (r *CategoryRepository) FindBySlug(tenantID uint64, slug string) (*Category, error) {
	var cat Category
	if err := r.db.Where("tenant_id = ? AND slug = ?", tenantID, slug).First(&cat).Error; err != nil {
		return nil, err
	}
	return &cat, nil
}

// FindByIDAndTenant retrieves a category by ID within a tenant.
func (r *CategoryRepository) FindByIDAndTenant(tenantID uint64, id uint) (*Category, error) {
	var cat Category
	if err := r.db.Where("tenant_id = ? AND id = ?", tenantID, id).First(&cat).Error; err != nil {
		return nil, err
	}
	return &cat, nil
}

// Create inserts a new category.
func (r *CategoryRepository) Create(cat *Category) error {
	return r.db.Create(cat).Error
}

// Update saves changes to a category.
func (r *CategoryRepository) Update(cat *Category) error {
	return r.db.Save(cat).Error
}

// Delete removes a category by ID.
func (r *CategoryRepository) Delete(id uint) error {
	return r.db.Delete(&Category{}, id).Error
}

// HasChildren checks if a category has child categories.
func (r *CategoryRepository) HasChildren(id uint) (bool, error) {
	var count int64
	if err := r.db.Model(&Category{}).Where("parent_id = ?", id).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// HasContent checks if a category has associated content.
func (r *CategoryRepository) HasContent(id uint) (bool, error) {
	var count int64
	if err := r.db.Table("content_categories").Where("category_id = ?", id).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// CategoryWithCount extends Category with the number of published content items.
type CategoryWithCount struct {
	Category
	ContentCount int `json:"content_count"`
}

// FindMenuCategories returns top-level categories that have show_in_menu = true,
// ordered by content count descending. Used by the build pipeline to generate
// auto-constructed navigation menus.
func (r *CategoryRepository) FindMenuCategories(tenantID uint64) ([]CategoryWithCount, error) {
	var results []CategoryWithCount
	query := r.db.Table("categories").
		Select("categories.*, COALESCE(cc.cnt, 0) AS content_count").
		Joins("LEFT JOIN (SELECT category_id, COUNT(*) AS cnt FROM content_categories GROUP BY category_id) cc ON cc.category_id = categories.id").
		Where("categories.tenant_id = ? AND (categories.parent_id IS NULL OR categories.parent_id = 0) AND categories.show_in_menu = 1", tenantID).
		Order("content_count DESC, categories.sort_order ASC, categories.id ASC")
	if err := query.Find(&results).Error; err != nil {
		return nil, err
	}
	return results, nil
}

// SlugExists checks if a slug is already taken within a tenant, optionally excluding a given ID.
func (r *CategoryRepository) SlugExists(tenantID uint64, slug string, excludeID uint) (bool, error) {
	var count int64
	query := r.db.Model(&Category{}).Where("tenant_id = ? AND slug = ?", tenantID, slug)
	if excludeID > 0 {
		query = query.Where("id != ?", excludeID)
	}
	if err := query.Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// TagRepository handles data access for tags.
type TagRepository struct {
	db *gorm.DB
}

// NewTagRepository creates a new TagRepository.
func NewTagRepository(db *gorm.DB) *TagRepository {
	return &TagRepository{db: db}
}

// WithContext returns a copy whose queries run under ctx (for tenant-isolation scoping).
func (r *TagRepository) WithContext(ctx context.Context) *TagRepository {
	return &TagRepository{db: r.db.WithContext(ctx)}
}

// FindAll returns tags for a tenant (tenantID=0 means all).
func (r *TagRepository) FindAll(tenantID uint64) ([]Tag, error) {
	var tags []Tag
	query := r.db.Model(&Tag{})
	if tenantID > 0 {
		query = query.Where("tenant_id = ?", tenantID)
	} else {
		query = query.Select("tags.*, tenants.slug AS tenant_slug").
			Joins("LEFT JOIN tenants ON tenants.id = tags.tenant_id")
	}
	if err := query.Order("name ASC").Find(&tags).Error; err != nil {
		return nil, err
	}
	return tags, nil
}

// FindByID retrieves a tag by ID.
func (r *TagRepository) FindByID(id uint) (*Tag, error) {
	var tag Tag
	if err := r.db.First(&tag, id).Error; err != nil {
		return nil, err
	}
	return &tag, nil
}

// Create inserts a new tag.
func (r *TagRepository) Create(tag *Tag) error {
	return r.db.Create(tag).Error
}

// Update saves changes to a tag.
func (r *TagRepository) Update(tag *Tag) error {
	return r.db.Save(tag).Error
}

// Delete removes a tag by ID.
func (r *TagRepository) Delete(id uint) error {
	return r.db.Delete(&Tag{}, id).Error
}

// SlugExists checks if a tag slug already exists within a tenant.
func (r *TagRepository) SlugExists(tenantID uint64, slug string) (bool, error) {
	var count int64
	if err := r.db.Model(&Tag{}).Where("tenant_id = ? AND slug = ?", tenantID, slug).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// HasContent checks if a tag has associated content.
func (r *TagRepository) HasContent(id uint) (bool, error) {
	var count int64
	if err := r.db.Table("content_tags").Where("tag_id = ?", id).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}
