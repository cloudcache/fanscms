package moderation

import (
	"context"

	"cms/internal/siteconfig"

	"gorm.io/gorm"
)

// Resolver resolves whether content or comment moderation is required
// for a given tenant, implementing the three-layer cascade:
//
//	Layer 1: site_configs (platform global defaults)
//	Layer 2: tenants.content_moderation / comment_moderation (inherit / required / off)
//	Layer 3: final decision
type Resolver struct {
	siteConfigSvc *siteconfig.Service
	db            *gorm.DB
}

// NewResolver creates a moderation Resolver.
func NewResolver(db *gorm.DB, siteConfigSvc *siteconfig.Service) *Resolver {
	return &Resolver{db: db, siteConfigSvc: siteConfigSvc}
}

// tenantModeration holds the moderation fields we need from the tenants table.
type tenantModeration struct {
	ContentModeration string
	CommentModeration string
}

func (r *Resolver) loadTenantModeration(tenantID uint64) (*tenantModeration, error) {
	var tm tenantModeration
	err := r.db.Table("tenants").
		Select("content_moderation, comment_moderation").
		Where("id = ? AND deleted_at IS NULL", tenantID).
		Scan(&tm).Error
	if err != nil {
		return nil, err
	}
	return &tm, nil
}

// NeedsContentModeration returns true if content published by the given tenant
// must go through admin review.
//
// Resolution order:
//  1. If tenantID == 0 (platform/main site), use "platform.content_moderation"
//  2. If tenant.content_moderation == "required" → true
//  3. If tenant.content_moderation == "off" → false
//  4. If tenant.content_moderation == "inherit" → use "creator.content_moderation_default"
func (r *Resolver) NeedsContentModeration(ctx context.Context, tenantID uint64) bool {
	// Main site (tenantID == 0): use platform-level config directly
	if tenantID == 0 {
		return r.siteConfigSvc.GetBool(ctx, "platform.content_moderation", false)
	}

	tm, err := r.loadTenantModeration(tenantID)
	if err != nil {
		// On error, fail open (allow publish) to avoid blocking creators
		return false
	}

	switch tm.ContentModeration {
	case "required":
		return true
	case "off":
		return false
	default: // "inherit" or empty
		return r.siteConfigSvc.GetBool(ctx, "creator.content_moderation_default", false)
	}
}

// NeedsCommentModeration returns true if comments on the given tenant's content
// must go through admin review.
//
// Resolution order:
//  1. If tenantID == 0 (platform/main site), use "platform.comment_moderation"
//  2. If tenant.comment_moderation == "required" → true
//  3. If tenant.comment_moderation == "off" → false
//  4. If tenant.comment_moderation == "inherit" → use "creator.comment_moderation_default"
func (r *Resolver) NeedsCommentModeration(ctx context.Context, tenantID uint64) bool {
	if tenantID == 0 {
		return r.siteConfigSvc.GetBool(ctx, "platform.comment_moderation", false)
	}

	tm, err := r.loadTenantModeration(tenantID)
	if err != nil {
		return false
	}

	switch tm.CommentModeration {
	case "required":
		return true
	case "off":
		return false
	default:
		return r.siteConfigSvc.GetBool(ctx, "creator.comment_moderation_default", false)
	}
}
