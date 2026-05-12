package workspace

import (
	"context"
	"strings"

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

		return tx.Model(&SiteWorkspace{}).
			Where("id = ?", rev.WorkspaceID).
			Update("active_revision_id", rev.ID).Error
	})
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
	err := s.db.WithContext(ctx).Model(&WorkspaceRevision{}).Where("id = ?", *revisionID).Update("status", status).Error
	if isMissingWorkspaceTableErr(err) {
		return nil
	}
	return err
}
