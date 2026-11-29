package plangate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"gorm.io/gorm"
)

// Sentinel errors for feature gating.
var (
	ErrFeatureDisabled = errors.New("当前计划不支持此功能")
	ErrQuotaExceeded   = errors.New("已达当前计划上限")
	ErrNoPlan          = errors.New("未找到有效计划")
)

// GateResult carries detailed info when a feature check fails.
type GateResult struct {
	Allowed    bool   `json:"allowed"`
	Feature    string `json:"feature"`
	Current    int    `json:"current"`
	Limit      int    `json:"limit"` // -1 = unlimited, 0 = disabled
	PlanName   string `json:"plan_name"`
	UpgradeURL string `json:"upgrade_url"`
	Message    string `json:"message"`
}

// Gate checks whether a tenant's current creator plan allows certain features.
type Gate struct {
	db *gorm.DB
}

// NewGate creates a new feature gate checker.
func NewGate(db *gorm.DB) *Gate {
	return &Gate{db: db}
}

// GetTenantPlan returns the active creator plan for a tenant.
// Falls back to the default (Free) plan if no plan_id is set.
func (g *Gate) GetTenantPlan(ctx context.Context, tenantID uint64) (*CreatorPlan, error) {
	var row struct {
		PlanID        *uint
		PlanExpiresAt *time.Time
	}
	err := g.db.WithContext(ctx).
		Raw("SELECT plan_id, plan_expires_at FROM tenants WHERE id = ? AND deleted_at IS NULL", tenantID).
		Scan(&row).Error
	if err != nil {
		return nil, fmt.Errorf("查询租户计划失败: %w", err)
	}
	planID := row.PlanID
	// An expired paid plan resolves to the default (free) plan — features and the
	// reduced earning-fee rate must not persist past plan_expires_at (report 12 §P0-2).
	// The scheduler also proactively resets tenants.plan_id on expiry; this read-path
	// guard makes expiry effective immediately regardless of sweep timing.
	if row.PlanExpiresAt != nil && row.PlanExpiresAt.Before(time.Now()) {
		return g.getDefaultPlan(ctx)
	}

	var plan CreatorPlan
	if planID != nil && *planID > 0 {
		if err := g.db.WithContext(ctx).First(&plan, *planID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return g.getDefaultPlan(ctx)
			}
			return nil, err
		}
		return &plan, nil
	}

	return g.getDefaultPlan(ctx)
}

// getDefaultPlan returns the plan marked is_default=1.
func (g *Gate) getDefaultPlan(ctx context.Context) (*CreatorPlan, error) {
	var plan CreatorPlan
	err := g.db.WithContext(ctx).
		Where("is_default = ? AND status = ?", true, "active").
		First(&plan).Error
	if err != nil {
		return nil, fmt.Errorf("未找到默认计划: %w", err)
	}
	return &plan, nil
}

// ParseFeatures parses the JSON features string from a CreatorPlan.
func ParseFeatures(featuresJSON string) (PlanFeatures, error) {
	var f PlanFeatures
	if err := json.Unmarshal([]byte(featuresJSON), &f); err != nil {
		return f, fmt.Errorf("解析计划功能配置失败: %w", err)
	}
	return f, nil
}

// CanUseFeature checks if a boolean feature is enabled for the tenant's plan.
// Boolean features: custom_payment, custom_ads, custom_branding, paid_themes,
// api_access, priority_build, multi_language.
func (g *Gate) CanUseFeature(ctx context.Context, tenantID uint64, feature string) (*GateResult, error) {
	plan, err := g.GetTenantPlan(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	features, err := ParseFeatures(plan.Features)
	if err != nil {
		return nil, err
	}

	allowed := getBoolFeature(features, feature)
	result := &GateResult{
		Allowed:    allowed,
		Feature:    feature,
		PlanName:   plan.Name,
		UpgradeURL: "/creator/settings/billing",
	}
	if !allowed {
		result.Message = fmt.Sprintf("当前计划「%s」不支持%s，请升级计划", plan.Name, featureLabel(feature))
	}
	return result, nil
}

// CheckQuota checks if the tenant has remaining quota for a countable feature.
// Countable features: storage_mb, custom_domains, visitor_plans, custom_pages, collaborators.
// Returns: allowed, current usage, limit (-1=unlimited, 0=disabled).
func (g *Gate) CheckQuota(ctx context.Context, tenantID uint64, feature string) (*GateResult, error) {
	plan, err := g.GetTenantPlan(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	features, err := ParseFeatures(plan.Features)
	if err != nil {
		return nil, err
	}

	limit := getQuotaLimit(features, feature)
	current, err := g.getCurrentUsage(ctx, tenantID, feature)
	if err != nil {
		return nil, err
	}

	result := &GateResult{
		Feature:    feature,
		Current:    current,
		Limit:      limit,
		PlanName:   plan.Name,
		UpgradeURL: "/creator/settings/billing",
	}

	if limit == 0 {
		result.Allowed = false
		result.Message = fmt.Sprintf("当前计划「%s」不支持%s，请升级计划", plan.Name, featureLabel(feature))
	} else if limit == -1 {
		result.Allowed = true // unlimited
	} else if current >= limit {
		result.Allowed = false
		result.Message = fmt.Sprintf("已达%s上限 (%d/%d)，请升级计划", featureLabel(feature), current, limit)
	} else {
		result.Allowed = true
	}

	return result, nil
}

// GetUsageSummary returns all quota usage for a tenant (for the billing page).
func (g *Gate) GetUsageSummary(ctx context.Context, tenantID uint64) (map[string]int, error) {
	quotaFeatures := []string{"storage_mb", "custom_domains", "visitor_plans", "custom_pages", "collaborators"}
	usage := make(map[string]int, len(quotaFeatures))
	for _, f := range quotaFeatures {
		val, err := g.getCurrentUsage(ctx, tenantID, f)
		if err != nil {
			return nil, err
		}
		usage[f] = val
	}
	return usage, nil
}

// getCurrentUsage queries the actual current usage for a countable feature.
func (g *Gate) getCurrentUsage(ctx context.Context, tenantID uint64, feature string) (int, error) {
	var count int64
	switch feature {
	case "custom_domains":
		err := g.db.WithContext(ctx).
			Raw("SELECT COUNT(*) FROM tenant_domains WHERE tenant_id = ?", tenantID).
			Scan(&count).Error
		return int(count), err

	case "visitor_plans":
		err := g.db.WithContext(ctx).
			Raw("SELECT COUNT(*) FROM visitor_plans WHERE tenant_id = ? AND status IN ('active','inactive')", tenantID).
			Scan(&count).Error
		return int(count), err

	case "custom_pages":
		// Count contents of type 'page' for this tenant
		err := g.db.WithContext(ctx).
			Raw("SELECT COUNT(*) FROM contents WHERE tenant_id = ? AND type = 'page' AND deleted_at IS NULL", tenantID).
			Scan(&count).Error
		return int(count), err

	case "collaborators":
		// Active/suspended members + pending invites count toward the quota
		// (report 11 §B). Tables may be absent in older test schemas — guard.
		db := g.db.WithContext(ctx)
		if !db.Migrator().HasTable("tenant_members") {
			return 0, nil
		}
		var members, invites int64
		if err := db.Raw("SELECT COUNT(*) FROM tenant_members WHERE tenant_id = ? AND status <> 'revoked'", tenantID).
			Scan(&members).Error; err != nil {
			return 0, err
		}
		if db.Migrator().HasTable("tenant_member_invites") {
			db.Raw("SELECT COUNT(*) FROM tenant_member_invites WHERE tenant_id = ? AND status = 'pending'", tenantID).
				Scan(&invites)
		}
		return int(members + invites), nil

	case "storage_mb":
		var totalBytes *int64
		db := g.db.WithContext(ctx)

		switch {
		case db.Migrator().HasColumn("media", "tenant_id"):
			err := db.Raw(`SELECT SUM(m.file_size) FROM media m
				WHERE m.tenant_id = ? AND m.deleted_at IS NULL`, tenantID).
				Scan(&totalBytes).Error
			if err != nil {
				return 0, err
			}
		case db.Migrator().HasColumn("media", "uploader_id"):
			err := db.Raw(`SELECT SUM(m.file_size) FROM media m
				JOIN tenants t ON t.creator_id = m.uploader_id
				WHERE t.id = ? AND t.deleted_at IS NULL`, tenantID).
				Scan(&totalBytes).Error
			if err != nil {
				return 0, err
			}
		default:
			if db.Migrator().HasColumn("media", "user_id") {
				// Backward compatibility for old schema/tests using media.user_id
				err := db.Raw(`SELECT SUM(m.file_size) FROM media m
					JOIN tenants t ON t.creator_id = m.user_id
					WHERE t.id = ? AND t.deleted_at IS NULL`, tenantID).
					Scan(&totalBytes).Error
				if err != nil {
					return 0, err
				}
			} else {
				// Unknown/partial schema: avoid noisy SQL errors and treat as zero usage.
				return 0, nil
			}
		}

		if totalBytes == nil {
			return 0, nil
		}
		return int(*totalBytes / (1024 * 1024)), nil // bytes -> MB

	default:
		return 0, nil
	}
}

// ──────────────────── Upload-size helpers ────────────────────

// ResolveMediaSizeBytes returns the effective per-file upload size limit (in bytes)
// for media library and markdown-editor image uploads for a given tenant.
//
// Resolution order:
//  1. creator_plans.features.max_media_size_mb  (-1 = unlimited → returns 0, N = explicit cap)
//  2. site_configs key "platform.media.max_upload_size_mb"
//  3. fallbackBytes (pass your config.Media.MaxImageSize or similar hardcoded default)
//
// Returns 0 when the plan grants unlimited uploads.
func ResolveMediaSizeBytes(ctx context.Context, db *gorm.DB, tenantID uint64, fallbackBytes int64) int64 {
	if tenantID > 0 {
		gate := NewGate(db)
		if plan, err := gate.GetTenantPlan(ctx, tenantID); err == nil {
			if features, err := ParseFeatures(plan.Features); err == nil {
				switch features.MaxMediaSizeMB {
				case -1:
					return 0 // unlimited
				case 0:
					// fall through to site_config
				default:
					return int64(features.MaxMediaSizeMB) * 1024 * 1024
				}
			}
		}
	}
	// Fall back to global site_config.
	var val string
	db.WithContext(ctx).
		Raw("SELECT config_value FROM site_configs WHERE config_key = 'platform.media.max_upload_size_mb' LIMIT 1").
		Scan(&val)
	if mb, err := strconv.Atoi(val); err == nil && mb > 0 {
		return int64(mb) * 1024 * 1024
	}
	// Final fallback: caller's config value (e.g. cfg.Media.MaxImageSize).
	return fallbackBytes
}

// ──────────────────── Helpers ────────────────────

func getBoolFeature(f PlanFeatures, name string) bool {
	switch name {
	case "custom_payment":
		return f.CustomPayment
	case "custom_ads":
		return f.CustomAds
	case "custom_branding":
		return f.CustomBranding
	case "paid_themes":
		return f.PaidThemes
	case "api_access":
		return f.APIAccess
	case "priority_build":
		return f.PriorityBuild
	case "multi_language":
		return f.MultiLanguage
	default:
		return false
	}
}

func getQuotaLimit(f PlanFeatures, name string) int {
	switch name {
	case "storage_mb":
		return f.StorageMB
	case "custom_domains":
		return f.CustomDomains
	case "visitor_plans":
		return f.VisitorPlans
	case "custom_pages":
		return f.CustomPages
	case "collaborators":
		return f.Collaborators
	default:
		return 0
	}
}

func featureLabel(feature string) string {
	labels := map[string]string{
		"storage_mb":      "存储空间",
		"custom_domains":  "自定义域名",
		"visitor_plans":   "访客订阅计划",
		"custom_pages":    "自定义页面",
		"collaborators":   "协作者",
		"custom_payment":  "自定义支付渠道",
		"custom_ads":      "自定义广告",
		"custom_branding": "自定义品牌",
		"paid_themes":     "付费主题",
		"api_access":      "API 访问",
		"priority_build":  "优先构建",
		"multi_language":  "多语言站点",
	}
	if l, ok := labels[feature]; ok {
		return l
	}
	return feature
}
