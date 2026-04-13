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

type parsedImportData struct {
	SourceType     string
	Entries        []importEntry
	Navigation     []tenant.NavigationItem
	LanguageCounts map[string]int
	Warnings       []string
}

type importEntry struct {
	SourceID    string
	SourceSlug  string
	SourcePath  string
	Type        string
	Title       string
	Slug        string
	Body        string
	Language    string
	Status      string
	PublishedAt *time.Time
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
	}

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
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
			nav, warn := parseHugoNavigationFromConfig(lower, data)
			if warn != "" {
				out.Warnings = append(out.Warnings, warn)
			}
			if len(nav) > 0 {
				out.Navigation = nav
			}
			continue
		}

		if !isHugoContentFile(lower) {
			continue
		}
		data, readErr := readZipFile(f, 8*1024*1024)
		if readErr != nil {
			return nil, readErr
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

		out.Entries = append(out.Entries, importEntry{
			SourceID:    toString(m["id"]),
			SourceSlug:  slug,
			SourcePath:  "ghost:" + slug,
			Type:        entryType,
			Title:       pickFirstNonEmpty(title, slug),
			Slug:        slug,
			Body:        body,
			Language:    language,
			Status:      status,
			PublishedAt: publishedAt,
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
	typ := inferContentTypeFromPath(path)
	publishedAt := parseFlexibleTime(getMetaString(meta, "date"))
	if publishedAt == nil {
		publishedAt = parseFlexibleTime(getMetaString(meta, "publishDate"))
	}

	return importEntry{
		SourceSlug:  slug,
		SourcePath:  path,
		Type:        typ,
		Title:       title,
		Slug:        slug,
		Body:        body,
		Language:    lang,
		Status:      status,
		PublishedAt: publishedAt,
	}, true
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

func parseHugoNavigationFromConfig(path string, data []byte) ([]tenant.NavigationItem, string) {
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

	menuNode := cfg["menu"]
	// Support config/_default/menus.*: { main: [...] } without top-level menu.
	if menuNode == nil {
		menuNode = cfg
	}
	menuMap := asMap(menuNode)
	main := menuMap["main"]
	mainList, _ := main.([]interface{})
	items := make([]tenant.NavigationItem, 0, len(mainList))
	for _, it := range mainList {
		m := asMap(it)
		label := pickFirstNonEmpty(toString(m["name"]), toString(m["title"]))
		url := normalizeNavURL(pickFirstNonEmpty(toString(m["url"]), toString(m["link"]), toString(m["pageRef"]), toString(m["identifier"])))
		if label == "" || url == "" {
			continue
		}
		items = append(items, tenant.NavigationItem{Label: label, URL: url})
	}
	return items, ""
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
	if strings.HasPrefix(path, "config/_default/menus.") {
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
	if strings.Contains(lower, "/posts/") || strings.Contains(lower, "/post/") {
		return "post"
	}
	if strings.Contains(lower, "/pages/") || strings.HasSuffix(lower, "/_index.md") || strings.HasSuffix(lower, "/index.md") {
		return "page"
	}
	return "post"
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
	for k, v := range meta {
		if strings.EqualFold(strings.TrimSpace(k), key) {
			return strings.TrimSpace(fmt.Sprintf("%v", v))
		}
	}
	return ""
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
