package user

import (
	"context"
	"errors"
	"fmt"
	"time"

	"cms/internal/auth"
	"cms/pkg/contentpolicy"
	"cms/pkg/utils"

	"gorm.io/gorm"
)

// UserDTO is the API response representation of a user.
type UserDTO struct {
	ID          string    `json:"id"` // UUID
	Username    string    `json:"username"`
	Email       string    `json:"email"`
	DisplayName string    `json:"display_name"`
	AvatarURL   string    `json:"avatar_url"`
	Status      string    `json:"status"`
	Roles       []string  `json:"roles"`
	CreatedAt   time.Time `json:"created_at"`
}

// ListParams holds query parameters for listing users.
type ListParams struct {
	Page    int    `form:"page,default=1"`
	PerPage int    `form:"per_page,default=20"`
	Status  string `form:"status"`
	Role    string `form:"role"`
	Keyword string `form:"keyword"`
}

// UpdateProfileRequest holds the fields for updating a user profile (self-service).
type UpdateProfileRequest struct {
	DisplayName string `json:"display_name"`
	AvatarURL   string `json:"avatar_url"`
}

// AdminUpdateUserRequest holds the fields an admin can modify on any user.
type AdminUpdateUserRequest struct {
	DisplayName *string `json:"display_name"`
	AvatarURL   *string `json:"avatar_url"`
	Email       *string `json:"email"`
	Username    *string `json:"username"`
}

// AdminResetPasswordRequest holds the new password for admin password reset.
type AdminResetPasswordRequest struct {
	Password string `json:"password" binding:"required,min=6"`
}

// ChangePasswordRequest holds the fields for a user to change their own password.
type ChangePasswordRequest struct {
	OldPassword string `json:"old_password" binding:"required"`
	NewPassword string `json:"new_password" binding:"required,min=6"`
}

// UserService contains business logic for user management.
type UserService struct {
	db   *gorm.DB
	repo *UserRepository
}

// NewUserService creates a new UserService.
func NewUserService(db *gorm.DB) *UserService {
	return &UserService{
		db:   db,
		repo: NewUserRepository(db),
	}
}

// ListUsers retrieves a paginated list of users with optional filters.
func (s *UserService) ListUsers(_ context.Context, params ListParams) ([]UserDTO, int64, error) {
	if params.Page < 1 {
		params.Page = 1
	}
	if params.PerPage < 1 || params.PerPage > 100 {
		params.PerPage = 20
	}

	users, total, err := s.repo.ListWithFilters(params.Page, params.PerPage, params.Status, params.Role, params.Keyword)
	if err != nil {
		return nil, 0, err
	}

	dtos := make([]UserDTO, 0, len(users))
	for _, u := range users {
		roles, _ := s.GetUserRoles(nil, u.ID)
		roleNames := make([]string, 0, len(roles))
		for _, r := range roles {
			roleNames = append(roleNames, r.Name)
		}
		dtos = append(dtos, UserDTO{
			ID:          u.UUID,
			Username:    u.Username,
			Email:       u.Email,
			DisplayName: u.DisplayName,
			AvatarURL:   u.AvatarURL,
			Status:      u.Status,
			Roles:       roleNames,
			CreatedAt:   u.CreatedAt,
		})
	}

	return dtos, total, nil
}

// GetUserByID retrieves a single user by internal numeric ID.
func (s *UserService) GetUserByID(_ context.Context, id uint64) (*UserDTO, error) {
	user, err := s.repo.FindByID(id)
	if err != nil {
		return nil, err
	}
	return s.toDTO(user)
}

// GetUserByUUID retrieves a single user by UUID.
func (s *UserService) GetUserByUUID(_ context.Context, uuid string) (*UserDTO, error) {
	user, err := s.repo.FindByUUID(uuid)
	if err != nil {
		return nil, err
	}
	return s.toDTO(user)
}

// UpdateStatus changes a user's account status.
func (s *UserService) UpdateStatus(_ context.Context, uuid string, status string) error {
	validStatuses := map[string]bool{"active": true, "disabled": true, "banned": true}
	if !validStatuses[status] {
		return errors.New("invalid status: must be active, disabled, or banned")
	}
	return s.repo.UpdateStatus(uuid, status)
}

// UpdateStatusByID changes a user's account status by internal numeric ID.
func (s *UserService) UpdateStatusByID(_ context.Context, id uint64, status string) error {
	validStatuses := map[string]bool{"active": true, "disabled": true, "banned": true}
	if !validStatuses[status] {
		return errors.New("invalid status: must be active, disabled, or banned")
	}
	return s.db.Model(&auth.User{}).Where("id = ?", id).Update("status", status).Error
}

// CloseAccount performs self-service account closure (report 12 §P1): the account
// is deactivated (login already rejects non-active) and all sessions are revoked
// (token_version bump). It is reversible by an admin within the retention window;
// the scheduler erases PII after the window.
func (s *UserService) CloseAccount(_ context.Context, id uint64) error {
	return s.db.Model(&auth.User{}).Where("id = ? AND status = 'active'", id).
		Updates(map[string]interface{}{
			"status":         "deactivated",
			"deactivated_at": time.Now(),
			"token_version":  gorm.Expr("token_version + 1"),
		}).Error
}

// UpdateRoles replaces all roles for a user identified by UUID.
func (s *UserService) UpdateRoles(_ context.Context, uuid string, roleIDs []uint) error {
	user, err := s.repo.FindByUUID(uuid)
	if err != nil {
		return err
	}
	return s.repo.UpdateRoles(user.ID, roleIDs)
}

// ResolveRoleNames converts role name strings to role IDs.
func (s *UserService) ResolveRoleNames(_ context.Context, names []string) ([]uint, error) {
	var roles []auth.Role
	if err := s.db.Where("name IN ?", names).Find(&roles).Error; err != nil {
		return nil, err
	}
	if len(roles) != len(names) {
		found := make(map[string]bool)
		for _, r := range roles {
			found[r.Name] = true
		}
		var missing []string
		for _, n := range names {
			if !found[n] {
				missing = append(missing, n)
			}
		}
		return nil, errors.New("unknown roles: " + fmt.Sprintf("%v", missing))
	}
	ids := make([]uint, len(roles))
	for i, r := range roles {
		ids[i] = r.ID
	}
	return ids, nil
}

// UpdateProfile updates the current user's display name and avatar.
func (s *UserService) UpdateProfile(_ context.Context, userID uint64, req UpdateProfileRequest) error {
	return s.repo.UpdateProfile(userID, req.DisplayName, req.AvatarURL)
}

// AdminUpdateUser updates user fields as an admin (by UUID).
func (s *UserService) AdminUpdateUser(_ context.Context, uuid string, req AdminUpdateUserRequest) error {
	user, err := s.repo.FindByUUID(uuid)
	if err != nil {
		return err
	}

	updates := make(map[string]interface{})
	if req.DisplayName != nil {
		updates["display_name"] = *req.DisplayName
	}
	if req.AvatarURL != nil {
		updates["avatar_url"] = *req.AvatarURL
	}
	if req.Email != nil {
		if *req.Email == "" {
			return errors.New("email cannot be empty")
		}
		// Check email uniqueness
		existing, _ := s.repo.FindByEmail(*req.Email)
		if existing != nil && existing.ID != user.ID {
			return errors.New("email already in use")
		}
		updates["email"] = *req.Email
	}
	if req.Username != nil {
		if *req.Username == "" {
			return errors.New("username cannot be empty")
		}
		// Check username uniqueness
		existing, _ := s.repo.FindByUsername(*req.Username)
		if existing != nil && existing.ID != user.ID {
			return errors.New("username already in use")
		}
		updates["username"] = *req.Username
	}

	if len(updates) == 0 {
		return nil
	}
	return s.repo.UpdateFields(user.ID, updates)
}

// AdminResetPassword resets a user's password (by UUID). Admin-only.
func (s *UserService) AdminResetPassword(_ context.Context, uuid string, newPassword string, bcryptCost int) error {
	user, err := s.repo.FindByUUID(uuid)
	if err != nil {
		return err
	}
	hashed, err := utils.HashPassword(newPassword, bcryptCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	return s.repo.UpdateFields(user.ID, map[string]interface{}{
		"password":         hashed,
		"login_fail_count": 0,
		"locked_until":     nil,
		// J4: revoke all existing refresh tokens for this user.
		"token_version": gorm.Expr("token_version + 1"),
	})
}

// ChangePassword allows a user to change their own password by verifying the old one.
func (s *UserService) ChangePassword(_ context.Context, userID uint64, oldPassword, newPassword string, bcryptCost int) error {
	user, err := s.repo.FindByID(userID)
	if err != nil {
		return err
	}
	if !utils.CheckPassword(oldPassword, user.Password) {
		return errors.New("incorrect current password")
	}
	hashed, err := utils.HashPassword(newPassword, bcryptCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	return s.repo.UpdateFields(user.ID, map[string]interface{}{
		"password": hashed,
		// J4: revoke all existing refresh tokens so old sessions can't be refreshed.
		"token_version": gorm.Expr("token_version + 1"),
	})
}

// GetUserRoles retrieves all roles assigned to a user.
func (s *UserService) GetUserRoles(_ context.Context, userID uint64) ([]auth.Role, error) {
	var roles []auth.Role
	err := s.db.Model(&auth.Role{}).
		Joins("JOIN user_roles ON user_roles.role_id = roles.id").
		Where("user_roles.user_id = ?", userID).
		Find(&roles).Error
	return roles, err
}

// GetHighestRole returns the name of the user's highest-privilege role.
func (s *UserService) GetHighestRole(_ context.Context, userID uint64) (string, error) {
	roles, err := s.GetUserRoles(nil, userID)
	if err != nil {
		return "", err
	}
	if len(roles) == 0 {
		return "guest", nil
	}

	weights := map[string]int{
		"guest":       0,
		"member":      1,
		"author":      2,
		"editor":      3,
		"admin":       4,
		"super_admin": 5,
	}

	highest := roles[0].Name
	for _, r := range roles[1:] {
		if weights[r.Name] > weights[highest] {
			highest = r.Name
		}
	}
	return highest, nil
}

// PublicProfileDTO is the public-facing representation of a user profile.
type PublicProfileDTO struct {
	ID             string    `json:"id"`
	Username       string    `json:"username"`
	DisplayName    string    `json:"display_name"`
	AvatarURL      string    `json:"avatar_url"`
	IsCreator      bool      `json:"is_creator"`
	FollowerCount  int       `json:"follower_count"`
	FollowingCount int       `json:"following_count"`
	PostCount      int       `json:"post_count"`
	CreatedAt      time.Time `json:"created_at"`
}

// GetPublicProfile returns a public profile for the given username.
func (s *UserService) GetPublicProfile(_ context.Context, username string) (*PublicProfileDTO, error) {
	user, err := s.repo.FindByUsername(username)
	if err != nil {
		return nil, err
	}

	// Query is_creator directly since auth.User doesn't have this field.
	var isCreator bool
	s.db.Table("users").Where("id = ?", user.ID).Pluck("is_creator", &isCreator)

	// Get stats from user_stats table.
	var stats struct {
		FollowerCount  int `gorm:"column:follower_count"`
		FollowingCount int `gorm:"column:following_count"`
		PostCount      int `gorm:"column:post_count"`
	}
	s.db.Table("user_stats").Where("user_id = ?", user.ID).Scan(&stats)

	return &PublicProfileDTO{
		ID:             user.UUID,
		Username:       user.Username,
		DisplayName:    user.DisplayName,
		AvatarURL:      user.AvatarURL,
		IsCreator:      isCreator,
		FollowerCount:  stats.FollowerCount,
		FollowingCount: stats.FollowingCount,
		PostCount:      stats.PostCount,
		CreatedAt:      user.CreatedAt,
	}, nil
}

// GetPublicContents returns published contents for the given username with pagination.
func (s *UserService) GetPublicContents(_ context.Context, username string, page, perPage int) ([]map[string]interface{}, int64, error) {
	user, err := s.repo.FindByUsername(username)
	if err != nil {
		return nil, 0, err
	}

	var contents []map[string]interface{}
	var total int64

	now := time.Now()
	query := s.db.Table("contents").
		Where("author_id = ?", user.ID).
		Where(contentpolicy.SQLPredicate(""), now, now)

	query.Count(&total)

	offset := (page - 1) * perPage
	query.Select("id, uuid, title, slug, `type`, excerpt, cover_image_url, visibility, language, status, published_at, created_at, updated_at").
		Order("published_at DESC").
		Offset(offset).Limit(perPage).
		Find(&contents)

	return contents, total, nil
}

// toDTO converts an auth.User to a UserDTO, including role names.
func (s *UserService) toDTO(user *auth.User) (*UserDTO, error) {
	roles, err := s.GetUserRoles(nil, user.ID)
	if err != nil {
		return nil, err
	}
	roleNames := make([]string, 0, len(roles))
	for _, r := range roles {
		roleNames = append(roleNames, r.Name)
	}
	return &UserDTO{
		ID:          user.UUID,
		Username:    user.Username,
		Email:       user.Email,
		DisplayName: user.DisplayName,
		AvatarURL:   user.AvatarURL,
		Status:      user.Status,
		Roles:       roleNames,
		CreatedAt:   user.CreatedAt,
	}, nil
}
