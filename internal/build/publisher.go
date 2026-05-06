package build

import (
	"cms/pkg/mq"
	"context"
	"fmt"
	"log"
	"time"

	"gorm.io/gorm"
)

// prefetchBuildPayload fetches all data the builder needs so it can run
// without querying the database itself. Called just before MQ publish.
func prefetchBuildPayload(db *gorm.DB, tenantID uint64) (*mq.BuildPayload, error) {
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
	type contentRow struct {
		ID            uint64     `gorm:"column:id"`
		Title         string     `gorm:"column:title"`
		Slug          string     `gorm:"column:slug"`
		Type          string     `gorm:"column:type"`
		Excerpt       string     `gorm:"column:excerpt"`
		CoverImage    string     `gorm:"column:cover_image"`
		AuthorID      uint64     `gorm:"column:author_id"`
		AuthorName    string     `gorm:"column:author_name"`
		AuthorAvatar  string     `gorm:"column:avatar_url"`
		Status        string     `gorm:"column:status"`
		Visibility    string     `gorm:"column:visibility"`
		RequiredTier  string     `gorm:"column:required_tier"`
		Language      string     `gorm:"column:language"`
		Layout        string     `gorm:"column:layout"`
		MetaJSON      string     `gorm:"column:meta_json"`
		Version       int        `gorm:"column:version"`
		PublishedAt   *time.Time `gorm:"column:published_at"`
		UpdatedAt     time.Time  `gorm:"column:updated_at"`
		BlockFilePath string     `gorm:"column:block_file_path"`
	}
	var contentRows []contentRow
	if err := db.Raw(`
		SELECT c.id, c.title, c.slug, c.type,
		    COALESCE(c.excerpt,'') AS excerpt,
		    COALESCE(c.cover_image_url,'') AS cover_image,
		    c.author_id, COALESCE(u.display_name,'') AS author_name,
		    COALESCE(u.avatar_url,'') AS avatar_url,
		    c.status, c.visibility,
		    COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(c.access_policy,'$.required_tier')),'null'),
		             NULLIF(JSON_UNQUOTE(JSON_EXTRACT(c.pricing_rule,'$.required_tier')),'null'),'') AS required_tier,
		    COALESCE(c.language,'') AS language, c.version,
		    COALESCE(c.layout,'') AS layout,
		    COALESCE(c.meta_json,'') AS meta_json,
		    c.published_at, c.updated_at, COALESCE(c.block_file_path,'') AS block_file_path
		FROM contents c
		LEFT JOIN users u ON u.id = c.author_id
		WHERE c.status = 'published' AND c.tenant_id = ?
		ORDER BY c.published_at DESC`, tenantID).Scan(&contentRows).Error; err != nil {
		return nil, fmt.Errorf("query contents: %w", err)
	}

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
			ID: r.ID, Title: r.Title, Slug: r.Slug, Type: r.Type, Excerpt: r.Excerpt,
			CoverImage: r.CoverImage, AuthorID: r.AuthorID, AuthorName: r.AuthorName,
			AuthorAvatar: r.AuthorAvatar, Status: r.Status, Visibility: r.Visibility,
			RequiredTier: r.RequiredTier, Language: r.Language, Version: r.Version,
			Layout: r.Layout, MetaJSON: r.MetaJSON,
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
	    COUNT(cc.content_id) AS count
	    FROM categories c
	    LEFT JOIN content_categories cc ON cc.category_id = c.id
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
	db.Raw(`SELECT t.id, t.name, t.slug, COUNT(ct.content_id) AS count
	    FROM tags t
	    LEFT JOIN content_tags ct ON ct.tag_id = t.id
	    WHERE t.tenant_id = ? GROUP BY t.id ORDER BY t.name`, tenantID).Scan(&siteTagRows)
	for _, r := range siteTagRows {
		payload.Tags = append(payload.Tags,
			mq.TagPayload{ID: r.ID, Name: r.Name, Slug: r.Slug, Count: r.Count})
	}

	// ── Active tier plans ─────────────────────────────────────────────────────
	type tierRow struct {
		Slug      string `gorm:"column:slug"`
		TierLevel uint   `gorm:"column:tier_level"`
	}
	var tierRows []tierRow
	db.Raw(`SELECT slug, tier_level FROM visitor_plans
	    WHERE tenant_id = ? AND status = 'active'`, tenantID).Scan(&tierRows)
	if len(tierRows) > 0 {
		payload.TierLevels = make(map[string]uint, len(tierRows))
		for _, r := range tierRows {
			payload.TierLevels[r.Slug] = r.TierLevel
		}
	}

	return payload, nil
}

// BuildPublisher is used by the API server to enqueue builds.
type BuildPublisher struct {
	db        *gorm.DB
	publisher *mq.Publisher
	enabled   bool // false = no-op (MQ not configured)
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

	// Create build_jobs record
	job := &BuildJob{
		TenantID:    tenantID,
		Status:      StatusQueued,
		Priority:    priority,
		Reason:      reason,
		GitMode:     gitMode,
		CommitHash:  o.commitHash,
		GitRepoURL:  o.gitRepoURL,
		GitBranch:   o.gitBranch,
		FullRebuild: o.fullRebuild,
	}
	if o.contentIDs != nil {
		job.ContentIDs = UintSlice(o.contentIDs)
	}

	// Dedup: merge with existing pending job for same tenant
	var existing BuildJob
	err := p.db.Where("tenant_id = ? AND status = ?", tenantID, StatusQueued).First(&existing).Error
	if err == nil {
		// Merge content IDs
		merged := mergeContentIDs([]uint64(existing.ContentIDs), o.contentIDs)
		updates := map[string]interface{}{
			"content_ids": UintSlice(merged),
			"reason":      reason,
		}
		if o.commitHash != nil {
			updates["commit_hash"] = o.commitHash
		}
		if o.fullRebuild {
			updates["full_rebuild"] = true
			updates["content_ids"] = nil
		}
		p.db.Model(&existing).Updates(updates)
		job = &existing
		job.ContentIDs = UintSlice(merged)
		log.Printf("[build] merged build for tenant %d into job %d", tenantID, existing.ID)
	} else {
		if err := p.db.Create(job).Error; err != nil {
			return 0, fmt.Errorf("create build job: %w", err)
		}
	}

	if !p.enabled {
		log.Printf("[build] MQ disabled, build job %d created but not published", job.ID)
		return job.ID, nil
	}

	// Pre-fetch all site data so the worker does not need DB access for content.
	var payload *mq.BuildPayload
	if tenantID > 0 {
		if p, prefetchErr := prefetchBuildPayload(p.db, tenantID); prefetchErr != nil {
			log.Printf("[build] WARNING: payload prefetch for tenant %d failed (worker will fall back to DB): %v",
				tenantID, prefetchErr)
		} else {
			payload = p
		}
	}

	// Publish to MQ
	msg := &mq.BuildMessage{
		BuildJobID:  job.ID,
		TenantID:    tenantID,
		Priority:    priority,
		Reason:      reason,
		ContentIDs:  o.contentIDs,
		FullRebuild: o.fullRebuild,
		GitMode:     gitMode,
		CommitHash:  strOrEmpty(o.commitHash),
		GitRepoURL:  strOrEmpty(o.gitRepoURL),
		GitBranch:   strOrEmpty(o.gitBranch),
		MaxRetry:    3,
		EnqueuedAt:  time.Now(),
		Payload:     payload,
	}

	if err := p.publisher.Publish(ctx, msg); err != nil {
		// Mark as mq_failed for compensation
		p.db.Model(job).Update("status", StatusMQFailed)
		return job.ID, fmt.Errorf("publish to MQ: %w", err)
	}

	return job.ID, nil
}

// BuildOption configures a PublishBuild call.
type BuildOption func(*buildOptions)

type buildOptions struct {
	contentIDs  []uint64
	commitHash  *string
	fullRebuild bool
	gitRepoURL  *string
	gitBranch   *string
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

func strOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
