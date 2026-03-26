package content

import (
	"errors"
	"fmt"
	"time"

	"cms/pkg/utils"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Allowed status transitions (state machine).
var allowedTransitions = map[string][]string{
	"draft":     {"review", "published", "deleted"},
	"review":    {"draft", "published", "hidden"},
	"scheduled": {"draft", "published"},
	"published": {"archived", "hidden"},
	"archived":  {"published", "deleted"},
	"hidden":    {"published", "deleted"},
}

// ContentService contains business logic for content management.
type ContentService struct {
	repo *ContentRepository
	db   *gorm.DB
}

// NewContentService creates a new ContentService.
func NewContentService(db *gorm.DB) *ContentService {
	return &ContentService{
		repo: NewContentRepository(db),
		db:   db,
	}
}

// List returns a paginated and filtered list of contents.
func (s *ContentService) List(params ContentListParams) ([]Content, int64, error) {
	if params.Page < 1 {
		params.Page = 1
	}
	if params.PerPage < 1 || params.PerPage > 100 {
		params.PerPage = 20
	}
	return s.repo.List(params)
}

// Create creates a new content item.
func (s *ContentService) Create(req CreateContentRequest, authorID uint64, tenantID uint64) (*Content, error) {
	slug := req.Slug
	if slug == "" {
		slug = utils.Slugify(req.Title)
	}

	// Ensure slug uniqueness.
	uniqueSlug, err := s.ensureUniqueSlug(slug, 0)
	if err != nil {
		return nil, fmt.Errorf("slug generation failed: %w", err)
	}

	renderMode := req.RenderMode
	if renderMode == "" {
		renderMode = "static"
	}
	language := req.Language
	if language == "" {
		language = "zh"
	}
	visibility := req.Visibility
	if visibility == "" {
		visibility = "public"
	}

	content := &Content{
		UUID:       uuid.New().String(),
		TenantID:   tenantID,
		Title:      req.Title,
		Slug:       uniqueSlug,
		AuthorID:   authorID,
		Type:       req.Type,
		Status:     "draft",
		RenderMode: renderMode,
		Language:   language,
		Visibility: visibility,
		Version:    1,
	}

	if req.Excerpt != "" {
		content.Excerpt = &req.Excerpt
	}
	if req.CoverImageURL != "" {
		content.CoverImageURL = &req.CoverImageURL
	}
	if len(req.SEOMeta) > 0 {
		raw := string(req.SEOMeta)
		content.SEOMeta = &raw
	}
	if len(req.AccessPolicy) > 0 {
		raw := string(req.AccessPolicy)
		content.AccessPolicy = &raw
	}

	if err := s.repo.Create(content); err != nil {
		return nil, fmt.Errorf("failed to create content: %w", err)
	}

	// Set category and tag relations.
	if len(req.CategoryIDs) > 0 {
		if err := s.repo.SetCategories(content.ID, req.CategoryIDs); err != nil {
			return nil, fmt.Errorf("failed to set categories: %w", err)
		}
	}
	if len(req.TagIDs) > 0 {
		if err := s.repo.SetTags(content.ID, req.TagIDs); err != nil {
			return nil, fmt.Errorf("failed to set tags: %w", err)
		}
	}

	return content, nil
}

// GetByUUID retrieves a content by UUID.
func (s *ContentService) GetByUUID(uuid string) (*Content, error) {
	return s.repo.FindByUUID(uuid)
}

// GetBySlug retrieves a content by slug.
func (s *ContentService) GetBySlug(slug string) (*Content, error) {
	return s.repo.FindBySlug(slug)
}

// Update modifies an existing content and creates a version snapshot.
func (s *ContentService) Update(content *Content, req UpdateContentRequest, editorID uint64) error {
	if req.Title != "" {
		content.Title = req.Title
	}
	if req.Slug != "" && req.Slug != content.Slug {
		uniqueSlug, err := s.ensureUniqueSlug(req.Slug, content.ID)
		if err != nil {
			return fmt.Errorf("slug generation failed: %w", err)
		}
		content.Slug = uniqueSlug
	}
	if req.Excerpt != nil {
		content.Excerpt = req.Excerpt
	}
	if req.CoverImageURL != nil {
		content.CoverImageURL = req.CoverImageURL
	}
	if req.RenderMode != "" {
		content.RenderMode = req.RenderMode
	}
	if req.Language != "" {
		content.Language = req.Language
	}
	if req.Visibility != "" {
		content.Visibility = req.Visibility
	}
	if len(req.SEOMeta) > 0 {
		raw := string(req.SEOMeta)
		content.SEOMeta = &raw
	}
	if len(req.AccessPolicy) > 0 {
		raw := string(req.AccessPolicy)
		content.AccessPolicy = &raw
	}

	// Bump version.
	content.Version++

	if err := s.repo.Update(content); err != nil {
		return fmt.Errorf("failed to update content: %w", err)
	}

	// Record version history.
	ver := &ContentVersion{
		ContentID:     content.ID,
		Version:       content.Version,
		Title:         content.Title,
		BlockFilePath: content.BlockFilePath,
		ContentHash:   content.ContentHash,
		EditorID:      editorID,
	}
	if req.ChangeNote != nil {
		ver.ChangeNote = req.ChangeNote
	}
	if err := s.repo.CreateVersion(ver); err != nil {
		return fmt.Errorf("failed to create version: %w", err)
	}

	// Update relations if provided.
	if req.CategoryIDs != nil {
		if err := s.repo.SetCategories(content.ID, *req.CategoryIDs); err != nil {
			return fmt.Errorf("failed to update categories: %w", err)
		}
	}
	if req.TagIDs != nil {
		if err := s.repo.SetTags(content.ID, *req.TagIDs); err != nil {
			return fmt.Errorf("failed to update tags: %w", err)
		}
	}

	return nil
}

// UpdateStatus transitions the content status according to the state machine.
func (s *ContentService) UpdateStatus(content *Content, req UpdateStatusRequest) error {
	if !s.isValidTransition(content.Status, req.Status) {
		return fmt.Errorf("invalid status transition from %q to %q", content.Status, req.Status)
	}

	content.Status = req.Status

	if req.Status == "published" && content.PublishedAt == nil {
		now := time.Now()
		content.PublishedAt = &now
	}

	if req.ScheduledAt != nil {
		t, err := time.Parse(time.RFC3339, *req.ScheduledAt)
		if err != nil {
			return fmt.Errorf("invalid scheduled_at format: %w", err)
		}
		content.ScheduledAt = &t
	}
	if req.ExpiredAt != nil {
		t, err := time.Parse(time.RFC3339, *req.ExpiredAt)
		if err != nil {
			return fmt.Errorf("invalid expired_at format: %w", err)
		}
		content.ExpiredAt = &t
	}

	return s.repo.Update(content)
}

// Delete performs a soft delete on a content.
func (s *ContentService) Delete(id uint64) error {
	return s.repo.SoftDelete(id)
}

// ListVersions returns version history for a content.
func (s *ContentService) ListVersions(contentID uint64) ([]ContentVersion, error) {
	return s.repo.ListVersions(contentID)
}

// RollbackVersion rolls back a content to a previous version.
func (s *ContentService) RollbackVersion(content *Content, targetVersion uint, editorID uint64) error {
	ver, err := s.repo.FindVersion(content.ID, targetVersion)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("version %d not found", targetVersion)
		}
		return fmt.Errorf("failed to find version: %w", err)
	}

	content.Title = ver.Title
	content.BlockFilePath = ver.BlockFilePath
	content.ContentHash = ver.ContentHash
	content.Version++

	if err := s.repo.Update(content); err != nil {
		return fmt.Errorf("failed to rollback content: %w", err)
	}

	note := fmt.Sprintf("rollback to version %d", targetVersion)
	rv := &ContentVersion{
		ContentID:     content.ID,
		Version:       content.Version,
		Title:         content.Title,
		BlockFilePath: content.BlockFilePath,
		ContentHash:   content.ContentHash,
		EditorID:      editorID,
		ChangeNote:    &note,
	}
	return s.repo.CreateVersion(rv)
}

// ListPublished returns published contents for public access.
func (s *ContentService) ListPublished(page, perPage int, contentType string, tenantID uint64) ([]Content, int64, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}
	return s.repo.ListPublished(page, perPage, contentType, tenantID)
}

// CheckAccess determines whether a user can view a content based on visibility settings.
// Returns true if access is allowed.
func (s *ContentService) CheckAccess(content *Content, userID uint64, role string) bool {
	switch content.Visibility {
	case "public":
		return true
	case "login_required":
		return userID > 0
	case "hidden":
		// Only editors and above can see hidden content.
		return isEditorOrAbove(role)
	default:
		// For tier_required, subscribed, purchased: require login at minimum.
		return userID > 0
	}
}

// isValidTransition checks if the status transition is allowed.
func (s *ContentService) isValidTransition(from, to string) bool {
	allowed, ok := allowedTransitions[from]
	if !ok {
		return false
	}
	for _, a := range allowed {
		if a == to {
			return true
		}
	}
	return false
}

// ensureUniqueSlug makes a slug unique by appending a numeric suffix if needed.
func (s *ContentService) ensureUniqueSlug(base string, excludeID uint64) (string, error) {
	slug := utils.Slugify(base)
	for i := 0; i < 100; i++ {
		candidate := utils.SlugifyWithSuffix(slug, i)
		exists, err := s.repo.SlugExists(candidate, excludeID)
		if err != nil {
			return "", err
		}
		if !exists {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("unable to generate unique slug for %q", base)
}

// isEditorOrAbove checks if a role has editor-level privileges or higher.
func isEditorOrAbove(role string) bool {
	switch role {
	case "editor", "admin", "super_admin":
		return true
	default:
		return false
	}
}
