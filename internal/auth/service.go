package auth

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cms/internal/config"
	"cms/pkg/utils"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Service error codes
const (
	ErrCodeConflict     = "conflict"
	ErrCodeUnauthorized = "unauthorized"
	ErrCodeLocked       = "locked"
	ErrCodeNotFound     = "not_found"
	ErrCodeInvalidToken = "invalid_token"
	ErrCodeInternal     = "internal"
)

// ServiceError represents a typed service-layer error.
type ServiceError struct {
	Code    string
	Message string
}

func (e *ServiceError) Error() string {
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

func newServiceError(code string, message string) *ServiceError {
	return &ServiceError{Code: code, Message: message}
}

// RefreshTokenData holds metadata for a stored refresh token.
type RefreshTokenData struct {
	UserID    uint64
	Role      string
	ExpiresAt time.Time
	// TokenVersion is the user's token_version at issue time. On refresh it is compared
	// against the user's current token_version; a mismatch (e.g. after a password change)
	// invalidates the token. Revokes all of a user's sessions without enumerating tokens.
	TokenVersion uint
}

// AuthService provides authentication business logic.
type AuthService struct {
	db     *gorm.DB
	cfg    *config.Config
	store  TokenStore // refresh-token + blacklist persistence (Redis or in-memory)
	mailer Mailer     // password-reset email delivery (nil → log fallback)
}

// SetMailer installs an email delivery backend for transactional mail (e.g. SMTP).
// When unset, a logging fallback is used so the flow works in dev without a provider.
func (s *AuthService) SetMailer(m Mailer) { s.mailer = m }

// NewAuthService creates a new AuthService. The refresh-token store backend is chosen
// from cache config (Redis when configured and reachable, else in-memory).
func NewAuthService(db *gorm.DB, cfg *config.Config) *AuthService {
	return &AuthService{
		db:    db,
		cfg:   cfg,
		store: NewTokenStore(cfg),
	}
}

// Register creates a new user account.
func (s *AuthService) Register(ctx context.Context, req *RegisterRequest) (*User, error) {
	// Check for duplicate username
	var count int64
	if err := s.db.WithContext(ctx).Model(&User{}).Where("username = ?", req.Username).Count(&count).Error; err != nil {
		return nil, newServiceError(ErrCodeInternal, "数据库查询失败")
	}
	if count > 0 {
		return nil, newServiceError(ErrCodeConflict, "用户名已存在")
	}

	// Check for duplicate email
	if err := s.db.WithContext(ctx).Model(&User{}).Where("email = ?", req.Email).Count(&count).Error; err != nil {
		return nil, newServiceError(ErrCodeInternal, "数据库查询失败")
	}
	if count > 0 {
		return nil, newServiceError(ErrCodeConflict, "邮箱已被注册")
	}

	// Hash password
	hashedPassword, err := utils.HashPassword(req.Password, s.cfg.Security.BcryptCost)
	if err != nil {
		return nil, newServiceError(ErrCodeInternal, "密码加密失败")
	}

	user := &User{
		UUID:        uuid.NewString(),
		Username:    req.Username,
		Email:       req.Email,
		Password:    hashedPassword,
		DisplayName: req.Username,
		Status:      "active",
	}

	// Create user and bootstrap creator access in a transaction
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(user).Error; err != nil {
			return err
		}

		memberRoleID, err := s.ensureRoleTx(tx, "member", "Member", "Default member role")
		if err != nil {
			return err
		}
		return s.ensureUserRoleTx(tx, user.ID, memberRoleID)
	})

	if err != nil {
		return nil, newServiceError(ErrCodeInternal, "创建用户失败")
	}

	return user, nil
}

// Login authenticates a user and returns tokens.
func (s *AuthService) Login(ctx context.Context, req *LoginRequest) (*TokenResponse, error) {
	var user User
	if err := s.db.WithContext(ctx).Where("email = ?", req.Email).First(&user).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, newServiceError(ErrCodeUnauthorized, "邮箱或密码错误")
		}
		return nil, newServiceError(ErrCodeInternal, "数据库查询失败")
	}

	// Check if account is locked
	if user.LockedUntil != nil && user.LockedUntil.After(time.Now()) {
		return nil, newServiceError(ErrCodeLocked, "账户已被锁定，请稍后再试")
	}

	// Verify password
	if !utils.CheckPassword(req.Password, user.Password) {
		// Increment failure count
		newFailCount := user.LoginFailCount + 1
		updates := map[string]interface{}{
			"login_fail_count": newFailCount,
		}

		// Lock account if max failures reached
		if newFailCount >= s.cfg.Security.LoginMaxFailures {
			lockUntil := time.Now().Add(time.Duration(s.cfg.Security.AccountLockMinutes) * time.Minute)
			updates["locked_until"] = lockUntil
		}

		s.db.WithContext(ctx).Model(&user).Updates(updates)
		return nil, newServiceError(ErrCodeUnauthorized, "邮箱或密码错误")
	}

	// J3: reject non-active accounts (disabled/banned) even with valid credentials,
	// so an admin suspend/ban actually blocks login. Checked after password
	// verification to avoid leaking account state to unauthenticated probers.
	if user.Status != "" && user.Status != "active" {
		return nil, newServiceError(ErrCodeLocked, "账户已被禁用，请联系管理员")
	}

	// Successful login: reset fail count, update last_login_at
	now := time.Now()
	s.db.WithContext(ctx).Model(&user).Updates(map[string]interface{}{
		"login_fail_count": 0,
		"locked_until":     nil,
		"last_login_at":    now,
	})

	return s.issueTokens(ctx, &user)
}

// issueTokens generates an access+refresh pair for an authenticated user.
func (s *AuthService) issueTokens(ctx context.Context, user *User) (*TokenResponse, error) {
	role := s.getUserRole(ctx, user.ID)
	accessToken, err := utils.GenerateAccessToken(s.cfg.JWT.Secret, user.ID, role, s.cfg.JWT.AccessTokenTTL)
	if err != nil {
		return nil, newServiceError(ErrCodeInternal, "生成访问令牌失败")
	}
	refreshToken, err := utils.GenerateRefreshToken()
	if err != nil {
		return nil, newServiceError(ErrCodeInternal, "生成刷新令牌失败")
	}
	if err := s.store.SaveRefresh(ctx, refreshToken, RefreshTokenData{
		UserID:       user.ID,
		Role:         role,
		ExpiresAt:    time.Now().Add(s.cfg.JWT.RefreshTokenTTL),
		TokenVersion: user.TokenVersion,
	}, s.cfg.JWT.RefreshTokenTTL); err != nil {
		return nil, newServiceError(ErrCodeInternal, "存储刷新令牌失败")
	}
	return &TokenResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    int(s.cfg.JWT.AccessTokenTTL.Seconds()),
	}, nil
}

// BecomeCreator upgrades a member to a creator: it ensures the creator role and
// tenant, then issues fresh tokens (the current access token still carries the old
// role). Idempotent for users who already own a site.
func (s *AuthService) BecomeCreator(ctx context.Context, userID uint64) (*TokenResponse, error) {
	var user User
	if err := s.db.WithContext(ctx).First(&user, userID).Error; err != nil {
		return nil, newServiceError(ErrCodeUnauthorized, "用户不存在")
	}
	if user.Status != "" && user.Status != "active" {
		return nil, newServiceError(ErrCodeLocked, "账户已被禁用")
	}
	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return s.ensureCreatorBootstrapTx(tx, &user)
	}); err != nil {
		return nil, newServiceError(ErrCodeInternal, "开通创作者站点失败")
	}
	return s.issueTokens(ctx, &user)
}

// RefreshToken validates an existing refresh token and issues new tokens.
func (s *AuthService) RefreshToken(ctx context.Context, oldToken string) (*TokenResponse, error) {
	blacklisted, err := s.store.IsBlacklisted(ctx, oldToken)
	if err != nil {
		return nil, newServiceError(ErrCodeInternal, "校验刷新令牌失败")
	}
	data, exists, err := s.store.GetRefresh(ctx, oldToken)
	if err != nil {
		return nil, newServiceError(ErrCodeInternal, "校验刷新令牌失败")
	}

	if !exists || blacklisted {
		return nil, newServiceError(ErrCodeInvalidToken, "刷新令牌无效")
	}

	if data.ExpiresAt.Before(time.Now()) {
		// Clean up expired token
		_ = s.store.DeleteRefresh(ctx, oldToken)
		return nil, newServiceError(ErrCodeInvalidToken, "刷新令牌已过期")
	}

	// J4: reject tokens whose version is stale (password changed / sessions revoked),
	// and re-check account status so a ban/disable takes effect at refresh too.
	var u User
	if err := s.db.WithContext(ctx).Select("token_version", "status").
		First(&u, data.UserID).Error; err != nil {
		return nil, newServiceError(ErrCodeInvalidToken, "刷新令牌无效")
	}
	if u.TokenVersion != data.TokenVersion {
		_ = s.store.Blacklist(ctx, oldToken, s.cfg.JWT.RefreshTokenTTL)
		_ = s.store.DeleteRefresh(ctx, oldToken)
		return nil, newServiceError(ErrCodeInvalidToken, "刷新令牌已失效，请重新登录")
	}
	if u.Status != "" && u.Status != "active" {
		_ = s.store.DeleteRefresh(ctx, oldToken)
		return nil, newServiceError(ErrCodeLocked, "账户已被禁用")
	}

	// Generate new tokens
	accessToken, err := utils.GenerateAccessToken(
		s.cfg.JWT.Secret,
		data.UserID,
		data.Role,
		s.cfg.JWT.AccessTokenTTL,
	)
	if err != nil {
		return nil, newServiceError(ErrCodeInternal, "生成访问令牌失败")
	}

	newRefreshToken, err := utils.GenerateRefreshToken()
	if err != nil {
		return nil, newServiceError(ErrCodeInternal, "生成刷新令牌失败")
	}

	// Rotate: blacklist the old token (so it can't be reused) and store the new one.
	_ = s.store.Blacklist(ctx, oldToken, s.cfg.JWT.RefreshTokenTTL)
	_ = s.store.DeleteRefresh(ctx, oldToken)
	if err := s.store.SaveRefresh(ctx, newRefreshToken, RefreshTokenData{
		UserID:       data.UserID,
		Role:         data.Role,
		ExpiresAt:    time.Now().Add(s.cfg.JWT.RefreshTokenTTL),
		TokenVersion: u.TokenVersion,
	}, s.cfg.JWT.RefreshTokenTTL); err != nil {
		return nil, newServiceError(ErrCodeInternal, "存储刷新令牌失败")
	}

	return &TokenResponse{
		AccessToken:  accessToken,
		RefreshToken: newRefreshToken,
		ExpiresIn:    int(s.cfg.JWT.AccessTokenTTL.Seconds()),
	}, nil
}

// Logout invalidates the given refresh token.
func (s *AuthService) Logout(ctx context.Context, refreshToken string, _ string) error {
	_ = s.store.Blacklist(ctx, refreshToken, s.cfg.JWT.RefreshTokenTTL)
	return s.store.DeleteRefresh(ctx, refreshToken)
}

// getUserRole retrieves the highest-priority role name for a user.
// Role priority: admin > editor > member.
func (s *AuthService) getUserRole(ctx context.Context, userID uint64) string {
	var roles []Role
	err := s.db.WithContext(ctx).
		Joins("JOIN user_roles ON user_roles.role_id = roles.id").
		Where("user_roles.user_id = ?", userID).
		Find(&roles).Error
	if err != nil || len(roles) == 0 {
		return "member"
	}

	// Priority map
	priority := map[string]int{
		"member":      1,
		"creator":     2,
		"author":      2,
		"editor":      3,
		"admin":       4,
		"super_admin": 5,
	}

	best := roles[0].Name
	bestPri := priority[best]
	for _, r := range roles[1:] {
		if p, ok := priority[r.Name]; ok && p > bestPri {
			best = r.Name
			bestPri = p
		}
	}

	return best
}

func (s *AuthService) ensureCreatorBootstrapTx(tx *gorm.DB, user *User) error {
	if user == nil {
		return fmt.Errorf("user is nil")
	}

	creatorRoleID, err := s.ensureRoleTx(tx, "creator", "Creator", "创作者：可创建和管理自己的内容")
	if err != nil {
		return err
	}
	if err := s.ensureUserRoleTx(tx, user.ID, creatorRoleID); err != nil {
		return err
	}

	if tx.Migrator().HasColumn("users", "is_creator") {
		updates := map[string]interface{}{
			"is_creator": true,
		}
		if tx.Migrator().HasColumn("users", "creator_verified_at") {
			updates["creator_verified_at"] = time.Now()
		}
		if err := tx.Table("users").Where("id = ?", user.ID).Updates(updates).Error; err != nil {
			return err
		}
	}

	if !tx.Migrator().HasTable("tenants") {
		return nil
	}
	var existing int64
	if err := tx.Table("tenants").Where("creator_id = ? AND deleted_at IS NULL", user.ID).Count(&existing).Error; err != nil {
		return err
	}
	if existing > 0 {
		return nil
	}

	slug, err := s.nextAvailableTenantSlugTx(tx, user.Username, user.ID)
	if err != nil {
		return err
	}

	name := strings.TrimSpace(user.DisplayName)
	if name == "" {
		name = user.Username + " 的博客"
	}

	if tx.Migrator().HasColumn("tenants", "platform_subdomain") {
		return tx.Exec(`INSERT INTO tenants (uuid, creator_id, slug, platform_subdomain, name, plan, status, language, timezone, locale)
			VALUES (?, ?, ?, ?, ?, 'free', 'active', 'zh', 'Asia/Shanghai', 'zh-CN')`,
			uuid.NewString(), user.ID, slug, slug, name).Error
	}
	return tx.Exec(`INSERT INTO tenants (uuid, creator_id, slug, name, plan, status, language, timezone, locale)
		VALUES (?, ?, ?, ?, 'free', 'active', 'zh', 'Asia/Shanghai', 'zh-CN')`,
		uuid.NewString(), user.ID, slug, name).Error
}

func (s *AuthService) ensureRoleTx(tx *gorm.DB, name, displayName, description string) (uint, error) {
	var role Role
	err := tx.Where("name = ?", name).First(&role).Error
	switch {
	case err == nil:
		return role.ID, nil
	case err == gorm.ErrRecordNotFound:
		role = Role{
			Name:        name,
			DisplayName: displayName,
			Description: description,
		}
		if createErr := tx.Create(&role).Error; createErr != nil {
			return 0, createErr
		}
		return role.ID, nil
	default:
		return 0, err
	}
}

func (s *AuthService) ensureUserRoleTx(tx *gorm.DB, userID uint64, roleID uint) error {
	var count int64
	if err := tx.Model(&UserRole{}).Where("user_id = ? AND role_id = ?", userID, roleID).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	return tx.Create(&UserRole{
		UserID: userID,
		RoleID: roleID,
	}).Error
}

func (s *AuthService) nextAvailableTenantSlugTx(tx *gorm.DB, username string, userID uint64) (string, error) {
	base := sanitizeTenantSlug(username)
	if base == "" {
		base = fmt.Sprintf("u%d", userID)
	}
	candidates := []string{
		base,
		fmt.Sprintf("%s-%d", base, userID),
		fmt.Sprintf("u%d", userID),
	}
	for _, c := range candidates {
		ok, err := isTenantSlugAvailableTx(tx, c)
		if err != nil {
			return "", err
		}
		if ok {
			return c, nil
		}
	}

	for i := 1; i <= 99; i++ {
		candidate := fmt.Sprintf("%s-%d", base, i)
		ok, err := isTenantSlugAvailableTx(tx, candidate)
		if err != nil {
			return "", err
		}
		if ok {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("无法为用户 %d 生成可用 slug", userID)
}

func sanitizeTenantSlug(input string) string {
	s := strings.ToLower(strings.TrimSpace(input))
	if s == "" {
		return ""
	}

	var b strings.Builder
	lastDash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 64 {
		out = strings.Trim(out[:64], "-")
	}
	if out == "" {
		return ""
	}
	return out
}

func isTenantSlugAvailableTx(tx *gorm.DB, slug string) (bool, error) {
	if strings.TrimSpace(slug) == "" {
		return false, nil
	}
	var count int64
	if err := tx.Table("tenants").Where("slug = ?", slug).Count(&count).Error; err != nil {
		return false, err
	}
	return count == 0, nil
}
