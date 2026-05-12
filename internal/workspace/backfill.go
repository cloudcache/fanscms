package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gorm.io/gorm"
)

type BackfillOptions struct {
	TenantID uint64
	Limit    int
	DryRun   bool
}

type BackfillResult struct {
	TenantID            uint64
	Slug                string
	WorkspaceID         uint64
	RevisionID          uint64
	Changed             bool
	WorkspaceCreated    bool
	RevisionCreated     bool
	RevisionActivated   bool
	StorageEnsured      bool
	LayersEnsured       int
	WorkspaceMode       string
	WorkspaceSourceType string
}

type BackfillReport struct {
	Scanned int
	Changed int
	Skipped int
	Failed  int
	Results []BackfillResult
}

type ensureBootstrapOutcome struct {
	WorkspaceCreated  bool
	RevisionCreated   bool
	RevisionActivated bool
	StorageEnsured    bool
	LayersEnsured     int
	WorkspaceUpdated  bool
}

type backfillTenantScanRow struct {
	TenantID uint64 `gorm:"column:tenant_id"`
	Slug     string `gorm:"column:slug"`
}

var errDryRunRollback = errors.New("workspace backfill dry-run rollback")

func (o ensureBootstrapOutcome) changed() bool {
	return o.WorkspaceCreated || o.RevisionCreated || o.RevisionActivated || o.StorageEnsured || o.LayersEnsured > 0 || o.WorkspaceUpdated
}

func (s *Service) BackfillTenantWorkspaces(ctx context.Context, opts BackfillOptions) (*BackfillReport, error) {
	if s.db == nil {
		return nil, fmt.Errorf("workspace: db is nil")
	}

	tenants, err := s.listBackfillTenants(ctx, opts)
	if err != nil {
		if isMissingWorkspaceTableErr(err) {
			return &BackfillReport{}, nil
		}
		return nil, err
	}

	report := &BackfillReport{
		Results: make([]BackfillResult, 0, len(tenants)),
	}

	for _, tenantRow := range tenants {
		report.Scanned++
		result, backfillErr := s.backfillTenantWorkspace(ctx, tenantRow.TenantID, opts.DryRun)
		if backfillErr != nil {
			report.Failed++
			return report, fmt.Errorf("workspace backfill tenant %d: %w", tenantRow.TenantID, backfillErr)
		}
		report.Results = append(report.Results, result)
		if result.Changed {
			report.Changed++
		} else {
			report.Skipped++
		}
	}

	return report, nil
}

func (s *Service) listBackfillTenants(ctx context.Context, opts BackfillOptions) ([]backfillTenantScanRow, error) {
	query := `
		SELECT t.id AS tenant_id, t.slug
		FROM tenants t
		WHERE t.deleted_at IS NULL
	`
	args := make([]interface{}, 0, 2)
	if opts.TenantID > 0 {
		query += ` AND t.id = ?`
		args = append(args, opts.TenantID)
	}
	query += ` ORDER BY t.id ASC`
	if opts.Limit > 0 {
		query += ` LIMIT ?`
		args = append(args, opts.Limit)
	}

	var rows []backfillTenantScanRow
	if err := s.db.WithContext(ctx).Raw(query, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *Service) backfillTenantWorkspace(ctx context.Context, tenantID uint64, dryRun bool) (BackfillResult, error) {
	var result BackfillResult
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, rowErr := s.loadBootstrapRow(ctx, tx, tenantID)
		if rowErr != nil {
			return rowErr
		}

		ws, rev, outcome, ensureErr := s.ensureBootstrapWorkspaceStateTx(ctx, tx, row)
		if ensureErr != nil {
			return ensureErr
		}

		result = BackfillResult{
			TenantID:            row.TenantID,
			Slug:                row.Slug,
			WorkspaceID:         ws.ID,
			RevisionID:          rev.ID,
			Changed:             outcome.changed(),
			WorkspaceCreated:    outcome.WorkspaceCreated,
			RevisionCreated:     outcome.RevisionCreated,
			RevisionActivated:   outcome.RevisionActivated,
			StorageEnsured:      outcome.StorageEnsured,
			LayersEnsured:       outcome.LayersEnsured,
			WorkspaceMode:       ws.Mode,
			WorkspaceSourceType: ws.SourceType,
		}

		if dryRun {
			return errDryRunRollback
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, errDryRunRollback) {
			return result, nil
		}
		if isMissingWorkspaceTableErr(err) {
			return result, nil
		}
		return result, err
	}
	return result, nil
}

func (s *Service) ensureBootstrapWorkspaceStateTx(ctx context.Context, tx *gorm.DB, row *bootstrapTenantRow) (*SiteWorkspace, *WorkspaceRevision, ensureBootstrapOutcome, error) {
	outcome := ensureBootstrapOutcome{}
	var ws SiteWorkspace
	err := tx.WithContext(ctx).Where("tenant_id = ?", row.TenantID).First(&ws).Error
	if err != nil && err != gorm.ErrRecordNotFound {
		return nil, nil, outcome, err
	}
	if err == gorm.ErrRecordNotFound {
		baseThemeName := row.ThemeName
		ws = SiteWorkspace{
			TenantID:        row.TenantID,
			Mode:            themeModeToWorkspaceMode(row.ThemeMode),
			SourceType:      themeModeToSourceType(row.ThemeMode),
			BaseThemeID:     row.ThemeID,
			WorkspaceStatus: WorkspaceStatusActive,
		}
		if baseThemeName != "" {
			ws.BaseThemeName = &baseThemeName
		}
		if createErr := tx.WithContext(ctx).Create(&ws).Error; createErr != nil {
			return nil, nil, outcome, createErr
		}
		outcome.WorkspaceCreated = true
	} else {
		updates := map[string]interface{}{}
		expectedMode := themeModeToWorkspaceMode(row.ThemeMode)
		expectedSourceType := themeModeToSourceType(row.ThemeMode)
		if strings.TrimSpace(ws.Mode) == "" {
			updates["mode"] = expectedMode
			ws.Mode = expectedMode
		}
		if strings.TrimSpace(ws.SourceType) == "" {
			updates["source_type"] = expectedSourceType
			ws.SourceType = expectedSourceType
		}
		if ws.BaseThemeName == nil && strings.TrimSpace(row.ThemeName) != "" {
			updates["base_theme_name"] = row.ThemeName
			ws.BaseThemeName = &row.ThemeName
		}
		if ws.BaseThemeID == nil && row.ThemeID != nil {
			updates["base_theme_id"] = row.ThemeID
			ws.BaseThemeID = row.ThemeID
		}
		if len(updates) > 0 {
			if saveErr := tx.WithContext(ctx).Model(&SiteWorkspace{}).Where("id = ?", ws.ID).Updates(updates).Error; saveErr != nil {
				return nil, nil, outcome, saveErr
			}
			outcome.WorkspaceUpdated = true
		}
	}

	rev, activated, revisionCreated, revErr := s.ensureActiveRevisionTx(ctx, tx, &ws, row)
	if revErr != nil {
		return nil, nil, outcome, revErr
	}
	outcome.RevisionActivated = activated
	outcome.RevisionCreated = revisionCreated

	storageEnsured, storageErr := s.ensureRevisionStorageTx(ctx, tx, row.Slug, rev)
	if storageErr != nil {
		return nil, nil, outcome, storageErr
	}
	outcome.StorageEnsured = storageEnsured

	layersEnsured, layerErr := s.ensureBootstrapLayersTx(ctx, tx, row, rev)
	if layerErr != nil {
		return nil, nil, outcome, layerErr
	}
	outcome.LayersEnsured = layersEnsured

	return &ws, rev, outcome, nil
}

func (s *Service) ensureActiveRevisionTx(ctx context.Context, tx *gorm.DB, ws *SiteWorkspace, row *bootstrapTenantRow) (*WorkspaceRevision, bool, bool, error) {
	if ws.ActiveRevisionID != nil && *ws.ActiveRevisionID > 0 {
		var rev WorkspaceRevision
		if err := tx.WithContext(ctx).First(&rev, *ws.ActiveRevisionID).Error; err == nil {
			return &rev, false, false, nil
		}
	}

	var latest WorkspaceRevision
	if err := tx.WithContext(ctx).Where("workspace_id = ?", ws.ID).Order("revision_no DESC").First(&latest).Error; err == nil {
		ws.ActiveRevisionID = &latest.ID
		if saveErr := tx.WithContext(ctx).Model(&SiteWorkspace{}).Where("id = ?", ws.ID).Update("active_revision_id", latest.ID).Error; saveErr != nil {
			return nil, false, false, saveErr
		}
		return &latest, true, false, nil
	} else if err != gorm.ErrRecordNotFound {
		return nil, false, false, err
	}

	storagePath := filepath.Join("workspaces", "revisions", "bootstrap-pending")
	rev := WorkspaceRevision{
		WorkspaceID: ws.ID,
		TenantID:    row.TenantID,
		RevisionNo:  1,
		Source:      RevisionSourceBootstrap,
		StoragePath: storagePath,
		Status:      RevisionStatusReady,
	}
	if createErr := tx.WithContext(ctx).Create(&rev).Error; createErr != nil {
		return nil, false, false, createErr
	}
	ws.ActiveRevisionID = &rev.ID
	if saveErr := tx.WithContext(ctx).Model(&SiteWorkspace{}).Where("id = ?", ws.ID).Update("active_revision_id", rev.ID).Error; saveErr != nil {
		return nil, false, false, saveErr
	}
	return &rev, true, true, nil
}

func (s *Service) ensureRevisionStorageTx(ctx context.Context, tx *gorm.DB, slug string, rev *WorkspaceRevision) (bool, error) {
	if s.fs == nil || strings.TrimSpace(slug) == "" || rev == nil {
		return false, nil
	}
	if _, err := s.fs.EnsureDirs(slug); err != nil {
		return false, err
	}
	root, err := s.fs.EnsureWorkspaceRevisionDirs(slug, rev.ID)
	if err != nil {
		return false, err
	}
	needsUpdate := strings.TrimSpace(rev.StoragePath) == "" || rev.StoragePath != root
	if !needsUpdate {
		if _, statErr := os.Stat(root); statErr != nil {
			needsUpdate = true
		}
	}
	if !needsUpdate {
		return false, nil
	}
	if saveErr := tx.WithContext(ctx).Model(&WorkspaceRevision{}).Where("id = ?", rev.ID).Update("storage_path", root).Error; saveErr != nil {
		return false, saveErr
	}
	rev.StoragePath = root
	return true, nil
}

func (s *Service) ensureBootstrapLayersTx(ctx context.Context, tx *gorm.DB, row *bootstrapTenantRow, rev *WorkspaceRevision) (int, error) {
	var layers []WorkspaceLayer
	if err := tx.WithContext(ctx).Where("revision_id = ?", rev.ID).Find(&layers).Error; err != nil {
		return 0, err
	}

	hasBase := false
	hasOverlay := false
	for _, layer := range layers {
		switch layer.LayerType {
		case LayerTypeBaseTheme:
			hasBase = true
		case LayerTypeTenantOverlay:
			hasOverlay = true
		}
	}

	toCreate := make([]WorkspaceLayer, 0, 2)
	if !hasBase {
		base := WorkspaceLayer{
			RevisionID:  rev.ID,
			TenantID:    row.TenantID,
			LayerType:   LayerTypeBaseTheme,
			MountTarget: "/",
			Priority:    100,
			ReadOnly:    true,
		}
		if strings.TrimSpace(row.ThemeName) != "" {
			base.SourceRef = &row.ThemeName
		}
		toCreate = append(toCreate, base)
	}
	if !hasOverlay {
		toCreate = append(toCreate, WorkspaceLayer{
			RevisionID:  rev.ID,
			TenantID:    row.TenantID,
			LayerType:   LayerTypeTenantOverlay,
			MountTarget: "/",
			Priority:    10,
			ReadOnly:    false,
		})
	}
	if len(toCreate) == 0 {
		return 0, nil
	}
	if err := tx.WithContext(ctx).Create(&toCreate).Error; err != nil {
		return 0, err
	}
	return len(toCreate), nil
}
