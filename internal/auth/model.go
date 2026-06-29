package auth

import (
	"time"

	"gorm.io/gorm"
)

// User represents a CMS user account.
type User struct {
	ID              uint64         `gorm:"primaryKey;autoIncrement" json:"-"`
	UUID            string         `gorm:"type:varchar(36);uniqueIndex" json:"id"`
	Username        string         `gorm:"type:varchar(64);uniqueIndex" json:"username"`
	Email           string         `gorm:"type:varchar(255);uniqueIndex" json:"email"`
	Password        string         `gorm:"type:varchar(255)" json:"-"`
	DisplayName     string         `gorm:"type:varchar(128)" json:"display_name"`
	AvatarURL       string         `gorm:"type:varchar(512)" json:"avatar_url"`
	Status          string         `gorm:"type:varchar(20);default:active" json:"status"`
	EmailVerifiedAt *time.Time     `json:"email_verified_at,omitempty"`
	LastLoginAt     *time.Time     `json:"last_login_at,omitempty"`
	LoginFailCount  int            `gorm:"default:0" json:"-"`
	LockedUntil     *time.Time     `json:"-"`
	TokenVersion    uint           `gorm:"default:0" json:"-"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	DeletedAt       gorm.DeletedAt `gorm:"index" json:"-"`
}

// Role represents a user role in the system.
type Role struct {
	ID          uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Name        string    `gorm:"type:varchar(64);uniqueIndex" json:"name"`
	DisplayName string    `gorm:"type:varchar(128)" json:"display_name"`
	Description string    `gorm:"type:text" json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}

// UserRole is the join table between users and roles.
type UserRole struct {
	UserID uint64 `gorm:"primaryKey"`
	RoleID uint   `gorm:"primaryKey"`
}
