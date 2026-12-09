package taxonomy

import "time"

// Category represents a content category with optional parent for tree structure.
type Category struct {
	ID          uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID    uint64     `gorm:"index;default:0;uniqueIndex:idx_categories_tenant_slug,priority:1" json:"tenant_id,omitempty"`
	Name        string     `gorm:"type:varchar(128)" json:"name"`
	Slug        string     `gorm:"type:varchar(128);uniqueIndex:idx_categories_tenant_slug,priority:2" json:"slug"`
	ParentID    *uint      `json:"parent_id,omitempty"`
	Description *string    `gorm:"type:text" json:"description,omitempty"`
	SortOrder   int        `gorm:"default:0" json:"sort_order"`
	ShowInMenu  *bool      `gorm:"default:true" json:"show_in_menu"`
	CreatedAt   time.Time  `json:"created_at"`
	Children    []Category `gorm:"foreignKey:ParentID" json:"children,omitempty"`
	TenantSlug  string     `gorm:"->;column:tenant_slug" json:"tenant_slug,omitempty"`
}

// TenantScopedModel opts Category into automatic tenant isolation (gormtenant plugin).
func (Category) TenantScopedModel() {}

// Tag represents a content tag.
type Tag struct {
	ID         uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID   uint64    `gorm:"index;default:0;uniqueIndex:idx_tags_tenant_slug,priority:1" json:"tenant_id,omitempty"`
	Name       string    `gorm:"type:varchar(128)" json:"name"`
	Slug       string    `gorm:"type:varchar(128);uniqueIndex:idx_tags_tenant_slug,priority:2" json:"slug"`
	CreatedAt  time.Time `json:"created_at"`
	TenantSlug string    `gorm:"->;column:tenant_slug" json:"tenant_slug,omitempty"`
}

// TenantScopedModel opts Tag into automatic tenant isolation (gormtenant plugin).
func (Tag) TenantScopedModel() {}

// CreateCategoryRequest is the request body for creating a category.
type CreateCategoryRequest struct {
	Name        string `json:"name" binding:"required,max=128"`
	Slug        string `json:"slug"`
	ParentID    *uint  `json:"parent_id"`
	Description string `json:"description"`
	SortOrder   int    `json:"sort_order"`
	ShowInMenu  *bool  `json:"show_in_menu"`
}

// UpdateCategoryRequest is the request body for updating a category.
type UpdateCategoryRequest struct {
	Name        string `json:"name" binding:"required,max=128"`
	Slug        string `json:"slug"`
	ParentID    *uint  `json:"parent_id"`
	Description string `json:"description"`
	SortOrder   int    `json:"sort_order"`
	ShowInMenu  *bool  `json:"show_in_menu"`
}

// CreateTagRequest is the request body for creating a tag.
type CreateTagRequest struct {
	Name string `json:"name" binding:"required,max=128"`
	Slug string `json:"slug"`
}
