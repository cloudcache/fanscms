package content

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"cms/internal/moderation"
	"cms/pkg/utils"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ErrModerationRequired is returned when content is redirected to review.
var ErrModerationRequired = errors.New("内容已提交审核，等待管理员审批")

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
	repo      *ContentRepository
	db        *gorm.DB
	moderator *moderation.Resolver
}

// NewContentService creates a new ContentService.
func NewContentService(db *gorm.DB) *ContentService {
	return &ContentService{
		repo: NewContentRepository(db),
		db:   db,
	}
}

// WithContext returns a copy of the service whose DB access runs under ctx. Combined
// with the gormtenant plugin, this auto-scopes content queries to the tenant carried on
// the context — a backstop alongside the explicit *ForTenant methods. Callers in request
// handlers should use s.WithContext(c.Request.Context()).
func (s *ContentService) WithContext(ctx context.Context) *ContentService {
	cp := *s
	cp.db = s.db.WithContext(ctx)
	cp.repo = s.repo.WithContext(ctx)
	return &cp
}

// AttachInteractionCounts populates the transient CommentCount + ReactionCounts on each
// content via batch queries (O(1) round-trips for the page). Used by the creator stats
// view to show real interaction numbers.
func (s *ContentService) AttachInteractionCounts(items []Content) {
	if len(items) == 0 {
		return
	}
	ids := make([]uint64, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}

	type rcRow struct {
		ContentID    uint64
		LikeCount    int64
		DislikeCount int64
	}
	var rcs []rcRow
	s.db.Raw(`SELECT content_id, like_count, dislike_count FROM reaction_counts WHERE content_id IN ?`, ids).Scan(&rcs)
	rcMap := make(map[uint64]ReactionCounts, len(rcs))
	for _, r := range rcs {
		rcMap[r.ContentID] = ReactionCounts{Like: r.LikeCount, Dislike: r.DislikeCount}
	}

	type ccRow struct {
		ContentID uint64
		N         int64
	}
	var ccs []ccRow
	s.db.Raw(`SELECT content_id, COUNT(*) AS n FROM comments WHERE content_id IN ? AND status = 'approved' GROUP BY content_id`, ids).Scan(&ccs)
	ccMap := make(map[uint64]int64, len(ccs))
	for _, r := range ccs {
		ccMap[r.ContentID] = r.N
	}

	for i := range items {
		if rc, ok := rcMap[items[i].ID]; ok {
			c := rc
			items[i].ReactionCounts = &c
		}
		items[i].CommentCount = int(ccMap[items[i].ID])
	}
}

// SetModerator injects the moderation resolver (called during server init).
func (s *ContentService) SetModerator(m *moderation.Resolver) {
	s.moderator = m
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
	uniqueSlug, err := s.ensureUniqueSlug(tenantID, slug, 0)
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
	if len(req.PricingRule) > 0 {
		raw := string(req.PricingRule)
		content.PricingRule = &raw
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

// GetByUUIDForTenant retrieves a content by UUID within a tenant.
func (s *ContentService) GetByUUIDForTenant(uuid string, tenantID uint64) (*Content, error) {
	return s.repo.FindByUUIDAndTenant(uuid, tenantID)
}

// GetBySlug retrieves a content by slug.
func (s *ContentService) GetBySlug(slug string) (*Content, error) {
	return s.repo.FindBySlug(slug)
}

// GetBySlugForTenant retrieves a content by slug within a tenant.
func (s *ContentService) GetBySlugForTenant(slug string, tenantID uint64) (*Content, error) {
	return s.repo.FindBySlugAndTenant(slug, tenantID)
}

// GetPublishedBySlug searches for the first published content with the given
// slug across all tenants.  Used when there is no tenant context (e.g. a
// server-side metadata fetch from Next.js using localhost as the Host header).
func (s *ContentService) GetPublishedBySlug(slug string) (*Content, error) {
	return s.repo.FindPublishedBySlug(slug)
}

// Update modifies an existing content and creates a version snapshot.
func (s *ContentService) Update(content *Content, req UpdateContentRequest, editorID uint64) error {
	if req.Title != "" {
		content.Title = req.Title
	}
	if req.Slug != "" && req.Slug != content.Slug {
		// Explicit slug change requested by the editor.
		uniqueSlug, err := s.ensureUniqueSlug(content.TenantID, req.Slug, content.ID)
		if err != nil {
			return fmt.Errorf("slug generation failed: %w", err)
		}
		content.Slug = uniqueSlug
	} else if req.Title != "" && isUntitledSlug(content.Slug) && content.PublishedAt == nil {
		// Auto-upgrade: content was created without a title ("untitled-N" slug).
		// Now that a real title is being set for the first time, derive a proper
		// slug from it so the published URL reflects the actual content title.
		// Only do this when no explicit slug was provided in the request — if the
		// editor wants to keep the old slug they can set req.Slug explicitly.
		//
		// GUARD: never auto-mutate the slug of content that has been published
		// (PublishedAt != nil). The live URL is already in use; silently changing it
		// here would 404 the old path (a content_update build is incremental and does
		// not purge the old static file). Once published, slug changes must be an
		// explicit editor action (req.Slug), not a side effect of setting a title.
		newSlug := utils.Slugify(req.Title)
		if !isUntitledSlug(newSlug) { // only upgrade if new slug is meaningful
			uniqueSlug, err := s.ensureUniqueSlug(content.TenantID, newSlug, content.ID)
			if err != nil {
				return fmt.Errorf("slug generation failed: %w", err)
			}
			content.Slug = uniqueSlug
		}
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
	if req.Layout != nil {
		content.Layout = *req.Layout
	}
	if req.MetaJSON != nil {
		// Empty string is a meaningful "clear" signal; persist as NULL.
		if *req.MetaJSON == "" {
			content.MetaJSON = nil
		} else {
			v := *req.MetaJSON
			content.MetaJSON = &v
		}
	}
	if len(req.SEOMeta) > 0 {
		raw := string(req.SEOMeta)
		content.SEOMeta = &raw
	}
	if len(req.AccessPolicy) > 0 {
		raw := string(req.AccessPolicy)
		content.AccessPolicy = &raw
	}
	if len(req.PricingRule) > 0 {
		raw := string(req.PricingRule)
		content.PricingRule = &raw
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
// If the caller is a creator (not admin) attempting draft→published and moderation
// is required, the status is redirected to "review" and ErrModerationRequired is returned.
func (s *ContentService) UpdateStatus(content *Content, req UpdateStatusRequest, isAdmin bool) error {
	targetStatus := req.Status

	// Moderation intercept: creator tries to publish, but review is required
	if !isAdmin && content.Status == "draft" && targetStatus == "published" && s.moderator != nil {
		if s.moderator.NeedsContentModeration(context.Background(), content.TenantID) {
			targetStatus = "review"
		}
	}

	if !s.isValidTransition(content.Status, targetStatus) {
		return fmt.Errorf("invalid status transition from %q to %q", content.Status, targetStatus)
	}

	content.Status = targetStatus

	if targetStatus == "published" && content.PublishedAt == nil {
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

	if err := s.repo.Update(content); err != nil {
		return err
	}

	// Signal the caller that the status was redirected to review
	if targetStatus == "review" && req.Status == "published" {
		return ErrModerationRequired
	}
	return nil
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
		return isEditorOrAbove(role)
	case "subscribed", "subscribers_only", "subscription_required":
		if userID == 0 {
			return false
		}
		// Check visitor subscription for creator site content
		if content.TenantID > 0 {
			return s.hasActiveVisitorSubscription(userID, content.TenantID)
		}
		return userID > 0
	case "tier_required":
		if userID == 0 {
			return false
		}
		if content.TenantID > 0 {
			return s.hasActiveVisitorSubscription(userID, content.TenantID)
		}
		return userID > 0
	default:
		return userID > 0
	}
}

// hasActiveVisitorSubscription checks if a user has an active visitor subscription for a tenant.
func (s *ContentService) hasActiveVisitorSubscription(userID uint64, tenantID uint64) bool {
	var count int64
	s.db.Raw(
		`SELECT COUNT(*) FROM visitor_subscriptions
		 WHERE user_id = ? AND tenant_id = ? AND status IN ('active','trialing','grace_period')
		 AND (expires_at IS NULL OR expires_at > NOW())`,
		userID, tenantID,
	).Scan(&count)
	return count > 0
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

// untitledSlugRE matches auto-generated placeholder slugs produced when content
// is created without a title: "untitled", "untitled-1", "untitled-2", etc.
var untitledSlugRE = regexp.MustCompile(`^untitled(-\d+)?$`)

// isUntitledSlug reports whether slug is an auto-generated placeholder that
// should be replaced with a real title-derived slug once a title is set.
func isUntitledSlug(slug string) bool {
	return untitledSlugRE.MatchString(slug)
}

// ensureUniqueSlug makes a slug unique within a tenant by appending a numeric suffix if needed.
func (s *ContentService) ensureUniqueSlug(tenantID uint64, base string, excludeID uint64) (string, error) {
	slug := utils.Slugify(base)
	for i := 0; i < 100; i++ {
		candidate := utils.SlugifyWithSuffix(slug, i)
		exists, err := s.repo.SlugExists(tenantID, candidate, excludeID)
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
