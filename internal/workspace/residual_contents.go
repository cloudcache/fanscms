package workspace

import (
	"context"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

type ResidualLegacyContent struct {
	TenantID             uint64    `json:"tenant_id"`
	ActiveRevisionID     uint64    `json:"active_revision_id"`
	LegacyContentID      uint64    `json:"legacy_content_id"`
	LegacySlug           string    `json:"legacy_slug"`
	LegacyUpdatedAt      time.Time `json:"legacy_updated_at"`
	WorkspaceContentID   uint64    `json:"workspace_content_id"`
	WorkspaceSlug        string    `json:"workspace_slug"`
	WorkspaceRevisionID  uint64    `json:"workspace_revision_id"`
	WorkspaceLogicalPath string    `json:"workspace_logical_path,omitempty"`
	Title                string    `json:"title"`
	Type                 string    `json:"type"`
	Language             string    `json:"language"`
	AuthorID             uint64    `json:"author_id"`
	Reason               string    `json:"reason"`
}

type residualContentRow struct {
	ID                  uint64    `gorm:"column:id"`
	TenantID            uint64    `gorm:"column:tenant_id"`
	Title               string    `gorm:"column:title"`
	Slug                string    `gorm:"column:slug"`
	Type                string    `gorm:"column:type"`
	Language            string    `gorm:"column:language"`
	AuthorID            uint64    `gorm:"column:author_id"`
	ContentHash         string    `gorm:"column:content_hash"`
	Excerpt             string    `gorm:"column:excerpt"`
	UpdatedAt           time.Time `gorm:"column:updated_at"`
	LogicalPath         string    `gorm:"column:logical_path"`
	SourcePath          string    `gorm:"column:source_path"`
	WorkspaceRevisionID *uint64   `gorm:"column:workspace_revision_id"`
}

type residualWorkspaceContext struct {
	TenantID         uint64 `gorm:"column:tenant_id"`
	ActiveRevisionID uint64 `gorm:"column:active_revision_id"`
}

func (s *Service) ScanResidualLegacyContents(ctx context.Context, tenantID uint64) ([]ResidualLegacyContent, error) {
	if s == nil || s.db == nil {
		return nil, nil
	}
	var results []ResidualLegacyContent
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var workspaces []residualWorkspaceContext
		query := tx.Raw(`SELECT tenant_id, COALESCE(active_revision_id, 0) AS active_revision_id FROM tenant_site_workspaces`)
		if tenantID > 0 {
			query = tx.Raw(`SELECT tenant_id, COALESCE(active_revision_id, 0) AS active_revision_id FROM tenant_site_workspaces WHERE tenant_id = ?`, tenantID)
		}
		if err := query.Scan(&workspaces).Error; err != nil {
			if isMissingWorkspaceTableErr(err) {
				return nil
			}
			return err
		}
		for _, ws := range workspaces {
			if ws.TenantID == 0 || ws.ActiveRevisionID == 0 {
				continue
			}
			revisionIDs, err := collectRevisionChainIDsTx(ctx, tx, ws.ActiveRevisionID)
			if err != nil {
				return err
			}
			if len(revisionIDs) == 0 {
				continue
			}
			matches, err := findShadowedLegacyPublishedContentsTx(ctx, tx, ws.TenantID, ws.ActiveRevisionID, revisionIDs)
			if err != nil {
				return err
			}
			results = append(results, matches...)
		}
		return nil
	})
	if isMissingWorkspaceTableErr(err) {
		return nil, nil
	}
	return results, err
}

func findShadowedLegacyPublishedContentsTx(ctx context.Context, tx *gorm.DB, tenantID uint64, activeRevisionID uint64, revisionIDs []uint64) ([]ResidualLegacyContent, error) {
	if tx == nil || tenantID == 0 || len(revisionIDs) == 0 {
		return nil, nil
	}

	var workspaceRows []residualContentRow
	err := tx.WithContext(ctx).Raw(`
		SELECT id, tenant_id, title, slug, type, COALESCE(language,'') AS language, author_id,
		       COALESCE(content_hash,'') AS content_hash,
		       COALESCE(excerpt,'') AS excerpt,
		       updated_at,
		       COALESCE(logical_path,'') AS logical_path,
		       COALESCE(source_path,'') AS source_path,
		       workspace_revision_id
		FROM contents
		WHERE tenant_id = ?
		  AND status = 'published'
		  AND deleted_at IS NULL
		  AND workspace_revision_id IN ?
	`, tenantID, revisionIDs).Scan(&workspaceRows).Error
	if isMissingContentsTableErr(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(workspaceRows) == 0 {
		return nil, nil
	}

	workspaceCounts := map[string]int{}
	workspaceNewest := map[string]time.Time{}
	workspaceHashes := map[string]map[string]uint64{}
	workspaceExcerpts := map[string]map[string]uint64{}
	workspaceSingles := map[string]residualContentRow{}
	for _, row := range workspaceRows {
		key := legacyShadowKey(row.Title, row.Type, row.Language, row.AuthorID)
		if key == "" {
			continue
		}
		workspaceCounts[key]++
		if workspaceNewest[key].IsZero() || row.UpdatedAt.After(workspaceNewest[key]) {
			workspaceNewest[key] = row.UpdatedAt
		}
		if workspaceCounts[key] == 1 {
			workspaceSingles[key] = row
		}
		if hash := strings.TrimSpace(row.ContentHash); hash != "" {
			if workspaceHashes[key] == nil {
				workspaceHashes[key] = map[string]uint64{}
			}
			workspaceHashes[key][hash] = row.ID
		}
		if excerpt := normalizeLegacyExcerpt(row.Excerpt); excerpt != "" {
			if workspaceExcerpts[key] == nil {
				workspaceExcerpts[key] = map[string]uint64{}
			}
			workspaceExcerpts[key][excerpt] = row.ID
		}
	}

	var legacyRows []residualContentRow
	err = tx.WithContext(ctx).Raw(`
		SELECT id, tenant_id, title, slug, type, COALESCE(language,'') AS language, author_id,
		       COALESCE(content_hash,'') AS content_hash,
		       COALESCE(excerpt,'') AS excerpt,
		       updated_at,
		       COALESCE(logical_path,'') AS logical_path,
		       COALESCE(source_path,'') AS source_path,
		       workspace_revision_id
		FROM contents
		WHERE tenant_id = ?
		  AND status = 'published'
		  AND deleted_at IS NULL
		  AND workspace_revision_id IS NULL
		  AND COALESCE(logical_path,'') = ''
		  AND COALESCE(source_path,'') = ''
	`, tenantID).Scan(&legacyRows).Error
	if isMissingContentsTableErr(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(legacyRows) == 0 {
		return nil, nil
	}

	legacyCounts := map[string]int{}
	for _, row := range legacyRows {
		if key := legacyShadowKey(row.Title, row.Type, row.Language, row.AuthorID); key != "" {
			legacyCounts[key]++
		}
	}

	out := make([]ResidualLegacyContent, 0)
	for _, row := range legacyRows {
		key := legacyShadowKey(row.Title, row.Type, row.Language, row.AuthorID)
		if key == "" || workspaceCounts[key] == 0 {
			continue
		}
		newestWorkspace := workspaceNewest[key]
		if !newestWorkspace.IsZero() && row.UpdatedAt.After(newestWorkspace) {
			continue
		}

		reason := ""
		workspaceID := uint64(0)
		workspaceSlug := ""
		workspaceRevisionID := uint64(0)
		workspaceLogicalPath := ""

		hash := strings.TrimSpace(row.ContentHash)
		if hash != "" {
			if matchedID, ok := workspaceHashes[key][hash]; ok {
				reason = "content_hash_match"
				workspaceID = matchedID
			}
		}
		if reason == "" {
			excerpt := normalizeLegacyExcerpt(row.Excerpt)
			if excerpt != "" {
				if matchedID, ok := workspaceExcerpts[key][excerpt]; ok {
					reason = "excerpt_match"
					workspaceID = matchedID
				}
			}
		}
		if reason == "" && workspaceCounts[key] == 1 && legacyCounts[key] == 1 {
			reason = "single_pair_same_title_type_author"
			workspaceID = workspaceSingles[key].ID
		}
		if reason == "" {
			continue
		}

		workspaceRow := workspaceSingles[key]
		if workspaceID != 0 {
			for _, candidate := range workspaceRows {
				if candidate.ID == workspaceID {
					workspaceRow = candidate
					break
				}
			}
		}
		workspaceSlug = workspaceRow.Slug
		workspaceLogicalPath = workspaceRow.LogicalPath
		if workspaceRow.WorkspaceRevisionID != nil {
			workspaceRevisionID = *workspaceRow.WorkspaceRevisionID
		}

		out = append(out, ResidualLegacyContent{
			TenantID:             tenantID,
			ActiveRevisionID:     activeRevisionID,
			LegacyContentID:      row.ID,
			LegacySlug:           row.Slug,
			LegacyUpdatedAt:      row.UpdatedAt,
			WorkspaceContentID:   workspaceRow.ID,
			WorkspaceSlug:        workspaceSlug,
			WorkspaceRevisionID:  workspaceRevisionID,
			WorkspaceLogicalPath: workspaceLogicalPath,
			Title:                row.Title,
			Type:                 row.Type,
			Language:             row.Language,
			AuthorID:             row.AuthorID,
			Reason:               reason,
		})
	}
	return out, nil
}

func collectRevisionChainIDsTx(ctx context.Context, tx *gorm.DB, revisionID uint64) ([]uint64, error) {
	if tx == nil || revisionID == 0 {
		return nil, nil
	}
	type revisionLink struct {
		ID               uint64  `gorm:"column:id"`
		ParentRevisionID *uint64 `gorm:"column:parent_revision_id"`
	}
	out := make([]uint64, 0, 4)
	seen := map[uint64]bool{}
	current := revisionID
	for current > 0 && !seen[current] {
		seen[current] = true
		out = append(out, current)
		var row revisionLink
		err := tx.WithContext(ctx).Raw(`SELECT id, parent_revision_id FROM tenant_workspace_revisions WHERE id = ? LIMIT 1`, current).Scan(&row).Error
		if isMissingWorkspaceTableErr(err) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		if row.ID == 0 || row.ParentRevisionID == nil || *row.ParentRevisionID == 0 {
			break
		}
		current = *row.ParentRevisionID
	}
	return out, nil
}

func legacyShadowKey(title, contentType, language string, authorID uint64) string {
	normalizedTitle := strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(title))), " ")
	if normalizedTitle == "" {
		return ""
	}
	return normalizedTitle + "|" + normalizeLegacyTypeFamily(contentType) + "|" + strings.ToLower(strings.TrimSpace(language)) + "|" + strconv.FormatUint(authorID, 10)
}

func normalizeLegacyTypeFamily(contentType string) string {
	switch strings.ToLower(strings.TrimSpace(contentType)) {
	case "article", "post":
		return "post"
	default:
		return strings.ToLower(strings.TrimSpace(contentType))
	}
}

func normalizeLegacyExcerpt(excerpt string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(excerpt))), " ")
}

func isMissingContentsTableErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "contents") &&
		(strings.Contains(msg, "no such table") || strings.Contains(msg, "doesn't exist"))
}
