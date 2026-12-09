package tenant

import (
	"reflect"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Tenant represents a creator's sub-site (one creator = one tenant).
// Theme and git integration fields live in dedicated 1:1 tables;
// the virtual fields below are populated by the AfterFind hook after
// ThemeConfig is preloaded by the service layer.
type Tenant struct {
	ID        uint64 `json:"id" gorm:"primaryKey;autoIncrement"`
	UUID      string `json:"uuid" gorm:"type:varchar(36);uniqueIndex"`
	CreatorID uint64 `json:"creator_id" gorm:"uniqueIndex"`
	Slug      string `json:"slug" gorm:"type:varchar(64);uniqueIndex"`
	// PlatformSubdomain is the tenant's default subdomain prefix under platform_domain.
	PlatformSubdomain string `json:"platform_subdomain" gorm:"type:varchar(64);uniqueIndex"`

	// Brand
	Name        string  `json:"name" gorm:"type:varchar(255)"`
	Tagline     *string `json:"tagline" gorm:"type:varchar(255)"`
	Description *string `json:"description" gorm:"type:text"`
	LogoURL     *string `json:"logo_url" gorm:"type:varchar(512)"`
	FaviconURL  *string `json:"favicon_url" gorm:"type:varchar(512)"`
	CoverURL    *string `json:"cover_url" gorm:"type:varchar(512)"`
	AccentColor string  `json:"accent_color" gorm:"type:varchar(7);default:'#15803d'"`

	// Config
	Plan     string `json:"plan" gorm:"type:varchar(20);default:'free'"`
	Status   string `json:"status" gorm:"type:varchar(20);default:'active'"`
	Language string `json:"language" gorm:"type:varchar(10);default:'zh'"`
	Timezone string `json:"timezone" gorm:"type:varchar(64);default:'Asia/Shanghai'"`
	Locale   string `json:"locale" gorm:"type:varchar(10);default:'zh-CN'"`
	PerPage  uint   `json:"per_page" gorm:"default:10"`

	// Moderation
	ContentModeration string  `json:"content_moderation" gorm:"type:enum('inherit','required','off');default:'inherit'"`
	CommentModeration string  `json:"comment_moderation" gorm:"type:enum('inherit','required','off');default:'inherit'"`
	SuspendReason     *string `json:"suspend_reason,omitempty" gorm:"type:text"`
	SuspendMessage    *string `json:"suspend_message,omitempty" gorm:"type:text"`

	// SEO & social & features (JSON)
	Settings *string `json:"settings" gorm:"type:json"`

	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `json:"-" gorm:"index"`

	// ── Associations ──────────────────────────────────────────────────────────
	Creator     *User              `json:"creator,omitempty"      gorm:"foreignKey:CreatorID"`
	Domains     []TenantDomain     `json:"domains,omitempty"      gorm:"foreignKey:TenantID"`
	ThemeConfig *TenantThemeConfig `json:"theme_config,omitempty" gorm:"foreignKey:TenantID"`

	// ── Virtual theme fields — NOT stored in tenants table ────────────────────
	// Populated by AfterFind after ThemeConfig is preloaded.
	// Kept for API backward-compatibility and handler convenience.
	ThemeMode   string  `json:"theme_mode"   gorm:"-"`
	ThemeEngine string  `json:"theme_engine" gorm:"-"`
	ThemeID     *uint64 `json:"theme_id"     gorm:"-"`
	ThemeName   string  `json:"theme_name"   gorm:"-"`
	ThemeParams *string `json:"theme_params" gorm:"-"`
	CustomCSS   *string `json:"custom_css"   gorm:"-"`

	// ── Runtime-only quick access fields (not persisted) ──────────────────────
	DefaultDomain     string `json:"default_domain,omitempty"      gorm:"-"`
	DefaultSiteURL    string `json:"default_site_url,omitempty"    gorm:"-"`
	CreatorProfileURL string `json:"creator_profile_url,omitempty" gorm:"-"`
}

func (Tenant) TableName() string { return "tenants" }

// AfterFind flattens the ThemeConfig association into virtual fields so that
// all existing handler code can continue using tenant.ThemeName etc. directly.
// GORM v2 fires this hook after all Preloads have been applied.
func (t *Tenant) AfterFind(_ *gorm.DB) error {
	if t.ThemeConfig != nil {
		t.ThemeMode   = t.ThemeConfig.ThemeMode
		t.ThemeEngine = t.ThemeConfig.ThemeEngine
		t.ThemeID     = t.ThemeConfig.ThemeID
		t.ThemeName   = t.ThemeConfig.ThemeName
		t.ThemeParams = t.ThemeConfig.ThemeParams
		t.CustomCSS   = t.ThemeConfig.CustomCSS
	} else {
		// Safe defaults when ThemeConfig was not preloaded.
		if t.ThemeMode == "" {
			t.ThemeMode = "platform"
		}
		if t.ThemeEngine == "" {
			t.ThemeEngine = "go"
		}
		if t.ThemeName == "" {
			t.ThemeName = "default"
		}
	}
	return nil
}

// AfterCreate inserts a default TenantThemeConfig row whenever a Tenant is created.
func (t *Tenant) AfterCreate(tx *gorm.DB) error {
	return tx.Create(&TenantThemeConfig{
		TenantID:    t.ID,
		ThemeMode:   "platform",
		ThemeEngine: "go",
		ThemeName:   "default",
	}).Error
}

// ─────────────────────────────────────────────────────────────────────────────

// TenantThemeConfig holds the active theme selection for a tenant.
// 1:1 with tenants (tenant_id is PK).
type TenantThemeConfig struct {
	TenantID    uint64  `json:"tenant_id"    gorm:"primaryKey"`
	ThemeMode   string  `json:"theme_mode"   gorm:"type:enum('platform','marketplace','custom');default:'platform'"`
	ThemeEngine string  `json:"theme_engine" gorm:"type:varchar(20);default:'go'"`
	ThemeID     *uint64 `json:"theme_id"`
	ThemeName   string  `json:"theme_name"   gorm:"type:varchar(128);default:'default'"`
	ThemeParams *string `json:"theme_params" gorm:"type:json"`
	CustomCSS   *string `json:"custom_css"   gorm:"type:text"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (TenantThemeConfig) TableName() string { return "tenant_theme_config" }

// ─────────────────────────────────────────────────────────────────────────────

// TenantGitConfig holds git-sync integration settings for a tenant.
// 1:1 with tenants (tenant_id is PK), sparse — most tenants won't have a row.
// Reserved for future git-sync feature; no service code reads/writes this yet.
type TenantGitConfig struct {
	TenantID       uint64     `json:"tenant_id"      gorm:"primaryKey"`
	RepoURL        *string    `json:"repo_url"       gorm:"type:varchar(512)"`
	Branch         string     `json:"branch"         gorm:"type:varchar(128);default:'main'"`
	DeployKeyEnc   *string    `json:"-"              gorm:"type:text"`         // AES-encrypted private key
	WebhookSecret  *string    `json:"-"              gorm:"type:varchar(128)"`
	SyncEnabled    bool       `json:"sync_enabled"   gorm:"default:false"`
	LastSyncedAt   *time.Time `json:"last_synced_at"`
	LastCommit     *string    `json:"last_commit"    gorm:"type:varchar(40)"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

func (TenantGitConfig) TableName() string { return "tenant_git_config" }

// ─────────────────────────────────────────────────────────────────────────────

// TenantDomain represents a custom domain bound to a tenant.
type TenantDomain struct {
	ID          uint64     `json:"id" gorm:"primaryKey;autoIncrement"`
	TenantID    uint64     `json:"tenant_id"`
	Domain      string     `json:"domain" gorm:"type:varchar(255);uniqueIndex"`
	IsPrimary   bool       `json:"is_primary" gorm:"default:false"`
	VerifyToken string     `json:"verify_token" gorm:"type:varchar(64)"`
	SSLStatus   string     `json:"ssl_status" gorm:"type:enum('pending','verifying','provisioning','active','failed');default:'pending'"`
	VerifiedAt  *time.Time `json:"verified_at"`
	LastCheckAt *time.Time `json:"last_check_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`

	// DNS verification hints (derived, not persisted).
	VerifyRecordType  string `json:"verify_record_type,omitempty"  gorm:"-"`
	VerifyRecordName  string `json:"verify_record_name,omitempty"  gorm:"-"`
	VerifyRecordValue string `json:"verify_record_value,omitempty" gorm:"-"`
}

func (TenantDomain) TableName() string { return "tenant_domains" }

// ─────────────────────────────────────────────────────────────────────────────

// ThemeMarketplace represents a theme available in the marketplace.
type ThemeMarketplace struct {
	ID   uint64 `json:"id" gorm:"primaryKey;autoIncrement"`
	UUID string `json:"uuid" gorm:"type:varchar(36);uniqueIndex"`

	Name            string  `json:"name" gorm:"type:varchar(128)"`
	Slug            string  `json:"slug" gorm:"type:varchar(128);uniqueIndex"`
	Description     *string `json:"description" gorm:"type:text"`
	LongDescription *string `json:"long_description" gorm:"type:text"`
	AuthorID        *uint64 `json:"author_id"`
	AuthorName      string  `json:"author_name" gorm:"type:varchar(128)"`

	Version   string  `json:"version" gorm:"type:varchar(20);default:'1.0.0'"`
	Changelog *string `json:"changelog" gorm:"type:text"`

	EngineType   string `json:"engine_type" gorm:"type:varchar(20);default:'go'"`
	// SourceFormat was dropped in migration 023 — kept for JSON serialisation only.
	SourceFormat string `json:"source_format,omitempty" gorm:"-"`
	MinCMSVersion *string `json:"min_cms_version" gorm:"type:varchar(20)"`

	Category string  `json:"category" gorm:"type:varchar(64);default:'blog'"`
	Tags     *string `json:"tags" gorm:"type:json"`

	Pricing  string  `json:"pricing" gorm:"type:enum('free','paid','freemium');default:'free'"`
	Price    int64   `json:"price" gorm:"default:0"` // minor units (cents/分)
	Currency string  `json:"currency" gorm:"type:varchar(8);default:'CNY'"`

	Screenshots *string `json:"screenshots" gorm:"type:json"`
	PreviewURL  *string `json:"preview_url" gorm:"type:varchar(512)"`
	DemoURL     *string `json:"demo_url" gorm:"type:varchar(512)"`
	PackagePath string  `json:"package_path" gorm:"type:varchar(512)"`
	PackageHash *string `json:"package_hash" gorm:"type:varchar(64)"`

	Features *string `json:"features" gorm:"type:json"`

	InstallCount uint    `json:"install_count" gorm:"default:0"`
	RatingAvg    float64 `json:"rating_avg" gorm:"type:decimal(3,2);default:0"`
	RatingCount  uint    `json:"rating_count" gorm:"default:0"`

	Status      string     `json:"status" gorm:"type:enum('draft','review','published','rejected','suspended');default:'draft'"`
	ReviewNote  *string    `json:"review_note" gorm:"type:text"`
	PublishedAt *time.Time `json:"published_at"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Associations
	Author *User `json:"author,omitempty" gorm:"foreignKey:AuthorID"`
}

func (ThemeMarketplace) TableName() string { return "theme_marketplace" }

// ThemeReview represents a user's review of a marketplace theme.
type ThemeReview struct {
	ID        uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
	ThemeID   uint64    `json:"theme_id"`
	UserID    uint64    `json:"user_id"`
	Rating    uint8     `json:"rating"`
	Title     *string   `json:"title" gorm:"type:varchar(255)"`
	Body      *string   `json:"body" gorm:"type:text"`
	CreatedAt time.Time `json:"created_at"`

	User  *User             `json:"user,omitempty" gorm:"foreignKey:UserID"`
	Theme *ThemeMarketplace `json:"-"              gorm:"foreignKey:ThemeID"`
}

func (ThemeReview) TableName() string { return "theme_reviews" }

// ThemeInstallation tracks which themes are installed by which tenants.
type ThemeInstallation struct {
	ID            uint64     `json:"id" gorm:"primaryKey;autoIncrement"`
	TenantID      uint64     `json:"tenant_id"`
	ThemeID       uint64     `json:"theme_id"`
	Version       string     `json:"version" gorm:"type:varchar(20)"`
	OrderID       *uint64    `json:"order_id"`
	InstalledAt   time.Time  `json:"installed_at" gorm:"autoCreateTime"`
	UninstalledAt *time.Time `json:"uninstalled_at"`

	Theme *ThemeMarketplace `json:"theme,omitempty" gorm:"foreignKey:ThemeID"`
}

func (ThemeInstallation) TableName() string { return "theme_installations" }

// ThemeVersion tracks version history for rollback.
type ThemeVersion struct {
	ID          uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
	ThemeID     uint64    `json:"theme_id"`
	Version     string    `json:"version" gorm:"type:varchar(20)"`
	Changelog   *string   `json:"changelog" gorm:"type:text"`
	PackagePath string    `json:"package_path" gorm:"type:varchar(512)"`
	PackageHash *string   `json:"package_hash" gorm:"type:varchar(64)"`
	CreatedAt   time.Time `json:"created_at"`
}

func (ThemeVersion) TableName() string { return "theme_versions" }

// User is a lightweight user model for associations (avoids circular import).
type User struct {
	ID          uint64 `json:"id" gorm:"primaryKey"`
	UUID        string `json:"uuid" gorm:"type:varchar(36)"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	AvatarURL   string `json:"avatar_url"`
}

func (User) TableName() string { return "users" }

// ─────────────────────────── Request / Response DTOs ───────────────────────────

// UpdateSiteRequest is the body for PUT /creator/site
type UpdateSiteRequest struct {
	Name        *string `json:"name" binding:"omitempty,min=1,max=255"`
	Tagline     *string `json:"tagline" binding:"omitempty,max=255"`
	Description *string `json:"description"`
	LogoURL     *string `json:"logo_url" binding:"omitempty,url"`
	FaviconURL  *string `json:"favicon_url" binding:"omitempty,url"`
	CoverURL    *string `json:"cover_url" binding:"omitempty,url"`
	AccentColor *string `json:"accent_color" binding:"omitempty,max=7"`
	Language    *string `json:"language" binding:"omitempty,max=10"`
	Timezone    *string `json:"timezone" binding:"omitempty,max=64"`
	Locale      *string `json:"locale" binding:"omitempty,max=10"`
	PerPage     *uint   `json:"per_page" binding:"omitempty,min=1,max=100"`
	// PlatformSubdomain updates the tenant's default platform subdomain prefix.
	PlatformSubdomain *string `json:"platform_subdomain" binding:"omitempty,max=64"`
	Settings          *string `json:"settings"`
}

// UpdateDesignRequest is the body for PUT /creator/site/design
type UpdateDesignRequest struct {
	ThemeMode   *string `json:"theme_mode"   binding:"omitempty,oneof=platform marketplace custom"`
	ThemeEngine *string `json:"theme_engine" binding:"omitempty,oneof=go hugo"`
	ThemeName   *string `json:"theme_name"   binding:"omitempty,max=128"`
	ThemeParams *string `json:"theme_params"`
	CustomCSS   *string `json:"custom_css"`
}

// UpdateNavigationRequest is the body for PUT /creator/site/navigation.
// Legacy single-language API: writes to settings.navigation.main.<primary>.
type UpdateNavigationRequest struct {
	Navigation []NavigationItem `json:"navigation" binding:"required"`
}

type NavigationItem struct {
	Label string `json:"label" binding:"required,max=64"`
	URL   string `json:"url"   binding:"required,max=512,nav_url"`
}

// MenuItemPayload is one entry in the multi-language menu config.
// Mirrors build.MenuItem JSON shape so the build pipeline reads
// settings.navigation directly.
type MenuItemPayload struct {
	Name   string                 `json:"name"   binding:"required,max=64"`
	URL    string                 `json:"url"    binding:"required,max=512,nav_url"`
	Weight int                    `json:"weight,omitempty"`
	Params map[string]interface{} `json:"params,omitempty"`
}

// UpdateMenusRequest is the body for PUT /creator/site/menus —
// the multi-language version of UpdateNavigation.
//
// Shape: { menuName: { lang: [items] } }.
//
// Three-state semantics applied per (menu,lang):
//
//   * absent              → fall back to default lang or auto-construct
//   * empty array         → respect creator's "no menu in this language"
//   * non-empty array     → use as-is
//
// See docs/theme-fallback-architecture.md §4.3.
type UpdateMenusRequest struct {
	Menus map[string]map[string][]MenuItemPayload `json:"menus" binding:"required"`
}

// NavURLValidator is a custom validator that rejects javascript: and data: URLs.
func NavURLValidator(fl interface{ Field() reflect.Value }) bool {
	url := strings.ToLower(strings.TrimSpace(fl.Field().String()))
	return !strings.HasPrefix(url, "javascript:") &&
		!strings.HasPrefix(url, "data:") &&
		!strings.HasPrefix(url, "vbscript:")
}

// UpdateSEORequest is the body for PUT /creator/site/seo
type UpdateSEORequest struct {
	MetaTitle       *string `json:"meta_title"        binding:"omitempty,max=128"`
	MetaDescription *string `json:"meta_description"  binding:"omitempty,max=320"`
	OGImage         *string `json:"og_image"          binding:"omitempty,url"`
}

// LocalizationSettings represents tenant-level language entry configuration.
type LocalizationSettings struct {
	Enabled            bool              `json:"enabled"`
	SupportedLanguages []string          `json:"supported_languages"`
	DefaultLanguage    string            `json:"default_language"`
	AutoDetect         bool              `json:"auto_detect"`
	HomeSlugs          map[string]string `json:"home_slugs"`
}

// UpdateLocalizationRequest is the body for PUT /creator/site/localization.
type UpdateLocalizationRequest struct {
	Enabled            *bool             `json:"enabled"`
	SupportedLanguages []string          `json:"supported_languages"`
	DefaultLanguage    string            `json:"default_language"`
	AutoDetect         *bool             `json:"auto_detect"`
	HomeSlugs          map[string]string `json:"home_slugs"`
}

// AddDomainRequest is the body for POST /creator/domains
type AddDomainRequest struct {
	Domain string `json:"domain" binding:"required,fqdn"`
}

// UpdateModerationRequest is the body for PUT /admin/tenants/:id/moderation
type UpdateModerationRequest struct {
	ContentModeration *string `json:"content_moderation" binding:"omitempty,oneof=inherit required off"`
	CommentModeration *string `json:"comment_moderation" binding:"omitempty,oneof=inherit required off"`
}

// UpdateTenantThemeRequest is the body for PUT /admin/tenants/:id/theme
type UpdateTenantThemeRequest struct {
	ThemeMode   string  `json:"theme_mode"   binding:"required,oneof=platform marketplace custom"`
	ThemeEngine *string `json:"theme_engine" binding:"omitempty,oneof=go hugo"`
	ThemeName   string  `json:"theme_name"   binding:"required,max=128"`
	ThemeID     *uint64 `json:"theme_id"`
}

// SuspendTenantRequest is the body for POST /admin/tenants/:id/suspend
type SuspendTenantRequest struct {
	Reason  string `json:"reason"  binding:"required,max=1000"`
	Message string `json:"message" binding:"required,max=2000"`
}

// AdminNoteRequest is the body for PUT /admin/contents/:id/admin-note
type AdminNoteRequest struct {
	AdminNote string `json:"admin_note" binding:"required,max=2000"`
	Hidden    *bool  `json:"hidden"`
}
