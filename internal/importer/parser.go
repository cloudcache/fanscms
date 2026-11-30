package importer

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"cms/internal/tenant"
	"cms/pkg/utils"

	toml "github.com/pelletier/go-toml/v2"
	"gopkg.in/yaml.v3"
)

// sectionMeta stores metadata extracted from _index.md files.
// Used to name categories during import.
type sectionMeta struct {
	Title string // front matter title from _index.md
	Path  string // e.g. "posts", "blog/tutorials"
}

type parsedImportData struct {
	SourceType     string
	Entries        []importEntry
	WorkspaceFiles []importWorkspaceFile
	// SectionMetas holds titles extracted from _index.md files, keyed by
	// section path (e.g. "posts" → {Title: "Blog Posts"}).
	SectionMetas map[string]sectionMeta
	Navigation   []tenant.NavigationItem
	// Menus is the new multi-language navigation structure parsed from
	// Hugo config (config.toml/yaml `[languages.<lang>.menu.main]` etc.).
	// Format: { menuName: { lang: [items] } }. When present it is the
	// authoritative source; the legacy Navigation slice is kept for
	// backward compatibility with existing apply paths.
	// Items use the same shape that build.MenuItem JSON-encodes to.
	Menus MenuConfigJSON `json:"-"`
	// ThemeName extracted from config.toml/yaml's `theme` key. Set on
	// the tenant only when a matching platform theme exists.
	ThemeName string
	// ThemeParams extracted from config's `params` block. Stored as JSON
	// in tenant_theme_config.theme_params.
	ThemeParams map[string]any `json:"-"`
	// StaticFiles enumerates files under static/ in the import archive.
	// Paths are relative to static/ root.
	StaticFiles      []importStaticFile `json:"-"`
	WorkspaceRoots   map[string]int     `json:"-"`
	HasGoMod         bool
	HasVendorModules bool
	HasPackageJSON   bool
	HasPackageLock   bool
	HasPnpmLock      bool
	HasYarnLock      bool
	HasNodeModules   bool
	HasPostCSS       bool
	HasTailwind      bool
	UsesModules      bool
	UsesMounts       bool
	UsesOutputs      bool
	LanguageCounts   map[string]int
	Warnings         []string
}

// MenuConfigJSON mirrors build.MenuConfig without importing the build
// package (which would create an import cycle). Same JSON shape, hence
// stored verbatim into tenants.settings.navigation.
type MenuConfigJSON map[string]map[string][]map[string]interface{}

// importStaticFile is one file extracted from an import archive's static/
// directory. The bytes are kept in memory because static/ is typically
// small (< 10 MB); large sites will hit the per-file readZipFile cap and
// be skipped with a warning.
type importStaticFile struct {
	Path string // relative to static/ root, e.g. "css/site.css"
	Body []byte
}

type importWorkspaceFile struct {
	Path string // relative to workspace root, e.g. "layouts/_default/baseof.html"
	Body []byte
}

type importEntry struct {
	SourceID          string
	SourceSlug        string
	SourcePath        string
	LogicalPath       string
	BundleKind        string
	SectionPath       string
	SourceFormat      string
	SourceFrontMatter string
	Type              string
	Title             string
	Slug              string
	Body              string
	Language          string
	Status            string
	Layout            string
	Excerpt           string
	CoverImageURL     string
	MetaJSON          string
	// Section is the Hugo content section derived from the source directory
	// path (e.g. "posts" from content/posts/my-article/index.md).
	// Empty for root-level pages.
	Section string
	// Categories extracted from front matter (categories: [xxx]).
	Categories []string
	// Tags extracted from front matter (tags: [xxx]).
	FrontMatterTags []string
	PublishedAt     *time.Time
}

var (
	langCodeRe       = regexp.MustCompile(`^[a-z]{2}(?:-[a-z0-9]{2,8})*$`)
	hugoSuffixLangRe = regexp.MustCompile(`\.([a-z]{2}(?:-[a-z0-9]{2,8})?)\.(md|markdown)$`)
	hugoBaseLangRe   = regexp.MustCompile(`^(.*)\.([a-z]{2}(?:-[a-z0-9]{2,8})?)$`)
	wpItemRe         = regexp.MustCompile(`(?is)<item>(.*?)</item>`)
	wpPostMetaRe     = regexp.MustCompile(`(?is)<wp:postmeta>(.*?)</wp:postmeta>`)
	wpMetaKeyRe      = regexp.MustCompile(`(?is)<wp:meta_key>(.*?)</wp:meta_key>`)
	wpMetaValueRe    = regexp.MustCompile(`(?is)<wp:meta_value>(.*?)</wp:meta_value>`)
)

func parseImportArtifact(sourceType, storagePath string) (*parsedImportData, error) {
	source := strings.ToLower(strings.TrimSpace(sourceType))
	switch source {
	case "hugo":
		return parseHugoArchive(storagePath)
	case "ghost":
		return parseGhostJSON(storagePath)
	case "wordpress":
		return parseWordPressXML(storagePath)
	default:
		switch strings.ToLower(filepath.Ext(storagePath)) {
		case ".zip":
			return parseHugoArchive(storagePath)
		case ".json":
			return parseGhostJSON(storagePath)
		case ".xml":
			return parseWordPressXML(storagePath)
		default:
			return nil, fmt.Errorf("不支持的导入源类型: %s", sourceType)
		}
	}
}

func parseHugoArchive(storagePath string) (*parsedImportData, error) {
	zr, err := zip.OpenReader(storagePath)
	if err != nil {
		return nil, fmt.Errorf("打开 Hugo 导入包失败: %w", err)
	}
	defer zr.Close()

	out := &parsedImportData{
		SourceType:     "hugo",
		LanguageCounts: map[string]int{},
		WorkspaceRoots: map[string]int{},
	}

	out.ThemeParams = map[string]any{}
	out.Menus = MenuConfigJSON{}
	const (
		maxArchiveEntries      = 20000
		maxArchiveUncompressed = int64(1 << 30) // 1 GiB declared uncompressed total
	)
	if len(zr.File) > maxArchiveEntries {
		return nil, fmt.Errorf("导入包文件数量过多（%d）", len(zr.File))
	}
	var totalUncompressed int64
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if f.FileInfo().Mode()&os.ModeSymlink != 0 {
			continue
		}
		totalUncompressed += int64(f.UncompressedSize64)
		if totalUncompressed > maxArchiveUncompressed {
			return nil, fmt.Errorf("导入包解压后总体积过大（疑似压缩炸弹）")
		}
		name := filepath.ToSlash(strings.TrimSpace(f.Name))
		if isUnsafeArchivePath(name) {
			return nil, fmt.Errorf("导入包包含不安全路径: %s", f.Name)
		}
		lower := strings.ToLower(name)

		if isHugoConfigFile(lower) {
			data, readErr := readZipFile(f, 8*1024*1024)
			if readErr != nil {
				return nil, readErr
			}
			parsed, warn := parseHugoConfigFile(lower, data)
			if warn != "" {
				out.Warnings = append(out.Warnings, warn)
			}
			if parsed != nil {
				// Legacy single-array nav: only set when no multi-lang
				// version was found yet.
				if len(parsed.Nav) > 0 && len(out.Navigation) == 0 {
					out.Navigation = parsed.Nav
				}
				// Multi-language menus take priority — merge across files.
				for menuName, perLang := range parsed.Menus {
					if _, ok := out.Menus[menuName]; !ok {
						out.Menus[menuName] = map[string][]map[string]interface{}{}
					}
					for lang, items := range perLang {
						out.Menus[menuName][lang] = items
					}
				}
				if parsed.Theme != "" && out.ThemeName == "" {
					out.ThemeName = parsed.Theme
				}
				for k, v := range parsed.Params {
					if _, ok := out.ThemeParams[k]; !ok {
						out.ThemeParams[k] = v
					}
				}
				if parsed.UsesModules {
					out.UsesModules = true
				}
				if parsed.UsesMounts {
					out.UsesMounts = true
				}
				if parsed.UsesOutputs {
					out.UsesOutputs = true
				}
			}
			recordWorkspaceFile(out, name, data)
			continue
		}

		if isHugoStaticFile(lower) {
			data, readErr := readZipFile(f, 8*1024*1024)
			if readErr != nil {
				out.Warnings = append(out.Warnings, fmt.Sprintf("跳过过大静态文件: %s", name))
				continue
			}
			rel := strings.TrimPrefix(name, "static/")
			out.StaticFiles = append(out.StaticFiles, importStaticFile{Path: rel, Body: data})
			recordWorkspaceFile(out, name, data)
			continue
		}

		if shouldPreserveWorkspaceFile(lower) && !isHugoContentFile(lower) {
			data, readErr := readZipFile(f, 8*1024*1024)
			if readErr != nil {
				out.Warnings = append(out.Warnings, fmt.Sprintf("跳过过大工作区文件: %s", name))
				continue
			}
			recordWorkspaceFile(out, name, data)
			continue
		}

		if !isHugoContentFile(lower) {
			continue
		}
		data, readErr := readZipFile(f, 8*1024*1024)
		if readErr != nil {
			return nil, readErr
		}
		recordWorkspaceFile(out, name, data)

		// _index.md files are branch bundles (section metadata), not content.
		// Extract their title as section metadata for category naming.
		baseName := strings.ToLower(filepath.Base(name))
		if baseName == "_index.md" || baseName == "_index.markdown" {
			section := extractHugoSection(name)
			if section == "" {
				// Root _index.md — skip, it's the homepage.
				// But also try without section (e.g. content/_index.md).
				trimmed := strings.TrimPrefix(filepath.ToSlash(name), "content/")
				dir := filepath.Dir(trimmed)
				if dir != "." && dir != "" {
					section = strings.Split(dir, "/")[0]
				}
			}
			if section != "" {
				meta, _ := parseFrontMatter(string(data))
				title := getMetaString(meta, "title")
				if title != "" {
					if out.SectionMetas == nil {
						out.SectionMetas = map[string]sectionMeta{}
					}
					out.SectionMetas[section] = sectionMeta{
						Title: title,
						Path:  section,
					}
				}
			}
			continue // don't import _index.md as content
		}

		entry, ok := parseHugoContentFile(name, string(data))
		if !ok {
			continue
		}
		out.Entries = append(out.Entries, entry)
	}

	sort.Slice(out.Entries, func(i, j int) bool {
		return out.Entries[i].SourcePath < out.Entries[j].SourcePath
	})
	finalizeLanguageCounts(out)
	if len(out.Entries) == 0 {
		out.Warnings = append(out.Warnings, "未在 Hugo 导入包中发现可导入内容（content/*.md）")
	}
	return out, nil
}

func parseGhostJSON(storagePath string) (*parsedImportData, error) {
	b, err := os.ReadFile(storagePath)
	if err != nil {
		return nil, fmt.Errorf("读取 Ghost 导出文件失败: %w", err)
	}

	var payload map[string]interface{}
	if err := json.Unmarshal(b, &payload); err != nil {
		return nil, fmt.Errorf("解析 Ghost 导出文件失败: %w", err)
	}

	out := &parsedImportData{
		SourceType:     "ghost",
		LanguageCounts: map[string]int{},
	}

	dbList, _ := payload["db"].([]interface{})
	for _, dbNode := range dbList {
		dataNode := asMap(dbNode)["data"]
		dataMap := asMap(dataNode)
		parseGhostEntries(out, dataMap["posts"], "post")
		parseGhostEntries(out, dataMap["pages"], "page")
		if len(out.Navigation) == 0 {
			out.Navigation = parseGhostNavigation(dataMap["navigation"])
		}
	}
	finalizeLanguageCounts(out)
	if len(out.Entries) == 0 {
		out.Warnings = append(out.Warnings, "未在 Ghost 导出文件中发现可导入内容")
	}
	return out, nil
}

func parseWordPressXML(storagePath string) (*parsedImportData, error) {
	b, err := os.ReadFile(storagePath)
	if err != nil {
		return nil, fmt.Errorf("读取 WordPress 导出文件失败: %w", err)
	}
	raw := string(b)

	defaultLang := normalizeLanguage(stripXMLText(extractXMLTag(raw, "language")))
	if defaultLang == "" {
		defaultLang = "zh"
	}

	out := &parsedImportData{
		SourceType:     "wordpress",
		LanguageCounts: map[string]int{},
	}

	items := wpItemRe.FindAllStringSubmatch(raw, -1)
	for _, m := range items {
		if len(m) < 2 {
			continue
		}
		item := m[1]
		postType := strings.ToLower(stripXMLText(extractXMLTag(item, "wp:post_type")))
		if postType != "post" && postType != "page" {
			continue
		}

		title := stripXMLText(extractXMLTag(item, "title"))
		slug := stripXMLText(extractXMLTag(item, "wp:post_name"))
		if slug == "" {
			slug = utils.Slugify(title)
		}
		if slug == "" {
			slug = fmt.Sprintf("wp-%d", len(out.Entries)+1)
		}

		status := strings.ToLower(stripXMLText(extractXMLTag(item, "wp:status")))
		if status != "publish" && status != "published" {
			status = "draft"
		} else {
			status = "published"
		}

		body := stripXMLText(extractXMLTag(item, "content:encoded"))
		if body == "" {
			body = stripXMLText(extractXMLTag(item, "description"))
		}

		lang := detectWordPressItemLanguage(item, defaultLang)
		postID := stripXMLText(extractXMLTag(item, "wp:post_id"))
		var publishedAt *time.Time
		if t := parseFlexibleTime(stripXMLText(extractXMLTag(item, "wp:post_date_gmt"))); t != nil {
			publishedAt = t
		} else if t := parseFlexibleTime(stripXMLText(extractXMLTag(item, "pubDate"))); t != nil {
			publishedAt = t
		}

		wpExcerpt := stripXMLText(extractXMLTag(item, "excerpt:encoded"))

		out.Entries = append(out.Entries, importEntry{
			SourceID:    postID,
			SourceSlug:  slug,
			SourcePath:  "wxr:item:" + postID,
			Type:        postType,
			Title:       pickFirstNonEmpty(title, slug),
			Slug:        slug,
			Body:        body,
			Language:    lang,
			Status:      status,
			Excerpt:     wpExcerpt,
			PublishedAt: publishedAt,
		})
	}

	finalizeLanguageCounts(out)
	if len(out.Entries) == 0 {
		out.Warnings = append(out.Warnings, "未在 WordPress 导出文件中发现可导入内容")
	}
	return out, nil
}

func parseGhostEntries(out *parsedImportData, node interface{}, entryType string) {
	list, _ := node.([]interface{})
	for _, item := range list {
		m := asMap(item)
		title := toString(m["title"])
		slug := toString(m["slug"])
		if slug == "" {
			slug = utils.Slugify(title)
		}
		if slug == "" {
			continue
		}

		status := strings.ToLower(toString(m["status"]))
		if status != "published" {
			status = "draft"
		}

		body := toString(m["html"])
		if body == "" {
			body = toString(m["plaintext"])
		}
		if body == "" {
			body = toString(m["mobiledoc"])
		}
		if body == "" {
			body = toString(m["lexical"])
		}

		var publishedAt *time.Time
		publishedAt = parseFlexibleTime(toString(m["published_at"]))
		language := normalizeLanguage(toString(m["locale"]))
		if language == "" {
			language = "en"
		}

		excerpt := pickFirstNonEmpty(
			toString(m["custom_excerpt"]),
			toString(m["meta_description"]),
		)
		coverImage := pickFirstNonEmpty(
			toString(m["feature_image"]),
			toString(m["og_image"]),
		)

		out.Entries = append(out.Entries, importEntry{
			SourceID:      toString(m["id"]),
			SourceSlug:    slug,
			SourcePath:    "ghost:" + slug,
			Type:          entryType,
			Title:         pickFirstNonEmpty(title, slug),
			Slug:          slug,
			Body:          body,
			Language:      language,
			Status:        status,
			Excerpt:       excerpt,
			CoverImageURL: coverImage,
			PublishedAt:   publishedAt,
		})
	}
}

func parseGhostNavigation(node interface{}) []tenant.NavigationItem {
	list, _ := node.([]interface{})
	items := make([]tenant.NavigationItem, 0, len(list))
	for _, n := range list {
		m := asMap(n)
		label := toString(m["label"])
		if label == "" {
			label = toString(m["title"])
		}
		url := normalizeNavURL(toString(m["url"]))
		if label == "" || url == "" {
			continue
		}
		items = append(items, tenant.NavigationItem{Label: label, URL: url})
	}
	return items
}

func parseHugoContentFile(path string, raw string) (importEntry, bool) {
	path = filepath.ToSlash(path)
	meta, body := parseFrontMatter(raw)
	lang := pickFirstNonEmpty(
		normalizeLanguage(getMetaString(meta, "lang")),
		normalizeLanguage(getMetaString(meta, "language")),
		detectLanguageFromHugoPath(path),
		"zh",
	)
	title := pickFirstNonEmpty(getMetaString(meta, "title"), getMetaString(meta, "name"), filepath.Base(path))
	slug := pickFirstNonEmpty(getMetaString(meta, "slug"), getMetaString(meta, "url"))
	if slug == "" {
		slug = slugFromHugoFile(path)
	}
	slug = normalizeSlug(slug)
	if slug == "" {
		return importEntry{}, false
	}

	status := "published"
	if getMetaBool(meta, "draft") || strings.ToLower(getMetaString(meta, "status")) == "draft" {
		status = "draft"
	}
	typ := pickFirstNonEmpty(getMetaString(meta, "type"), inferContentTypeFromPath(path))
	publishedAt := parseFlexibleTime(getMetaString(meta, "date"))
	if publishedAt == nil {
		publishedAt = parseFlexibleTime(getMetaString(meta, "publishDate"))
	}

	layout := getMetaString(meta, "layout")
	excerpt := pickFirstNonEmpty(
		getMetaString(meta, "description"),
		getMetaString(meta, "summary"),
	)
	coverImage := pickFirstNonEmpty(
		getMetaString(meta, "image"),
		getMetaString(meta, "cover"),
		getMetaString(meta, "featured_image"),
		getMetaString(meta, "thumbnail"),
	)
	// Hugo sometimes uses images.cover or params.cover as a map; try
	// to extract string value from nested structures.
	if coverImage == "" {
		if images, ok := meta["images"].([]interface{}); ok && len(images) > 0 {
			coverImage = toString(images[0])
		}
	}

	// Extract Hugo section from directory structure.
	section := extractHugoSection(path)
	logicalPath := strings.TrimPrefix(filepath.ToSlash(path), "content/")
	bundleKind := inferHugoBundleKind(path)
	sourceFrontMatter := ""
	if len(meta) > 0 {
		if b, err := json.Marshal(meta); err == nil {
			sourceFrontMatter = string(b)
		}
	}

	// Extract categories and tags from front matter.
	fmCategories := mergeFrontMatterLists(
		extractFrontMatterList(meta, "categories"),
		extractFrontMatterList(meta, "category"),
	)
	fmTags := mergeFrontMatterLists(
		extractFrontMatterList(meta, "tags"),
		extractFrontMatterList(meta, "tag"),
	)

	// If no front matter categories but we have a section, use the section
	// as an implicit category — this preserves the Hugo convention where
	// content/posts/ means the content belongs to the "posts" section.
	if len(fmCategories) == 0 && section != "" {
		fmCategories = []string{section}
	}

	return importEntry{
		SourceSlug:        slug,
		SourcePath:        path,
		LogicalPath:       logicalPath,
		BundleKind:        bundleKind,
		SectionPath:       section,
		SourceFormat:      "markdown",
		SourceFrontMatter: sourceFrontMatter,
		Type:              typ,
		Title:             title,
		Slug:              slug,
		Body:              body,
		Language:          lang,
		Status:            status,
		Layout:            layout,
		Excerpt:           excerpt,
		CoverImageURL:     coverImage,
		MetaJSON:          importMetaJSON(meta),
		Section:           section,
		Categories:        fmCategories,
		FrontMatterTags:   fmTags,
		PublishedAt:       publishedAt,
	}, true
}

func importMetaJSON(meta map[string]interface{}) string {
	if len(meta) == 0 {
		return ""
	}
	out := map[string]interface{}{}
	for k, v := range meta {
		key := strings.ToLower(strings.TrimSpace(k))
		if key == "" || isImportControlledFrontMatterKey(key) {
			continue
		}
		out[k] = v
	}
	if len(out) == 0 {
		return ""
	}
	b, err := json.Marshal(out)
	if err != nil {
		return ""
	}
	return string(b)
}

func isImportControlledFrontMatterKey(key string) bool {
	switch key {
	case "title", "slug", "type", "draft", "date", "publishdate", "published", "lastmod",
		"lang", "language", "layout", "description", "summary",
		"image", "images", "cover", "featured_image", "thumbnail",
		"categories", "category", "tags", "tag",
		"author", "authors", "aliases", "url":
		return true
	default:
		return false
	}
}

func inferHugoBundleKind(path string) string {
	base := strings.ToLower(filepath.Base(path))
	switch base {
	case "index.md", "index.markdown":
		return "leaf"
	case "_index.md", "_index.markdown":
		return "branch"
	default:
		return "regular"
	}
}

func parseFrontMatter(raw string) (map[string]interface{}, string) {
	if strings.HasPrefix(raw, "---\n") {
		if idx := strings.Index(raw[4:], "\n---"); idx >= 0 {
			front := raw[4 : idx+4]
			body := strings.TrimLeft(raw[idx+8:], "\n\r")
			meta := map[string]interface{}{}
			if err := yaml.Unmarshal([]byte(front), &meta); err == nil {
				return meta, body
			}
		}
	}
	if strings.HasPrefix(raw, "+++\n") {
		if idx := strings.Index(raw[4:], "\n+++"); idx >= 0 {
			front := raw[4 : idx+4]
			body := strings.TrimLeft(raw[idx+8:], "\n\r")
			meta := map[string]interface{}{}
			if err := toml.Unmarshal([]byte(front), &meta); err == nil {
				return meta, body
			}
		}
	}
	return map[string]interface{}{}, raw
}

// parsedHugoConfig is what one Hugo config file (or a config/_default/menus.*
// file) yields after parsing. Aggregated across files in parseHugoArchive.
type parsedHugoConfig struct {
	Nav         []tenant.NavigationItem // legacy single-language fallback
	Menus       MenuConfigJSON          // multi-language: menuName → lang → items
	Theme       string                  // top-level `theme` setting
	Params      map[string]any          // top-level `params`
	UsesModules bool
	UsesMounts  bool
	UsesOutputs bool
}

// parseHugoConfigFile decodes a Hugo config file and extracts:
//
//   - top-level `menu.<name>`         (single-language; mapped to default lang)
//   - `[languages.<lang>.menu.<name>]` blocks (multi-language)
//   - per-language menus.<lang>.<name> file (Hugo's split-config layout)
//   - `theme = "..."`
//   - `[params]`
//
// The function tolerates both top-level menus (`menu.main`) and Hugo's
// split-config style (`config/_default/menus.<lang>.<name>` listing items
// directly).
func parseHugoConfigFile(path string, data []byte) (*parsedHugoConfig, string) {
	ext := strings.ToLower(filepath.Ext(path))
	cfg := map[string]interface{}{}
	switch ext {
	case ".yaml", ".yml":
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return nil, "导航配置解析失败（yaml）"
		}
	case ".toml":
		if err := toml.Unmarshal(data, &cfg); err != nil {
			return nil, "导航配置解析失败（toml）"
		}
	case ".json":
		if err := json.Unmarshal(data, &cfg); err != nil {
			return nil, "导航配置解析失败（json）"
		}
	default:
		return nil, ""
	}

	out := &parsedHugoConfig{
		Menus:  MenuConfigJSON{},
		Params: map[string]any{},
	}
	if bytesLookLikeHugoModules(data) {
		out.UsesModules = true
	}
	if bytesLookLikeHugoMounts(data) {
		out.UsesMounts = true
	}
	if bytesLookLikeHugoOutputs(data) {
		out.UsesOutputs = true
	}

	// 1) Hugo split-config: config/_default/menus.<lang>.<ext>
	//    File body itself maps menu name → list (no nesting under "menu").
	//    Accepts paths like config/_default/menus.en.toml.
	if strings.Contains(path, "config/_default/menus.") {
		base := filepath.Base(path)
		// menus.<lang>.<ext>
		stripped := strings.TrimPrefix(base, "menus.")
		stripped = strings.TrimSuffix(stripped, ext)
		lang := strings.ToLower(stripped)
		if lang == "" {
			lang = "zh"
		}
		for menuName, raw := range cfg {
			items := decodeMenuItems(raw)
			if len(items) > 0 {
				if _, ok := out.Menus[menuName]; !ok {
					out.Menus[menuName] = map[string][]map[string]interface{}{}
				}
				out.Menus[menuName][lang] = items
			}
		}
		return out, ""
	}

	// 2) Theme + params from main config.
	if v := toString(cfg["theme"]); v != "" {
		out.Theme = v
	}
	if pm := asMap(cfg["params"]); len(pm) > 0 {
		for k, v := range pm {
			out.Params[k] = v
		}
	}

	// 3) Top-level `menu.<name>` (single language).
	defaultLang := strings.ToLower(toString(cfg["defaultContentLanguage"]))
	if defaultLang == "" {
		defaultLang = strings.ToLower(toString(cfg["languageCode"]))
	}
	if defaultLang == "" {
		defaultLang = "zh"
	}
	if dash := strings.IndexByte(defaultLang, '-'); dash > 0 {
		defaultLang = defaultLang[:dash]
	}

	if menuMap := asMap(cfg["menu"]); len(menuMap) > 0 {
		for menuName, raw := range menuMap {
			items := decodeMenuItems(raw)
			if len(items) > 0 {
				if _, ok := out.Menus[menuName]; !ok {
					out.Menus[menuName] = map[string][]map[string]interface{}{}
				}
				out.Menus[menuName][defaultLang] = items
				if menuName == "main" {
					out.Nav = legacyNavFromMenuItems(items)
				}
			}
		}
	}

	// 4) Multi-language: [languages.<lang>] { menu = { main = [...] } }
	if langsMap := asMap(cfg["languages"]); len(langsMap) > 0 {
		for rawLang, langCfg := range langsMap {
			lang := strings.ToLower(rawLang)
			if dash := strings.IndexByte(lang, '-'); dash > 0 {
				lang = lang[:dash]
			}
			lc := asMap(langCfg)
			menuMap := asMap(lc["menu"])
			if len(menuMap) == 0 {
				// Hugo also accepts [languages.<lang>.menus.<name>]
				menuMap = asMap(lc["menus"])
			}
			for menuName, raw := range menuMap {
				items := decodeMenuItems(raw)
				if len(items) == 0 {
					continue
				}
				if _, ok := out.Menus[menuName]; !ok {
					out.Menus[menuName] = map[string][]map[string]interface{}{}
				}
				out.Menus[menuName][lang] = items
			}
		}
	}

	return out, ""
}

// decodeMenuItems converts a config menu list into the [{name,url,...}] shape
// our MenuItem encoder expects. Tolerates both `[[menu.main]]` array-of-table
// (TOML) and `menu.main: [...]` (YAML) forms.
func decodeMenuItems(raw interface{}) []map[string]interface{} {
	list, ok := raw.([]interface{})
	if !ok {
		return nil
	}
	out := make([]map[string]interface{}, 0, len(list))
	for i, it := range list {
		m := asMap(it)
		name := pickFirstNonEmpty(toString(m["name"]), toString(m["title"]))
		url := normalizeNavURL(pickFirstNonEmpty(
			toString(m["url"]), toString(m["link"]),
			toString(m["pageRef"]), toString(m["identifier"]),
		))
		if name == "" || url == "" {
			continue
		}
		item := map[string]interface{}{
			"name":   name,
			"url":    url,
			"weight": menuItemWeight(m, i),
		}
		// Optional i18n_key is preserved when source explicitly sets it.
		if key := toString(m["i18n_key"]); key != "" {
			item["params"] = map[string]interface{}{"i18n_key": key}
		}
		out = append(out, item)
	}
	return out
}

func menuItemWeight(m map[string]interface{}, fallbackIndex int) int {
	for _, key := range []string{"weight", "Weight"} {
		switch v := m[key].(type) {
		case int:
			return v
		case int64:
			return int(v)
		case float64:
			return int(v)
		}
	}
	return (fallbackIndex + 1) * 10
}

// legacyNavFromMenuItems projects the new shape back into the legacy
// []tenant.NavigationItem so existing single-language apply paths keep
// working. Multi-language imports rely on parsedImportData.Menus directly.
func legacyNavFromMenuItems(items []map[string]interface{}) []tenant.NavigationItem {
	out := make([]tenant.NavigationItem, 0, len(items))
	for _, it := range items {
		out = append(out, tenant.NavigationItem{
			Label: toString(it["name"]),
			URL:   toString(it["url"]),
		})
	}
	return out
}

func bytesLookLikeHugoModules(data []byte) bool {
	lower := strings.ToLower(string(data))
	return strings.Contains(lower, "module:") ||
		strings.Contains(lower, "[module]") ||
		strings.Contains(lower, "module.imports") ||
		strings.Contains(lower, "[[module.imports]]")
}

func bytesLookLikeHugoMounts(data []byte) bool {
	lower := strings.ToLower(string(data))
	return strings.Contains(lower, "module.mounts") ||
		strings.Contains(lower, "[[module.mounts]]") ||
		strings.Contains(lower, "mounts:")
}

func bytesLookLikeHugoOutputs(data []byte) bool {
	lower := strings.ToLower(string(data))
	return strings.Contains(lower, "outputs:") ||
		strings.Contains(lower, "[outputs]") ||
		strings.Contains(lower, "outputformats:") ||
		strings.Contains(lower, "[outputformats]") ||
		strings.Contains(lower, "mediatypes:") ||
		strings.Contains(lower, "[mediatypes]")
}

func shouldPreserveWorkspaceFile(path string) bool {
	path = filepath.ToSlash(strings.TrimSpace(path))
	lower := strings.ToLower(path)
	if lower == "" {
		return false
	}
	switch {
	case isHugoConfigFile(lower):
		return true
	case strings.HasPrefix(lower, "content/"),
		strings.HasPrefix(lower, "layouts/"),
		strings.HasPrefix(lower, "assets/"),
		strings.HasPrefix(lower, "data/"),
		strings.HasPrefix(lower, "i18n/"),
		strings.HasPrefix(lower, "static/"),
		strings.HasPrefix(lower, "archetypes/"),
		strings.HasPrefix(lower, "_vendor/"),
		strings.HasPrefix(lower, "node_modules/"),
		strings.HasPrefix(lower, "themes/"),
		strings.HasPrefix(lower, "config/"):
		return true
	case lower == "go.mod",
		lower == "go.sum",
		lower == "package.json",
		lower == "package-lock.json",
		lower == "pnpm-lock.yaml",
		lower == "yarn.lock",
		lower == "postcss.config.js",
		lower == "postcss.config.cjs",
		lower == "postcss.config.mjs",
		lower == "tailwind.config.js",
		lower == "tailwind.config.cjs",
		lower == "tailwind.config.mjs":
		return true
	default:
		return false
	}
}

func recordWorkspaceFile(out *parsedImportData, path string, body []byte) {
	clean := filepath.ToSlash(strings.TrimSpace(path))
	if clean == "" || !shouldPreserveWorkspaceFile(clean) {
		return
	}
	out.WorkspaceFiles = append(out.WorkspaceFiles, importWorkspaceFile{
		Path: clean,
		Body: body,
	})
	if out.WorkspaceRoots == nil {
		out.WorkspaceRoots = map[string]int{}
	}
	root := workspaceRootName(clean)
	if root != "" {
		out.WorkspaceRoots[root]++
	}
	lower := strings.ToLower(clean)
	if lower == "go.mod" || lower == "go.sum" {
		out.HasGoMod = true
	}
	if strings.HasPrefix(lower, "_vendor/") {
		out.HasVendorModules = true
	}
	if lower == "package.json" {
		out.HasPackageJSON = true
	}
	if lower == "package-lock.json" {
		out.HasPackageLock = true
	}
	if lower == "pnpm-lock.yaml" {
		out.HasPnpmLock = true
	}
	if lower == "yarn.lock" {
		out.HasYarnLock = true
	}
	if lower == "postcss.config.js" || lower == "postcss.config.cjs" || lower == "postcss.config.mjs" {
		out.HasPostCSS = true
	}
	if lower == "tailwind.config.js" || lower == "tailwind.config.cjs" || lower == "tailwind.config.mjs" {
		out.HasTailwind = true
	}
	if strings.HasPrefix(lower, "node_modules/") {
		out.HasNodeModules = true
	}
}

func workspaceRootName(path string) string {
	clean := filepath.ToSlash(strings.TrimSpace(path))
	if clean == "" {
		return ""
	}
	if idx := strings.IndexByte(clean, '/'); idx > 0 {
		return clean[:idx]
	}
	return "root"
}

func readZipFile(f *zip.File, limit int64) ([]byte, error) {
	fr, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("读取导入包文件失败(%s): %w", f.Name, err)
	}
	defer fr.Close()
	data, err := io.ReadAll(io.LimitReader(fr, limit))
	if err != nil {
		return nil, fmt.Errorf("读取导入包文件失败(%s): %w", f.Name, err)
	}
	return data, nil
}

func isHugoConfigFile(path string) bool {
	if strings.HasPrefix(path, "config.") {
		return true
	}
	if strings.HasPrefix(path, "config/") {
		return true
	}
	return false
}

func isHugoContentFile(path string) bool {
	if !strings.HasPrefix(path, "content/") {
		return false
	}
	return strings.HasSuffix(path, ".md") || strings.HasSuffix(path, ".markdown")
}

// isHugoStaticFile matches files under the archive's static/ directory.
// We pull these into the tenant's static workspace so themes that reference
// /css/style.css, /js/app.js etc. continue to work after import.
func isHugoStaticFile(path string) bool {
	return strings.HasPrefix(path, "static/")
}

func isUnsafeArchivePath(name string) bool {
	if name == "" {
		return true
	}
	clean := filepath.Clean(name)
	if strings.HasPrefix(clean, "..") {
		return true
	}
	if filepath.IsAbs(clean) {
		return true
	}
	return false
}

func inferContentTypeFromPath(path string) string {
	lower := strings.ToLower(path)
	if strings.Contains(lower, "/pages/") || strings.HasSuffix(lower, "/_index.md") {
		return "page"
	}
	return "post"
}

// extractHugoSection derives the Hugo section from a content file path.
// Hugo sections correspond to the first-level directory under content/:
//
//	content/posts/my-article/index.md → "posts"
//	content/en/blog/hello.md          → "blog" (language prefix stripped)
//	content/about/index.md            → "" (leaf bundle at root)
//	content/my-page.md                → "" (root-level file)
func extractHugoSection(path string) string {
	// Strip "content/" prefix.
	trimmed := strings.TrimPrefix(filepath.ToSlash(path), "content/")
	parts := strings.Split(trimmed, "/")

	// Need at least 2 parts for a section: section/file.md or section/slug/index.md
	if len(parts) < 2 {
		return ""
	}

	first := parts[0]

	// Check if the first part is a language code (e.g. "en", "zh-CN").
	if langCodeRe.MatchString(normalizeLanguage(first)) {
		// Skip lang prefix: content/en/posts/... → section = "posts"
		if len(parts) < 3 {
			return ""
		}
		first = parts[1]
		parts = parts[1:]
	}

	// If only 2 parts remain (section/file.md), it's a standalone file in a section.
	// If 3+ parts (section/slug/index.md), it's a leaf bundle in a section.
	// Either way, first directory is the section.
	// But if it's just "slug/index.md" with no deeper nesting, that's a root leaf bundle.
	if len(parts) == 2 {
		// section/file.md — only a section if the file is not index.md (that would be a root leaf bundle)
		base := strings.ToLower(parts[1])
		if base == "index.md" || base == "index.markdown" {
			return "" // root-level leaf bundle like content/about/index.md
		}
		// section/article.md — the first part is the section
		return first
	}

	// 3+ parts: section/slug/index.md or deeper
	return first
}

// extractFrontMatterList extracts a string slice from front matter.
// Handles both []interface{} and []string representations.
func extractFrontMatterList(meta map[string]interface{}, key string) []string {
	val, ok := getMetaValue(meta, key)
	if !ok {
		return nil
	}
	switch v := val.(type) {
	case []interface{}:
		result := make([]string, 0, len(v))
		for _, item := range v {
			s := toString(item)
			if s != "" {
				result = append(result, s)
			}
		}
		return result
	case []string:
		return v
	case string:
		if v != "" {
			return []string{v}
		}
	}
	return nil
}

func mergeFrontMatterLists(lists ...[]string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, list := range lists {
		for _, item := range list {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			key := strings.ToLower(item)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, item)
		}
	}
	return out
}

func detectLanguageFromHugoPath(path string) string {
	trimmed := strings.TrimPrefix(filepath.ToSlash(path), "content/")
	parts := strings.Split(trimmed, "/")
	if len(parts) > 1 {
		first := normalizeLanguage(parts[0])
		if first != "" && langCodeRe.MatchString(first) {
			return first
		}
	}
	file := strings.ToLower(filepath.Base(path))
	if m := hugoSuffixLangRe.FindStringSubmatch(file); len(m) >= 2 {
		return normalizeLanguage(m[1])
	}
	return ""
}

func slugFromHugoFile(path string) string {
	base := filepath.Base(path)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	if m := hugoBaseLangRe.FindStringSubmatch(strings.ToLower(base)); len(m) >= 3 {
		base = m[1]
	}
	return normalizeSlug(utils.Slugify(base))
}

func parseFlexibleTime(s string) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	layouts := []string{
		time.RFC3339,
		time.RFC3339Nano,
		time.RFC1123Z,
		time.RFC1123,
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02T15:04:05Z",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return &t
		}
	}
	return nil
}

func getMetaString(meta map[string]interface{}, key string) string {
	if v, ok := getMetaValue(meta, key); ok {
		return strings.TrimSpace(fmt.Sprintf("%v", v))
	}
	return ""
}

func getMetaValue(meta map[string]interface{}, key string) (interface{}, bool) {
	for k, v := range meta {
		if strings.EqualFold(strings.TrimSpace(k), key) {
			return v, true
		}
	}
	return nil, false
}

func getMetaBool(meta map[string]interface{}, key string) bool {
	v := strings.ToLower(getMetaString(meta, key))
	return v == "true" || v == "1" || v == "yes"
}

func normalizeLanguage(lang string) string {
	lang = strings.ToLower(strings.TrimSpace(lang))
	lang = strings.ReplaceAll(lang, "_", "-")
	if lang == "" {
		return ""
	}
	if langCodeRe.MatchString(lang) {
		return lang
	}
	return ""
}

func normalizeSlug(slug string) string {
	slug = strings.TrimSpace(slug)
	slug = strings.TrimPrefix(slug, "/")
	slug = strings.TrimSuffix(slug, "/")
	if slug == "" {
		return ""
	}
	return utils.Slugify(slug)
}

func normalizeNavURL(url string) string {
	url = strings.TrimSpace(url)
	if url == "" {
		return ""
	}
	lower := strings.ToLower(url)
	if strings.HasPrefix(lower, "javascript:") || strings.HasPrefix(lower, "data:") {
		return ""
	}
	if strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://") {
		return url
	}
	if !strings.HasPrefix(url, "/") {
		url = "/" + strings.TrimPrefix(url, "./")
	}
	return url
}

func finalizeLanguageCounts(data *parsedImportData) {
	if data.LanguageCounts == nil {
		data.LanguageCounts = map[string]int{}
	}
	for i := range data.Entries {
		lang := normalizeLanguage(data.Entries[i].Language)
		if lang == "" {
			lang = "zh"
			data.Entries[i].Language = lang
		}
		data.LanguageCounts[lang]++
	}
}

func detectWordPressItemLanguage(item string, fallback string) string {
	fallback = normalizeLanguage(fallback)
	if fallback == "" {
		fallback = "zh"
	}

	metaBlocks := wpPostMetaRe.FindAllStringSubmatch(item, -1)
	for _, b := range metaBlocks {
		if len(b) < 2 {
			continue
		}
		key := strings.ToLower(stripXMLText(extractRegexGroup(wpMetaKeyRe, b[1])))
		if !strings.Contains(key, "lang") && !strings.Contains(key, "locale") && key != "language" {
			continue
		}
		v := normalizeLanguage(stripXMLText(extractRegexGroup(wpMetaValueRe, b[1])))
		if v != "" {
			return v
		}
	}
	return fallback
}

func extractRegexGroup(re *regexp.Regexp, raw string) string {
	m := re.FindStringSubmatch(raw)
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

func extractXMLTag(raw string, tag string) string {
	re := regexp.MustCompile(`(?is)<` + regexp.QuoteMeta(tag) + `(?:\s[^>]*)?>(.*?)</` + regexp.QuoteMeta(tag) + `>`)
	m := re.FindStringSubmatch(raw)
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

func stripXMLText(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "<![CDATA[")
	s = strings.TrimSuffix(s, "]]>")
	return strings.TrimSpace(s)
}

func asMap(v interface{}) map[string]interface{} {
	m, ok := v.(map[string]interface{})
	if ok {
		return m
	}
	return map[string]interface{}{}
}

func toString(v interface{}) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprintf("%v", v))
}

func pickFirstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
