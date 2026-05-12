package workspace

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

type overlaySiteConfigRow struct {
	TenantID    uint64  `gorm:"column:tenant_id"`
	TenantSlug  string  `gorm:"column:tenant_slug"`
	Name        string  `gorm:"column:name"`
	Tagline     string  `gorm:"column:tagline"`
	Description string  `gorm:"column:description"`
	LogoURL     string  `gorm:"column:logo_url"`
	FaviconURL  string  `gorm:"column:favicon_url"`
	CoverURL    string  `gorm:"column:cover_url"`
	AccentColor string  `gorm:"column:accent_color"`
	Language    string  `gorm:"column:language"`
	Locale      string  `gorm:"column:locale"`
	Timezone    string  `gorm:"column:timezone"`
	PerPage     int     `gorm:"column:per_page"`
	ThemeParams *string `gorm:"column:theme_params"`
	CustomCSS   *string `gorm:"column:custom_css"`
	Settings    *string `gorm:"column:settings"`
	ThemeMode   string  `gorm:"column:theme_mode"`
	ThemeEngine string  `gorm:"column:theme_engine"`
	ThemeName   string  `gorm:"column:theme_name"`
}

type overlayNavigationItem struct {
	Name   string                 `json:"name"`
	Label  string                 `json:"label"`
	URL    string                 `json:"url"`
	Weight int                    `json:"weight"`
	Params map[string]interface{} `json:"params"`
}

type overlayLocalization struct {
	Enabled            bool              `json:"enabled"`
	SupportedLanguages []string          `json:"supported_languages"`
	DefaultLanguage    string            `json:"default_language"`
	AutoDetect         bool              `json:"auto_detect"`
	HomeSlugs          map[string]string `json:"home_slugs"`
}

func (s *Service) SyncOverlaySiteConfig(ctx context.Context, revisionID, tenantID uint64) error {
	if s == nil || s.db == nil || s.fs == nil || revisionID == 0 || tenantID == 0 {
		return nil
	}

	var row overlaySiteConfigRow
	if err := s.db.WithContext(ctx).Raw(`
		SELECT t.id AS tenant_id, t.slug AS tenant_slug, t.name,
		       COALESCE(t.tagline, '') AS tagline,
		       COALESCE(t.description, '') AS description,
		       COALESCE(t.logo_url, '') AS logo_url,
		       COALESCE(t.favicon_url, '') AS favicon_url,
		       COALESCE(t.cover_url, '') AS cover_url,
		       COALESCE(t.accent_color, '') AS accent_color,
		       COALESCE(t.language, '') AS language,
		       COALESCE(t.locale, '') AS locale,
		       COALESCE(t.timezone, '') AS timezone,
		       COALESCE(t.per_page, 10) AS per_page,
		       tc.theme_params, tc.custom_css,
		       t.settings,
		       COALESCE(tc.theme_mode, 'platform') AS theme_mode,
		       COALESCE(tc.theme_engine, 'go') AS theme_engine,
		       COALESCE(tc.theme_name, 'default') AS theme_name
		  FROM tenants t
		  LEFT JOIN tenant_theme_config tc ON tc.tenant_id = t.id
		 WHERE t.id = ? AND t.deleted_at IS NULL
		 LIMIT 1`, tenantID).Scan(&row).Error; err != nil {
		return err
	}
	if row.TenantID == 0 || row.TenantSlug == "" {
		return nil
	}

	if _, err := s.fs.EnsureWorkspaceRevisionDirs(row.TenantSlug, revisionID); err != nil {
		return err
	}
	overlayRoot := filepath.Join(s.fs.WorkspaceSourceDir(row.TenantSlug, revisionID), "overlay")
	configDir := filepath.Join(overlayRoot, "config", "_default")
	staticCSSDir := filepath.Join(overlayRoot, "static", "css")
	dataDir := filepath.Join(overlayRoot, "data")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(staticCSSDir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}

	settings := map[string]interface{}{}
	if row.Settings != nil && strings.TrimSpace(*row.Settings) != "" {
		_ = json.Unmarshal([]byte(*row.Settings), &settings)
	}

	defaultLang := normalizeOverlayLanguage(row.Language)
	if defaultLang == "" {
		defaultLang = "zh"
	}
	siteLangs, localization := resolveOverlaySiteLanguages(settings, defaultLang)
	params := buildOverlaySiteParams(row, settings)
	if err := syncOverlayCustomCSS(staticCSSDir, row.CustomCSS, params); err != nil {
		return err
	}

	menusByLang := buildOverlayMenus(settings, siteLangs, localization.DefaultLanguage)

	hugoDoc := map[string]interface{}{
		"title":                          firstNonEmptyOverlay(row.Name, row.TenantSlug),
		"defaultContentLanguage":         localization.DefaultLanguage,
		"defaultContentLanguageInSubdir": false,
		"languageCode":                   firstNonEmptyOverlay(strings.ToLower(row.Locale), localization.DefaultLanguage),
		"locale":                         firstNonEmptyOverlay(row.Locale, localization.DefaultLanguage),
		"timeZone":                       firstNonEmptyOverlay(row.Timezone, "Asia/Shanghai"),
		"pagination": map[string]interface{}{
			"pagerSize": overlayPerPage(row.PerPage),
		},
		"enableRobotsTXT": true,
		"canonifyURLs":    false,
		"disableKinds":    []string{},
		"markup": map[string]interface{}{
			"goldmark": map[string]interface{}{
				"renderer": map[string]interface{}{
					"unsafe": true,
				},
			},
		},
		"buildDrafts": false,
		"buildFuture": false,
	}

	languagesDoc := map[string]interface{}{
		"languages": buildOverlayLanguagesDoc(siteLangs, localization, row.Name, menusByLang),
	}

	menusDoc := map[string]interface{}{"menus": map[string]interface{}{}}
	if len(siteLangs) == 1 {
		if main := buildOverlayRootMenus(menusByLang[siteLangs[0]]); len(main) > 0 {
			menusDoc = map[string]interface{}{"menus": main}
		}
	}

	paramsDoc := map[string]interface{}{
		"params": params,
	}

	for name, doc := range map[string]map[string]interface{}{
		"hugo.yaml":      hugoDoc,
		"languages.yaml": languagesDoc,
		"menus.yaml":     menusDoc,
		"params.yaml":    paramsDoc,
	} {
		if err := writeOverlayYAML(filepath.Join(configDir, name), doc); err != nil {
			return err
		}
	}
	if err := syncOverlaySiteDataFiles(dataDir, row, settings, siteLangs, localization, menusByLang, params); err != nil {
		return err
	}
	return nil
}

func writeOverlayYAML(path string, doc map[string]interface{}) error {
	data, err := yaml.Marshal(doc)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func syncOverlaySiteDataFiles(
	dataDir string,
	row overlaySiteConfigRow,
	settings map[string]interface{},
	siteLangs []string,
	localization overlayLocalization,
	menusByLang map[string]map[string][]map[string]interface{},
	params map[string]interface{},
) error {
	siteData := map[string]interface{}{
		"title":        firstNonEmptyOverlay(row.Name, row.TenantSlug),
		"slug":         row.TenantSlug,
		"description":  row.Description,
		"tagline":      row.Tagline,
		"logo":         row.LogoURL,
		"favicon":      row.FaviconURL,
		"cover":        row.CoverURL,
		"accent_color": row.AccentColor,
		"language":     normalizeOverlayLanguage(row.Language),
		"locale":       firstNonEmptyOverlay(row.Locale, localization.DefaultLanguage),
		"timezone":     firstNonEmptyOverlay(row.Timezone, "Asia/Shanghai"),
		"per_page":     overlayPerPage(row.PerPage),
		"theme": map[string]interface{}{
			"mode":   row.ThemeMode,
			"engine": row.ThemeEngine,
			"name":   row.ThemeName,
		},
		"params":       params,
		"localization": localization,
	}
	if err := writeOverlayJSON(filepath.Join(dataDir, "site.json"), siteData); err != nil {
		return err
	}

	platformData := map[string]interface{}{
		"tenant_slug":         row.TenantSlug,
		"default_language":    localization.DefaultLanguage,
		"supported_languages": siteLangs,
		"workspace_mode":      row.ThemeMode,
		"theme_engine":        row.ThemeEngine,
		"theme_name":          row.ThemeName,
		"menus":               menusByLang,
	}
	if seo, ok := settings["seo"]; ok {
		platformData["seo"] = seo
	}
	if nav, ok := settings["navigation"]; ok {
		platformData["navigation"] = nav
	}
	if err := writeOverlayJSON(filepath.Join(dataDir, "platform.json"), platformData); err != nil {
		return err
	}
	return nil
}

func writeOverlayJSON(path string, doc interface{}) error {
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

func overlayPerPage(v int) int {
	if v <= 0 {
		return 10
	}
	return v
}

func buildOverlaySiteParams(row overlaySiteConfigRow, settings map[string]interface{}) map[string]interface{} {
	params := map[string]interface{}{
		"description":  row.Description,
		"tagline":      row.Tagline,
		"logo":         row.LogoURL,
		"favicon":      row.FaviconURL,
		"cover":        row.CoverURL,
		"accent_color": row.AccentColor,
		"lang":         normalizeOverlayLanguage(row.Language),
		"author": map[string]interface{}{
			"name":        firstNonEmptyOverlay(row.Name, row.TenantSlug),
			"description": row.Description,
		},
		"author_name": firstNonEmptyOverlay(row.Name, row.TenantSlug),
		"cms": map[string]interface{}{
			"runtime_enabled":     true,
			"auth_entry_mode":     "reserved_routes",
			"commerce_entry_mode": "reserved_routes",
			"gate_style":          "runtime_default",
		},
	}
	if row.ThemeParams != nil && strings.TrimSpace(*row.ThemeParams) != "" {
		var extra map[string]interface{}
		if err := json.Unmarshal([]byte(*row.ThemeParams), &extra); err == nil {
			for k, v := range extra {
				params[k] = v
			}
		}
	}
	if seo, ok := settings["seo"].(map[string]interface{}); ok && len(seo) > 0 {
		params["seo"] = seo
		if metaTitle := interfaceStringValue(seo["meta_title"]); metaTitle != "" {
			params["meta_title"] = metaTitle
		}
		if metaDesc := interfaceStringValue(seo["meta_description"]); metaDesc != "" {
			params["meta_description"] = metaDesc
		}
		if ogImage := interfaceStringValue(seo["og_image"]); ogImage != "" {
			params["og_image"] = ogImage
		}
	}
	return params
}

func syncOverlayCustomCSS(staticCSSDir string, customCSS *string, params map[string]interface{}) error {
	targetPath := filepath.Join(staticCSSDir, "custom.css")
	css := ""
	if customCSS != nil {
		css = strings.TrimSpace(*customCSS)
	}
	if css == "" {
		_ = os.Remove(targetPath)
		return nil
	}
	if err := os.WriteFile(targetPath, []byte(css+"\n"), 0o644); err != nil {
		return err
	}
	params["customCSS"] = "/css/custom.css"
	return nil
}

func resolveOverlaySiteLanguages(settings map[string]interface{}, fallback string) ([]string, overlayLocalization) {
	loc := overlayLocalization{
		Enabled:            false,
		SupportedLanguages: []string{fallback},
		DefaultLanguage:    fallback,
		AutoDetect:         false,
		HomeSlugs:          map[string]string{},
	}
	raw, ok := settings["localization"]
	if !ok {
		return loc.SupportedLanguages, loc
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return loc.SupportedLanguages, loc
	}
	_ = json.Unmarshal(data, &loc)
	loc.DefaultLanguage = normalizeOverlayLanguage(loc.DefaultLanguage)
	if loc.DefaultLanguage == "" {
		loc.DefaultLanguage = fallback
	}
	langs := dedupeOverlayLanguages(loc.SupportedLanguages, loc.DefaultLanguage)
	if len(langs) == 0 {
		langs = []string{loc.DefaultLanguage}
	}
	loc.SupportedLanguages = langs
	if !containsOverlayLanguage(langs, loc.DefaultLanguage) {
		loc.DefaultLanguage = langs[0]
	}
	if loc.HomeSlugs == nil {
		loc.HomeSlugs = map[string]string{}
	}
	return langs, loc
}

func buildOverlayLanguagesDoc(siteLangs []string, loc overlayLocalization, siteTitle string, menusByLang map[string]map[string][]map[string]interface{}) map[string]interface{} {
	doc := map[string]interface{}{}
	for idx, lang := range siteLangs {
		entry := map[string]interface{}{
			"languageName": overlayLanguageDisplayName(lang),
			"weight":       idx + 1,
			"disabled":     false,
			"title":        siteTitle,
			"params": map[string]interface{}{
				"lang": lang,
			},
		}
		if len(menusByLang[lang]) > 0 {
			entry["menus"] = buildOverlayRootMenus(menusByLang[lang])
		}
		doc[lang] = entry
	}
	return doc
}

func buildOverlayRootMenus(perLang map[string][]map[string]interface{}) map[string]interface{} {
	menus := map[string]interface{}{}
	names := make([]string, 0, len(perLang))
	for name := range perLang {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		items := perLang[name]
		list := make([]interface{}, 0, len(items))
		for _, item := range items {
			list = append(list, item)
		}
		menus[name] = list
	}
	return menus
}

func buildOverlayMenus(settings map[string]interface{}, siteLangs []string, defaultLang string) map[string]map[string][]map[string]interface{} {
	out := make(map[string]map[string][]map[string]interface{}, len(siteLangs))
	for _, lang := range siteLangs {
		out[lang] = map[string][]map[string]interface{}{}
	}

	navRaw, ok := settings["navigation"]
	if !ok || navRaw == nil {
		return out
	}
	data, err := json.Marshal(navRaw)
	if err != nil {
		return out
	}

	var legacy []overlayNavigationItem
	if err := json.Unmarshal(data, &legacy); err == nil && len(legacy) > 0 {
		out[defaultLang]["main"] = overlayMenuItemsToMaps(legacy)
		return out
	}

	var modern map[string]map[string][]overlayNavigationItem
	if err := json.Unmarshal(data, &modern); err != nil {
		return out
	}
	for menuName, perLang := range modern {
		for _, lang := range siteLangs {
			items, ok := perLang[lang]
			if !ok {
				if fallback, ok := perLang[defaultLang]; ok {
					items = fallback
				}
			}
			if items == nil {
				continue
			}
			out[lang][menuName] = overlayMenuItemsToMaps(items)
		}
	}
	return out
}

func overlayMenuItemsToMaps(items []overlayNavigationItem) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(items))
	for _, item := range items {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = strings.TrimSpace(item.Label)
		}
		if name == "" || strings.TrimSpace(item.URL) == "" {
			continue
		}
		entry := map[string]interface{}{
			"name": name,
			"url":  item.URL,
		}
		if item.Weight != 0 {
			entry["weight"] = item.Weight
		}
		if len(item.Params) > 0 {
			entry["params"] = item.Params
		}
		out = append(out, entry)
	}
	return out
}

func dedupeOverlayLanguages(items []string, fallback string) []string {
	out := make([]string, 0, len(items)+1)
	seen := map[string]struct{}{}
	if lang := normalizeOverlayLanguage(fallback); lang != "" {
		seen[lang] = struct{}{}
		out = append(out, lang)
	}
	for _, item := range items {
		lang := normalizeOverlayLanguage(item)
		if lang == "" {
			continue
		}
		if _, ok := seen[lang]; ok {
			continue
		}
		seen[lang] = struct{}{}
		out = append(out, lang)
	}
	if len(out) == 0 && fallback != "" {
		out = append(out, normalizeOverlayLanguage(fallback))
	}
	if len(out) > 1 && out[0] == normalizeOverlayLanguage(fallback) {
		return out
	}
	return out
}

func containsOverlayLanguage(items []string, target string) bool {
	target = normalizeOverlayLanguage(target)
	for _, item := range items {
		if normalizeOverlayLanguage(item) == target {
			return true
		}
	}
	return false
}

func normalizeOverlayLanguage(lang string) string {
	lang = strings.TrimSpace(strings.ToLower(lang))
	lang = strings.ReplaceAll(lang, "_", "-")
	return lang
}

func overlayLanguageDisplayName(lang string) string {
	switch normalizeOverlayLanguage(lang) {
	case "zh", "zh-cn":
		return "中文"
	case "en", "en-us":
		return "English"
	case "ja":
		return "日本語"
	case "ko":
		return "한국어"
	case "fr":
		return "Français"
	case "de":
		return "Deutsch"
	default:
		return strings.ToUpper(lang)
	}
}

func firstNonEmptyOverlay(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func interfaceStringValue(v interface{}) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}
