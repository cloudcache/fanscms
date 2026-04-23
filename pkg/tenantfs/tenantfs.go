// Package tenantfs provides per-tenant filesystem layout management.
//
// Each tenant gets an isolated directory tree:
//
//	{root}/{slug}/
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
	Root      string // {dataRoot}/{slug}
	ThemesDir string // {root}/themes
	PublicDir string // {root}/public
	UploadsDir string // {root}/uploads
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

// GetDataRoot returns the base data root path.
func (m *Manager) GetDataRoot() string {
	return m.dataRoot
}

// ForTenant returns the layout for a given tenant slug.
func (m *Manager) ForTenant(slug string) Layout {
	root := filepath.Join(m.dataRoot, slug)
	return Layout{
		Root:       root,
		ThemesDir:  filepath.Join(root, "themes"),
		PublicDir:  filepath.Join(root, "public"),
		UploadsDir: filepath.Join(root, "uploads"),
	}
}

// EnsureDirs creates all directories for a tenant if they don't exist.
func (m *Manager) EnsureDirs(slug string) (Layout, error) {
	l := m.ForTenant(slug)
	for _, dir := range []string{l.Root, l.ThemesDir, l.PublicDir, l.UploadsDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return l, fmt.Errorf("tenantfs: create %s: %w", dir, err)
		}
	}
	return l, nil
}

// ThemeDir returns the path to a specific theme for a tenant.
// Returns the tenant's installed copy if it exists, otherwise the platform base.
func (m *Manager) ThemeDir(slug, themeName string) string {
	tenantTheme := filepath.Join(m.dataRoot, slug, "themes", themeName)
	if info, err := os.Stat(tenantTheme); err == nil && info.IsDir() {
		return tenantTheme
	}
	return filepath.Join(m.platformThemes, themeName)
}

// TenantThemeDir returns the tenant-specific theme dir (may not exist yet).
func (m *Manager) TenantThemeDir(slug, themeName string) string {
	return filepath.Join(m.dataRoot, slug, "themes", themeName)
}

// HasTenantTheme checks if a tenant has their own copy of a theme.
func (m *Manager) HasTenantTheme(slug, themeName string) bool {
	tenantTheme := filepath.Join(m.dataRoot, slug, "themes", themeName)
	info, err := os.Stat(tenantTheme)
	return err == nil && info.IsDir()
}

// PlatformThemeDir returns the path to a platform theme's source directory.
func (m *Manager) PlatformThemeDir(themeDirName string) string {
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
