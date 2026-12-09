package workspace

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"
)

type RevisionArtifacts struct {
	SummaryJSON   *string
	ManifestJSON  *string
	WorkspaceHash *string
}

func (s *Service) MarkRevisionBuilding(ctx context.Context, revisionID *uint64) error {
	return s.updateRevisionStatus(ctx, revisionID, RevisionStatusBuilding)
}

func (s *Service) MarkRevisionMaterialized(ctx context.Context, revisionID *uint64) error {
	return s.updateRevisionStatus(ctx, revisionID, RevisionStatusMaterialized)
}

func (s *Service) MarkRevisionBuilt(ctx context.Context, revisionID *uint64) error {
	return s.updateRevisionStatus(ctx, revisionID, RevisionStatusBuilt)
}

func (s *Service) MarkRevisionVerified(ctx context.Context, revisionID *uint64) error {
	return s.updateRevisionStatus(ctx, revisionID, RevisionStatusVerified)
}

func (s *Service) MarkRevisionFailed(ctx context.Context, revisionID *uint64) error {
	return s.updateRevisionStatus(ctx, revisionID, RevisionStatusFailed)
}

func (s *Service) PublishRevision(ctx context.Context, revisionID *uint64, artifacts *RevisionArtifacts) error {
	if s.db == nil || revisionID == nil || *revisionID == 0 {
		return nil
	}

	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rev WorkspaceRevision
		if err := tx.First(&rev, *revisionID).Error; err != nil {
			return err
		}

		// Monotonic publish guard: never move the active pointer backwards to an
		// older revision because a stale build finished later. An explicit rollback
		// sets active_revision_id to the target BEFORE building, so here rev is the
		// active one and the guard does not interfere.
		var ws SiteWorkspace
		if err := tx.First(&ws, rev.WorkspaceID).Error; err != nil {
			return err
		}
		if ws.ActiveRevisionID != nil && *ws.ActiveRevisionID != rev.ID {
			var active WorkspaceRevision
			if err := tx.First(&active, *ws.ActiveRevisionID).Error; err == nil && active.RevisionNo > rev.RevisionNo {
				// A newer revision is already live; ignore this stale publish.
				return nil
			}
		}

		updates := map[string]interface{}{
			"status": RevisionStatusPublished,
		}
		if artifacts != nil {
			if artifacts.SummaryJSON != nil {
				updates["summary_json"] = *artifacts.SummaryJSON
			}
			if artifacts.ManifestJSON != nil {
				updates["manifest_json"] = *artifacts.ManifestJSON
			}
			if artifacts.WorkspaceHash != nil {
				updates["workspace_hash"] = *artifacts.WorkspaceHash
			}
		}
		if err := tx.Model(&WorkspaceRevision{}).Where("id = ?", rev.ID).Updates(updates).Error; err != nil {
			return err
		}

		if err := tx.Model(&WorkspaceRevision{}).
			Where("workspace_id = ? AND id <> ? AND status = ?", rev.WorkspaceID, rev.ID, RevisionStatusPublished).
			Update("status", RevisionStatusArchived).Error; err != nil {
			return err
		}

		if err := tx.Model(&SiteWorkspace{}).
			Where("id = ?", rev.WorkspaceID).
			Update("active_revision_id", rev.ID).Error; err != nil {
			return err
		}

		return s.archiveShadowedLegacyPublishedContentsTx(ctx, tx, &rev)
	})
}

func (s *Service) archiveShadowedLegacyPublishedContentsTx(ctx context.Context, tx *gorm.DB, rev *WorkspaceRevision) error {
	if tx == nil || rev == nil || rev.ID == 0 || rev.TenantID == 0 {
		return nil
	}

	revisionIDs, err := collectRevisionChainIDsTx(ctx, tx, rev.ID)
	if err != nil {
		return err
	}
	if len(revisionIDs) == 0 {
		return nil
	}
	matches, err := findShadowedLegacyPublishedContentsTx(ctx, tx, rev.TenantID, rev.ID, revisionIDs)
	if err != nil {
		return err
	}
	archiveIDs := make([]uint64, 0, len(matches))
	for _, match := range matches {
		archiveIDs = append(archiveIDs, match.LegacyContentID)
	}
	if len(archiveIDs) == 0 {
		return nil
	}

	return tx.WithContext(ctx).Table("contents").
		Where("id IN ?", archiveIDs).
		Updates(map[string]interface{}{
			"status":     RevisionStatusArchived,
			"updated_at": time.Now(),
		}).Error
}

func (s *Service) UpdateRevisionArtifacts(ctx context.Context, revisionID *uint64, artifacts *RevisionArtifacts) error {
	if s.db == nil || revisionID == nil || *revisionID == 0 || artifacts == nil {
		return nil
	}
	updates := map[string]interface{}{}
	if artifacts.SummaryJSON != nil {
		updates["summary_json"] = *artifacts.SummaryJSON
	}
	if artifacts.ManifestJSON != nil {
		updates["manifest_json"] = *artifacts.ManifestJSON
	}
	if artifacts.WorkspaceHash != nil {
		updates["workspace_hash"] = *artifacts.WorkspaceHash
	}
	if len(updates) == 0 {
		return nil
	}
	err := s.db.WithContext(ctx).Model(&WorkspaceRevision{}).Where("id = ?", *revisionID).Updates(updates).Error
	if isMissingWorkspaceTableErr(err) {
		return nil
	}
	return err
}

func (s *Service) updateRevisionStatus(ctx context.Context, revisionID *uint64, status string) error {
	if s.db == nil || revisionID == nil || *revisionID == 0 || strings.TrimSpace(status) == "" {
		return nil
	}
	q := s.db.WithContext(ctx).Model(&WorkspaceRevision{}).Where("id = ?", *revisionID)
	// Never downgrade a live/archived revision through an intermediate or failure
	// transition. A stale preview/failed build for the same revision must not
	// rewrite a status that PublishRevision already advanced.
	switch status {
	case RevisionStatusBuilding, RevisionStatusMaterialized, RevisionStatusBuilt,
		RevisionStatusVerified, RevisionStatusPreviewed, RevisionStatusFailed:
		q = q.Where("status NOT IN ?", []string{RevisionStatusPublished, RevisionStatusArchived})
	}
	err := q.Update("status", status).Error
	if isMissingWorkspaceTableErr(err) {
		return nil
	}
	return err
}
