// Package tenantfs provides per-tenant filesystem layout management.
//
// Each tenant gets an isolated directory tree:
//
//	{root}/{slug}/
//	  workspaces/
//	    revisions/
//	  protected/
//	  themes/{theme_name}/    — installed theme (full copy)
//	    layouts/
//	    static/
//	    theme.yaml
//	  public/                 — SSG build output
//	  uploads/                — media files
//
// This layout maps naturally to POSIX uid/gid isolation:
// each {slug}/ directory can be owned by a system user (via LDAP/PAM),
// enabling filesystem-level access control on multi-server deployments.
package tenantfs

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Layout holds the resolved paths for a single tenant.
type Layout struct {
	Root               string // {dataRoot}/{slug}
	ThemesDir          string // {root}/themes
	PublicDir          string // {root}/public
	ProtectedDir       string // {root}/protected
	ProtectedBlurDir   string // {root}/protected/blur
	ProtectedFullDir   string // {root}/protected/full
	UploadsDir         string // {root}/uploads
	StaticDir          string // {root}/static
	CacheDir           string // {root}/cache
	WorkspacesDir      string // {root}/workspaces
	WorkspaceCurrent   string // {root}/workspaces/current
	WorkspaceRevisions string // {root}/workspaces/revisions
}

// Manager provides tenant filesystem operations.
type Manager struct {
	dataRoot       string // e.g. ./data/tenants
	platformThemes string // e.g. ./themes (base theme templates)
}

// NewManager creates a tenant filesystem manager.
// dataRoot: per-tenant data root (e.g. ./data/tenants)
// platformThemes: global platform themes directory (e.g. ./themes)
func NewManager(dataRoot, platformThemes string) *Manager {
	return &Manager{
		dataRoot:       dataRoot,
		platformThemes: platformThemes,
	}
}

// validComponent reports whether s is a single safe path component (no
// separators, no "."/"..", not absolute). Used for client-supplied theme names.
func validComponent(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || s == "." || s == ".." {
		return false
	}
	if strings.ContainsAny(s, `/\`) || filepath.IsAbs(s) || filepath.VolumeName(s) != "" {
		return false
	}
	return true
}

// GetDataRoot returns the base data root path.
func (m *Manager) GetDataRoot() string {
	return m.dataRoot
}

// ForTenant returns the layout for a given tenant slug.
func (m *Manager) ForTenant(slug string) Layout {
	root := filepath.Join(m.dataRoot, slug)
	return Layout{
		Root:               root,
		ThemesDir:          filepath.Join(root, "themes"),
		PublicDir:          filepath.Join(root, "public"),
		ProtectedDir:       filepath.Join(root, "protected"),
		ProtectedBlurDir:   filepath.Join(root, "protected", "blur"),
		ProtectedFullDir:   filepath.Join(root, "protected", "full"),
		UploadsDir:         filepath.Join(root, "uploads"),
		StaticDir:          filepath.Join(root, "static"),
		CacheDir:           filepath.Join(root, "cache"),
		WorkspacesDir:      filepath.Join(root, "workspaces"),
		WorkspaceCurrent:   filepath.Join(root, "workspaces", "current"),
		WorkspaceRevisions: filepath.Join(root, "workspaces", "revisions"),
	}
}

// EnsureDirs creates all directories for a tenant if they don't exist.
func (m *Manager) EnsureDirs(slug string) (Layout, error) {
	l := m.ForTenant(slug)
	for _, dir := range []string{
		l.Root,
		l.ThemesDir,
		l.PublicDir,
		l.ProtectedDir,
		l.ProtectedBlurDir,
		l.ProtectedFullDir,
		l.UploadsDir,
		l.StaticDir,
		l.CacheDir,
		l.WorkspacesDir,
		l.WorkspaceRevisions,
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return l, fmt.Errorf("tenantfs: create %s: %w", dir, err)
		}
	}
	return l, nil
}

// WorkspaceRevisionDir returns the root directory for a specific workspace revision.
func (m *Manager) WorkspaceRevisionDir(slug string, revisionID uint64) string {
	return filepath.Join(m.ForTenant(slug).WorkspaceRevisions, fmt.Sprintf("%06d", revisionID))
}

// WorkspaceSourceDir returns the source directory for a specific revision and layer root.
func (m *Manager) WorkspaceSourceDir(slug string, revisionID uint64) string {
	return filepath.Join(m.WorkspaceRevisionDir(slug, revisionID), "source")
}

// WorkspaceMaterializedDir returns the generated Hugo workspace for a revision.
func (m *Manager) WorkspaceMaterializedDir(slug string, revisionID uint64) string {
	return filepath.Join(m.WorkspaceRevisionDir(slug, revisionID), "materialized")
}

// WorkspaceManifestDir returns the manifest output directory for a revision.
func (m *Manager) WorkspaceManifestDir(slug string, revisionID uint64) string {
	return filepath.Join(m.WorkspaceRevisionDir(slug, revisionID), "manifest")
}

// WorkspacePreviewDir returns the persisted preview output directory for a revision.
func (m *Manager) WorkspacePreviewDir(slug string, revisionID uint64) string {
	return filepath.Join(m.WorkspaceRevisionDir(slug, revisionID), "preview")
}

// EnsureWorkspaceRevisionDirs creates the standard directory structure for a revision.
func (m *Manager) EnsureWorkspaceRevisionDirs(slug string, revisionID uint64) (string, error) {
	root := m.WorkspaceRevisionDir(slug, revisionID)
	dirs := []string{
		root,
		m.WorkspaceSourceDir(slug, revisionID),
		filepath.Join(m.WorkspaceSourceDir(slug, revisionID), "base"),
		filepath.Join(m.WorkspaceSourceDir(slug, revisionID), "overlay"),
		filepath.Join(m.WorkspaceSourceDir(slug, revisionID), "runtime"),
		m.WorkspaceMaterializedDir(slug, revisionID),
		m.WorkspaceManifestDir(slug, revisionID),
		m.WorkspacePreviewDir(slug, revisionID),
	}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return root, fmt.Errorf("tenantfs: create %s: %w", dir, err)
		}
	}
	return root, nil
}

// ThemeDir returns the path to a specific theme for a tenant.
// Returns the tenant's installed copy if it exists, otherwise the platform base.
func (m *Manager) ThemeDir(slug, themeName string) string {
	if !validComponent(themeName) {
		return ""
	}
	tenantTheme := filepath.Join(m.dataRoot, slug, "themes", themeName)
	if info, err := os.Stat(tenantTheme); err == nil && info.IsDir() {
		return tenantTheme
	}
	return filepath.Join(m.platformThemes, themeName)
}

// TenantThemeDir returns the tenant-specific theme dir (may not exist yet).
func (m *Manager) TenantThemeDir(slug, themeName string) string {
	if !validComponent(themeName) {
		return ""
	}
	return filepath.Join(m.dataRoot, slug, "themes", themeName)
}

// HasTenantTheme checks if a tenant has their own copy of a theme.
func (m *Manager) HasTenantTheme(slug, themeName string) bool {
	if !validComponent(themeName) {
		return false
	}
	tenantTheme := filepath.Join(m.dataRoot, slug, "themes", themeName)
	info, err := os.Stat(tenantTheme)
	return err == nil && info.IsDir()
}

// PlatformThemeDir returns the path to a platform theme's source directory.
func (m *Manager) PlatformThemeDir(themeDirName string) string {
	if !validComponent(themeDirName) {
		return ""
	}
	return filepath.Join(m.platformThemes, themeDirName)
}

// InstallTheme copies a theme from srcDir into the tenant's isolated directory.
// srcDir is provided by the caller — it may be a platform theme dir, a marketplace
// extracted package dir, or any other location. The destination is always
// {dataRoot}/{tenantSlug}/themes/{themeDirName}.
//
// If the tenant already has a copy and force=false, this is a no-op (returns nil).
// force=true removes the existing copy before copying.
func (m *Manager) InstallTheme(tenantSlug, themeDirName, srcDir string, force bool) error {
	if !validComponent(tenantSlug) || !validComponent(themeDirName) {
		return fmt.Errorf("tenantfs: invalid tenant slug or theme name")
	}
	if _, err := os.Stat(srcDir); err != nil {
		return fmt.Errorf("tenantfs: theme source %q not found: %w", srcDir, err)
	}

	dst := filepath.Join(m.dataRoot, tenantSlug, "themes", themeDirName)

	if !force {
		if _, err := os.Stat(dst); err == nil {
			return nil // already installed
		}
	}

	// Ensure parent dir exists
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}

	// Remove old copy if force
	if force {
		os.RemoveAll(dst)
	}

	return copyDir(srcDir, dst)
}

// LayoutsPath returns the layouts directory for a tenant's theme,
// with automatic fallback to platform theme.
func (m *Manager) LayoutsPath(slug, themeName string) string {
	return filepath.Join(m.ThemeDir(slug, themeName), "layouts")
}

// copyDir recursively copies a directory tree.
func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		// Security: prevent path traversal
		if strings.Contains(rel, "..") {
			return nil
		}

		target := filepath.Join(dst, rel)

		if info.IsDir() {
			return os.MkdirAll(target, info.Mode())
		}

		return copyFile(path, target, info.Mode())
	})
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}

	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	return err
}
