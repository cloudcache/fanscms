package taxonomy

import (
	"context"
	"errors"
	"fmt"

	"cms/pkg/utils"
)

// TaxonomyService provides business logic for categories and tags.
type TaxonomyService struct {
	catRepo *CategoryRepository
	tagRepo *TagRepository
}

// WithContext returns a copy of the service whose DB access runs under ctx, so the
// tenant-isolation plugin scopes category/tag queries to the request's tenant.
func (s *TaxonomyService) WithContext(ctx context.Context) *TaxonomyService {
	return &TaxonomyService{
		catRepo: s.catRepo.WithContext(ctx),
		tagRepo: s.tagRepo.WithContext(ctx),
	}
}

// NewTaxonomyService creates a new TaxonomyService.
func NewTaxonomyService(catRepo *CategoryRepository, tagRepo *TagRepository) *TaxonomyService {
	return &TaxonomyService{catRepo: catRepo, tagRepo: tagRepo}
}

// --- Category operations ---

// ListCategoryTree returns categories for a tenant (tenantID=0 means all).
func (s *TaxonomyService) ListCategoryTree(tenantID uint64) ([]Category, error) {
	all, err := s.catRepo.FindAll(tenantID)
	if err != nil {
		return nil, fmt.Errorf("failed to list categories: %w", err)
	}
	return buildTree(all), nil
}

// CreateCategory creates a new category.
func (s *TaxonomyService) CreateCategory(tenantID uint64, req *CreateCategoryRequest) (*Category, error) {
	slug := req.Slug
	if slug == "" {
		slug = utils.Slugify(req.Name)
	}

	// Ensure slug uniqueness
	slug, err := s.ensureUniqueCategorySlug(tenantID, slug, 0)
	if err != nil {
		return nil, err
	}

	// Validate parent exists if provided
	if req.ParentID != nil {
		if _, err := s.catRepo.FindByID(*req.ParentID); err != nil {
			return nil, errors.New("parent category not found")
		}
	}

	var desc *string
	if req.Description != "" {
		desc = &req.Description
	}

	showInMenu := boolPtr(true) // default to visible
	if req.ShowInMenu != nil {
		showInMenu = req.ShowInMenu
	}

	cat := &Category{
		TenantID:    tenantID,
		Name:        req.Name,
		Slug:        slug,
		ParentID:    req.ParentID,
		Description: desc,
		SortOrder:   req.SortOrder,
		ShowInMenu:  showInMenu,
	}

	if err := s.catRepo.Create(cat); err != nil {
		return nil, fmt.Errorf("failed to create category: %w", err)
	}
	return cat, nil
}

// UpdateCategory updates an existing category.
func (s *TaxonomyService) UpdateCategory(tenantID uint64, id uint, req *UpdateCategoryRequest) (*Category, error) {
	cat, err := s.catRepo.FindByID(id)
	if err != nil {
		return nil, errors.New("category not found")
	}
	if tenantID > 0 && cat.TenantID != tenantID {
		return nil, errors.New("category not found")
	}

	slug := req.Slug
	if slug == "" {
		slug = utils.Slugify(req.Name)
	}

	// Ensure slug uniqueness excluding this category
	slug, err = s.ensureUniqueCategorySlug(cat.TenantID, slug, id)
	if err != nil {
		return nil, err
	}

	// Validate parent exists if provided and is not self
	if req.ParentID != nil {
		if *req.ParentID == id {
			return nil, errors.New("category cannot be its own parent")
		}
		if _, err := s.catRepo.FindByID(*req.ParentID); err != nil {
			return nil, errors.New("parent category not found")
		}
	}

	var desc *string
	if req.Description != "" {
		desc = &req.Description
	}

	cat.Name = req.Name
	cat.Slug = slug
	cat.ParentID = req.ParentID
	cat.Description = desc
	cat.SortOrder = req.SortOrder
	if req.ShowInMenu != nil {
		cat.ShowInMenu = req.ShowInMenu
	}

	if err := s.catRepo.Update(cat); err != nil {
		return nil, fmt.Errorf("failed to update category: %w", err)
	}
	return cat, nil
}

// DeleteCategory deletes a category if it has no children or content.
func (s *TaxonomyService) DeleteCategory(tenantID uint64, id uint) error {
	cat, err := s.catRepo.FindByID(id)
	if err != nil {
		return errors.New("category not found")
	}
	if tenantID > 0 && cat.TenantID != tenantID {
		return errors.New("category not found")
	}

	hasChildren, err := s.catRepo.HasChildren(id)
	if err != nil {
		return fmt.Errorf("failed to check children: %w", err)
	}
	if hasChildren {
		return errors.New("cannot delete category with child categories")
	}

	hasContent, err := s.catRepo.HasContent(id)
	if err != nil {
		return fmt.Errorf("failed to check content: %w", err)
	}
	if hasContent {
		return errors.New("cannot delete category with associated content")
	}

	return s.catRepo.Delete(id)
}

// --- Tag operations ---

// ListTags returns tags for a tenant (tenantID=0 means all).
func (s *TaxonomyService) ListTags(tenantID uint64) ([]Tag, error) {
	return s.tagRepo.FindAll(tenantID)
}

// CreateTag creates a new tag.
func (s *TaxonomyService) CreateTag(tenantID uint64, req *CreateTagRequest) (*Tag, error) {
	slug := req.Slug
	if slug == "" {
		slug = utils.Slugify(req.Name)
	}

	exists, err := s.tagRepo.SlugExists(tenantID, slug)
	if err != nil {
		return nil, fmt.Errorf("failed to check slug: %w", err)
	}
	if exists {
		return nil, errors.New("tag slug already exists")
	}

	tag := &Tag{
		TenantID: tenantID,
		Name:     req.Name,
		Slug:     slug,
	}

	if err := s.tagRepo.Create(tag); err != nil {
		return nil, fmt.Errorf("failed to create tag: %w", err)
	}
	return tag, nil
}

// UpdateTag updates an existing tag.
func (s *TaxonomyService) UpdateTag(tenantID uint64, id uint, req *CreateTagRequest) (*Tag, error) {
	tag, err := s.tagRepo.FindByID(id)
	if err != nil {
		return nil, errors.New("tag not found")
	}
	if tenantID > 0 && tag.TenantID != tenantID {
		return nil, errors.New("tag not found")
	}

	slug := req.Slug
	if slug == "" {
		slug = utils.Slugify(req.Name)
	}

	// Check slug uniqueness (excluding current tag)
	if slug != tag.Slug {
		exists, err := s.tagRepo.SlugExists(tag.TenantID, slug)
		if err != nil {
			return nil, fmt.Errorf("failed to check slug: %w", err)
		}
		if exists {
			return nil, errors.New("tag slug already exists")
		}
	}

	tag.Name = req.Name
	tag.Slug = slug

	if err := s.tagRepo.Update(tag); err != nil {
		return nil, fmt.Errorf("failed to update tag: %w", err)
	}
	return tag, nil
}

// DeleteTag deletes a tag by ID.
func (s *TaxonomyService) DeleteTag(tenantID uint64, id uint) error {
	tag, err := s.tagRepo.FindByID(id)
	if err != nil {
		return errors.New("tag not found")
	}
	if tenantID > 0 && tag.TenantID != tenantID {
		return errors.New("tag not found")
	}
	return s.tagRepo.Delete(id)
}

// --- helpers ---

// buildTree converts a flat list of categories into a tree structure.
func buildTree(categories []Category) []Category {
	idMap := make(map[uint]*Category, len(categories))
	for i := range categories {
		categories[i].Children = nil
		idMap[categories[i].ID] = &categories[i]
	}

	var roots []Category
	for i := range categories {
		cat := &categories[i]
		if cat.ParentID == nil || *cat.ParentID == 0 {
			roots = append(roots, *cat)
		} else {
			parent, ok := idMap[*cat.ParentID]
			if ok {
				parent.Children = append(parent.Children, *cat)
			} else {
				// Orphan: treat as root
				roots = append(roots, *cat)
			}
		}
	}

	// Update roots in idMap so children are propagated
	result := make([]Category, 0, len(roots))
	for _, root := range roots {
		result = append(result, *idMap[root.ID])
	}
	return result
}

func boolPtr(v bool) *bool { return &v }

// ensureUniqueCategorySlug returns a unique slug, appending a suffix if necessary.
func (s *TaxonomyService) ensureUniqueCategorySlug(tenantID uint64, base string, excludeID uint) (string, error) {
	slug := base
	for i := 0; i < 100; i++ {
		exists, err := s.catRepo.SlugExists(tenantID, slug, excludeID)
		if err != nil {
			return "", fmt.Errorf("failed to check slug: %w", err)
		}
		if !exists {
			return slug, nil
		}
		slug = utils.SlugifyWithSuffix(base, i+1)
	}
	return "", errors.New("unable to generate unique slug")
}
