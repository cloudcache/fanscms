package user

import (
	"cms/internal/auth"

	"gorm.io/gorm"
)

// UserRepository handles data access for user entities.
type UserRepository struct {
	db *gorm.DB
}

// NewUserRepository creates a new UserRepository.
func NewUserRepository(db *gorm.DB) *UserRepository {
	return &UserRepository{db: db}
}

// FindByID retrieves a user by internal numeric ID.
func (r *UserRepository) FindByID(id uint64) (*auth.User, error) {
	var user auth.User
	if err := r.db.First(&user, id).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

// FindByUUID retrieves a user by UUID.
func (r *UserRepository) FindByUUID(uuid string) (*auth.User, error) {
	var user auth.User
	if err := r.db.Where("uuid = ?", uuid).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

// FindByEmail retrieves a user by email address.
func (r *UserRepository) FindByEmail(email string) (*auth.User, error) {
	var user auth.User
	if err := r.db.Where("email = ?", email).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

// FindByUsername retrieves a user by username.
func (r *UserRepository) FindByUsername(username string) (*auth.User, error) {
	var user auth.User
	if err := r.db.Where("username = ?", username).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

// ListWithFilters retrieves a paginated list of users with optional filters.
func (r *UserRepository) ListWithFilters(page, perPage int, status, role, keyword string) ([]auth.User, int64, error) {
	query := r.db.Model(&auth.User{})

	if status != "" {
		query = query.Where("status = ?", status)
	}

	if role != "" {
		query = query.Where("id IN (?)",
			r.db.Model(&auth.UserRole{}).
				Select("user_id").
				Joins("JOIN roles ON roles.id = user_roles.role_id").
				Where("roles.name = ?", role),
		)
	}

	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("username LIKE ? OR email LIKE ?", like, like)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var users []auth.User
	offset := (page - 1) * perPage
	if err := query.Offset(offset).Limit(perPage).Order("created_at DESC").Find(&users).Error; err != nil {
		return nil, 0, err
	}

	return users, total, nil
}

// UpdateStatus updates a user's status by UUID.
func (r *UserRepository) UpdateStatus(uuid string, status string) error {
	return r.db.Model(&auth.User{}).Where("uuid = ?", uuid).Update("status", status).Error
}

// UpdateRoles replaces all roles for a user identified by internal ID.
func (r *UserRepository) UpdateRoles(userID uint64, roleIDs []uint) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Delete(&auth.UserRole{}).Error; err != nil {
			return err
		}
		for _, rid := range roleIDs {
			ur := auth.UserRole{UserID: userID, RoleID: rid}
			if err := tx.Create(&ur).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// UpdateProfile updates display_name and avatar_url for a user.
func (r *UserRepository) UpdateProfile(userID uint64, displayName, avatarURL string) error {
	return r.db.Model(&auth.User{}).Where("id = ?", userID).
		Updates(map[string]interface{}{
			"display_name": displayName,
			"avatar_url":   avatarURL,
		}).Error
}

// UpdateFields updates arbitrary fields for a user by internal ID.
func (r *UserRepository) UpdateFields(userID uint64, fields map[string]interface{}) error {
	return r.db.Model(&auth.User{}).Where("id = ?", userID).Updates(fields).Error
}

// CountByRole returns the count of users who have the given role name.
func (r *UserRepository) CountByRole(roleName string) (int64, error) {
	var count int64
	err := r.db.Model(&auth.User{}).
		Where("id IN (?)",
			r.db.Model(&auth.UserRole{}).
				Select("user_id").
				Joins("JOIN roles ON roles.id = user_roles.role_id").
				Where("roles.name = ?", roleName),
		).Count(&count).Error
	return count, err
}
