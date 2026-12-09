// Package manifest manages the build manifest (manifest.json) that describes
// the contents of a static site build, including which pages are protected.
package manifest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Manifest describes a single build's output for a tenant site.
type Manifest struct {
	TenantID uint64           `json:"tenant_id"`
	Slug     string           `json:"slug"`
	BuildID  string           `json:"build_id"`
	BuiltAt  time.Time        `json:"built_at"`
	Theme    string           `json:"theme"`
	Entries  map[string]Entry `json:"entries"`
	Assets   []string         `json:"assets"`
}

// Entry describes a single page in the build output.
type Entry struct {
	Protected         bool   `json:"protected"`
	ContentID         uint64 `json:"content_id,omitempty"`
	Visibility        string `json:"visibility,omitempty"`
	RequiredTier      string `json:"required_tier,omitempty"`       // tier slug (legacy)
	RequiredTierLevel uint   `json:"required_tier_level,omitempty"` // numeric tier level for V2 access-check
	HasPaidBlocks     bool   `json:"has_paid_blocks,omitempty"`
	HasPaidOnceBlocks bool   `json:"has_paid_once_blocks,omitempty"` // true if page has <!-- paid_once --> blocks
}

type manifestV2 struct {
	TenantID uint64            `json:"tenant_id"`
	BuildID  string            `json:"build_id"`
	Entries  []manifestV2Entry `json:"entries"`
}

type manifestV2Entry struct {
	RoutePath         string `json:"route_path"`
	ContentID         uint64 `json:"content_id,omitempty"`
	PublicPath        string `json:"public_path,omitempty"`
	BlurPath          string `json:"blur_path,omitempty"`
	FullPath          string `json:"full_path,omitempty"`
	Visibility        string `json:"visibility,omitempty"`
	RequiredTierLevel uint   `json:"required_tier_level,omitempty"`
	SupportsPaidOnce  bool   `json:"supports_paid_once,omitempty"`
	ReservedRoute     bool   `json:"reserved_route"`
}

// Builder accumulates entries during a build and writes the final manifest.
type Builder struct {
	manifest Manifest
}

// NewBuilder creates a manifest builder for a tenant build.
func NewBuilder(tenantID uint64, slug, buildID, theme string) *Builder {
	return &Builder{
		manifest: Manifest{
			TenantID: tenantID,
			Slug:     slug,
			BuildID:  buildID,
			BuiltAt:  time.Now(),
			Theme:    theme,
			Entries:  make(map[string]Entry),
		},
	}
}

// AddPublic records a public (unprotected) page.
func (b *Builder) AddPublic(relPath string, contentID uint64) {
	b.manifest.Entries[relPath] = Entry{
		Protected: false,
		ContentID: contentID,
	}
}

// AddProtected records a protected page (needs blur/full variants).
func (b *Builder) AddProtected(relPath string, contentID uint64, visibility, requiredTier string, requiredTierLevel uint, hasPaidBlocks, hasPaidOnceBlocks bool) {
	b.manifest.Entries[relPath] = Entry{
		Protected:         true,
		ContentID:         contentID,
		Visibility:        visibility,
		RequiredTier:      requiredTier,
		RequiredTierLevel: requiredTierLevel,
		HasPaidBlocks:     hasPaidBlocks,
		HasPaidOnceBlocks: hasPaidOnceBlocks,
	}
}

// AddAsset records a static asset path.
func (b *Builder) AddAsset(relPath string) {
	b.manifest.Assets = append(b.manifest.Assets, relPath)
}

// Write serialises the manifest to the given directory as manifest.json.
func (b *Builder) Write(dir string) error {
	data, err := json.MarshalIndent(&b.manifest, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "manifest.json"), data, 0o644)
}

// Load reads a manifest.json from disk.
func Load(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// LoadFromDir reads the newest router-consumable manifest from a build output
// directory. It prefers manifest.v2.json and falls back to legacy manifest.json.
func LoadFromDir(dir string) (*Manifest, error) {
	v2Path := filepath.Join(dir, "manifest.v2.json")
	if _, err := os.Stat(v2Path); err == nil {
		return loadV2(v2Path)
	}
	return Load(filepath.Join(dir, "manifest.json"))
}

// LookupEntry returns the entry for a given path, or nil if not found.
// The path is normalised (leading slash stripped).
func (m *Manifest) LookupEntry(path string) *Entry {
	if len(path) > 0 && path[0] == '/' {
		path = path[1:]
	}
	if e, ok := m.Entries[path]; ok {
		return &e
	}
	// Try with index.html suffix
	candidate := filepath.Join(path, "index.html")
	if e, ok := m.Entries[candidate]; ok {
		return &e
	}
	return nil
}

// IsAsset returns true if the path matches a recorded asset.
func (m *Manifest) IsAsset(path string) bool {
	if len(path) > 0 && path[0] == '/' {
		path = path[1:]
	}
	for _, a := range m.Assets {
		if a == path {
			return true
		}
	}
	// Heuristic: common static extensions
	ext := filepath.Ext(path)
	switch ext {
	case ".css", ".js", ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg",
		".ico", ".woff", ".woff2", ".ttf", ".eot", ".map":
		return true
	}
	return false
}

func loadV2(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc manifestV2
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}

	out := &Manifest{
		TenantID: doc.TenantID,
		BuildID:  doc.BuildID,
		BuiltAt:  time.Now(),
		Entries:  make(map[string]Entry, len(doc.Entries)),
		Assets:   []string{},
	}
	for _, item := range doc.Entries {
		if item.ReservedRoute {
			continue
		}
		relPath, err := relPathFromV2Entry(item)
		if err != nil || relPath == "" {
			continue
		}
		out.Entries[relPath] = Entry{
			Protected:         item.FullPath != "" || item.BlurPath != "",
			ContentID:         item.ContentID,
			Visibility:        item.Visibility,
			RequiredTierLevel: item.RequiredTierLevel,
			HasPaidBlocks:     item.BlurPath != "",
			HasPaidOnceBlocks: item.SupportsPaidOnce,
		}
	}
	return out, nil
}

func relPathFromV2Entry(item manifestV2Entry) (string, error) {
	candidate := strings.TrimSpace(item.PublicPath)
	if candidate == "" {
		candidate = strings.TrimSpace(item.FullPath)
	}
	if candidate == "" {
		candidate = strings.TrimSpace(item.BlurPath)
	}
	if candidate == "" {
		return "", fmt.Errorf("manifest v2 entry has no output path")
	}
	candidate = filepath.ToSlash(candidate)
	candidate = strings.TrimPrefix(candidate, "public/")
	candidate = strings.TrimPrefix(candidate, "protected/full/")
	candidate = strings.TrimPrefix(candidate, "protected/blur/")
	candidate = strings.TrimPrefix(candidate, "/")
	return candidate, nil
}
