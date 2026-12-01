package content

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"cms/internal/media"
	"cms/internal/moderation"
	"cms/pkg/utils"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ErrModerationRequired is returned when content is redirected to review.
var ErrModerationRequired = errors.New("内容已提交审核，等待管理员审批")

const (
	ContentKindArticle  = "article"
	ContentKindTextPost = "text_post"
	ContentKindPhoto    = "photo"
	ContentKindVideo    = "video"
	MaxTextPostRunes    = 280
)

type ComposeContentRequest struct {
	Action     string   `json:"action" binding:"required,oneof=text_post photo video"`
	Title      string   `json:"title"`
	Body       string   `json:"body"`
	MediaIDs   []string `json:"media_ids"`
	Status     string   `json:"status" binding:"omitempty,oneof=draft published"`
	Visibility string   `json:"visibility"`
	Language   string   `json:"language"`
}

// Allowed status transitions (state machine).
var allowedTransitions = map[string][]string{
	"draft":     {"review", "published", "scheduled", "deleted"},
	"review":    {"draft", "published", "scheduled", "hidden"},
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
	items, total, err := s.repo.List(params)
	if err != nil {
		return nil, 0, err
	}
	if err := s.AttachContentMedia(context.Background(), items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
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
	contentKind := normalizeContentKind(req.ContentKind)

	content := &Content{
		UUID:        uuid.New().String(),
		TenantID:    tenantID,
		Title:       req.Title,
		Slug:        uniqueSlug,
		AuthorID:    authorID,
		Type:        req.Type,
		ContentKind: contentKind,
		Status:      "draft",
		RenderMode:  renderMode,
		Language:    language,
		Visibility:  visibility,
		Version:     1,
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
	if len(req.MetaJSON) > 0 {
		raw := string(req.MetaJSON)
		content.MetaJSON = &raw
	}

	// Content + taxonomy + initial version commit atomically.
	ver := &ContentVersion{
		Version:       content.Version,
		Title:         content.Title,
		BlockFilePath: content.BlockFilePath,
		ContentHash:   content.ContentHash,
		EditorID:      authorID,
		SnapshotJSON:  makeSnapshot(content, req.CategoryIDs, req.TagIDs),
	}
	mediaIDs, err := s.resolveMediaIDs(context.Background(), tenantID, req.MediaIDs)
	if err != nil {
		return nil, err
	}
	if err := s.repo.CreateWithVersion(content, req.CategoryIDs, req.TagIDs, ver, mediaIDs, req.MediaRole); err != nil {
		return nil, fmt.Errorf("failed to create content: %w", err)
	}

	return content, nil
}

// resolveMediaIDs maps media UUIDs to IDs for the tenant, in request order.
func (s *ContentService) resolveMediaIDs(ctx context.Context, tenantID uint64, uuids []string) ([]uint64, error) {
	if len(uuids) == 0 {
		return nil, nil
	}
	var rows []media.Media
	if err := s.db.WithContext(ctx).Where("tenant_id = ? AND uuid IN ?", tenantID, uuids).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("query media: %w", err)
	}
	byUUID := make(map[string]uint64, len(rows))
	for _, row := range rows {
		byUUID[row.UUID] = row.ID
	}
	ids := make([]uint64, 0, len(uuids))
	for _, u := range uuids {
		id, ok := byUUID[u]
		if !ok {
			return nil, fmt.Errorf("media %s not found", u)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (s *ContentService) Compose(ctx context.Context, req ComposeContentRequest, authorID, tenantID uint64) (*Content, string, error) {
	if err := s.validateComposeRequest(ctx, req, tenantID); err != nil {
		return nil, "", err
	}
	mediaItems, err := s.mediaByUUIDs(ctx, tenantID, req.MediaIDs)
	if err != nil {
		return nil, "", err
	}
	kind := composeActionToContentKind(req.Action)
	title := strings.TrimSpace(req.Title)
	if title == "" {
		switch req.Action {
		case ContentKindTextPost:
			title = firstTextLine(req.Body, "未命名帖子")
		case ContentKindPhoto:
			title = "新照片"
		case ContentKindVideo:
			title = "新视频"
		}
	}
	meta := map[string]interface{}{"composer_action": req.Action}
	metaJSON, _ := json.Marshal(meta)
	role := "body"
	switch req.Action {
	case ContentKindPhoto:
		role = "gallery"
	case ContentKindVideo:
		role = "video"
	}
	// Content + taxonomy + version + media all commit together; a failed media
	// reference no longer leaves an orphan content row behind.
	ct, err := s.Create(CreateContentRequest{
		Title:       title,
		Type:        "post",
		ContentKind: kind,
		Visibility:  firstNonEmpty(req.Visibility, "public"),
		Language:    req.Language,
		MetaJSON:    metaJSON,
		MediaIDs:    req.MediaIDs,
		MediaRole:   role,
	}, authorID, tenantID)
	if err != nil {
		return nil, "", err
	}
	return ct, s.renderComposeMarkdown(req, mediaItems), nil
}

func (s *ContentService) validateComposeRequest(ctx context.Context, req ComposeContentRequest, tenantID uint64) error {
	switch req.Action {
	case ContentKindTextPost:
		if strings.TrimSpace(req.Body) == "" {
			return errors.New("帖子内容不能为空")
		}
		if len([]rune(stripTextPostMediaSyntax(req.Body))) > MaxTextPostRunes {
			return fmt.Errorf("帖子不能超过 %d 字", MaxTextPostRunes)
		}
	case ContentKindPhoto:
		if len(req.MediaIDs) == 0 {
			return errors.New("晒照片至少需要上传一张图片")
		}
	case ContentKindVideo:
		if len(req.MediaIDs) != 1 {
			return errors.New("拍视频需要且只能选择一个视频文件")
		}
	default:
		return errors.New("不支持的发布类型")
	}
	if len(req.MediaIDs) == 0 {
		return nil
	}
	items, err := s.mediaByUUIDs(ctx, tenantID, req.MediaIDs)
	if err != nil {
		return err
	}
	if len(items) != len(req.MediaIDs) {
		return errors.New("部分媒体文件不存在")
	}
	for _, item := range items {
		switch req.Action {
		case ContentKindPhoto:
			if !strings.HasPrefix(item.MimeType, "image/") {
				return errors.New("晒照片只能选择图片文件")
			}
		case ContentKindVideo:
			if !strings.HasPrefix(item.MimeType, "video/") {
				return errors.New("拍视频只能选择视频文件")
			}
		}
	}
	return nil
}

func (s *ContentService) renderComposeMarkdown(req ComposeContentRequest, mediaItems []media.Media) string {
	body := strings.TrimSpace(req.Body)
	switch req.Action {
	case ContentKindTextPost:
		return body + "\n"
	case ContentKindPhoto:
		var b strings.Builder
		if body != "" {
			b.WriteString(body)
			b.WriteString("\n\n")
		}
		if len(mediaItems) == 1 {
			b.WriteString(fmt.Sprintf("![%s](%s)\n", markdownAlt(mediaItems[0]), mediaURL(mediaItems[0])))
			return b.String()
		}
		b.WriteString("{{< gallery columns=\"3\" >}}\n")
		for _, item := range mediaItems {
			b.WriteString(fmt.Sprintf("![%s](%s)\n", markdownAlt(item), mediaURL(item)))
		}
		b.WriteString("{{< /gallery >}}\n")
		return b.String()
	case ContentKindVideo:
		if len(mediaItems) == 0 {
			return body + "\n"
		}
		title := strings.TrimSpace(req.Title)
		if title == "" {
			title = strings.TrimSpace(mediaItems[0].Filename)
		}
		line := fmt.Sprintf("{{< video src=\"%s\" title=\"%s\" >}}\n", mediaURL(mediaItems[0]), escapeShortcodeAttr(title))
		if body == "" {
			return line
		}
		return line + "\n" + body + "\n"
	default:
		return body + "\n"
	}
}

// GetByUUID retrieves a content by UUID.
func (s *ContentService) GetByUUID(uuid string) (*Content, error) {
	ct, err := s.repo.FindByUUID(uuid)
	if err != nil {
		return nil, err
	}
	mediaItems, mediaErr := s.ListContentMedia(context.Background(), ct.TenantID, ct.ID)
	if mediaErr == nil {
		ct.Media = mediaItems
	}
	return ct, nil
}

// GetByUUIDForTenant retrieves a content by UUID within a tenant.
func (s *ContentService) GetByUUIDForTenant(uuid string, tenantID uint64) (*Content, error) {
	ct, err := s.repo.FindByUUIDAndTenant(uuid, tenantID)
	if err != nil {
		return nil, err
	}
	mediaItems, mediaErr := s.ListContentMedia(context.Background(), tenantID, ct.ID)
	if mediaErr == nil {
		ct.Media = mediaItems
	}
	return ct, nil
}

// GetBySlug retrieves a content by slug.
func (s *ContentService) GetBySlug(slug string) (*Content, error) {
	return s.repo.FindBySlug(slug)
}

// AttachTaxonomy fills the transient CategoryIDs/TagIDs used by the editor so a
// metadata save does not wipe existing taxonomy selections.
func (s *ContentService) AttachTaxonomy(content *Content) {
	if content == nil || content.ID == 0 || s.db == nil {
		return
	}
	s.db.Table("content_categories").Where("content_id = ?", content.ID).Order("category_id").Pluck("category_id", &content.CategoryIDs)
	s.db.Table("content_tags").Where("content_id = ?", content.ID).Order("tag_id").Pluck("tag_id", &content.TagIDs)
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
	if req.ContentKind != nil {
		content.ContentKind = normalizeContentKind(*req.ContentKind)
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

	// Bump version and persist content + history atomically, guarded by the version
	// the caller loaded (optimistic concurrency). A concurrent edit yields
	// ErrVersionConflict instead of silently overwriting it.
	expected := content.Version
	content.Version = expected + 1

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
	catIDs := content.CategoryIDs
	tagIDs := content.TagIDs
	if req.CategoryIDs != nil {
		catIDs = *req.CategoryIDs
	}
	if req.TagIDs != nil {
		tagIDs = *req.TagIDs
	}
	ver.SnapshotJSON = makeSnapshot(content, catIDs, tagIDs)
	applied, err := s.repo.UpdateAndCreateVersion(content, expected, ver)
	if err != nil {
		return fmt.Errorf("failed to update content: %w", err)
	}
	if !applied {
		return ErrVersionConflict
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
	if req.MediaIDs != nil {
		if err := s.SetContentMedia(context.Background(), content.TenantID, content.ID, *req.MediaIDs, "body"); err != nil {
			return fmt.Errorf("failed to update media: %w", err)
		}
	}

	return nil
}

func (s *ContentService) SetContentMedia(ctx context.Context, tenantID, contentID uint64, mediaUUIDs []string, role string) error {
	role = normalizeContentMediaRole(role)
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("content_id = ? AND role = ?", contentID, role).Delete(&ContentMedia{}).Error; err != nil {
			return err
		}
		if len(mediaUUIDs) == 0 {
			return nil
		}
		var mediaRows []media.Media
		if err := tx.Where("tenant_id = ? AND uuid IN ?", tenantID, mediaUUIDs).Find(&mediaRows).Error; err != nil {
			return err
		}
		byUUID := make(map[string]media.Media, len(mediaRows))
		for _, row := range mediaRows {
			byUUID[row.UUID] = row
		}
		for i, id := range mediaUUIDs {
			row, ok := byUUID[id]
			if !ok {
				return fmt.Errorf("media %s not found", id)
			}
			if err := tx.Create(&ContentMedia{
				TenantID:  tenantID,
				ContentID: contentID,
				MediaID:   row.ID,
				Role:      role,
				SortOrder: i,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *ContentService) ListContentMedia(ctx context.Context, tenantID, contentID uint64) ([]ContentMediaItem, error) {
	type row struct {
		UUID         string  `gorm:"column:uuid"`
		Filename     string  `gorm:"column:filename"`
		PublicURL    *string `gorm:"column:public_url"`
		MimeType     string  `gorm:"column:mime_type"`
		FileSize     int64   `gorm:"column:file_size"`
		Width        *uint   `gorm:"column:width"`
		Height       *uint   `gorm:"column:height"`
		DurationMS   *int64  `gorm:"column:duration_ms"`
		AltText      *string `gorm:"column:alt_text"`
		Role         string  `gorm:"column:role"`
		SortOrder    int     `gorm:"column:sort_order"`
		MetadataJSON *string `gorm:"column:metadata_json"`
	}
	var rows []row
	err := s.db.WithContext(ctx).Raw(`
		SELECT m.uuid, m.filename, m.public_url, m.mime_type, m.file_size,
		       m.width, m.height, m.duration_ms, m.alt_text,
		       cm.role, cm.sort_order, cm.metadata_json
		  FROM content_media cm
		  JOIN media m ON m.id = cm.media_id
		 WHERE cm.tenant_id = ? AND cm.content_id = ? AND m.deleted_at IS NULL
		 ORDER BY cm.role, cm.sort_order, cm.id`, tenantID, contentID).Scan(&rows).Error
	if err != nil {
		if isMissingContentMediaTableErr(err) {
			return nil, nil
		}
		return nil, err
	}
	items := make([]ContentMediaItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, ContentMediaItem{
			ID:           r.UUID,
			Filename:     r.Filename,
			PublicURL:    r.PublicURL,
			MimeType:     r.MimeType,
			FileSize:     r.FileSize,
			Width:        r.Width,
			Height:       r.Height,
			DurationMS:   r.DurationMS,
			AltText:      r.AltText,
			Role:         r.Role,
			SortOrder:    r.SortOrder,
			MetadataJSON: r.MetadataJSON,
		})
	}
	return items, nil
}

func (s *ContentService) AttachContentMedia(ctx context.Context, items []Content) error {
	for i := range items {
		mediaItems, err := s.ListContentMedia(ctx, items[i].TenantID, items[i].ID)
		if err != nil {
			return err
		}
		items[i].Media = mediaItems
	}
	return nil
}

func (s *ContentService) mediaByUUIDs(ctx context.Context, tenantID uint64, mediaUUIDs []string) ([]media.Media, error) {
	if len(mediaUUIDs) == 0 {
		return nil, nil
	}
	var rows []media.Media
	if err := s.db.WithContext(ctx).Where("tenant_id = ? AND uuid IN ?", tenantID, mediaUUIDs).Find(&rows).Error; err != nil {
		return nil, err
	}
	byUUID := make(map[string]media.Media, len(rows))
	for _, row := range rows {
		byUUID[row.UUID] = row
	}
	out := make([]media.Media, 0, len(mediaUUIDs))
	for _, id := range mediaUUIDs {
		if row, ok := byUUID[id]; ok {
			out = append(out, row)
		}
	}
	return out, nil
}

func normalizeContentKind(v string) string {
	switch strings.TrimSpace(v) {
	case ContentKindTextPost, ContentKindPhoto, ContentKindVideo:
		return strings.TrimSpace(v)
	default:
		return ContentKindArticle
	}
}

func composeActionToContentKind(action string) string {
	switch action {
	case ContentKindTextPost, ContentKindPhoto, ContentKindVideo:
		return action
	default:
		return ContentKindArticle
	}
}

func normalizeContentMediaRole(role string) string {
	switch strings.TrimSpace(role) {
	case "cover", "gallery", "video", "poster", "attachment":
		return strings.TrimSpace(role)
	default:
		return "body"
	}
}

func mediaURL(m media.Media) string {
	if m.PublicURL != nil && strings.TrimSpace(*m.PublicURL) != "" {
		return strings.TrimSpace(*m.PublicURL)
	}
	return "/api/v1/media/" + m.UUID + "/file"
}

func markdownAlt(m media.Media) string {
	if m.AltText != nil && strings.TrimSpace(*m.AltText) != "" {
		return strings.TrimSpace(*m.AltText)
	}
	return strings.TrimSpace(m.Filename)
}

func escapeShortcodeAttr(v string) string {
	v = strings.ReplaceAll(v, `\`, `\\`)
	return strings.ReplaceAll(v, `"`, `\"`)
}

var (
	markdownImageSyntaxRE  = regexp.MustCompile(`!\[[^\]]*]\([^)]+\)`)
	videoShortcodeSyntaxRE = regexp.MustCompile(`\{\{<\s*video\b[^>]*>\}\}`)
)

func stripTextPostMediaSyntax(body string) string {
	body = markdownImageSyntaxRE.ReplaceAllString(body, "")
	body = videoShortcodeSyntaxRE.ReplaceAllString(body, "")
	return strings.TrimSpace(body)
}

func firstTextLine(body, fallback string) string {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			runes := []rune(line)
			if len(runes) > 32 {
				line = string(runes[:32])
			}
			return line
		}
	}
	return fallback
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func isMissingContentMediaTableErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "content_media") &&
		(strings.Contains(msg, "no such table") || strings.Contains(msg, "doesn't exist"))
}

// ErrPublishRequiresApproval is returned when a non-admin tries to publish content
// that is in review/hidden/archived state. Only an admin may approve or restore
// such content; otherwise a creator could bypass moderation or undo a takedown.
var ErrPublishRequiresApproval = errors.New("publishing this content requires admin approval")

// UpdateStatus transitions the content status according to the state machine.
// If the caller is a creator (not admin) attempting draft→published and moderation
// is required, the status is redirected to "review" and ErrModerationRequired is returned.
func (s *ContentService) UpdateStatus(content *Content, req UpdateStatusRequest, isAdmin bool) error {
	targetStatus := req.Status

	// Non-admin may not move review/hidden/archived content straight to published:
	// this closes the "publish twice to bypass review" and "undo an admin takedown"
	// paths. Re-publishing those states requires an admin.
	if !isAdmin && targetStatus == "published" {
		switch content.Status {
		case "review", "hidden", "archived":
			return ErrPublishRequiresApproval
		}
	}

	// Moderation intercept: creator tries to publish, but review is required
	if !isAdmin && content.Status == "draft" && targetStatus == "published" && s.moderator != nil {
		if s.moderator.NeedsContentModeration(context.Background(), content.TenantID) {
			targetStatus = "review"
		}
	}

	var scheduledAt *time.Time
	if req.ScheduledAt != nil {
		t, err := time.Parse(time.RFC3339, *req.ScheduledAt)
		if err != nil {
			return fmt.Errorf("invalid scheduled_at format: %w", err)
		}
		scheduledAt = &t
	}

	// Future-dated publish becomes 'scheduled'; the scheduler flips it to published
	// (and rebuilds) when the time arrives.
	if targetStatus == "published" && scheduledAt != nil && scheduledAt.After(time.Now()) {
		targetStatus = "scheduled"
	}

	if !s.isValidTransition(content.Status, targetStatus) {
		return fmt.Errorf("invalid status transition from %q to %q", content.Status, targetStatus)
	}

	content.Status = targetStatus

	if targetStatus == "published" && content.PublishedAt == nil {
		now := time.Now()
		content.PublishedAt = &now
	}
	if scheduledAt != nil {
		content.ScheduledAt = scheduledAt
	}
	if req.ExpiredAt != nil {
		t, err := time.Parse(time.RFC3339, *req.ExpiredAt)
		if err != nil {
			return fmt.Errorf("invalid expired_at format: %w", err)
		}
		content.ExpiredAt = &t
	}

	applied, err := s.repo.UpdateWithVersion(content, content.Version)
	if err != nil {
		return err
	}
	if !applied {
		return ErrVersionConflict
	}

	// Signal the caller that the status was redirected to review
	if targetStatus == "review" && req.Status == "published" {
		return ErrModerationRequired
	}
	return nil
}

// RestoreByUUID restores a soft-deleted content record and returns it.
func (s *ContentService) RestoreByUUID(uuid string) (*Content, error) {
	content, err := s.repo.FindByUUIDUnscoped(uuid)
	if err != nil {
		return nil, err
	}
	if err := s.repo.Restore(content.ID); err != nil {
		return nil, err
	}
	content.DeletedAt = gorm.DeletedAt{}
	return content, nil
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

	var snap *contentSnapshot
	if ver.SnapshotJSON != nil && strings.TrimSpace(*ver.SnapshotJSON) != "" {
		var parsed contentSnapshot
		if jsonErr := json.Unmarshal([]byte(*ver.SnapshotJSON), &parsed); jsonErr == nil {
			snap = &parsed
			applySnapshot(content, snap)
		}
	}
	// Fall back to the legacy columns when no snapshot was captured.
	content.Title = ver.Title
	content.BlockFilePath = ver.BlockFilePath
	content.ContentHash = ver.ContentHash
	expected := content.Version
	content.Version = expected + 1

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
	if snap != nil {
		rv.SnapshotJSON = ver.SnapshotJSON
	} else {
		rv.SnapshotJSON = makeSnapshot(content, nil, nil)
	}
	applied, err := s.repo.UpdateAndCreateVersion(content, expected, rv)
	if err != nil {
		return fmt.Errorf("failed to rollback content: %w", err)
	}
	if !applied {
		return ErrVersionConflict
	}
	if snap != nil {
		if err := s.repo.SetCategories(content.ID, snap.CategoryIDs); err != nil {
			return fmt.Errorf("failed to restore categories: %w", err)
		}
		if err := s.repo.SetTags(content.ID, snap.TagIDs); err != nil {
			return fmt.Errorf("failed to restore tags: %w", err)
		}
	}
	return nil
}

// ListPublished returns published contents for public access.
func (s *ContentService) ListPublished(params PublishedContentListParams) ([]Content, int64, error) {
	if params.Page < 1 {
		params.Page = 1
	}
	if params.PerPage < 1 || params.PerPage > 100 {
		params.PerPage = 20
	}
	return s.repo.ListPublished(params)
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
		 WHERE user_id = ? AND tenant_id = ? AND status IN ('active','trialing','grace_period','past_due')
		 AND (status IN ('grace_period','past_due') OR expires_at IS NULL OR expires_at > ?)`,
		userID, tenantID, time.Now(),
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
