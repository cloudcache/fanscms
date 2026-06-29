package template

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"gopkg.in/yaml.v3"
)

// ThemeConfig represents the parsed theme descriptor (theme.toml, theme.yaml, or theme.yml).
//
// Field names follow Hugo's own theme.toml convention so that community Hugo themes
// can be dropped in without modification:
//
//	name         = "My Theme"
//	description  = "..."
//	license      = "MIT"
//	licenselink  = "https://github.com/..."
//	homepage     = "https://..."
//	min_version  = "0.41.0"
//	tags         = ["blog", "minimal"]
//	features     = ["blog"]
//
//	[author]
//	  name     = "Author Name"
//	  homepage = "https://..."
//
// For themes that use YAML descriptors the same fields apply with yaml: tags.
type ThemeConfig struct {
	Name        string `yaml:"name"         json:"name"`
	DirName     string `yaml:"-"            json:"dir_name"` // filesystem directory slug — never from descriptor
	Version     string `yaml:"version"      json:"version"`
	Description string `yaml:"description"  json:"description"`
	// Author stores the display name of the theme author.
	// In YAML themes this is typically a plain string ("author: John").
	// In Hugo TOML themes it comes from the [author] table; AuthorName() normalises
	// both forms.
	Author  string `yaml:"author"       json:"author"`
	License string `yaml:"license"      json:"license"`
	// LicenseLink mirrors Hugo's "licenselink" TOML key.
	LicenseLink string                 `yaml:"licenselink"  json:"license_link,omitempty"`
	Homepage    string                 `yaml:"homepage"     json:"homepage,omitempty"`
	MinVersion  string                 `yaml:"min_version"  json:"min_version"`
	Tags        []string               `yaml:"tags"         json:"tags,omitempty"`
	Features    []string               `yaml:"features"     json:"features,omitempty"`
	Params      map[string]interface{} `yaml:"params"       json:"params,omitempty"`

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

// ListThemes scans themesDir for directories containing a theme descriptor or a
// Hugo-style layouts/ directory and returns the parsed ThemeConfig for each one.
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
		tc, err := LoadThemeDescriptorOrFallback(filepath.Join(m.themesDir, entry.Name()))
		if err != nil {
			// skip non-theme directories
			continue
		}
		// DirName is always the filesystem directory slug, never overridden from descriptor
		tc.DirName = entry.Name()
		// Ensure display name falls back to dir name when not set in descriptor
		if tc.Name == "" {
			tc.Name = entry.Name()
		}
		themes = append(themes, *tc)
	}
	return themes, nil
}

// GetActiveTheme loads and returns the config for the currently active theme.
// Results are cached after the first load; call SetActiveTheme to reset.
func (m *ThemeManager) GetActiveTheme() (*ThemeConfig, error) {
	if m.config != nil {
		return m.config, nil
	}

	tc, err := LoadThemeDescriptorOrFallback(filepath.Join(m.themesDir, m.active))
	if err != nil {
		return nil, fmt.Errorf("theme %q: %w", m.active, err)
	}
	tc.DirName = m.active
	if tc.Name == "" {
		tc.Name = m.active
	}
	m.config = tc
	return m.config, nil
}

// SetActiveTheme validates that the given theme exists and sets it as active.
func (m *ThemeManager) SetActiveTheme(name string) error {
	themeDir := filepath.Join(m.themesDir, name)
	if !IsThemeDirectory(themeDir) {
		return fmt.Errorf("theme %q does not exist (no theme.toml/theme.yaml/theme.yml or layouts directory)", name)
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

// ---------------------------------------------------------------------------
// Internal helpers — descriptor loading & parsing
// ---------------------------------------------------------------------------

// FindThemeDescriptorPath returns the path to the first theme descriptor found
// in dir, trying theme.toml → theme.yaml → theme.yml in that order.
// Returns os.ErrNotExist-wrapped error when none is present.
// Exported so other packages (e.g. tenant) can validate theme directories.
func FindThemeDescriptorPath(dir string) (string, error) {
	return findThemeDescriptorPath(dir)
}

// IsThemeDirectory reports whether dir is a usable platform theme. Descriptor
// files are preferred, but many imported Hugo themes only contain layouts/.
func IsThemeDirectory(dir string) bool {
	if _, err := findThemeDescriptorPath(dir); err == nil {
		return true
	}
	info, err := os.Stat(filepath.Join(dir, "layouts"))
	return err == nil && info.IsDir()
}

// findThemeDescriptorPath returns the path to the first theme descriptor found
// in dir, trying theme.toml → theme.yaml → theme.yml in that order.
// Returns os.ErrNotExist-wrapped error when none is present.
func findThemeDescriptorPath(dir string) (string, error) {
	for _, name := range []string{"theme.toml", "theme.yaml", "theme.yml"} {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("%w: no theme descriptor in %s", os.ErrNotExist, dir)
}

// DetectThemeEngine returns the build engine ("hugo" or "go") for the theme
// directory at dir.
//
// Detection rules (first match wins):
//  1. theme.toml exists → Hugo theme (TOML is Hugo's own descriptor format)
//  2. layouts/ sub-directory exists but no theme.yaml/theme.yml → likely Hugo
//  3. Anything else → Go template engine
func DetectThemeEngine(dir string) string {
	// Rule 1: TOML descriptor is Hugo's convention
	if _, err := os.Stat(filepath.Join(dir, "theme.toml")); err == nil {
		return "hugo"
	}
	// Rule 2: layouts/ present without a YAML descriptor → Hugo
	hasLayouts := func() bool {
		_, err := os.Stat(filepath.Join(dir, "layouts"))
		return err == nil
	}
	hasYAML := func() bool {
		for _, name := range []string{"theme.yaml", "theme.yml"} {
			if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
				return true
			}
		}
		return false
	}
	if hasLayouts() && !hasYAML() {
		return "hugo"
	}
	return "go"
}

// LoadThemeDescriptorOrFallback loads descriptor metadata when present. For
// descriptorless Hugo themes it returns a minimal config so list/activate flows
// stay consistent with DetectThemeEngine.
func LoadThemeDescriptorOrFallback(dir string) (*ThemeConfig, error) {
	tc, err := loadThemeDescriptor(dir)
	if err == nil {
		return tc, nil
	}
	if !IsThemeDirectory(dir) {
		return nil, err
	}
	return &ThemeConfig{Name: filepath.Base(dir)}, nil
}

// DetectSourceFormat returns the source_format string for theme_marketplace.
// Hugo themes use "hugo"; native Go themes use "native".
func DetectSourceFormat(dir string) string {
	if DetectThemeEngine(dir) == "hugo" {
		return "hugo"
	}
	return "native"
}

// LoadThemeDescriptor reads and parses the first theme descriptor found in dir.
// Exported so other packages (e.g. tenant) can load theme metadata.
func LoadThemeDescriptor(dir string) (*ThemeConfig, error) {
	return loadThemeDescriptor(dir)
}

// loadThemeDescriptor reads and parses the first theme descriptor found in dir.
// Supports theme.toml (Hugo-style), theme.yaml, and theme.yml.
func loadThemeDescriptor(dir string) (*ThemeConfig, error) {
	p, err := findThemeDescriptorPath(dir)
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(p)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", p, err)
	}

	ext := strings.ToLower(filepath.Ext(p))
	switch ext {
	case ".toml":
		return parseThemeTOML(data)
	case ".yaml", ".yml":
		return parseThemeYAML(data)
	default:
		return nil, fmt.Errorf("unsupported theme descriptor format: %s", ext)
	}
}

// parseThemeYAML parses a YAML theme descriptor into ThemeConfig.
func parseThemeYAML(data []byte) (*ThemeConfig, error) {
	var tc ThemeConfig
	if err := yaml.Unmarshal(data, &tc); err != nil {
		return nil, fmt.Errorf("parse theme YAML: %w", err)
	}
	return &tc, nil
}

// parseThemeTOML parses a Hugo-style TOML theme descriptor.
//
// TOML descriptors differ from YAML in two important ways that require special
// handling:
//
//  1. The [author] key is a table in Hugo themes:
//     [author]
//     name     = "John Doe"
//     homepage = "https://..."
//     rather than a plain string as in YAML themes.
//
//  2. Hugo uses "licenselink" (no separator) while our YAML themes use
//     "licenselink" as well — both are normalised to ThemeConfig.LicenseLink.
//
// Menu definitions in Hugo themes use the [[menu.main]] / [[menu.footer]]
// array-of-table convention rather than our [menus] map convention.
// Both are recognised and merged into ThemeConfig.Menus.
func parseThemeTOML(data []byte) (*ThemeConfig, error) {
	// Decode into a raw map so we can handle polymorphic fields (especially
	// "author" which can be a string or a table).
	var raw map[string]interface{}
	if err := toml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse theme.toml: %w", err)
	}
	return themeConfigFromRawMap(raw), nil
}

// themeConfigFromRawMap extracts a ThemeConfig from a decoded TOML map.
// This function handles all the Hugo naming conventions and polymorphic types.
func themeConfigFromRawMap(m map[string]interface{}) *ThemeConfig {
	tc := &ThemeConfig{}

	tc.Name = rawString(m, "name")
	tc.Version = rawString(m, "version")
	tc.Description = rawString(m, "description")
	tc.License = rawString(m, "license")
	tc.LicenseLink = rawString(m, "licenselink", "license_link")
	tc.Homepage = rawString(m, "homepage")
	tc.MinVersion = rawString(m, "min_version", "minVersion", "minversion")
	tc.Tags = rawStringSlice(m, "tags")
	tc.Features = rawStringSlice(m, "features")

	// author — Hugo TOML: [author] table or plain string
	if v, ok := m["author"]; ok {
		switch av := v.(type) {
		case string:
			tc.Author = av
		case map[string]interface{}:
			// [author] table: extract "name" field
			tc.Author = rawString(av, "name")
		}
	}

	// params map
	if v, ok := m["params"]; ok {
		if pm, ok := v.(map[string]interface{}); ok {
			tc.Params = pm
		}
	}

	// taxonomies map (singular → plural)
	if v, ok := m["taxonomies"]; ok {
		if pm, ok := v.(map[string]interface{}); ok {
			tc.Taxonomies = make(map[string]string, len(pm))
			for k, vv := range pm {
				if s, ok := vv.(string); ok {
					tc.Taxonomies[k] = s
				}
			}
		}
	}

	// menus — Hugo TOML uses either:
	//   [menus.main]  [[menus.main]]   (our convention, key = "menus")
	//   [menu.main]   [[menu.main]]    (Hugo convention, key = "menu")
	// Try both keys; "menus" wins over "menu" if both are present.
	for _, menuKey := range []string{"menus", "menu"} {
		if v, ok := m[menuKey]; ok {
			if menuMap, ok := v.(map[string]interface{}); ok {
				tc.Menus = rawMenus(menuMap)
				break
			}
		}
	}

	return tc
}

// rawMenus converts a decoded TOML menu map into our map[string][]MenuItem type.
// Each key is a menu name (e.g. "main"); each value is an array of menu item
// tables that have at minimum a "name" and "url" key.
func rawMenus(m map[string]interface{}) map[string][]MenuItem {
	out := make(map[string][]MenuItem, len(m))
	for menuName, items := range m {
		itemList, ok := items.([]interface{})
		if !ok {
			continue
		}
		menuItems := make([]MenuItem, 0, len(itemList))
		for _, item := range itemList {
			itemMap, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			mi := MenuItem{
				Name:   rawString(itemMap, "name"),
				URL:    rawString(itemMap, "url", "URL"),
				Weight: rawInt(itemMap, "weight"),
			}
			if mi.Name != "" {
				menuItems = append(menuItems, mi)
			}
		}
		out[menuName] = menuItems
	}
	return out
}

// ---------------------------------------------------------------------------
// Low-level map extraction helpers
// ---------------------------------------------------------------------------

// rawString returns the string value for the first matching key found in m.
// Returns "" when no key matches or the value is not a string.
func rawString(m map[string]interface{}, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok {
				return s
			}
		}
	}
	return ""
}

// rawStringSlice returns the slice of strings for key in m.
// Handles both []string (rare) and []interface{} (go-toml output) forms.
// Returns nil when the key is absent or the value is not a slice.
func rawStringSlice(m map[string]interface{}, key string) []string {
	v, ok := m[key]
	if !ok {
		return nil
	}
	switch arr := v.(type) {
	case []string:
		return arr
	case []interface{}:
		out := make([]string, 0, len(arr))
		for _, item := range arr {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// rawInt returns the int value for key in m, normalising int64 and float64
// (go-toml decodes TOML integers as int64).  Returns 0 when absent.
func rawInt(m map[string]interface{}, key string) int {
	v, ok := m[key]
	if !ok {
		return 0
	}
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}
