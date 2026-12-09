package creator

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"cms/pkg/tenantfs"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// CreatorService provides business logic for the creator system.
type CreatorService struct {
	db       *gorm.DB
	tenantFS *tenantfs.Manager
}

// NewCreatorService creates a new CreatorService.
func NewCreatorService(db *gorm.DB, tfs *tenantfs.Manager) *CreatorService {
	return &CreatorService{db: db, tenantFS: tfs}
}

// ---------------------------------------------------------------------------
// Application flow
// ---------------------------------------------------------------------------

// Apply creates a new creator application for the given user.
func (s *CreatorService) Apply(ctx context.Context, userID uint64, text string, portfolioURLs []string) error {
	// Check user is not already a creator.
	var isCreator bool
	if err := s.db.WithContext(ctx).Table("users").Where("id = ?", userID).Pluck("is_creator", &isCreator).Error; err != nil {
		return fmt.Errorf("查询用户失败: %w", err)
	}
	if isCreator {
		return fmt.Errorf("您已经是创作者")
	}

	// Check no pending application exists.
	var count int64
	if err := s.db.WithContext(ctx).Model(&CreatorApplication{}).
		Where("user_id = ? AND status = 'pending'", userID).
		Count(&count).Error; err != nil {
		return fmt.Errorf("查询申请失败: %w", err)
	}
	if count > 0 {
		return fmt.Errorf("您已有待审核的申请")
	}

	urlsJSON := "[]"
	if len(portfolioURLs) > 0 {
		b, err := json.Marshal(portfolioURLs)
		if err != nil {
			return fmt.Errorf("序列化URL失败: %w", err)
		}
		urlsJSON = string(b)
	}

	app := CreatorApplication{
		UserID:          userID,
		Status:          "pending",
		ApplicationText: text,
		PortfolioURLs:   urlsJSON,
	}
	return s.db.WithContext(ctx).Create(&app).Error
}

// GetApplicationStatus returns the latest application for the user.
func (s *CreatorService) GetApplicationStatus(ctx context.Context, userID uint64) (*CreatorApplication, error) {
	var app CreatorApplication
	err := s.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("created_at DESC").
		First(&app).Error
	if err != nil {
		return nil, err
	}
	return &app, nil
}

// ListApplications returns a paginated list of applications filtered by status.
func (s *CreatorService) ListApplications(ctx context.Context, status string, page, perPage int) ([]CreatorApplication, int64, error) {
	q := s.db.WithContext(ctx).Model(&CreatorApplication{})
	if status != "" {
		q = q.Where("status = ?", status)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var apps []CreatorApplication
	offset := (page - 1) * perPage
	err := q.Preload("User").Preload("Reviewer").
		Order("created_at DESC").
		Offset(offset).Limit(perPage).
		Find(&apps).Error
	return apps, total, err
}

// ReviewApplication approves or rejects a creator application.
func (s *CreatorService) ReviewApplication(ctx context.Context, appID uint64, reviewerID uint64, approved bool, note string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var app CreatorApplication
		if err := tx.First(&app, appID).Error; err != nil {
			return fmt.Errorf("申请不存在: %w", err)
		}
		if app.Status != "pending" {
			return fmt.Errorf("该申请已被处理")
		}

		now := time.Now()
		status := "rejected"
		if approved {
			status = "approved"
		}

		if err := tx.Model(&app).Updates(map[string]interface{}{
			"status":      status,
			"reviewer_id": reviewerID,
			"review_note": note,
			"reviewed_at": now,
		}).Error; err != nil {
			return fmt.Errorf("更新申请失败: %w", err)
		}

		if approved {
			return s.promoteToCreatorTx(tx, app.UserID)
		}
		return nil
	})
}

// ---------------------------------------------------------------------------
// Invitation flow
// ---------------------------------------------------------------------------

// CreateInvitation generates a new creator invitation code.
func (s *CreatorService) CreateInvitation(ctx context.Context, createdBy uint64, maxUses int, expiresAt *time.Time) (*CreatorInvitation, error) {
	code, err := generateCode()
	if err != nil {
		return nil, fmt.Errorf("生成邀请码失败: %w", err)
	}

	if maxUses <= 0 {
		maxUses = 1
	}

	inv := CreatorInvitation{
		Code:      code,
		CreatedBy: createdBy,
		MaxUses:   maxUses,
		ExpiresAt: expiresAt,
	}
	if err := s.db.WithContext(ctx).Create(&inv).Error; err != nil {
		return nil, err
	}
	return &inv, nil
}

// ListInvitations returns a paginated list of invitations.
func (s *CreatorService) ListInvitations(ctx context.Context, page, perPage int) ([]CreatorInvitation, int64, error) {
	var total int64
	if err := s.db.WithContext(ctx).Model(&CreatorInvitation{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var invs []CreatorInvitation
	offset := (page - 1) * perPage
	err := s.db.WithContext(ctx).Order("created_at DESC").Offset(offset).Limit(perPage).Find(&invs).Error
	return invs, total, err
}

// RedeemInvitation validates and uses an invitation code to promote a user to creator.
func (s *CreatorService) RedeemInvitation(ctx context.Context, userID uint64, code string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var inv CreatorInvitation
		if err := tx.Where("code = ?", code).First(&inv).Error; err != nil {
			return fmt.Errorf("邀请码无效")
		}

		if inv.UseCount >= inv.MaxUses {
			return fmt.Errorf("邀请码已用完")
		}
		if inv.ExpiresAt != nil && inv.ExpiresAt.Before(time.Now()) {
			return fmt.Errorf("邀请码已过期")
		}

		// Check user not already creator.
		var isCreator bool
		if err := tx.Table("users").Where("id = ?", userID).Pluck("is_creator", &isCreator).Error; err != nil {
			return fmt.Errorf("查询用户失败: %w", err)
		}
		if isCreator {
			return fmt.Errorf("您已经是创作者")
		}

		if err := tx.Model(&inv).Updates(map[string]interface{}{
			"use_count": gorm.Expr("use_count + 1"),
			"used_by":   userID,
		}).Error; err != nil {
			return fmt.Errorf("更新邀请码失败: %w", err)
		}

		return s.promoteToCreatorTx(tx, userID)
	})
}

// ---------------------------------------------------------------------------
// Follow system
// ---------------------------------------------------------------------------

// Follow creates a follow relationship.
func (s *CreatorService) Follow(ctx context.Context, followerID, followingID uint64) error {
	if followerID == followingID {
		return fmt.Errorf("不能关注自己")
	}

	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		follow := Follow{
			FollowerID:  followerID,
			FollowingID: followingID,
			CreatedAt:   time.Now(),
		}
		if err := tx.Create(&follow).Error; err != nil {
			return fmt.Errorf("关注失败（可能已关注）: %w", err)
		}

		// Update follower's following_count.
		if err := s.ensureUserStats(tx, followerID); err != nil {
			return err
		}
		if err := tx.Model(&UserStats{}).Where("user_id = ?", followerID).
			Update("following_count", gorm.Expr("following_count + 1")).Error; err != nil {
			return err
		}

		// Update following's follower_count.
		if err := s.ensureUserStats(tx, followingID); err != nil {
			return err
		}
		if err := tx.Model(&UserStats{}).Where("user_id = ?", followingID).
			Update("follower_count", gorm.Expr("follower_count + 1")).Error; err != nil {
			return err
		}

		return nil
	})
}

// Unfollow removes a follow relationship.
func (s *CreatorService) Unfollow(ctx context.Context, followerID, followingID uint64) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Where("follower_id = ? AND following_id = ?", followerID, followingID).Delete(&Follow{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return fmt.Errorf("未关注该用户")
		}

		if err := tx.Model(&UserStats{}).Where("user_id = ?", followerID).
			Update("following_count", gorm.Expr("GREATEST(following_count - 1, 0)")).Error; err != nil {
			return err
		}
		if err := tx.Model(&UserStats{}).Where("user_id = ?", followingID).
			Update("follower_count", gorm.Expr("GREATEST(follower_count - 1, 0)")).Error; err != nil {
			return err
		}

		return nil
	})
}

// GetFollowers returns a paginated list of followers for a user.
func (s *CreatorService) GetFollowers(ctx context.Context, userID uint64, page, perPage int) ([]User, int64, error) {
	var total int64
	if err := s.db.WithContext(ctx).Model(&Follow{}).Where("following_id = ?", userID).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var users []User
	offset := (page - 1) * perPage
	err := s.db.WithContext(ctx).
		Table("users").
		Joins("JOIN follows ON follows.follower_id = users.id").
		Where("follows.following_id = ?", userID).
		Select("users.id, users.username, users.display_name, users.avatar_url").
		Order("follows.created_at DESC").
		Offset(offset).Limit(perPage).
		Find(&users).Error
	return users, total, err
}

// GetFollowing returns a paginated list of users that a user follows.
func (s *CreatorService) GetFollowing(ctx context.Context, userID uint64, page, perPage int) ([]User, int64, error) {
	var total int64
	if err := s.db.WithContext(ctx).Model(&Follow{}).Where("follower_id = ?", userID).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var users []User
	offset := (page - 1) * perPage
	err := s.db.WithContext(ctx).
		Table("users").
		Joins("JOIN follows ON follows.following_id = users.id").
		Where("follows.follower_id = ?", userID).
		Select("users.id, users.username, users.display_name, users.avatar_url").
		Order("follows.created_at DESC").
		Offset(offset).Limit(perPage).
		Find(&users).Error
	return users, total, err
}

// IsFollowing checks if followerID is following followingID.
func (s *CreatorService) IsFollowing(ctx context.Context, followerID, followingID uint64) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&Follow{}).
		Where("follower_id = ? AND following_id = ?", followerID, followingID).
		Count(&count).Error
	return count > 0, err
}

// GetUserStats returns the stats for a user, creating a default record if needed.
func (s *CreatorService) GetUserStats(ctx context.Context, userID uint64) (*UserStats, error) {
	var stats UserStats
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).First(&stats).Error
	if err == gorm.ErrRecordNotFound {
		stats = UserStats{UserID: userID}
		if err := s.db.WithContext(ctx).Create(&stats).Error; err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}

	// post_count and total_likes_received are not maintained as denormalized counters
	// (J6), so derive them live. follower/following counts ARE maintained in the row.
	var postCount int64
	s.db.WithContext(ctx).
		Raw(`SELECT COUNT(*) FROM contents WHERE author_id = ? AND status = 'published' AND deleted_at IS NULL`, userID).
		Scan(&postCount)
	stats.PostCount = int(postCount)

	var likes int64
	s.db.WithContext(ctx).
		Raw(`SELECT COALESCE(SUM(rc.like_count), 0)
		       FROM reaction_counts rc
		       JOIN contents c ON c.id = rc.content_id
		      WHERE c.author_id = ? AND c.deleted_at IS NULL`, userID).
		Scan(&likes)
	stats.TotalLikesReceived = int(likes)

	return &stats, nil
}

// ---------------------------------------------------------------------------
// Auto-promotion
// ---------------------------------------------------------------------------

// CheckPromotion evaluates whether the user meets the auto-promotion criteria.
func (s *CreatorService) CheckPromotion(ctx context.Context, userID uint64) error {
	// Check if promotion is enabled.
	enabled := s.getConfigValue(ctx, "creator_promotion_enabled")
	if enabled != "true" {
		return nil
	}

	// Check user is not already a creator.
	var isCreator bool
	if err := s.db.WithContext(ctx).Table("users").Where("id = ?", userID).Pluck("is_creator", &isCreator).Error; err != nil {
		return err
	}
	if isCreator {
		return nil
	}

	// Load stats.
	stats, err := s.GetUserStats(ctx, userID)
	if err != nil {
		return err
	}

	// Load promotion thresholds.
	mode := s.getConfigValue(ctx, "creator_promotion_mode")
	minFollowers := s.getConfigInt(ctx, "creator_promotion_min_followers")
	minLikes := s.getConfigInt(ctx, "creator_promotion_min_likes")
	minPosts := s.getConfigInt(ctx, "creator_promotion_min_posts")
	minAgeDays := s.getConfigInt(ctx, "creator_promotion_min_account_age_days")
	autoApprove := s.getConfigValue(ctx, "creator_promotion_auto_approve") == "true"

	// Get account age.
	var createdAt time.Time
	if err := s.db.WithContext(ctx).Table("users").Where("id = ?", userID).Pluck("created_at", &createdAt).Error; err != nil {
		return err
	}
	accountAgeDays := int(time.Since(createdAt).Hours() / 24)

	// Evaluate conditions.
	conditions := []bool{
		stats.FollowerCount >= minFollowers,
		stats.TotalLikesReceived >= minLikes,
		stats.PostCount >= minPosts,
		accountAgeDays >= minAgeDays,
	}

	var met bool
	if mode == "any" {
		met = false
		for _, c := range conditions {
			if c {
				met = true
				break
			}
		}
	} else {
		// "all" mode (default)
		met = true
		for _, c := range conditions {
			if !c {
				met = false
				break
			}
		}
	}

	if !met {
		return nil
	}

	if autoApprove {
		return s.promoteToCreator(ctx, userID)
	}

	// Create an auto-recommended application if none pending.
	var count int64
	if err := s.db.WithContext(ctx).Model(&CreatorApplication{}).
		Where("user_id = ? AND status = 'pending'", userID).
		Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		app := CreatorApplication{
			UserID:          userID,
			Status:          "pending",
			ApplicationText: "系统自动推荐：满足创作者晋升条件",
			PortfolioURLs:   "[]",
		}
		return s.db.WithContext(ctx).Create(&app).Error
	}
	return nil
}

// ---------------------------------------------------------------------------
// Internal helpers
// ---------------------------------------------------------------------------

// promoteToCreator promotes a user to creator role.
func (s *CreatorService) promoteToCreator(ctx context.Context, userID uint64) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return s.promoteToCreatorTx(tx, userID)
	})
}

// promoteToCreatorTx promotes a user to creator within an existing transaction.
// It also auto-creates a tenant (sub-site) for the new creator.
func (s *CreatorService) promoteToCreatorTx(tx *gorm.DB, userID uint64) error {
	// Find the creator role.
	var roleID uint
	if err := tx.Table("roles").Where("name = 'creator'").Pluck("id", &roleID).Error; err != nil {
		return fmt.Errorf("创作者角色不存在: %w", err)
	}

	// Check if user already has the creator role.
	var count int64
	if err := tx.Table("user_roles").Where("user_id = ? AND role_id = ?", userID, roleID).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		if err := tx.Exec("INSERT INTO user_roles (user_id, role_id) VALUES (?, ?)", userID, roleID).Error; err != nil {
			return fmt.Errorf("分配创作者角色失败: %w", err)
		}
	}

	// Update user record.
	now := time.Now()
	if err := tx.Table("users").Where("id = ?", userID).Updates(map[string]interface{}{
		"is_creator":          true,
		"creator_verified_at": now,
	}).Error; err != nil {
		return fmt.Errorf("更新用户状态失败: %w", err)
	}

	// Auto-create tenant (sub-site) for the creator.
	if err := s.createTenantForCreatorTx(tx, userID); err != nil {
		return fmt.Errorf("创建子站失败: %w", err)
	}

	return nil
}

// createTenantForCreatorTx creates a tenant record for a new creator.
func (s *CreatorService) createTenantForCreatorTx(tx *gorm.DB, userID uint64) error {
	// Check if tenant already exists for this creator.
	var existing int64
	if err := tx.Table("tenants").Where("creator_id = ?", userID).Count(&existing).Error; err != nil {
		return err
	}
	if existing > 0 {
		return nil // already has a tenant
	}

	// Fetch user info for defaults.
	var user struct {
		Username    string
		DisplayName string
	}
	if err := tx.Table("users").Select("username, display_name").Where("id = ?", userID).Scan(&user).Error; err != nil {
		return fmt.Errorf("查询用户信息失败: %w", err)
	}

	slug := user.Username
	name := user.DisplayName
	if name == "" {
		name = user.Username + " 的博客"
	}

	tenantUUID := uuid.New().String()
	var dbErr error
	if tx.Migrator().HasColumn("tenants", "platform_subdomain") {
		dbErr = tx.Exec(`INSERT INTO tenants (uuid, creator_id, slug, platform_subdomain, name, plan, status, language, timezone, locale)
			VALUES (?, ?, ?, ?, ?, 'free', 'active', 'zh', 'Asia/Shanghai', 'zh-CN')`,
			tenantUUID, userID, slug, slug, name).Error
	} else {
		dbErr = tx.Exec(`INSERT INTO tenants (uuid, creator_id, slug, name, plan, status, language, timezone, locale)
			VALUES (?, ?, ?, ?, 'free', 'active', 'zh', 'Asia/Shanghai', 'zh-CN')`,
			tenantUUID, userID, slug, name).Error
	}
	if dbErr != nil {
		return dbErr
	}

	// Create per-tenant data directories (themes, public, uploads)
	if s.tenantFS != nil {
		if _, err := s.tenantFS.EnsureDirs(slug); err != nil {
			return fmt.Errorf("创建租户数据目录失败: %w", err)
		}
	}
	return nil
}

// ensureUserStats creates a user_stats row if it doesn't exist.
func (s *CreatorService) ensureUserStats(tx *gorm.DB, userID uint64) error {
	var count int64
	if err := tx.Model(&UserStats{}).Where("user_id = ?", userID).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return tx.Create(&UserStats{UserID: userID}).Error
	}
	return nil
}

// getConfigValue reads a site config value by key.
func (s *CreatorService) getConfigValue(ctx context.Context, key string) string {
	var value string
	s.db.WithContext(ctx).Table("site_configs").Where("config_key = ?", key).Pluck("config_value", &value)
	return value
}

// getConfigInt reads a site config value as int.
func (s *CreatorService) getConfigInt(ctx context.Context, key string) int {
	val := s.getConfigValue(ctx, key)
	n, _ := strconv.Atoi(val)
	return n
}

// generateCode generates a cryptographically random 32-character hex code.
func generateCode() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
