package tenant

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Service handles tenant business logic.
type Service struct {
	db *gorm.DB
}

// NewService creates a new tenant service.
func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

// ─────────────────────────── Tenant CRUD ───────────────────────────

// GetByCreatorID returns the tenant belonging to a creator user.
func (s *Service) GetByCreatorID(ctx context.Context, creatorID uint64) (*Tenant, error) {
	var t Tenant
	err := s.db.WithContext(ctx).
		Preload("Domains").
		Where("creator_id = ?", creatorID).
		First(&t).Error
	return &t, err
}

// GetBySlug returns a tenant by its slug.
func (s *Service) GetBySlug(ctx context.Context, slug string) (*Tenant, error) {
	var t Tenant
	tx := s.db.WithContext(ctx).Where("slug = ?", slug).Limit(1).Find(&t)
	if tx.Error != nil {
		return nil, tx.Error
	}
	if tx.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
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
	err = s.db.WithContext(ctx).First(&t, td.TenantID).Error
	return &t, err
}

// GetByID returns a tenant by its numeric ID.
func (s *Service) GetByID(ctx context.Context, id uint64) (*Tenant, error) {
	var t Tenant
	err := s.db.WithContext(ctx).Preload("Domains").First(&t, id).Error
	return &t, err
}

// CreateForCreator creates a tenant for a newly approved creator.
func (s *Service) CreateForCreator(ctx context.Context, creatorID uint64, slug, name string) (*Tenant, error) {
	t := &Tenant{
		UUID:      uuid.New().String(),
		CreatorID: creatorID,
		Slug:      slug,
		Name:      name,
		Plan:      "free",
		Status:    "active",
		Language:  "zh",
	}
	err := s.db.WithContext(ctx).Create(t).Error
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

	err := s.db.WithContext(ctx).Model(&Tenant{}).Where("id = ?", tenantID).Updates(updates).Error
	if err != nil {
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

// ─────────────────────────── Domain Management ───────────────────────────

// ListDomains returns all custom domains for a tenant.
func (s *Service) ListDomains(ctx context.Context, tenantID uint64) ([]TenantDomain, error) {
	var domains []TenantDomain
	err := s.db.WithContext(ctx).Where("tenant_id = ?", tenantID).Find(&domains).Error
	return domains, err
}

// AddDomain adds a custom domain to a tenant.
func (s *Service) AddDomain(ctx context.Context, tenantID uint64, domain string) (*TenantDomain, error) {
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

	// TODO: Implement actual DNS TXT record verification
	// For now, just update the status to verifying
	err = s.db.WithContext(ctx).Model(&td).Update("ssl_status", "verifying").Error
	return &td, err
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
func (s *Service) ActivateTheme(ctx context.Context, tenantID uint64, themeMode, themeName string, themeID *uint64) (*Tenant, error) {
	updates := map[string]interface{}{
		"theme_mode": themeMode,
		"theme_name": themeName,
	}
	if themeID != nil {
		updates["theme_id"] = *themeID
	}

	err := s.db.WithContext(ctx).Model(&Tenant{}).Where("id = ?", tenantID).Updates(updates).Error
	if err != nil {
		return nil, err
	}
	return s.GetByID(ctx, tenantID)
}

// AdminUpdateTenantTheme updates a tenant's theme fields from admin context.
func (s *Service) AdminUpdateTenantTheme(ctx context.Context, tenantID uint64, req *UpdateTenantThemeRequest) (*Tenant, error) {
	updates := map[string]interface{}{
		"theme_mode": req.ThemeMode,
		"theme_name": req.ThemeName,
	}
	if req.ThemeEngine != nil {
		updates["theme_engine"] = *req.ThemeEngine
	}
	if req.ThemeID != nil {
		updates["theme_id"] = *req.ThemeID
	} else {
		updates["theme_id"] = nil
	}

	if err := s.db.WithContext(ctx).Model(&Tenant{}).Where("id = ?", tenantID).Updates(updates).Error; err != nil {
		return nil, err
	}
	return s.GetByID(ctx, tenantID)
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
	err := s.db.WithContext(ctx).Where("slug = 'main'").First(&t).Error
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
