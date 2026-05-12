package workspace

import (
	"context"
	"fmt"
	"strings"

	"cms/pkg/tenantfs"

	"gorm.io/gorm"
)

type Service struct {
	db *gorm.DB
	fs *tenantfs.Manager
}

func NewService(db *gorm.DB, fs *tenantfs.Manager) *Service {
	return &Service{db: db, fs: fs}
}

func isMissingWorkspaceTableErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "tenant_site_workspaces") &&
		(strings.Contains(msg, "no such table") || strings.Contains(msg, "doesn't exist"))
}

type bootstrapTenantRow struct {
	TenantID  uint64  `gorm:"column:tenant_id"`
	Slug      string  `gorm:"column:slug"`
	ThemeMode string  `gorm:"column:theme_mode"`
	ThemeName string  `gorm:"column:theme_name"`
	ThemeID   *uint64 `gorm:"column:theme_id"`
}

func themeModeToWorkspaceMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "custom":
		return ModeHugoTheme
	case "marketplace":
		return ModeManagedTheme
	default:
		return ModeManagedTheme
	}
}

func themeModeToSourceType(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "custom":
		return SourceCustomZip
	case "marketplace":
		return SourceMarketplace
	default:
		return SourcePlatformTheme
	}
}

func (s *Service) loadBootstrapRow(ctx context.Context, tx *gorm.DB, tenantID uint64) (*bootstrapTenantRow, error) {
	var row bootstrapTenantRow
	err := tx.WithContext(ctx).Raw(`
		SELECT t.id AS tenant_id, t.slug,
		       COALESCE(tc.theme_mode, 'platform') AS theme_mode,
		       COALESCE(tc.theme_name, 'default') AS theme_name,
		       tc.theme_id
		FROM tenants t
		LEFT JOIN tenant_theme_config tc ON tc.tenant_id = t.id
		WHERE t.id = ? AND t.deleted_at IS NULL
		LIMIT 1
	`, tenantID).Scan(&row).Error
	if err != nil {
		return nil, err
	}
	if row.TenantID == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return &row, nil
}

func (s *Service) ensureBootstrapWorkspaceTx(ctx context.Context, tx *gorm.DB, row *bootstrapTenantRow) (*SiteWorkspace, *WorkspaceRevision, error) {
	ws, rev, _, err := s.ensureBootstrapWorkspaceStateTx(ctx, tx, row)
	return ws, rev, err
}

func (s *Service) EnsureBootstrapWorkspace(ctx context.Context, tenantID uint64) (*SiteWorkspace, *WorkspaceRevision, error) {
	if s.db == nil {
		return nil, nil, fmt.Errorf("workspace: db is nil")
	}
	var ws *SiteWorkspace
	var rev *WorkspaceRevision
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, rowErr := s.loadBootstrapRow(ctx, tx, tenantID)
		if isMissingWorkspaceTableErr(rowErr) {
			return nil
		}
		if rowErr != nil {
			return rowErr
		}
		var ensureErr error
		ws, rev, ensureErr = s.ensureBootstrapWorkspaceTx(ctx, tx, row)
		return ensureErr
	})
	if isMissingWorkspaceTableErr(err) {
		return nil, nil, nil
	}
	return ws, rev, err
}

func (s *Service) BootstrapTenantTx(
	ctx context.Context,
	tx *gorm.DB,
	tenantID uint64,
	slug, themeMode, themeName string,
	themeID *uint64,
) error {
	if tx == nil || tenantID == 0 {
		return nil
	}
	row := &bootstrapTenantRow{
		TenantID:  tenantID,
		Slug:      slug,
		ThemeMode: themeMode,
		ThemeName: themeName,
		ThemeID:   themeID,
	}
	if strings.TrimSpace(row.ThemeMode) == "" {
		row.ThemeMode = "platform"
	}
	if strings.TrimSpace(row.ThemeName) == "" {
		row.ThemeName = "default"
	}
	_, _, err := s.ensureBootstrapWorkspaceTx(ctx, tx, row)
	if isMissingWorkspaceTableErr(err) {
		return nil
	}
	return err
}
