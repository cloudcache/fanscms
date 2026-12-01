package block

import (
	"time"

	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// PublicAccessInput describes the content fields needed to decide whether an
// anonymous/authenticated visitor may read its body via a public endpoint.
type PublicAccessInput struct {
	ContentID   uint64
	TenantID    uint64
	Visibility  string
	ScheduledAt *time.Time
	ExpiredAt   *time.Time
}

// CheckPublicAccess enforces page-level access for public body delivery. It is the
// same policy used by the static router: scheduled/expired content is hidden;
// hidden/login/subscription/tier/purchase visibility is enforced here so a raw
// markdown endpoint cannot bypass the paywall.
//
// Returns (allowed, reason). Reason is a short machine-ish string for logging.
func CheckPublicAccess(db *gorm.DB, in PublicAccessInput, userID uint64) (bool, string) {
	now := time.Now()
	if in.ScheduledAt != nil && in.ScheduledAt.After(now) {
		return false, "scheduled"
	}
	if in.ExpiredAt != nil && !in.ExpiredAt.After(now) {
		return false, "expired"
	}

	switch in.Visibility {
	case "", "public":
		return true, ""
	case "hidden":
		// Not readable through public endpoints; editors use the editor APIs.
		return false, "hidden"
	case "login_required":
		if userID == 0 {
			return false, "login_required"
		}
		return true, ""
	case "subscribed", "subscribers_only", "subscription_required", "tier_required":
		if userID == 0 {
			return false, "subscription_required"
		}
		if in.TenantID == 0 || !hasActiveVisitorSubscription(db, userID, in.TenantID) {
			return false, "subscription_required"
		}
		return true, ""
	case "purchased":
		if userID == 0 {
			return false, "purchase_required"
		}
		if !hasCompletedPurchase(db, userID, in.ContentID) && !hasActiveVisitorSubscription(db, userID, in.TenantID) {
			return false, "purchase_required"
		}
		return true, ""
	default:
		if userID == 0 {
			return false, "login_required"
		}
		return true, ""
	}
}

func hasActiveVisitorSubscription(db *gorm.DB, userID, tenantID uint64) bool {
	if userID == 0 || tenantID == 0 {
		return false
	}
	var count int64
	if err := db.Raw(
		`SELECT COUNT(*) FROM visitor_subscriptions
		 WHERE user_id = ? AND tenant_id = ? AND status IN ('active','trialing','grace_period','past_due')
		 AND (status IN ('grace_period','past_due') OR expires_at IS NULL OR expires_at > ?)`,
		userID, tenantID, time.Now(),
	).Scan(&count).Error; err != nil {
		return false
	}
	return count > 0
}

func hasCompletedPurchase(db *gorm.DB, userID, contentID uint64) bool {
	if userID == 0 || contentID == 0 {
		return false
	}
	var count int64
	if err := db.Raw(
		`SELECT COUNT(*) FROM content_purchases
		 WHERE user_id = ? AND content_id = ? AND status = 'completed'`,
		userID, contentID,
	).Scan(&count).Error; err != nil {
		return false
	}
	return count > 0
}

// enforcePublicAccess loads the content's access metadata and responds 404/403 when
// the caller may not read the body. It returns true when reading may proceed.
func (h *MarkdownHandler) enforcePublicAccess(c *gin.Context, contentID, tenantID uint64) bool {
	var row struct {
		ID          uint64     `gorm:"column:id"`
		TenantID    uint64     `gorm:"column:tenant_id"`
		Visibility  string     `gorm:"column:visibility"`
		ScheduledAt *time.Time `gorm:"column:scheduled_at"`
		ExpiredAt   *time.Time `gorm:"column:expired_at"`
	}
	if err := h.svc.db.Table("contents").
		Select("id, tenant_id, visibility, scheduled_at, expired_at").
		Where("id = ?", contentID).Take(&row).Error; err != nil {
		response.NotFound(c, "content not found")
		return false
	}
	userID, _ := middleware.GetUserID(c)
	allowed, reason := CheckPublicAccess(h.svc.db, PublicAccessInput{
		ContentID:   row.ID,
		TenantID:    row.TenantID,
		Visibility:  row.Visibility,
		ScheduledAt: row.ScheduledAt,
		ExpiredAt:   row.ExpiredAt,
	}, userID)
	if allowed {
		return true
	}
	switch reason {
	case "hidden", "scheduled", "expired":
		// Do not reveal existence of hidden/unpublished-by-schedule content.
		response.NotFound(c, "content not found")
	default:
		response.Forbidden(c, "无权访问该内容")
	}
	return false
}

// authorizeContentAccess ensures a non-platform-admin caller may read/write a
// content record. This closes the cross-tenant IDOR on /admin/contents/:id/markdown:
// the route only proves the caller is "author+", not that they own or collaborate
// on the content's tenant.
func (h *MarkdownHandler) authorizeContentAccess(c *gin.Context, contentID uint64) bool {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return false
	}
	if middleware.HasMinRole(middleware.GetRole(c), "admin") {
		return true
	}

	var row struct {
		TenantID uint64 `gorm:"column:tenant_id"`
		AuthorID uint64 `gorm:"column:author_id"`
	}
	if err := h.svc.db.Table("contents").
		Select("tenant_id, author_id").
		Where("id = ?", contentID).Take(&row).Error; err != nil {
		response.NotFound(c, "content not found")
		return false
	}
	if row.AuthorID == userID {
		return true
	}

	// Site owner of the content's tenant.
	var owner int64
	if err := h.svc.db.Raw(
		`SELECT COUNT(*) FROM tenants WHERE id = ? AND creator_id = ? AND deleted_at IS NULL`,
		row.TenantID, userID,
	).Scan(&owner).Error; err == nil && owner > 0 {
		return true
	}

	// Collaborator (owner/admin/editor) of the content's tenant.
	var member int64
	if err := h.svc.db.Raw(
		`SELECT COUNT(*) FROM tenant_members
		 WHERE tenant_id = ? AND user_id = ? AND status = 'active' AND role IN ('owner','admin','editor')`,
		row.TenantID, userID,
	).Scan(&member).Error; err == nil && member > 0 {
		return true
	}

	response.Forbidden(c, "只能操作自己站点下的内容")
	return false
}
