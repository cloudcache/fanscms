package auth

import (
	"context"
	"fmt"
	"sync"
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
}

// AuthService provides authentication business logic.
type AuthService struct {
	db  *gorm.DB
	cfg *config.Config

	mu            sync.RWMutex
	refreshTokens map[string]RefreshTokenData // token string -> data
	blacklist     map[string]struct{}          // blacklisted token strings
}

// NewAuthService creates a new AuthService.
func NewAuthService(db *gorm.DB, cfg *config.Config) *AuthService {
	return &AuthService{
		db:            db,
		cfg:           cfg,
		refreshTokens: make(map[string]RefreshTokenData),
		blacklist:     make(map[string]struct{}),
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
		UUID:     uuid.NewString(),
		Username: req.Username,
		Email:    req.Email,
		Password: hashedPassword,
		Status:   "active",
	}

	// Create user and assign default role in a transaction
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(user).Error; err != nil {
			return err
		}

		// Find or create the default "member" role
		var role Role
		if err := tx.Where("name = ?", "member").First(&role).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				role = Role{
					Name:        "member",
					DisplayName: "Member",
					Description: "Default member role",
				}
				if err := tx.Create(&role).Error; err != nil {
					return err
				}
			} else {
				return err
			}
		}

		// Assign role to user
		userRole := UserRole{
			UserID: user.ID,
			RoleID: role.ID,
		}
		return tx.Create(&userRole).Error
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

	// Successful login: reset fail count, update last_login_at
	now := time.Now()
	s.db.WithContext(ctx).Model(&user).Updates(map[string]interface{}{
		"login_fail_count": 0,
		"locked_until":     nil,
		"last_login_at":    now,
	})

	// Get user's highest priority role
	role := s.getUserRole(ctx, user.ID)

	// Generate tokens
	accessToken, err := utils.GenerateAccessToken(
		s.cfg.JWT.Secret,
		user.ID,
		role,
		s.cfg.JWT.AccessTokenTTL,
	)
	if err != nil {
		return nil, newServiceError(ErrCodeInternal, "生成访问令牌失败")
	}

	refreshToken, err := utils.GenerateRefreshToken()
	if err != nil {
		return nil, newServiceError(ErrCodeInternal, "生成刷新令牌失败")
	}

	// Store refresh token
	s.mu.Lock()
	s.refreshTokens[refreshToken] = RefreshTokenData{
		UserID:    user.ID,
		Role:      role,
		ExpiresAt: time.Now().Add(s.cfg.JWT.RefreshTokenTTL),
	}
	s.mu.Unlock()

	return &TokenResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    int(s.cfg.JWT.AccessTokenTTL.Seconds()),
	}, nil
}

// RefreshToken validates an existing refresh token and issues new tokens.
func (s *AuthService) RefreshToken(ctx context.Context, oldToken string) (*TokenResponse, error) {
	s.mu.RLock()
	_, blacklisted := s.blacklist[oldToken]
	data, exists := s.refreshTokens[oldToken]
	s.mu.RUnlock()

	if !exists || blacklisted {
		return nil, newServiceError(ErrCodeInvalidToken, "刷新令牌无效")
	}

	if data.ExpiresAt.Before(time.Now()) {
		// Clean up expired token
		s.mu.Lock()
		delete(s.refreshTokens, oldToken)
		s.mu.Unlock()
		return nil, newServiceError(ErrCodeInvalidToken, "刷新令牌已过期")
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

	// Blacklist old token and store new one
	s.mu.Lock()
	s.blacklist[oldToken] = struct{}{}
	delete(s.refreshTokens, oldToken)
	s.refreshTokens[newRefreshToken] = RefreshTokenData{
		UserID:    data.UserID,
		Role:      data.Role,
		ExpiresAt: time.Now().Add(s.cfg.JWT.RefreshTokenTTL),
	}
	s.mu.Unlock()

	return &TokenResponse{
		AccessToken:  accessToken,
		RefreshToken: newRefreshToken,
		ExpiresIn:    int(s.cfg.JWT.AccessTokenTTL.Seconds()),
	}, nil
}

// Logout invalidates the given refresh token.
func (s *AuthService) Logout(_ context.Context, refreshToken string, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.blacklist[refreshToken] = struct{}{}
	delete(s.refreshTokens, refreshToken)
	return nil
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
