package workspace

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

type CreateDraftRevisionInput struct {
	WorkspaceID        uint64
	TenantID           uint64
	ParentRevisionID   *uint64
	Source             string
	CreatedBy          *uint64
	InitialStoragePath string
}

func (s *Service) CreateDraftRevision(ctx context.Context, in CreateDraftRevisionInput) (*WorkspaceRevision, error) {
	if s.db == nil || in.WorkspaceID == 0 || in.TenantID == 0 {
		return nil, nil
	}
	var created *WorkspaceRevision
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var txErr error
		created, txErr = s.createDraftRevisionTx(ctx, tx, in)
		return txErr
	})
	if isMissingWorkspaceTableErr(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (s *Service) createDraftRevisionTx(ctx context.Context, tx *gorm.DB, in CreateDraftRevisionInput) (*WorkspaceRevision, error) {
	if tx == nil || in.WorkspaceID == 0 || in.TenantID == 0 {
		return nil, nil
	}
	source := strings.TrimSpace(in.Source)
	if source == "" {
		source = RevisionSourceEditor
	}
	storagePath := strings.TrimSpace(in.InitialStoragePath)
	if storagePath == "" {
		storagePath = "workspaces/revisions/draft-pending"
	}

	var latest WorkspaceRevision
	nextRevisionNo := uint64(1)
	err := tx.WithContext(ctx).Where("workspace_id = ?", in.WorkspaceID).Order("revision_no DESC").First(&latest).Error
	switch {
	case err == nil:
		nextRevisionNo = latest.RevisionNo + 1
	case err == gorm.ErrRecordNotFound:
	default:
		return nil, err
	}

	created := &WorkspaceRevision{
		WorkspaceID:      in.WorkspaceID,
		TenantID:         in.TenantID,
		RevisionNo:       nextRevisionNo,
		ParentRevisionID: in.ParentRevisionID,
		Source:           source,
		StoragePath:      storagePath,
		Status:           RevisionStatusDraft,
		CreatedBy:        in.CreatedBy,
	}
	if err := tx.WithContext(ctx).Create(created).Error; err != nil {
		return nil, err
	}
	return created, nil
}

func (s *Service) CreateDraftRevisionForTenant(
	ctx context.Context,
	tenantID uint64,
	source string,
	createdBy *uint64,
) (*SiteWorkspace, *WorkspaceRevision, error) {
	if s.db == nil || tenantID == 0 {
		return nil, nil, nil
	}

	var ws *SiteWorkspace
	var draft *WorkspaceRevision
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, rowErr := s.loadBootstrapRow(ctx, tx, tenantID)
		if rowErr != nil {
			return rowErr
		}

		var ensureErr error
		ws, _, ensureErr = s.ensureBootstrapWorkspaceTx(ctx, tx, row)
		if ensureErr != nil {
			return ensureErr
		}
		if ws == nil {
			return nil
		}

		parentRevisionID := ws.ActiveRevisionID
		draft, ensureErr = s.findReusableDraftRevisionTx(ctx, tx, ws.ID, parentRevisionID, source)
		if ensureErr != nil {
			return ensureErr
		}
		if draft != nil {
			if _, ensureErr = s.ensureRevisionStorageTx(ctx, tx, row.Slug, draft); ensureErr != nil {
				return ensureErr
			}
			if _, ensureErr = s.ensureBootstrapLayersTx(ctx, tx, row, draft); ensureErr != nil {
				return ensureErr
			}
			return nil
		}

		draft, ensureErr = s.createDraftRevisionTx(ctx, tx, CreateDraftRevisionInput{
			WorkspaceID:      ws.ID,
			TenantID:         tenantID,
			ParentRevisionID: parentRevisionID,
			Source:           source,
			CreatedBy:        createdBy,
		})
		if ensureErr != nil {
			return ensureErr
		}
		if draft == nil {
			return nil
		}

		if _, ensureErr = s.ensureRevisionStorageTx(ctx, tx, row.Slug, draft); ensureErr != nil {
			return ensureErr
		}
		if _, ensureErr = s.ensureBootstrapLayersTx(ctx, tx, row, draft); ensureErr != nil {
			return ensureErr
		}
		return nil
	})
	if isMissingWorkspaceTableErr(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	return ws, draft, nil
}

func (s *Service) findReusableDraftRevisionTx(
	ctx context.Context,
	tx *gorm.DB,
	workspaceID uint64,
	parentRevisionID *uint64,
	source string,
) (*WorkspaceRevision, error) {
	if tx == nil || workspaceID == 0 {
		return nil, nil
	}
	statuses := []string{
		RevisionStatusDraft,
		RevisionStatusBuilding,
		RevisionStatusMaterialized,
		RevisionStatusBuilt,
		RevisionStatusVerified,
		RevisionStatusPreviewed,
	}
	query := tx.WithContext(ctx).
		Where("workspace_id = ? AND source = ? AND status IN ?", workspaceID, strings.TrimSpace(source), statuses)
	if parentRevisionID != nil && *parentRevisionID > 0 {
		query = query.Where("parent_revision_id = ?", *parentRevisionID)
	} else {
		query = query.Where("parent_revision_id IS NULL")
	}
	var rev WorkspaceRevision
	if err := query.Order("revision_no DESC").First(&rev).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &rev, nil
}

func (s *Service) MarkRevisionPreviewed(ctx context.Context, revisionID *uint64) error {
	return s.updateRevisionStatus(ctx, revisionID, RevisionStatusPreviewed)
}

func (s *Service) RollbackToRevision(ctx context.Context, revisionID *uint64) error {
	if s.db == nil || revisionID == nil || *revisionID == 0 {
		return nil
	}

	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var target WorkspaceRevision
		if err := tx.First(&target, *revisionID).Error; err != nil {
			return err
		}

		// Collect the currently-live revisions that this rollback archives. Their
		// published content must be re-pointed to the target revision; otherwise the
		// next build (scoped to the active revision chain) drops those articles and
		// they become "published but 404" on the static site.
		var archivedIDs []uint64
		if err := tx.Model(&WorkspaceRevision{}).
			Where("workspace_id = ? AND id <> ? AND status = ?", target.WorkspaceID, target.ID, RevisionStatusPublished).
			Pluck("id", &archivedIDs).Error; err != nil {
			return err
		}

		if err := tx.Model(&WorkspaceRevision{}).
			Where("workspace_id = ? AND id <> ? AND status = ?", target.WorkspaceID, target.ID, RevisionStatusPublished).
			Update("status", RevisionStatusArchived).Error; err != nil {
			return err
		}

		if len(archivedIDs) > 0 && target.TenantID > 0 {
			if err := tx.Table("contents").
				Where("tenant_id = ? AND status = 'published' AND workspace_revision_id IN ?", target.TenantID, archivedIDs).
				Update("workspace_revision_id", target.ID).Error; err != nil && !isMissingContentsTableErr(err) {
				return err
			}
		}

		if err := tx.Model(&WorkspaceRevision{}).
			Where("id = ?", target.ID).
			Update("status", RevisionStatusPublished).Error; err != nil {
			return err
		}

		if err := tx.Model(&SiteWorkspace{}).
			Where("id = ?", target.WorkspaceID).
			Update("active_revision_id", target.ID).Error; err != nil {
			return err
		}

		return nil
	})
}

func (s *Service) MustLoadWorkspace(ctx context.Context, workspaceID uint64) (*SiteWorkspace, error) {
	if s.db == nil || workspaceID == 0 {
		return nil, nil
	}
	var ws SiteWorkspace
	if err := s.db.WithContext(ctx).First(&ws, workspaceID).Error; err != nil {
		if isMissingWorkspaceTableErr(err) {
			return nil, nil
		}
		return nil, err
	}
	return &ws, nil
}

func (s *Service) MustLoadRevision(ctx context.Context, revisionID uint64) (*WorkspaceRevision, error) {
	if s.db == nil || revisionID == 0 {
		return nil, nil
	}
	var rev WorkspaceRevision
	if err := s.db.WithContext(ctx).First(&rev, revisionID).Error; err != nil {
		if isMissingWorkspaceTableErr(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("load revision %d: %w", revisionID, err)
	}
	return &rev, nil
}
