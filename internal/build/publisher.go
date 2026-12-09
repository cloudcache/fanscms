package build

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"cms/pkg/contentpolicy"
	"cms/pkg/mq"

	"cms/internal/workspace"

	"gorm.io/gorm"
)

// ErrBuildQueueDisabled is returned when a build cannot be enqueued because the MQ
// publisher is not configured. Reporting this as success would falsely claim the
// site was rebuilt (report: no-MQ fake success).
var ErrBuildQueueDisabled = errors.New("build queue disabled: message queue not configured")

type workspaceContentScope struct {
	RevisionIDs      []uint64
	AllowLegacyNil   bool
	RevisionPriority map[uint64]int
}

type prefetchedContentRow struct {
	ID                  uint64     `gorm:"column:id"`
	Title               string     `gorm:"column:title"`
	Slug                string     `gorm:"column:slug"`
	Type                string     `gorm:"column:type"`
	Excerpt             string     `gorm:"column:excerpt"`
	CoverImage          string     `gorm:"column:cover_image"`
	AuthorID            uint64     `gorm:"column:author_id"`
	AuthorName          string     `gorm:"column:author_name"`
	AuthorAvatar        string     `gorm:"column:avatar_url"`
	Status              string     `gorm:"column:status"`
	Visibility          string     `gorm:"column:visibility"`
	RequiredTier        string     `gorm:"column:required_tier"`
	PricingRule         string     `gorm:"column:pricing_rule"`
	ContentKind         string     `gorm:"column:content_kind"`
	Language            string     `gorm:"column:language"`
	Layout              string     `gorm:"column:layout"`
	MetaJSON            string     `gorm:"column:meta_json"`
	SourcePath          string     `gorm:"column:source_path"`
	LogicalPath         string     `gorm:"column:logical_path"`
	BundleKind          string     `gorm:"column:bundle_kind"`
	SectionPath         string     `gorm:"column:section_path"`
	SourceFormat        string     `gorm:"column:source_format"`
	Version             int        `gorm:"column:version"`
	PublishedAt         *time.Time `gorm:"column:published_at"`
	UpdatedAt           time.Time  `gorm:"column:updated_at"`
	BlockFilePath       string     `gorm:"column:block_file_path"`
	WorkspaceRevisionID *uint64    `gorm:"column:workspace_revision_id"`
}

// prefetchBuildPayload fetches all data the builder needs so it can run
// without querying the database itself. Called just before MQ publish.
func prefetchBuildPayload(db *gorm.DB, tenantID uint64, workspaceRevisionID *uint64, buildInputMode string) (*mq.BuildPayload, error) {
	payload := &mq.BuildPayload{}

	// ── Tenant config ─────────────────────────────────────────────────────────
	type tenantRow struct {
		TenantID    uint64  `gorm:"column:tenant_id"`
		Slug        string  `gorm:"column:slug"`
		Name        string  `gorm:"column:name"`
		Tagline     string  `gorm:"column:tagline"`
		Description string  `gorm:"column:description"`
		LogoURL     string  `gorm:"column:logo_url"`
		FaviconURL  string  `gorm:"column:favicon_url"`
		CoverURL    string  `gorm:"column:cover_url"`
		AccentColor string  `gorm:"column:accent_color"`
		Language    string  `gorm:"column:language"`
		PerPage     int     `gorm:"column:per_page"`
		ThemeMode   string  `gorm:"column:theme_mode"`
		ThemeEngine string  `gorm:"column:theme_engine"`
		ThemeName   string  `gorm:"column:theme_name"`
		ThemeID     *uint64 `gorm:"column:theme_id"`
		ThemeParams string  `gorm:"column:theme_params"`
		CustomCSS   string  `gorm:"column:custom_css"`
		Settings    string  `gorm:"column:settings"`
		SiteURL     string  `gorm:"column:site_url"`
	}
	var tr tenantRow
	if err := db.Raw(`
		SELECT t.id AS tenant_id, t.slug, t.name, COALESCE(t.tagline,'') AS tagline,
		    COALESCE(t.description,'') AS description,
		    COALESCE(t.logo_url,'') AS logo_url, COALESCE(t.favicon_url,'') AS favicon_url,
		    COALESCE(t.cover_url,'') AS cover_url, t.accent_color, t.language, t.per_page,
		    COALESCE(tc.theme_mode,'platform') AS theme_mode,
		    COALESCE(tc.theme_engine,'go') AS theme_engine,
		    COALESCE(tc.theme_name,'default') AS theme_name,
		    tc.theme_id,
		    COALESCE(tc.theme_params,'') AS theme_params,
		    COALESCE(tc.custom_css,'') AS custom_css,
		    COALESCE(t.settings,'{}') AS settings,
		    COALESCE(
		        (SELECT CONCAT('https://', domain)
		         FROM tenant_domains
		         WHERE tenant_id = t.id AND is_primary = 1 AND ssl_status = 'active'
		         LIMIT 1),
		        ''
		    ) AS site_url
		FROM tenants t
		LEFT JOIN tenant_theme_config tc ON tc.tenant_id = t.id
		WHERE t.id = ? AND t.deleted_at IS NULL`, tenantID).Scan(&tr).Error; err != nil {
		return nil, fmt.Errorf("query tenant: %w", err)
	}
	payload.Tenant = &mq.TenantPayload{
		TenantID: tr.TenantID, Slug: tr.Slug, Name: tr.Name, Tagline: tr.Tagline,
		Description: tr.Description, LogoURL: tr.LogoURL, FaviconURL: tr.FaviconURL,
		CoverURL: tr.CoverURL, AccentColor: tr.AccentColor, Language: tr.Language,
		PerPage: tr.PerPage, ThemeMode: tr.ThemeMode, ThemeEngine: tr.ThemeEngine,
		ThemeName: tr.ThemeName, ThemeID: tr.ThemeID, ThemeParams: tr.ThemeParams,
		CustomCSS: tr.CustomCSS, Settings: tr.Settings, SiteURL: tr.SiteURL,
	}

	// ── Published content ─────────────────────────────────────────────────────
	scope, err := resolveWorkspaceContentScope(db, tenantID, workspaceRevisionID, buildInputMode)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace content scope: %w", err)
	}
	var contentRows []prefetchedContentRow
	contentQuery := `
		SELECT c.id, c.title, c.slug, c.type, COALESCE(c.content_kind,'article') AS content_kind,
		    COALESCE(c.excerpt,'') AS excerpt,
		    COALESCE(c.cover_image_url,'') AS cover_image,
		    c.author_id, COALESCE(u.display_name,'') AS author_name,
		    COALESCE(u.avatar_url,'') AS avatar_url,
		    c.status, c.visibility,
		    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(c.access_policy,'$.required_tier')),'null'),
		             NULLIF(JSON_UNQUOTE(JSON_EXTRACT(c.pricing_rule,'$.required_tier')),'null'),'') AS required_tier,
		    COALESCE(c.pricing_rule,'') AS pricing_rule,
		    COALESCE(c.language,'') AS language,
		    COALESCE(c.layout,'') AS layout,
		    COALESCE(c.meta_json,'') AS meta_json,
		    COALESCE(c.source_path,'') AS source_path,
		    COALESCE(c.logical_path,'') AS logical_path,
		    COALESCE(c.bundle_kind,'') AS bundle_kind,
		    COALESCE(c.section_path,'') AS section_path,
		    COALESCE(c.source_format,'') AS source_format,
		    c.version,
		    c.published_at, c.updated_at, COALESCE(c.block_file_path,'') AS block_file_path,
		    c.workspace_revision_id
		FROM contents c
		LEFT JOIN users u ON u.id = c.author_id
		WHERE c.tenant_id = ? AND ` + contentpolicy.SQLPredicate("c") + ` `
	var queryArgs []interface{}
	now := time.Now()
	queryArgs = append(queryArgs, tenantID, now, now)
	if len(scope.RevisionIDs) > 0 {
		if scope.AllowLegacyNil {
			contentQuery += ` AND (c.workspace_revision_id IN ? OR c.workspace_revision_id IS NULL)`
		} else {
			contentQuery += ` AND c.workspace_revision_id IN ?`
		}
		queryArgs = append(queryArgs, scope.RevisionIDs)
	} else if !scope.AllowLegacyNil {
		contentQuery += ` AND c.workspace_revision_id IS NULL`
	}
	contentQuery += ` ORDER BY c.published_at DESC, c.updated_at DESC, c.id DESC`
	if err := db.Raw(contentQuery, queryArgs...).Scan(&contentRows).Error; err != nil {
		return nil, fmt.Errorf("query contents: %w", err)
	}
	contentRows = dedupeWorkspaceContentRows(contentRows, scope)

	// Collect content IDs for batch queries
	contentIDs := make([]uint64, 0, len(contentRows))
	for _, r := range contentRows {
		contentIDs = append(contentIDs, r.ID)
	}

	// Per-content categories (batch)
	type ccRow struct {
		ContentID uint64 `gorm:"column:content_id"`
		CatID     uint64 `gorm:"column:cat_id"`
		CatName   string `gorm:"column:cat_name"`
		CatSlug   string `gorm:"column:cat_slug"`
		ParentID  uint64 `gorm:"column:parent_id"`
	}
	catsByContent := make(map[uint64][]mq.ContentCategoryPayload)
	if len(contentIDs) > 0 {
		var ccRows []ccRow
		db.Raw(`SELECT cc.content_id, cat.id AS cat_id, cat.name AS cat_name,
		    cat.slug AS cat_slug, COALESCE(cat.parent_id,0) AS parent_id
		    FROM content_categories cc
		    JOIN categories cat ON cat.id = cc.category_id
		    WHERE cc.content_id IN ?`, contentIDs).Scan(&ccRows)
		for _, r := range ccRows {
			catsByContent[r.ContentID] = append(catsByContent[r.ContentID],
				mq.ContentCategoryPayload{ID: r.CatID, Name: r.CatName, Slug: r.CatSlug, ParentID: r.ParentID})
		}
	}

	// Per-content tags (batch)
	type ctRow struct {
		ContentID uint64 `gorm:"column:content_id"`
		TagID     uint64 `gorm:"column:tag_id"`
		TagName   string `gorm:"column:tag_name"`
		TagSlug   string `gorm:"column:tag_slug"`
	}
	tagsByContent := make(map[uint64][]mq.ContentTagPayload)
	if len(contentIDs) > 0 {
		var ctRows []ctRow
		db.Raw(`SELECT ct.content_id, t.id AS tag_id, t.name AS tag_name, t.slug AS tag_slug
		    FROM content_tags ct
		    JOIN tags t ON t.id = ct.tag_id
		    WHERE ct.content_id IN ?`, contentIDs).Scan(&ctRows)
		for _, r := range ctRows {
			tagsByContent[r.ContentID] = append(tagsByContent[r.ContentID],
				mq.ContentTagPayload{ID: r.TagID, Name: r.TagName, Slug: r.TagSlug})
		}
	}

	// Per-content reactions (batch)
	type reactionRow struct {
		ContentID    uint64 `gorm:"column:content_id"`
		LikeCount    int    `gorm:"column:like_count"`
		DislikeCount int    `gorm:"column:dislike_count"`
	}
	reactionsByContent := make(map[uint64]reactionRow)
	if len(contentIDs) > 0 {
		var rxRows []reactionRow
		db.Raw(`SELECT content_id,
		    COALESCE(SUM(CASE WHEN type='like' THEN 1 ELSE 0 END),0) AS like_count,
		    COALESCE(SUM(CASE WHEN type='dislike' THEN 1 ELSE 0 END),0) AS dislike_count
		    FROM reactions WHERE content_id IN ? GROUP BY content_id`, contentIDs).Scan(&rxRows)
		for _, r := range rxRows {
			reactionsByContent[r.ContentID] = r
		}
	}

	// Per-content comment counts (batch)
	type commentCount struct {
		ContentID uint64 `gorm:"column:content_id"`
		Count     int    `gorm:"column:cnt"`
	}
	commentsByContent := make(map[uint64]int)
	if len(contentIDs) > 0 {
		var ccountRows []commentCount
		db.Raw(`SELECT content_id, COUNT(*) AS cnt FROM comments
		    WHERE content_id IN ? AND status = 'approved'
		    GROUP BY content_id`, contentIDs).Scan(&ccountRows)
		for _, r := range ccountRows {
			commentsByContent[r.ContentID] = r.Count
		}
	}

	// Assemble content payloads
	payload.Contents = make([]mq.ContentPayload, 0, len(contentRows))
	for _, r := range contentRows {
		rx := reactionsByContent[r.ID]
		cp := mq.ContentPayload{
			ID: r.ID, Title: r.Title, Slug: r.Slug, Type: r.Type, ContentKind: r.ContentKind, Excerpt: r.Excerpt,
			CoverImage: r.CoverImage, AuthorID: r.AuthorID, AuthorName: r.AuthorName,
			AuthorAvatar: r.AuthorAvatar, Status: r.Status, Visibility: r.Visibility,
			RequiredTier: r.RequiredTier, RequiredPlanSlugs: parseRequiredPlanSlugsFromPricingRule(r.PricingRule), Language: r.Language, Version: r.Version,
			Layout: r.Layout, MetaJSON: r.MetaJSON,
			SourcePath: r.SourcePath, LogicalPath: r.LogicalPath, BundleKind: r.BundleKind,
			SectionPath: r.SectionPath, SourceFormat: r.SourceFormat, WorkspaceRevisionID: r.WorkspaceRevisionID,
			PublishedAt: r.PublishedAt, UpdatedAt: r.UpdatedAt, BlockFilePath: r.BlockFilePath,
			Categories: catsByContent[r.ID], Tags: tagsByContent[r.ID],
			LikeCount: rx.LikeCount, DislikeCount: rx.DislikeCount,
			CommentCount: commentsByContent[r.ID],
		}
		payload.Contents = append(payload.Contents, cp)
	}

	// ── Site-level categories ─────────────────────────────────────────────────
	type siteCatRow struct {
		ID       uint64 `gorm:"column:id"`
		Name     string `gorm:"column:name"`
		Slug     string `gorm:"column:slug"`
		ParentID uint64 `gorm:"column:parent_id"`
		Count    int    `gorm:"column:count"`
	}
	var siteCatRows []siteCatRow
	db.Raw(`SELECT c.id, c.name, c.slug, COALESCE(c.parent_id,0) AS parent_id,
	    COUNT(p.id) AS count
	    FROM categories c
	    LEFT JOIN content_categories cc ON cc.category_id = c.id
	    LEFT JOIN contents p ON p.id = cc.content_id AND p.status = 'published' AND p.deleted_at IS NULL
	    WHERE c.tenant_id = ? GROUP BY c.id ORDER BY c.name`, tenantID).Scan(&siteCatRows)
	for _, r := range siteCatRows {
		payload.Categories = append(payload.Categories,
			mq.CategoryPayload{ID: r.ID, Name: r.Name, Slug: r.Slug, ParentID: r.ParentID, Count: r.Count})
	}

	// ── Site-level tags ───────────────────────────────────────────────────────
	type siteTagRow struct {
		ID    uint64 `gorm:"column:id"`
		Name  string `gorm:"column:name"`
		Slug  string `gorm:"column:slug"`
		Count int    `gorm:"column:count"`
	}
	var siteTagRows []siteTagRow
	db.Raw(`SELECT t.id, t.name, t.slug, COUNT(p.id) AS count
	    FROM tags t
	    LEFT JOIN content_tags ct ON ct.tag_id = t.id
	    LEFT JOIN contents p ON p.id = ct.content_id AND p.status = 'published' AND p.deleted_at IS NULL
	    WHERE t.tenant_id = ? GROUP BY t.id ORDER BY t.name`, tenantID).Scan(&siteTagRows)
	for _, r := range siteTagRows {
		payload.Tags = append(payload.Tags,
			mq.TagPayload{ID: r.ID, Name: r.Name, Slug: r.Slug, Count: r.Count})
	}

	// ── Active tier plans ─────────────────────────────────────────────────────
	type tierRow struct {
		ID        uint64 `gorm:"column:id"`
		Slug      string `gorm:"column:slug"`
		TierLevel uint   `gorm:"column:tier_level"`
	}
	var tierRows []tierRow
	db.Raw(`SELECT id, slug, tier_level FROM visitor_plans
	    WHERE tenant_id = ? AND status = 'active'`, tenantID).Scan(&tierRows)
	if len(tierRows) > 0 {
		payload.TierLevels = make(map[string]uint, len(tierRows))
		payload.VisitorPlans = make([]mq.VisitorPlanPayload, 0, len(tierRows))
		for _, r := range tierRows {
			payload.TierLevels[r.Slug] = r.TierLevel
			payload.VisitorPlans = append(payload.VisitorPlans, mq.VisitorPlanPayload{
				ID:        r.ID,
				Slug:      r.Slug,
				TierLevel: r.TierLevel,
			})
		}
	}

	return payload, nil
}

// BuildPublisher is used by the API server to enqueue builds.
type BuildPublisher struct {
	db               *gorm.DB
	publisher        *mq.Publisher
	enabled          bool // false = no-op (MQ not configured)
	workspaceService *workspace.Service
}

// NewBuildPublisher creates a BuildPublisher.
// If publisher is nil, it operates in disabled mode (logs only).
func NewBuildPublisher(db *gorm.DB, publisher *mq.Publisher) *BuildPublisher {
	return &BuildPublisher{
		db:        db,
		publisher: publisher,
		enabled:   publisher != nil,
	}
}

func (p *BuildPublisher) SetWorkspaceService(svc *workspace.Service) {
	p.workspaceService = svc
}

// PublishBuild creates a build_jobs record and publishes to RabbitMQ.
func (p *BuildPublisher) PublishBuild(ctx context.Context, tenantID uint64, reason string, opts ...BuildOption) (uint64, error) {
	o := &buildOptions{}
	for _, fn := range opts {
		fn(o)
	}

	priority := mq.PriorityForReason(reason)
	gitMode := "local"
	if o.gitRepoURL != nil && *o.gitRepoURL != "" {
		gitMode = "remote"
	}
	workspaceRevisionID := o.workspaceRevisionID
	explicitWorkspaceRevision := workspaceRevisionID != nil && *workspaceRevisionID > 0
	if workspaceRevisionID == nil {
		revisionID, err := p.resolveActiveWorkspaceRevision(ctx, tenantID)
		if err != nil {
			return 0, fmt.Errorf("resolve active workspace revision: %w", err)
		}
		if revisionID == nil && p.workspaceService != nil {
			_, rev, ensureErr := p.workspaceService.EnsureBootstrapWorkspace(ctx, tenantID)
			if ensureErr != nil {
				return 0, fmt.Errorf("ensure bootstrap workspace: %w", ensureErr)
			}
			if rev != nil {
				revisionID = &rev.ID
			}
		}
		workspaceRevisionID = revisionID
	}
	buildInputMode := BuildInputModeLegacy
	if o.buildInputMode != nil && strings.TrimSpace(*o.buildInputMode) != "" {
		buildInputMode = strings.TrimSpace(*o.buildInputMode)
	} else if workspaceRevisionID != nil && *workspaceRevisionID > 0 {
		// Once a tenant has an active workspace revision, live builds should
		// default to the workspace overlay lane so full rebuilds and single-item
		// publishes share the same runtime/templates/styles contract.
		buildInputMode = BuildInputModeOverlay
	}
	if o.fullRebuild && !explicitWorkspaceRevision && workspaceRevisionID != nil && *workspaceRevisionID > 0 {
		if err := p.validateFullRebuildWorkspaceFreshness(ctx, tenantID, *workspaceRevisionID, buildInputMode); err != nil {
			return 0, err
		}
	}

	// Create build_jobs record
	job := &BuildJob{
		TenantID:            tenantID,
		Status:              StatusQueued,
		Priority:            priority,
		Reason:              reason,
		GitMode:             gitMode,
		CommitHash:          o.commitHash,
		GitRepoURL:          o.gitRepoURL,
		GitBranch:           o.gitBranch,
		WorkspaceRevisionID: workspaceRevisionID,
		BuildInputMode:      &buildInputMode,
		FullRebuild:         o.fullRebuild,
	}
	if o.contentIDs != nil {
		job.ContentIDs = UintSlice(o.contentIDs)
	}

	// Dedup: merge with an existing queued job only when it targets the same
	// effective workspace/build-input lane AND the same reason. Preview and live
	// publish share a draft revision/overlay lane, so omitting reason would let a
	// preview job absorb (and then drop) the live publish.
	//
	// Every merge bumps `generation`; the MQ message carries that generation so a
	// worker can discard an older payload that arrives/finishes after a newer one.
	var existing BuildJob
	query := p.db.Where("tenant_id = ? AND status = ? AND reason = ?", tenantID, StatusQueued, reason)
	if workspaceRevisionID != nil {
		query = query.Where("workspace_revision_id = ?", *workspaceRevisionID)
	} else {
		query = query.Where("workspace_revision_id IS NULL")
	}
	query = query.Where("build_input_mode = ?", buildInputMode)
	err := query.First(&existing).Error
	if err == nil {
		merged := mergeContentIDs([]uint64(existing.ContentIDs), o.contentIDs)
		fullRebuild := o.fullRebuild || existing.FullRebuild
		if fullRebuild {
			merged = nil
		}
		updates := map[string]interface{}{
			"content_ids":           UintSlice(merged),
			"reason":                reason,
			"build_input_mode":      buildInputMode,
			"workspace_revision_id": workspaceRevisionID,
			"full_rebuild":          fullRebuild,
			"generation":            gorm.Expr("generation + 1"),
		}
		if o.commitHash != nil {
			updates["commit_hash"] = o.commitHash
		}
		if err := p.db.Model(&existing).Updates(updates).Error; err != nil {
			return 0, fmt.Errorf("update merged build job: %w", err)
		}
		// Reload so the message carries the bumped generation and merged fields.
		if err := p.db.Where("id = ?", existing.ID).First(&existing).Error; err != nil {
			return 0, fmt.Errorf("reload merged build job: %w", err)
		}
		job = &existing
		log.Printf("[build] merged build for tenant %d into job %d (generation %d)", tenantID, existing.ID, existing.Generation)
	} else {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, fmt.Errorf("query queued build: %w", err)
		}
		job.Generation = 1
		if err := p.db.Create(job).Error; err != nil {
			return 0, fmt.Errorf("create build job: %w", err)
		}
	}

	if !p.enabled {
		// Do not report a queued build that will never run. Mark the job failed and
		// surface a concrete error so handlers/clients know the site was not rebuilt.
		p.db.Model(job).Updates(map[string]interface{}{
			"status":      StatusMQFailed,
			"error_log":   ErrBuildQueueDisabled.Error(),
			"retry_count": gorm.Expr("retry_count + 1"),
		})
		log.Printf("[build] MQ disabled, build job %d not enqueued", job.ID)
		return job.ID, ErrBuildQueueDisabled
	}

	// Pre-fetch all site data so the worker does not need DB access for content.
	// Fail closed: the Hugo lane cannot fall back to the DB, so a nil payload would
	// export an empty site and swap it live. Refuse to enqueue instead.
	var payload *mq.BuildPayload
	if tenantID > 0 {
		prefetched, prefetchErr := prefetchBuildPayload(p.db, tenantID, workspaceRevisionID, buildInputMode)
		if prefetchErr != nil {
			errMsg := fmt.Sprintf("prefetch build payload failed: %v", prefetchErr)
			p.db.Model(job).Updates(map[string]interface{}{
				"status":      StatusMQFailed,
				"error_log":   errMsg,
				"retry_count": gorm.Expr("retry_count + 1"),
			})
			return job.ID, fmt.Errorf("%s", errMsg)
		}
		payload = prefetched
	}

	// Publish to MQ
	msg := &mq.BuildMessage{
		BuildJobID:          job.ID,
		TenantID:            tenantID,
		Priority:            priority,
		Reason:              reason,
		ContentIDs:          []uint64(job.ContentIDs),
		FullRebuild:         job.FullRebuild,
		Generation:          job.Generation,
		WorkspaceRevisionID: job.WorkspaceRevisionID,
		BuildInputMode:      strOrEmpty(job.BuildInputMode),
		GitMode:             gitMode,
		CommitHash:          strOrEmpty(o.commitHash),
		GitRepoURL:          strOrEmpty(o.gitRepoURL),
		GitBranch:           strOrEmpty(o.gitBranch),
		MaxRetry:            3,
		EnqueuedAt:          time.Now(),
		Payload:             payload,
	}

	if err := p.publisher.Publish(ctx, msg); err != nil {
		// Mark as mq_failed for compensation; the retry sweep re-enqueues while
		// retry_count < max_retry.
		p.db.Model(job).Updates(map[string]interface{}{
			"status":      StatusMQFailed,
			"error_log":   fmt.Sprintf("publish to MQ failed: %v", err),
			"retry_count": gorm.Expr("retry_count + 1"),
		})
		return job.ID, fmt.Errorf("publish to MQ: %w", err)
	}

	return job.ID, nil
}

// RequeueMQFailed re-publishes jobs that failed to enqueue (or whose prefetch
// failed) and still have retry budget left. Called periodically by the scheduler
// so a transient MQ / DB outage does not leave published content permanently
// missing from the live site.
func (p *BuildPublisher) RequeueMQFailed(ctx context.Context, limit int) (int, error) {
	if p == nil || p.db == nil || !p.enabled || p.publisher == nil {
		return 0, nil
	}
	if limit <= 0 {
		limit = 20
	}
	var jobs []BuildJob
	if err := p.db.WithContext(ctx).
		Where("status = ? AND retry_count < max_retry", StatusMQFailed).
		Order("id ASC").Limit(limit).Find(&jobs).Error; err != nil {
		return 0, err
	}
	requeued := 0
	for i := range jobs {
		job := jobs[i]
		mode := BuildInputModeLegacy
		if job.BuildInputMode != nil && strings.TrimSpace(*job.BuildInputMode) != "" {
			mode = strings.TrimSpace(*job.BuildInputMode)
		}
		payload, err := prefetchBuildPayload(p.db, job.TenantID, job.WorkspaceRevisionID, mode)
		if err != nil {
			p.db.Model(&BuildJob{}).Where("id = ?", job.ID).Updates(map[string]interface{}{
				"retry_count": gorm.Expr("retry_count + 1"),
				"error_log":   fmt.Sprintf("prefetch retry failed: %v", err),
			})
			continue
		}
		msg := &mq.BuildMessage{
			BuildJobID:          job.ID,
			TenantID:            job.TenantID,
			Priority:            mq.PriorityForReason(job.Reason),
			Reason:              job.Reason,
			ContentIDs:          []uint64(job.ContentIDs),
			FullRebuild:         job.FullRebuild,
			Generation:          job.Generation,
			WorkspaceRevisionID: job.WorkspaceRevisionID,
			BuildInputMode:      mode,
			GitMode:             job.GitMode,
			CommitHash:          strOrEmpty(job.CommitHash),
			GitRepoURL:          strOrEmpty(job.GitRepoURL),
			GitBranch:           strOrEmpty(job.GitBranch),
			MaxRetry:            3,
			EnqueuedAt:          time.Now(),
			Payload:             payload,
		}
		if err := p.publisher.Publish(ctx, msg); err != nil {
			p.db.Model(&BuildJob{}).Where("id = ?", job.ID).Updates(map[string]interface{}{
				"retry_count": gorm.Expr("retry_count + 1"),
				"error_log":   fmt.Sprintf("requeue failed: %v", err),
			})
			continue
		}
		if err := p.db.Model(&BuildJob{}).Where("id = ?", job.ID).Updates(map[string]interface{}{
			"status":    StatusQueued,
			"error_log": "",
		}).Error; err != nil {
			log.Printf("[build] requeued job %d but failed to reset status: %v", job.ID, err)
			continue
		}
		requeued++
		log.Printf("[build] requeued mq_failed job %d for tenant %d", job.ID, job.TenantID)
	}
	return requeued, nil
}

// BuildOption configures a PublishBuild call.
type BuildOption func(*buildOptions)

type buildOptions struct {
	contentIDs          []uint64
	commitHash          *string
	fullRebuild         bool
	gitRepoURL          *string
	gitBranch           *string
	workspaceRevisionID *uint64
	buildInputMode      *string
}

func WithContentIDs(ids []uint64) BuildOption {
	return func(o *buildOptions) { o.contentIDs = ids }
}

func WithCommitHash(hash string) BuildOption {
	return func(o *buildOptions) { o.commitHash = &hash }
}

func WithFullRebuild() BuildOption {
	return func(o *buildOptions) { o.fullRebuild = true }
}

func WithGitRemote(url, branch string) BuildOption {
	return func(o *buildOptions) {
		o.gitRepoURL = &url
		o.gitBranch = &branch
	}
}

func WithWorkspaceRevision(id uint64) BuildOption {
	return func(o *buildOptions) { o.workspaceRevisionID = &id }
}

func WithBuildInputMode(mode string) BuildOption {
	return func(o *buildOptions) { o.buildInputMode = &mode }
}

func mergeContentIDs(existing, new []uint64) []uint64 {
	seen := make(map[uint64]bool)
	for _, id := range existing {
		seen[id] = true
	}
	merged := append([]uint64{}, existing...)
	for _, id := range new {
		if !seen[id] {
			merged = append(merged, id)
		}
	}
	return merged
}

func isMissingWorkspaceTableErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "tenant_site_workspaces") &&
		(strings.Contains(msg, "no such table") || strings.Contains(msg, "doesn't exist"))
}

func resolveWorkspaceContentScope(db *gorm.DB, tenantID uint64, workspaceRevisionID *uint64, buildInputMode string) (*workspaceContentScope, error) {
	scope := &workspaceContentScope{
		AllowLegacyNil:   true,
		RevisionPriority: map[uint64]int{},
	}
	if db == nil || tenantID == 0 || workspaceRevisionID == nil || *workspaceRevisionID == 0 || strings.TrimSpace(buildInputMode) != BuildInputModeOverlay {
		return scope, nil
	}

	type workspaceMeta struct {
		Mode string `gorm:"column:mode"`
	}
	var meta workspaceMeta
	if err := db.Raw(`
		SELECT w.mode
		FROM tenant_site_workspaces w
		JOIN tenant_workspace_revisions r ON r.workspace_id = w.id
		WHERE r.id = ? AND w.tenant_id = ?
		LIMIT 1
	`, *workspaceRevisionID, tenantID).Scan(&meta).Error; err != nil && !isMissingWorkspaceTableErr(err) {
		return nil, err
	}
	if meta.Mode == workspace.ModeImportedSite {
		scope.AllowLegacyNil = false
	}

	type revisionRow struct {
		ID               uint64  `gorm:"column:id"`
		ParentRevisionID *uint64 `gorm:"column:parent_revision_id"`
	}
	current := *workspaceRevisionID
	order := 0
	seen := map[uint64]bool{}
	for current > 0 && !seen[current] {
		seen[current] = true
		scope.RevisionIDs = append(scope.RevisionIDs, current)
		scope.RevisionPriority[current] = order
		order++
		var row revisionRow
		if err := db.Raw(`SELECT id, parent_revision_id FROM tenant_workspace_revisions WHERE id = ? LIMIT 1`, current).Scan(&row).Error; err != nil {
			if isMissingWorkspaceRevisionTableErr(err) {
				break
			}
			return nil, err
		}
		if row.ID == 0 || row.ParentRevisionID == nil || *row.ParentRevisionID == 0 {
			break
		}
		current = *row.ParentRevisionID
	}
	return scope, nil
}

func dedupeWorkspaceContentRows(rows []prefetchedContentRow, scope *workspaceContentScope) []prefetchedContentRow {
	if len(rows) == 0 {
		return rows
	}
	if scope == nil {
		scope = &workspaceContentScope{AllowLegacyNil: true, RevisionPriority: map[uint64]int{}}
	}
	type candidate struct {
		row       prefetchedContentRow
		sortKey   string
		priority  int
		updatedAt time.Time
	}
	best := make(map[string]candidate, len(rows))
	order := make([]string, 0, len(rows))
	for _, row := range rows {
		key := strings.TrimSpace(row.LogicalPath)
		if key == "" {
			key = strings.TrimSpace(row.SourcePath)
		}
		if key == "" {
			key = strings.ToLower(strings.TrimSpace(row.Type)) + ":" + strings.TrimSpace(row.Slug)
		}
		priority := 1000000
		if row.WorkspaceRevisionID == nil || *row.WorkspaceRevisionID == 0 {
			if scope.AllowLegacyNil {
				priority = 999999
			}
		} else if p, ok := scope.RevisionPriority[*row.WorkspaceRevisionID]; ok {
			priority = p
		}
		current := candidate{row: row, sortKey: key, priority: priority, updatedAt: row.UpdatedAt}
		existing, ok := best[key]
		if !ok {
			best[key] = current
			order = append(order, key)
			continue
		}
		if current.priority < existing.priority || (current.priority == existing.priority && current.updatedAt.After(existing.updatedAt)) {
			best[key] = current
		}
	}
	out := make([]prefetchedContentRow, 0, len(best))
	for _, key := range order {
		out = append(out, best[key].row)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].PublishedAt == nil {
			return false
		}
		if out[j].PublishedAt == nil {
			return true
		}
		if out[i].PublishedAt.Equal(*out[j].PublishedAt) {
			return out[i].UpdatedAt.After(out[j].UpdatedAt)
		}
		return out[i].PublishedAt.After(*out[j].PublishedAt)
	})
	return out
}

func (p *BuildPublisher) resolveActiveWorkspaceRevision(ctx context.Context, tenantID uint64) (*uint64, error) {
	var revisionID *uint64
	err := p.db.WithContext(ctx).
		Raw(`SELECT active_revision_id FROM tenant_site_workspaces WHERE tenant_id = ? LIMIT 1`, tenantID).
		Scan(&revisionID).Error
	if isMissingWorkspaceTableErr(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return revisionID, nil
}

func (p *BuildPublisher) validateFullRebuildWorkspaceFreshness(ctx context.Context, tenantID uint64, activeRevisionID uint64, buildInputMode string) error {
	if p == nil || p.db == nil || tenantID == 0 || activeRevisionID == 0 || strings.TrimSpace(buildInputMode) != BuildInputModeOverlay {
		return nil
	}
	scope, err := resolveWorkspaceContentScope(p.db.WithContext(ctx), tenantID, &activeRevisionID, BuildInputModeOverlay)
	if err != nil {
		return err
	}
	revisionIDs := []uint64{activeRevisionID}
	if scope != nil && len(scope.RevisionIDs) > 0 {
		revisionIDs = scope.RevisionIDs
	}

	type staleContentRow struct {
		ID                  uint64 `gorm:"column:id"`
		Slug                string `gorm:"column:slug"`
		WorkspaceRevisionID uint64 `gorm:"column:workspace_revision_id"`
		RevisionStatus      string `gorm:"column:revision_status"`
	}
	var rows []staleContentRow
	err = p.db.WithContext(ctx).Raw(`
		SELECT c.id, c.slug, c.workspace_revision_id, COALESCE(r.status, '') AS revision_status
		FROM contents c
		JOIN tenant_workspace_revisions r ON r.id = c.workspace_revision_id
		JOIN tenant_workspace_revisions active ON active.id = ? AND active.workspace_id = r.workspace_id
		WHERE c.tenant_id = ?
		  AND c.status = 'published'
		  AND c.deleted_at IS NULL
		  AND c.workspace_revision_id IS NOT NULL
		  AND c.workspace_revision_id NOT IN ?
		  AND r.revision_no > active.revision_no
		ORDER BY c.updated_at DESC, c.id DESC
		LIMIT 5
	`, activeRevisionID, tenantID, revisionIDs).Scan(&rows).Error
	if err != nil {
		if isMissingContentTableErr(err) || isMissingWorkspaceRevisionTableErr(err) {
			return nil
		}
		return err
	}
	if len(rows) == 0 {
		return nil
	}

	examples := make([]string, 0, len(rows))
	for _, row := range rows {
		examples = append(examples, fmt.Sprintf("content_id=%d slug=%s workspace_revision_id=%d status=%s",
			row.ID, row.Slug, row.WorkspaceRevisionID, row.RevisionStatus))
	}
	return fmt.Errorf("full rebuild targets active workspace revision %d, but published content exists outside that revision chain; publish the newer workspace revision or pass workspace_revision_id explicitly: %s",
		activeRevisionID, strings.Join(examples, "; "))
}

func strOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func isMissingContentTableErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "contents") &&
		(strings.Contains(msg, "no such table") || strings.Contains(msg, "doesn't exist"))
}
