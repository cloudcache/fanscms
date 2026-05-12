package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type overlayContentRow struct {
	ID            uint64     `gorm:"column:id"`
	TenantID      uint64     `gorm:"column:tenant_id"`
	TenantSlug    string     `gorm:"column:tenant_slug"`
	UUID          string     `gorm:"column:uuid"`
	Title         string     `gorm:"column:title"`
	Slug          string     `gorm:"column:slug"`
	Type          string     `gorm:"column:type"`
	Excerpt       *string    `gorm:"column:excerpt"`
	CoverImageURL *string    `gorm:"column:cover_image_url"`
	AuthorName    string     `gorm:"column:author_name"`
	AuthorAvatar  string     `gorm:"column:author_avatar"`
	Status        string     `gorm:"column:status"`
	Visibility    string     `gorm:"column:visibility"`
	AccessPolicy  *string    `gorm:"column:access_policy"`
	PricingRule   *string    `gorm:"column:pricing_rule"`
	Language      string     `gorm:"column:language"`
	Layout        string     `gorm:"column:layout"`
	MetaJSON      *string    `gorm:"column:meta_json"`
	LogicalPath   *string    `gorm:"column:logical_path"`
	BundleKind    *string    `gorm:"column:bundle_kind"`
	SectionPath   *string    `gorm:"column:section_path"`
	PublishedAt   *time.Time `gorm:"column:published_at"`
	UpdatedAt     *time.Time `gorm:"column:updated_at"`
}

type overlayNameRow struct {
	Name string `gorm:"column:name"`
}

var (
	overlayPaidOpenRE  = regexp.MustCompile(`(?i)<!--\s*(paid(?:_once)?)([^>]*)-->`)
	overlayPaidCloseRE = regexp.MustCompile(`(?i)<!--\s*/(paid(?:_once)?)\s*-->`)
)

// SyncOverlayContent writes one content item into source/overlay/content for
// the given workspace revision, making editor saves part of the workspace file
// tree instead of only existing in DB state.
func (s *Service) SyncOverlayContent(ctx context.Context, revisionID, contentID uint64, markdown string) error {
	if s == nil || s.db == nil || s.fs == nil || revisionID == 0 || contentID == 0 {
		return nil
	}

	var row overlayContentRow
	if err := s.db.WithContext(ctx).Raw(`
		SELECT c.id, c.tenant_id, t.slug AS tenant_slug, c.uuid, c.title, c.slug, c.type,
		       c.excerpt, c.cover_image_url,
		       COALESCE(u.display_name, '') AS author_name,
		       COALESCE(u.avatar_url, '') AS author_avatar,
		       c.status, c.visibility, c.access_policy, c.pricing_rule,
		       c.language, c.layout, c.meta_json, c.logical_path, c.bundle_kind,
		       c.section_path, c.published_at, c.updated_at
		  FROM contents c
		  JOIN tenants t ON t.id = c.tenant_id
		  LEFT JOIN users u ON u.id = c.author_id
		 WHERE c.id = ? AND c.deleted_at IS NULL
		 LIMIT 1`, contentID).Scan(&row).Error; err != nil {
		return err
	}
	if row.ID == 0 || row.TenantSlug == "" {
		return nil
	}

	var categories []overlayNameRow
	if err := s.db.WithContext(ctx).Raw(`
		SELECT cat.name
		  FROM content_categories cc
		  JOIN categories cat ON cat.id = cc.category_id
		 WHERE cc.content_id = ?
		 ORDER BY cat.id ASC`, contentID).Scan(&categories).Error; err != nil {
		return err
	}
	var tags []overlayNameRow
	if err := s.db.WithContext(ctx).Raw(`
		SELECT t.name
		  FROM content_tags ct
		  JOIN tags t ON t.id = ct.tag_id
		 WHERE ct.content_id = ?
		 ORDER BY t.id ASC`, contentID).Scan(&tags).Error; err != nil {
		return err
	}

	if _, err := s.fs.EnsureWorkspaceRevisionDirs(row.TenantSlug, revisionID); err != nil {
		return err
	}
	overlayRoot := filepath.Join(s.fs.WorkspaceSourceDir(row.TenantSlug, revisionID), "overlay")
	targetPath := filepath.Join(overlayRoot, "content", filepath.FromSlash(resolveOverlayRelativePath(row)))
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return err
	}

	fm := map[string]interface{}{
		"title":      row.Title,
		"slug":       strings.Trim(row.Slug, "/"),
		"draft":      row.Status != "published",
		"content_id": row.ID,
	}
	if row.Language != "" {
		fm["language"] = row.Language
	}
	if row.Layout != "" {
		fm["layout"] = row.Layout
	}
	if row.PublishedAt != nil {
		fm["date"] = row.PublishedAt.Format(time.RFC3339)
		fm["publishDate"] = row.PublishedAt.Format(time.RFC3339)
	}
	if row.UpdatedAt != nil && !row.UpdatedAt.IsZero() {
		fm["lastmod"] = row.UpdatedAt.Format(time.RFC3339)
	}
	if row.Excerpt != nil && strings.TrimSpace(*row.Excerpt) != "" {
		fm["description"] = *row.Excerpt
		fm["summary"] = *row.Excerpt
	}
	if row.CoverImageURL != nil && strings.TrimSpace(*row.CoverImageURL) != "" {
		fm["cover"] = map[string]interface{}{"image": *row.CoverImageURL}
		fm["image"] = *row.CoverImageURL
	}
	requiredTier := extractOverlayRequiredTier(row.AccessPolicy, row.PricingRule)
	if row.AuthorName != "" {
		fm["author"] = row.AuthorName
		authorObj := map[string]interface{}{"name": row.AuthorName}
		if row.AuthorAvatar != "" {
			authorObj["avatar"] = row.AuthorAvatar
		}
		fm["authors"] = []map[string]interface{}{authorObj}
	}
	if len(categories) > 0 {
		names := make([]string, 0, len(categories))
		for _, cat := range categories {
			names = append(names, cat.Name)
		}
		fm["categories"] = names
	}
	if len(tags) > 0 {
		names := make([]string, 0, len(tags))
		for _, tag := range tags {
			names = append(names, tag.Name)
		}
		fm["tags"] = names
	}
	if row.Visibility != "" && row.Visibility != "public" {
		fm["paid"] = true
		fm["access_policy"] = row.Visibility
	}
	if requiredTier != "" {
		fm["required_tier"] = requiredTier
	}
	if row.MetaJSON != nil && strings.TrimSpace(*row.MetaJSON) != "" {
		var meta map[string]interface{}
		if err := json.Unmarshal([]byte(*row.MetaJSON), &meta); err == nil {
			for k, v := range meta {
				if isReservedOverlayFrontMatterKey(k) {
					continue
				}
				fm[k] = v
			}
		}
	}

	return writeOverlayFrontMatter(targetPath, fm, convertOverlayPaidMarkers(markdown))
}

// DeleteOverlayContent removes one content file from source/overlay/content for
// the given workspace revision. Used when a CMS-managed page is deleted so the
// shared draft revision no longer carries a stale Hugo content file.
func (s *Service) DeleteOverlayContent(ctx context.Context, revisionID, contentID uint64) error {
	if s == nil || s.db == nil || s.fs == nil || revisionID == 0 || contentID == 0 {
		return nil
	}

	var row overlayContentRow
	if err := s.db.WithContext(ctx).Raw(`
		SELECT c.id, c.tenant_id, t.slug AS tenant_slug, c.slug, c.logical_path, c.bundle_kind, c.section_path
		  FROM contents c
		  JOIN tenants t ON t.id = c.tenant_id
		 WHERE c.id = ?
		 LIMIT 1`, contentID).Scan(&row).Error; err != nil {
		return err
	}
	if row.ID == 0 || row.TenantSlug == "" {
		return nil
	}

	targetPath := filepath.Join(
		s.fs.WorkspaceSourceDir(row.TenantSlug, revisionID),
		"overlay",
		"content",
		filepath.FromSlash(resolveOverlayRelativePath(row)),
	)
	if err := os.Remove(targetPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	pruneOverlayEmptyDirs(filepath.Dir(targetPath), filepath.Join(s.fs.WorkspaceSourceDir(row.TenantSlug, revisionID), "overlay", "content"))
	return nil
}

func resolveOverlayRelativePath(row overlayContentRow) string {
	logical := normalizeOverlayLogicalPath(row.LogicalPath, row.BundleKind)
	if logical != "" {
		return logical
	}
	slug := strings.Trim(strings.TrimSpace(row.Slug), "/")
	if slug == "" {
		slug = "untitled"
	}
	section := ""
	if row.SectionPath != nil {
		section = strings.Trim(filepath.ToSlash(strings.TrimSpace(*row.SectionPath)), "/")
	}
	if section != "" {
		return filepath.ToSlash(filepath.Join(section, slug, "index.md"))
	}
	return filepath.ToSlash(filepath.Join(slug, "index.md"))
}

func normalizeOverlayLogicalPath(logicalPath, bundleKind *string) string {
	if logicalPath == nil {
		return ""
	}
	logical := filepath.ToSlash(strings.TrimSpace(*logicalPath))
	logical = strings.TrimPrefix(logical, "content/")
	logical = strings.TrimPrefix(logical, "/")
	if logical == "" || strings.HasPrefix(logical, "../") {
		return ""
	}
	base := strings.ToLower(filepath.Base(logical))
	kind := ""
	if bundleKind != nil {
		kind = strings.ToLower(strings.TrimSpace(*bundleKind))
	}
	switch kind {
	case "leaf":
		if base == "index.md" || base == "index.markdown" || strings.HasSuffix(logical, ".md") || strings.HasSuffix(logical, ".markdown") {
			return logical
		}
		return filepath.ToSlash(filepath.Join(logical, "index.md"))
	case "branch":
		if base == "_index.md" || base == "_index.markdown" {
			return logical
		}
		return filepath.ToSlash(filepath.Join(logical, "_index.md"))
	case "regular":
		if strings.HasSuffix(logical, ".md") || strings.HasSuffix(logical, ".markdown") {
			return logical
		}
		return logical + ".md"
	default:
		if strings.HasSuffix(logical, ".md") || strings.HasSuffix(logical, ".markdown") {
			return logical
		}
		return filepath.ToSlash(filepath.Join(logical, "index.md"))
	}
}

func writeOverlayFrontMatter(targetPath string, fm map[string]interface{}, body string) error {
	data, err := yaml.Marshal(fm)
	if err != nil {
		return err
	}
	payload := "---\n" + string(data) + "---\n"
	if strings.TrimSpace(body) != "" {
		payload += body
		if !strings.HasSuffix(body, "\n") {
			payload += "\n"
		}
	}
	return os.WriteFile(targetPath, []byte(payload), 0o644)
}

func pruneOverlayEmptyDirs(dir, stop string) {
	stop = filepath.Clean(stop)
	for dir != "" {
		cleaned := filepath.Clean(dir)
		if cleaned == stop || len(cleaned) < len(stop) || !strings.HasPrefix(cleaned, stop) {
			return
		}
		entries, err := os.ReadDir(cleaned)
		if err != nil || len(entries) > 0 {
			return
		}
		_ = os.Remove(cleaned)
		parent := filepath.Dir(cleaned)
		if parent == cleaned {
			return
		}
		dir = parent
	}
}

func convertOverlayPaidMarkers(body string) string {
	body = overlayPaidOpenRE.ReplaceAllStringFunc(body, func(match string) string {
		parts := overlayPaidOpenRE.FindStringSubmatch(match)
		if len(parts) < 2 {
			return match
		}
		tagType := strings.TrimSpace(parts[1])
		attrStr := ""
		if len(parts) > 2 {
			attrStr = strings.TrimSpace(parts[2])
		}
		attrs := []string{}
		if tagType != "" {
			attrs = append(attrs, `type="`+tagType+`"`)
		}
		for _, token := range strings.Fields(attrStr) {
			kv := strings.SplitN(token, "=", 2)
			if len(kv) != 2 {
				continue
			}
			key := strings.TrimSpace(kv[0])
			val := strings.Trim(strings.TrimSpace(kv[1]), `"'`)
			if key == "" || val == "" {
				continue
			}
			attrs = append(attrs, key+`="`+val+`"`)
		}
		if len(attrs) > 0 {
			return "\n<cms-paid-start " + strings.Join(attrs, " ") + "></cms-paid-start>\n"
		}
		return "\n<cms-paid-start></cms-paid-start>\n"
	})
	body = overlayPaidCloseRE.ReplaceAllStringFunc(body, func(match string) string {
		parts := overlayPaidCloseRE.FindStringSubmatch(match)
		if len(parts) < 2 {
			return match
		}
		tagType := strings.TrimSpace(parts[1])
		if tagType != "" {
			return "\n<cms-paid-end type=\"" + tagType + "\"></cms-paid-end>\n"
		}
		return "\n<cms-paid-end></cms-paid-end>\n"
	})
	return body
}

func isReservedOverlayFrontMatterKey(key string) bool {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "title", "slug", "draft", "date", "publishdate", "lastmod", "layout",
		"description", "summary", "cover", "image", "author", "authors",
		"categories", "tags", "paid", "access_policy", "required_tier",
		"language", "content_id":
		return true
	default:
		return false
	}
}

func extractOverlayRequiredTier(accessPolicy, pricingRule *string) string {
	for _, raw := range []*string{accessPolicy, pricingRule} {
		if raw == nil || strings.TrimSpace(*raw) == "" {
			continue
		}
		var payload map[string]interface{}
		if err := json.Unmarshal([]byte(*raw), &payload); err != nil {
			continue
		}
		if v, ok := payload["required_tier"]; ok {
			if s := strings.TrimSpace(fmt.Sprint(v)); s != "" && s != "<nil>" {
				return s
			}
		}
	}
	return ""
}
