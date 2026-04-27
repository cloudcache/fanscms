package template

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// ThemeConfig represents theme.yaml
type ThemeConfig struct {
	Name        string                 `yaml:"name"        json:"name"`
	DirName     string                 `yaml:"-"           json:"dir_name"` // filesystem directory slug (never from yaml)
	Version     string                 `yaml:"version"     json:"version"`
	Description string                 `yaml:"description" json:"description"`
	Author      string                 `yaml:"author"      json:"author"`
	License     string                 `yaml:"license"     json:"license"`
	MinVersion  string                 `yaml:"min_version" json:"min_version"`
	Params      map[string]interface{} `yaml:"params"      json:"params"`

	// Taxonomies declares the custom taxonomies this theme understands beyond
	// the built-in categories and tags.  Keys are the singular form used in
	// content front matter; values are the plural form used in URLs.
	//
	// Example theme.yaml:
	//   taxonomies:
	//     series:  series
	//     author:  authors
	//
	// This matches Hugo's own config format so imported Hugo themes work
	// without modification.  "tag"/"tags" and "category"/"categories" are
	// always excluded — they are handled by the built-in taxonomy pipeline.
	Taxonomies map[string]string `yaml:"taxonomies" json:"taxonomies,omitempty"`

	// Menus defines the default navigation menus provided by the theme.
	// Keys are menu names (e.g. "main", "footer"); values are ordered menu items.
	// These act as fallback defaults — tenant nav and content-level menu entries
	// take priority over theme defaults.
	//
	// Example theme.yaml:
	//   menus:
	//     main:
	//       - name: Home
	//         url: /
	//         weight: 1
	//       - name: About
	//         url: /about/
	//         weight: 2
	//     footer:
	//       - name: Privacy
	//         url: /privacy/
	//         weight: 1
	Menus map[string][]MenuItem `yaml:"menus" json:"menus,omitempty"`
}

// ThemeManager handles theme discovery and selection
type ThemeManager struct {
	themesDir string
	active    string
	config    *ThemeConfig
}

// NewThemeManager creates a new ThemeManager.
func NewThemeManager(themesDir, activeTheme string) *ThemeManager {
	return &ThemeManager{
		themesDir: themesDir,
		active:    activeTheme,
	}
}

// ListThemes scans themesDir for directories containing a theme.yaml and
// returns the parsed ThemeConfig for each one.
func (m *ThemeManager) ListThemes() ([]ThemeConfig, error) {
	entries, err := os.ReadDir(m.themesDir)
	if err != nil {
		return nil, fmt.Errorf("read themes dir: %w", err)
	}

	var themes []ThemeConfig
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		cfgPath := filepath.Join(m.themesDir, entry.Name(), "theme.yaml")
		data, err := os.ReadFile(cfgPath)
		if err != nil {
			// skip directories without theme.yaml
			continue
		}
		var tc ThemeConfig
		if err := yaml.Unmarshal(data, &tc); err != nil {
			continue
		}
		// DirName is always the filesystem directory slug, never overridden from yaml
		tc.DirName = entry.Name()
		// Ensure display name falls back to dir name when not set in yaml
		if tc.Name == "" {
			tc.Name = entry.Name()
		}
		themes = append(themes, tc)
	}
	return themes, nil
}

// GetActiveTheme loads and returns the config for the currently active theme.
func (m *ThemeManager) GetActiveTheme() (*ThemeConfig, error) {
	if m.config != nil {
		return m.config, nil
	}

	cfgPath := filepath.Join(m.themesDir, m.active, "theme.yaml")
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return nil, fmt.Errorf("theme %q not found: %w", m.active, err)
	}

	var tc ThemeConfig
	if err := yaml.Unmarshal(data, &tc); err != nil {
		return nil, fmt.Errorf("parse theme.yaml for %q: %w", m.active, err)
	}
	tc.DirName = m.active
	if tc.Name == "" {
		tc.Name = m.active
	}
	m.config = &tc
	return m.config, nil
}

// SetActiveTheme validates that the given theme exists and sets it as active.
func (m *ThemeManager) SetActiveTheme(name string) error {
	cfgPath := filepath.Join(m.themesDir, name, "theme.yaml")
	if _, err := os.Stat(cfgPath); err != nil {
		return fmt.Errorf("theme %q does not exist (missing theme.yaml): %w", name, err)
	}
	m.active = name
	m.config = nil // force reload on next GetActiveTheme
	return nil
}

// GetThemesDir returns the base themes directory.
func (m *ThemeManager) GetThemesDir() string {
	return m.themesDir
}

// GetThemePath returns the full filesystem path to the active theme directory.
func (m *ThemeManager) GetThemePath() string {
	return filepath.Join(m.themesDir, m.active)
}

// GetLayoutsPath returns the path to the active theme's layouts directory.
func (m *ThemeManager) GetLayoutsPath() string {
	return filepath.Join(m.themesDir, m.active, "layouts")
}

// GetStaticPath returns the path to the active theme's static assets directory.
func (m *ThemeManager) GetStaticPath() string {
	return filepath.Join(m.themesDir, m.active, "static")
}
