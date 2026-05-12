package tenant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Service handles tenant business logic.
type Service struct {
	db                 *gorm.DB
	lookupTXT          func(ctx context.Context, host string) ([]string, error)
	workspaceBootstrap func(ctx context.Context, tx *gorm.DB, tenantID uint64, slug, themeMode, themeName string, themeID *uint64) error
}

// NewService creates a new tenant service.
func NewService(db *gorm.DB) *Service {
	return &Service{
		db:        db,
		lookupTXT: defaultLookupTXT,
	}
}

func (s *Service) SetWorkspaceBootstrapper(fn func(context.Context, *gorm.DB, uint64, string, string, string, *uint64) error) {
	s.workspaceBootstrap = fn
}

var ErrDomainTXTRecordNotFound = errors.New("dns txt record not found")

// ─────────────────────────── Tenant CRUD ───────────────────────────

// GetByCreatorID returns the tenant belonging to a creator user.
func (s *Service) GetByCreatorID(ctx context.Context, creatorID uint64) (*Tenant, error) {
	var t Tenant
	err := s.queryTenantWithFallback(ctx, true, func(q *gorm.DB) *gorm.DB {
		return q.Where("creator_id = ?", creatorID).First(&t)
	})
	if err == nil && strings.TrimSpace(t.PlatformSubdomain) == "" {
		t.PlatformSubdomain = strings.TrimSpace(t.Slug)
	}
	return &t, err
}

// GetBySlug returns a tenant by its slug.
func (s *Service) GetBySlug(ctx context.Context, slug string) (*Tenant, error) {
	var t Tenant
	err := s.queryTenantWithFallback(ctx, false, func(q *gorm.DB) *gorm.DB {
		return q.Where("slug = ?", slug).Limit(1).Find(&t)
	})
	if err != nil {
		return nil, err
	}
	if t.ID == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	if strings.TrimSpace(t.PlatformSubdomain) == "" {
		t.PlatformSubdomain = strings.TrimSpace(t.Slug)
	}
	return &t, nil
}

// GetByPlatformSubdomain returns a tenant by its configured platform subdomain.
func (s *Service) GetByPlatformSubdomain(ctx context.Context, subdomain string) (*Tenant, error) {
	subdomain = strings.TrimSpace(strings.ToLower(subdomain))
	if subdomain == "" {
		return nil, gorm.ErrRecordNotFound
	}

	var t Tenant
	err := s.queryTenantWithFallback(ctx, false, func(q *gorm.DB) *gorm.DB {
		return q.Where("(platform_subdomain = ?) OR ((platform_subdomain IS NULL OR platform_subdomain = '') AND slug = ?)", subdomain, subdomain).
			Limit(1).
			Find(&t)
	})
	if err != nil {
		return nil, err
	}
	if t.ID == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	if strings.TrimSpace(t.PlatformSubdomain) == "" {
		t.PlatformSubdomain = strings.TrimSpace(t.Slug)
	}
	return &t, nil
}

// GetByDomain returns a tenant by a custom domain.
func (s *Service) GetByDomain(ctx context.Context, domain string) (*Tenant, error) {
	var td TenantDomain
	err := s.db.WithContext(ctx).Where("domain = ? AND ssl_status = 'active'", domain).First(&td).Error
	if err != nil {
		return nil, err
	}
	var t Tenant
	err = s.queryTenantWithFallback(ctx, false, func(q *gorm.DB) *gorm.DB {
		return q.First(&t, td.TenantID)
	})
	if err == nil && strings.TrimSpace(t.PlatformSubdomain) == "" {
		t.PlatformSubdomain = strings.TrimSpace(t.Slug)
	}
	return &t, err
}

// GetByID returns a tenant by its numeric ID.
func (s *Service) GetByID(ctx context.Context, id uint64) (*Tenant, error) {
	var t Tenant
	err := s.queryTenantWithFallback(ctx, true, func(q *gorm.DB) *gorm.DB {
		return q.First(&t, id)
	})
	if err == nil && strings.TrimSpace(t.PlatformSubdomain) == "" {
		t.PlatformSubdomain = strings.TrimSpace(t.Slug)
	}
	return &t, err
}

func isMissingTenantDomainsTableErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "tenant_domains") &&
		(strings.Contains(msg, "no such table") || strings.Contains(msg, "doesn't exist"))
}

func isMissingTenantThemeConfigTableErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "tenant_theme_config") &&
		(strings.Contains(msg, "no such table") || strings.Contains(msg, "doesn't exist"))
}

func (s *Service) queryTenantWithFallback(
	ctx context.Context,
	includeDomains bool,
	apply func(*gorm.DB) *gorm.DB,
) error {
	type combo struct {
		domains bool
		theme   bool
	}
	combos := []combo{{domains: includeDomains, theme: true}}
	if includeDomains {
		combos = append(combos,
			combo{domains: false, theme: true},
			combo{domains: true, theme: false},
			combo{domains: false, theme: false},
		)
	} else {
		combos = append(combos, combo{domains: false, theme: false})
	}

	seen := make(map[combo]bool)
	var lastErr error
	for _, c := range combos {
		if seen[c] {
			continue
		}
		seen[c] = true

		q := s.db.WithContext(ctx)
		if c.domains {
			q = q.Preload("Domains")
		}
		if c.theme {
			q = q.Preload("ThemeConfig")
		}
		err := apply(q).Error
		if err == nil {
			return nil
		}
		lastErr = err
		if isMissingTenantDomainsTableErr(err) || isMissingTenantThemeConfigTableErr(err) {
			continue
		}
		return err
	}
	return lastErr
}

// CreateForCreator creates a tenant for a newly approved creator.
func (s *Service) CreateForCreator(ctx context.Context, creatorID uint64, slug, name string) (*Tenant, error) {
	t := &Tenant{
		UUID:              uuid.New().String(),
		CreatorID:         creatorID,
		Slug:              slug,
		PlatformSubdomain: slug,
		Name:              name,
		Plan:              "free",
		Status:            "active",
		Language:          "zh",
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(t).Error; err != nil {
			return err
		}
		if s.workspaceBootstrap != nil {
			if err := s.workspaceBootstrap(ctx, tx, t.ID, t.Slug, t.ThemeMode, t.ThemeName, t.ThemeID); err != nil {
				return err
			}
		}
		return nil
	})
	return t, err
}

// UpdateSite updates the basic site info for a tenant.
func (s *Service) UpdateSite(ctx context.Context, tenantID uint64, req *UpdateSiteRequest) (*Tenant, error) {
	updates := make(map[string]interface{})
	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.Tagline != nil {
		updates["tagline"] = *req.Tagline
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if req.LogoURL != nil {
		updates["logo_url"] = *req.LogoURL
	}
	if req.FaviconURL != nil {
		updates["favicon_url"] = *req.FaviconURL
	}
	if req.CoverURL != nil {
		updates["cover_url"] = *req.CoverURL
	}
	if req.AccentColor != nil {
		updates["accent_color"] = *req.AccentColor
	}
	if req.Language != nil {
		updates["language"] = *req.Language
	}
	if req.Timezone != nil {
		updates["timezone"] = *req.Timezone
	}
	if req.Locale != nil {
		updates["locale"] = *req.Locale
	}
	if req.PerPage != nil {
		updates["per_page"] = *req.PerPage
	}
	if req.PlatformSubdomain != nil {
		normalized, err := normalizePlatformSubdomain(*req.PlatformSubdomain)
		if err != nil {
			return nil, err
		}
		var count int64
		if err := s.db.WithContext(ctx).
			Model(&Tenant{}).
			Where("id <> ? AND platform_subdomain = ? AND deleted_at IS NULL", tenantID, normalized).
			Count(&count).Error; err != nil {
			return nil, err
		}
		if count > 0 {
			return nil, fmt.Errorf("子域名前缀已被占用")
		}
		updates["platform_subdomain"] = normalized
	}
	if req.Settings != nil {
		updates["settings"] = *req.Settings
	}

	if len(updates) == 0 {
		return s.GetByID(ctx, tenantID)
	}

	err := s.db.WithContext(ctx).Model(&Tenant{}).Where("id = ?", tenantID).Updates(updates).Error
	if err != nil {
		return nil, err
	}
	return s.GetByID(ctx, tenantID)
}

// UpdateDesign updates the theme/design configuration.
func (s *Service) UpdateDesign(ctx context.Context, tenantID uint64, req *UpdateDesignRequest) (*Tenant, error) {
	updates := make(map[string]interface{})
	if req.ThemeMode != nil {
		updates["theme_mode"] = *req.ThemeMode
	}
	if req.ThemeEngine != nil {
		updates["theme_engine"] = *req.ThemeEngine
	}
	if req.ThemeName != nil {
		updates["theme_name"] = *req.ThemeName
	}
	if req.ThemeParams != nil {
		updates["theme_params"] = *req.ThemeParams
	}
	if req.CustomCSS != nil {
		updates["custom_css"] = *req.CustomCSS
	}

	if len(updates) == 0 {
		return s.GetByID(ctx, tenantID)
	}

	if err := s.upsertThemeConfig(ctx, tenantID, updates); err != nil {
		return nil, err
	}
	return s.GetByID(ctx, tenantID)
}

// UpdateNavigation updates the navigation menu in the tenant's settings JSON.
func (s *Service) UpdateNavigation(ctx context.Context, tenantID uint64, items []NavigationItem) (*Tenant, error) {
	t, err := s.GetByID(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	settings := make(map[string]interface{})
	if t.Settings != nil && *t.Settings != "" {
		_ = json.Unmarshal([]byte(*t.Settings), &settings)
	}
	settings["navigation"] = items

	data, _ := json.Marshal(settings)
	settingsStr := string(data)
	err = s.db.WithContext(ctx).Model(&Tenant{}).Where("id = ?", tenantID).Update("settings", settingsStr).Error
	if err != nil {
		return nil, err
	}
	return s.GetByID(ctx, tenantID)
}

// UpdateMenus replaces tenants.settings.navigation with the multi-language
// menu structure { menuName: { lang: [items] } }. Used by
// PUT /creator/site/menus. Empty inner maps and arrays are preserved as
// "explicit empty" intent (see three-state semantics in
// docs/theme-fallback-architecture.md §4.3.2).
func (s *Service) UpdateMenus(
	ctx context.Context, tenantID uint64,
	menus map[string]map[string][]MenuItemPayload,
) (*Tenant, error) {

	t, err := s.GetByID(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	settings := make(map[string]interface{})
	if t.Settings != nil && *t.Settings != "" {
		_ = json.Unmarshal([]byte(*t.Settings), &settings)
	}

	// Pass through verbatim — the build pipeline (BuildAllMenus) is the
	// canonical interpreter of three-state semantics. Storing as plain
	// maps avoids a Go-side schema and keeps the JSON exactly what the
	// frontend sent.
	if menus == nil {
		menus = map[string]map[string][]MenuItemPayload{}
	}
	settings["navigation"] = menus

	data, _ := json.Marshal(settings)
	settingsStr := string(data)
	if err := s.db.WithContext(ctx).Model(&Tenant{}).
		Where("id = ?", tenantID).Update("settings", settingsStr).Error; err != nil {
		return nil, err
	}
	return s.GetByID(ctx, tenantID)
}

// UpdateSEO updates the SEO configuration in the tenant's settings JSON.
func (s *Service) UpdateSEO(ctx context.Context, tenantID uint64, req *UpdateSEORequest) (*Tenant, error) {
	t, err := s.GetByID(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	settings := make(map[string]interface{})
	if t.Settings != nil && *t.Settings != "" {
		_ = json.Unmarshal([]byte(*t.Settings), &settings)
	}

	seo := make(map[string]interface{})
	if existing, ok := settings["seo"].(map[string]interface{}); ok {
		seo = existing
	}
	if req.MetaTitle != nil {
		seo["meta_title"] = *req.MetaTitle
	}
	if req.MetaDescription != nil {
		seo["meta_description"] = *req.MetaDescription
	}
	if req.OGImage != nil {
		seo["og_image"] = *req.OGImage
	}
	settings["seo"] = seo

	data, _ := json.Marshal(settings)
	settingsStr := string(data)
	err = s.db.WithContext(ctx).Model(&Tenant{}).Where("id = ?", tenantID).Update("settings", settingsStr).Error
	if err != nil {
		return nil, err
	}
	return s.GetByID(ctx, tenantID)
}

// GetLocalization returns tenant localization settings with sensible defaults.
func (s *Service) GetLocalization(ctx context.Context, tenantID uint64) (*LocalizationSettings, error) {
	t, err := s.GetByID(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	defaultLang := normalizeLanguageCode(t.Language)
	if defaultLang == "" {
		defaultLang = "zh"
	}

	settings := parseSettingsJSON(t.Settings)
	loc := localizationFromSettings(settings, defaultLang)
	return &loc, nil
}

// UpdateLocalization validates and updates tenant localization settings in tenant.settings JSON.
func (s *Service) UpdateLocalization(ctx context.Context, tenantID uint64, req *UpdateLocalizationRequest, allowMultiLanguage bool) (*Tenant, error) {
	t, err := s.GetByID(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if req == nil {
		return nil, fmt.Errorf("请求参数不能为空")
	}

	defaultLang := normalizeLanguageCode(t.Language)
	if defaultLang == "" {
		defaultLang = "zh"
	}

	loc := LocalizationSettings{
		Enabled:            req.Enabled != nil && *req.Enabled,
		SupportedLanguages: normalizeLanguageList(req.SupportedLanguages),
		DefaultLanguage:    normalizeLanguageCode(req.DefaultLanguage),
		AutoDetect:         req.AutoDetect != nil && *req.AutoDetect,
		HomeSlugs:          map[string]string{},
	}

	if len(loc.SupportedLanguages) == 0 {
		if loc.DefaultLanguage != "" {
			loc.SupportedLanguages = []string{loc.DefaultLanguage}
		} else {
			loc.SupportedLanguages = []string{defaultLang}
		}
	}

	if loc.DefaultLanguage == "" {
		loc.DefaultLanguage = loc.SupportedLanguages[0]
	}

	if !containsLanguage(loc.SupportedLanguages, loc.DefaultLanguage) {
		return nil, fmt.Errorf("default_language 必须在 supported_languages 中")
	}

	if !allowMultiLanguage && len(loc.SupportedLanguages) > 1 {
		return nil, fmt.Errorf("当前套餐不支持多语言站点")
	}

	// Single-language configuration should not be marked as multi-language enabled.
	if len(loc.SupportedLanguages) <= 1 {
		loc.Enabled = false
	}

	for _, lang := range loc.SupportedLanguages {
		if req.HomeSlugs == nil {
			return nil, fmt.Errorf("home_slugs 不能为空")
		}
		raw := strings.TrimSpace(req.HomeSlugs[lang])
		if raw == "" {
			return nil, fmt.Errorf("home_slugs.%s 不能为空", lang)
		}
		loc.HomeSlugs[lang] = raw
	}

	for lang, slug := range loc.HomeSlugs {
		var count int64
		if err := s.db.WithContext(ctx).
			Table("contents").
			Where("tenant_id = ? AND slug = ? AND type = 'page' AND status = 'published' AND deleted_at IS NULL", tenantID, slug).
			Count(&count).Error; err != nil {
			return nil, err
		}
		if count == 0 {
			return nil, fmt.Errorf("home_slugs.%s 指向的页面不存在或未发布: %s", lang, slug)
		}
	}

	settings := parseSettingsJSON(t.Settings)
	settings["localization"] = loc

	data, _ := json.Marshal(settings)
	settingsStr := string(data)
	if err := s.db.WithContext(ctx).
		Model(&Tenant{}).
		Where("id = ?", tenantID).
		Update("settings", settingsStr).Error; err != nil {
		return nil, err
	}
	return s.GetByID(ctx, tenantID)
}

func parseSettingsJSON(raw *string) map[string]interface{} {
	settings := make(map[string]interface{})
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return settings
	}
	_ = json.Unmarshal([]byte(*raw), &settings)
	return settings
}

func normalizeLanguageCode(in string) string {
	s := strings.TrimSpace(strings.ToLower(in))
	s = strings.ReplaceAll(s, "_", "-")
	return s
}

func normalizeLanguageList(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, item := range in {
		lang := normalizeLanguageCode(item)
		if lang == "" {
			continue
		}
		if _, ok := seen[lang]; ok {
			continue
		}
		seen[lang] = struct{}{}
		out = append(out, lang)
	}
	return out
}

func containsLanguage(items []string, target string) bool {
	target = normalizeLanguageCode(target)
	for _, item := range items {
		if normalizeLanguageCode(item) == target {
			return true
		}
	}
	return false
}

func localizationFromSettings(settings map[string]interface{}, fallbackLang string) LocalizationSettings {
	loc := LocalizationSettings{
		Enabled:            false,
		SupportedLanguages: []string{fallbackLang},
		DefaultLanguage:    fallbackLang,
		AutoDetect:         false,
		HomeSlugs: map[string]string{
			fallbackLang: "home",
		},
	}

	raw, ok := settings["localization"]
	if !ok {
		return loc
	}
	obj, ok := raw.(map[string]interface{})
	if !ok {
		return loc
	}

	if v, ok := obj["enabled"].(bool); ok {
		loc.Enabled = v
	}
	if v, ok := obj["auto_detect"].(bool); ok {
		loc.AutoDetect = v
	}
	if v, ok := obj["default_language"].(string); ok {
		if n := normalizeLanguageCode(v); n != "" {
			loc.DefaultLanguage = n
		}
	}

	if list, ok := obj["supported_languages"].([]interface{}); ok {
		langs := make([]string, 0, len(list))
		for _, item := range list {
			str, _ := item.(string)
			if n := normalizeLanguageCode(str); n != "" {
				langs = append(langs, n)
			}
		}
		if normalized := normalizeLanguageList(langs); len(normalized) > 0 {
			loc.SupportedLanguages = normalized
		}
	}

	if !containsLanguage(loc.SupportedLanguages, loc.DefaultLanguage) {
		loc.DefaultLanguage = loc.SupportedLanguages[0]
	}

	loc.HomeSlugs = map[string]string{}
	if rawMap, ok := obj["home_slugs"].(map[string]interface{}); ok {
		for _, lang := range loc.SupportedLanguages {
			if slug, ok := rawMap[lang].(string); ok && strings.TrimSpace(slug) != "" {
				loc.HomeSlugs[lang] = strings.TrimSpace(slug)
			}
		}
	}
	for _, lang := range loc.SupportedLanguages {
		if _, ok := loc.HomeSlugs[lang]; !ok {
			if lang == loc.DefaultLanguage {
				loc.HomeSlugs[lang] = "home"
			} else {
				loc.HomeSlugs[lang] = "home-" + lang
			}
		}
	}

	return loc
}

// ─────────────────────────── Domain Management ───────────────────────────

// ListDomains returns all custom domains for a tenant.
func (s *Service) ListDomains(ctx context.Context, tenantID uint64) ([]TenantDomain, error) {
	var domains []TenantDomain
	err := s.db.WithContext(ctx).Where("tenant_id = ?", tenantID).Find(&domains).Error
	for i := range domains {
		s.decorateDomainVerificationRecord(&domains[i])
	}
	return domains, err
}

// AddDomain adds a custom domain to a tenant.
func (s *Service) AddDomain(ctx context.Context, tenantID uint64, domain string) (*TenantDomain, error) {
	domain = normalizeDomainName(domain)
	if domain == "" {
		return nil, fmt.Errorf("域名不能为空")
	}

	// Check domain limit by plan
	t, err := s.GetByID(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	var count int64
	s.db.WithContext(ctx).Model(&TenantDomain{}).Where("tenant_id = ?", tenantID).Count(&count)
	maxDomains := s.maxDomainsForPlan(t.Plan)
	if count >= int64(maxDomains) {
		return nil, fmt.Errorf("当前套餐最多绑定 %d 个自定义域名", maxDomains)
	}

	td := &TenantDomain{
		TenantID:    tenantID,
		Domain:      domain,
		VerifyToken: uuid.New().String()[:32],
		SSLStatus:   "pending",
	}
	err = s.db.WithContext(ctx).Create(td).Error
	s.decorateDomainVerificationRecord(td)
	return td, err
}

// DeleteDomain removes a custom domain.
func (s *Service) DeleteDomain(ctx context.Context, tenantID uint64, domainID uint64) error {
	return s.db.WithContext(ctx).
		Where("id = ? AND tenant_id = ?", domainID, tenantID).
		Delete(&TenantDomain{}).Error
}

// VerifyDomain triggers DNS verification for a domain.
func (s *Service) VerifyDomain(ctx context.Context, tenantID uint64, domainID uint64) (*TenantDomain, error) {
	var td TenantDomain
	err := s.db.WithContext(ctx).
		Where("id = ? AND tenant_id = ?", domainID, tenantID).
		First(&td).Error
	if err != nil {
		return nil, err
	}

	now := time.Now()
	hasToken, verifyHost, txtErr := s.verifyDomainTXT(ctx, td.Domain, td.VerifyToken)

	updates := map[string]interface{}{
		"last_check_at": now,
	}
	if hasToken {
		updates["ssl_status"] = "active"
		updates["verified_at"] = now
	} else if txtErr != nil {
		updates["ssl_status"] = "failed"
	} else {
		updates["ssl_status"] = "pending"
	}

	if err := s.db.WithContext(ctx).Model(&TenantDomain{}).Where("id = ?", td.ID).Updates(updates).Error; err != nil {
		return nil, err
	}

	if err := s.db.WithContext(ctx).First(&td, td.ID).Error; err != nil {
		return nil, err
	}
	s.decorateDomainVerificationRecord(&td)

	if txtErr != nil {
		return nil, fmt.Errorf("DNS 查询失败: %w", txtErr)
	}
	if !hasToken {
		return nil, fmt.Errorf("%w: 请为 %s 添加 TXT 记录，值为 %s", ErrDomainTXTRecordNotFound, verifyHost, td.VerifyToken)
	}
	return &td, nil
}

func (s *Service) maxDomainsForPlan(plan string) int {
	switch plan {
	case "enterprise":
		return 5
	case "creator_pro":
		return 1
	default:
		return 0
	}
}

func defaultLookupTXT(ctx context.Context, host string) ([]string, error) {
	resolver := net.Resolver{}
	return resolver.LookupTXT(ctx, host)
}

func normalizeDomainName(domain string) string {
	d := strings.ToLower(strings.TrimSpace(domain))
	d = strings.TrimPrefix(d, "https://")
	d = strings.TrimPrefix(d, "http://")
	if idx := strings.IndexByte(d, '/'); idx >= 0 {
		d = d[:idx]
	}
	if idx := strings.IndexByte(d, ':'); idx >= 0 {
		d = d[:idx]
	}
	return strings.TrimSpace(d)
}

func (s *Service) verifyDomainTXT(ctx context.Context, domain, token string) (bool, string, error) {
	verifyHost := "_cms-verify." + domain
	records, err := s.lookupTXT(ctx, verifyHost)
	if err != nil {
		var dnsErr *net.DNSError
		if errors.As(err, &dnsErr) && (dnsErr.IsNotFound || dnsErr.Err == "no such host") {
			return false, verifyHost, nil
		}
		// Fallback once to root domain TXT.
		rootRecords, rootErr := s.lookupTXT(ctx, domain)
		if rootErr != nil {
			return false, verifyHost, err
		}
		for _, rec := range rootRecords {
			if normalizeTXTValue(rec) == token {
				return true, verifyHost, nil
			}
		}
		return false, verifyHost, nil
	}

	for _, rec := range records {
		if normalizeTXTValue(rec) == token {
			return true, verifyHost, nil
		}
	}
	return false, verifyHost, nil
}

func normalizeTXTValue(s string) string {
	return strings.Trim(strings.TrimSpace(s), "\"")
}

func normalizePlatformSubdomain(input string) (string, error) {
	v := strings.TrimSpace(strings.ToLower(input))
	if v == "" {
		return "", fmt.Errorf("子域名前缀不能为空")
	}
	if len(v) > 64 {
		return "", fmt.Errorf("子域名前缀长度不能超过 64")
	}
	if strings.HasPrefix(v, "-") || strings.HasSuffix(v, "-") {
		return "", fmt.Errorf("子域名前缀不能以 - 开头或结尾")
	}
	if v == "www" {
		return "", fmt.Errorf("子域名前缀不能使用保留值 www")
	}
	for _, ch := range v {
		isAlpha := ch >= 'a' && ch <= 'z'
		isDigit := ch >= '0' && ch <= '9'
		if !isAlpha && !isDigit && ch != '-' {
			return "", fmt.Errorf("子域名前缀仅支持小写字母、数字和连字符 -")
		}
	}
	return v, nil
}

func (s *Service) decorateDomainVerificationRecord(td *TenantDomain) {
	if td == nil {
		return
	}
	domain := normalizeDomainName(td.Domain)
	if domain == "" {
		return
	}
	td.VerifyRecordType = "TXT"
	td.VerifyRecordName = "_cms-verify." + domain
	td.VerifyRecordValue = td.VerifyToken
}

// ─────────────────────────── Theme Marketplace (Public) ───────────────────────────

// ListMarketplaceThemes returns published themes with pagination.
func (s *Service) ListMarketplaceThemes(ctx context.Context, page, perPage int, category, engine, pricing, search string) ([]ThemeMarketplace, int64, error) {
	query := s.db.WithContext(ctx).Model(&ThemeMarketplace{}).Where("status = 'published'")

	if category != "" {
		query = query.Where("category = ?", category)
	}
	if engine != "" {
		query = query.Where("engine_type = ?", engine)
	}
	if pricing != "" {
		query = query.Where("pricing = ?", pricing)
	}
	if search != "" {
		query = query.Where("name LIKE ? OR description LIKE ?", "%"+search+"%", "%"+search+"%")
	}

	var total int64
	query.Count(&total)

	var themes []ThemeMarketplace
	err := query.
		Order("install_count DESC").
		Offset((page - 1) * perPage).
		Limit(perPage).
		Find(&themes).Error
	return themes, total, err
}

// GetMarketplaceTheme returns a single marketplace theme by slug.
func (s *Service) GetMarketplaceTheme(ctx context.Context, slug string) (*ThemeMarketplace, error) {
	var theme ThemeMarketplace
	err := s.db.WithContext(ctx).Where("slug = ? AND status = 'published'", slug).First(&theme).Error
	return &theme, err
}

// GetThemeReviews returns reviews for a marketplace theme.
func (s *Service) GetThemeReviews(ctx context.Context, themeID uint64, page, perPage int) ([]ThemeReview, int64, error) {
	var total int64
	s.db.WithContext(ctx).Model(&ThemeReview{}).Where("theme_id = ?", themeID).Count(&total)

	var reviews []ThemeReview
	err := s.db.WithContext(ctx).
		Preload("User").
		Where("theme_id = ?", themeID).
		Order("created_at DESC").
		Offset((page - 1) * perPage).
		Limit(perPage).
		Find(&reviews).Error
	return reviews, total, err
}

// CreateThemeReview creates or updates a review for a theme.
func (s *Service) CreateThemeReview(ctx context.Context, themeID, userID uint64, rating uint8, title, body *string) (*ThemeReview, error) {
	review := ThemeReview{
		ThemeID: themeID,
		UserID:  userID,
		Rating:  rating,
		Title:   title,
		Body:    body,
	}
	// Upsert: if user already reviewed, update
	err := s.db.WithContext(ctx).
		Where("theme_id = ? AND user_id = ?", themeID, userID).
		Assign(ThemeReview{Rating: rating, Title: title, Body: body}).
		FirstOrCreate(&review).Error
	if err != nil {
		return nil, err
	}

	// Update avg rating
	s.updateThemeRating(ctx, themeID)
	return &review, nil
}

func (s *Service) updateThemeRating(ctx context.Context, themeID uint64) {
	var result struct {
		Avg   float64
		Count int64
	}
	s.db.WithContext(ctx).Model(&ThemeReview{}).
		Select("COALESCE(AVG(rating), 0) as avg, COUNT(*) as count").
		Where("theme_id = ?", themeID).
		Scan(&result)

	s.db.WithContext(ctx).Model(&ThemeMarketplace{}).
		Where("id = ?", themeID).
		Updates(map[string]interface{}{
			"rating_avg":   result.Avg,
			"rating_count": result.Count,
		})
}

// ─────────────────────────── Theme Installation ───────────────────────────

// ListInstalledThemes returns themes installed by a tenant.
func (s *Service) ListInstalledThemes(ctx context.Context, tenantID uint64) ([]ThemeInstallation, error) {
	var installs []ThemeInstallation
	err := s.db.WithContext(ctx).
		Preload("Theme").
		Where("tenant_id = ? AND uninstalled_at IS NULL", tenantID).
		Find(&installs).Error
	return installs, err
}

// InstallTheme installs a marketplace theme for a tenant.
// If the theme was previously uninstalled, it re-activates the existing record.
func (s *Service) InstallTheme(ctx context.Context, tenantID, themeID uint64) (*ThemeInstallation, error) {
	theme, err := s.getThemeByID(ctx, themeID)
	if err != nil {
		return nil, fmt.Errorf("主题不存在")
	}

	// Check for existing record (including previously uninstalled)
	var existing ThemeInstallation
	err = s.db.WithContext(ctx).
		Where("tenant_id = ? AND theme_id = ?", tenantID, themeID).
		First(&existing).Error

	if err == nil {
		// Record exists
		if existing.UninstalledAt == nil {
			// Already installed and active — return as-is (idempotent)
			_ = s.db.WithContext(ctx).Preload("Theme").First(&existing, existing.ID).Error
			return &existing, nil
		}
		// Previously uninstalled — re-activate
		existing.UninstalledAt = nil
		existing.Version = theme.Version
		existing.InstalledAt = time.Now()
		if err := s.db.WithContext(ctx).Save(&existing).Error; err != nil {
			return nil, err
		}
		// Increment install count
		s.db.WithContext(ctx).Model(&ThemeMarketplace{}).
			Where("id = ?", themeID).
			UpdateColumn("install_count", gorm.Expr("install_count + 1"))
		_ = s.db.WithContext(ctx).Preload("Theme").First(&existing, existing.ID).Error
		return &existing, nil
	}

	// No existing record — create new
	install := &ThemeInstallation{
		TenantID:    tenantID,
		ThemeID:     themeID,
		Version:     theme.Version,
		InstalledAt: time.Now(),
	}

	if err := s.db.WithContext(ctx).Create(install).Error; err != nil {
		return nil, err
	}

	// Increment install count
	s.db.WithContext(ctx).Model(&ThemeMarketplace{}).
		Where("id = ?", themeID).
		UpdateColumn("install_count", gorm.Expr("install_count + 1"))

	_ = s.db.WithContext(ctx).Preload("Theme").First(install, install.ID).Error
	return install, nil
}

// UninstallTheme marks a theme as uninstalled.
func (s *Service) UninstallTheme(ctx context.Context, tenantID, themeID uint64) error {
	return s.db.WithContext(ctx).
		Model(&ThemeInstallation{}).
		Where("tenant_id = ? AND theme_id = ? AND uninstalled_at IS NULL", tenantID, themeID).
		Update("uninstalled_at", gorm.Expr("NOW()")).Error
}

// ActivateTheme sets the active theme for a tenant.
//
// engineType is the caller-supplied engine override ("go" or "hugo").
// When non-empty it is written directly to theme_engine.
// When empty, the engine is auto-detected from the marketplace record
// (if themeID is provided). Falls back to leaving theme_engine unchanged
// so existing tenants are never accidentally flipped.
func (s *Service) ActivateTheme(ctx context.Context, tenantID uint64, themeMode, themeName string, themeID *uint64, engineType string) (*Tenant, error) {
	updates := map[string]interface{}{
		"theme_mode": themeMode,
		"theme_name": themeName,
		"theme_id":   themeID, // nil-safe: sets to NULL when themeID is nil
	}

	switch {
	case engineType != "":
		// Caller already detected the engine (e.g. from disk for platform themes).
		updates["theme_engine"] = engineType
	case themeID != nil:
		// Marketplace theme — read engine from DB record.
		if theme, err := s.getThemeByID(ctx, *themeID); err == nil && theme.EngineType != "" {
			updates["theme_engine"] = theme.EngineType
		}
	}

	if err := s.upsertThemeConfig(ctx, tenantID, updates); err != nil {
		return nil, err
	}
	return s.GetByID(ctx, tenantID)
}

// AdminUpdateTenantTheme updates a tenant's theme fields from admin context.
func (s *Service) AdminUpdateTenantTheme(ctx context.Context, tenantID uint64, req *UpdateTenantThemeRequest) (*Tenant, error) {
	updates := map[string]interface{}{
		"theme_mode": req.ThemeMode,
		"theme_name": req.ThemeName,
		"theme_id":   req.ThemeID, // nil-safe
	}
	if req.ThemeEngine != nil {
		updates["theme_engine"] = *req.ThemeEngine
	}
	if err := s.upsertThemeConfig(ctx, tenantID, updates); err != nil {
		return nil, err
	}
	return s.GetByID(ctx, tenantID)
}

// upsertThemeConfig writes partial updates to tenant_theme_config.
// Creates the row with defaults if it doesn't exist yet.
func (s *Service) upsertThemeConfig(ctx context.Context, tenantID uint64, updates map[string]interface{}) error {
	// Ensure a base row exists (idempotent).
	s.db.WithContext(ctx).Exec(
		`INSERT IGNORE INTO tenant_theme_config (tenant_id, theme_mode, theme_engine, theme_name)
		 VALUES (?, 'platform', 'go', 'default')`,
		tenantID,
	)
	return s.db.WithContext(ctx).
		Model(&TenantThemeConfig{}).
		Where("tenant_id = ?", tenantID).
		Updates(updates).Error
}

func (s *Service) getThemeByID(ctx context.Context, id uint64) (*ThemeMarketplace, error) {
	var theme ThemeMarketplace
	err := s.db.WithContext(ctx).First(&theme, id).Error
	return &theme, err
}

// ─────────────────────────── Tenant Middleware Helper ───────────────────────────

// ResolveTenant resolves a tenant from various identifiers (used by middleware).
func (s *Service) ResolveTenant(ctx context.Context, slug, domain string) (*Tenant, error) {
	if domain != "" {
		return s.GetByDomain(ctx, domain)
	}
	if slug != "" {
		return s.GetBySlug(ctx, slug)
	}
	// Default tenant (main site)
	var t Tenant
	err := s.queryTenantWithFallback(ctx, false, func(q *gorm.DB) *gorm.DB {
		return q.Where("slug = 'main'").First(&t)
	})
	return &t, err
}

// ─────────────────────────── Admin: Theme Review ───────────────────────────

// AdminListThemes returns all themes (any status) for admin review.
func (s *Service) AdminListThemes(ctx context.Context, page, perPage int, status string) ([]ThemeMarketplace, int64, error) {
	query := s.db.WithContext(ctx).Model(&ThemeMarketplace{})
	if status != "" {
		query = query.Where("status = ?", status)
	}

	var total int64
	query.Count(&total)

	var themes []ThemeMarketplace
	err := query.
		Order("created_at DESC").
		Offset((page - 1) * perPage).
		Limit(perPage).
		Find(&themes).Error
	return themes, total, err
}

// AdminReviewTheme updates a theme's review status (approve/reject).
func (s *Service) AdminReviewTheme(ctx context.Context, themeID uint64, status, note string) (*ThemeMarketplace, error) {
	updates := map[string]interface{}{
		"status":      status,
		"review_note": note,
	}
	if status == "published" {
		updates["published_at"] = gorm.Expr("NOW()")
	}
	err := s.db.WithContext(ctx).Model(&ThemeMarketplace{}).Where("id = ?", themeID).Updates(updates).Error
	if err != nil {
		return nil, err
	}
	var theme ThemeMarketplace
	s.db.WithContext(ctx).First(&theme, themeID)
	return &theme, nil
}
