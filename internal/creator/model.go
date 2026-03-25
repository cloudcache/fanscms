package creator

import "time"

// CreatorApplication represents a user's application to become a creator.
type CreatorApplication struct {
	ID              uint64     `json:"id" gorm:"primaryKey;autoIncrement"`
	UserID          uint64     `json:"user_id"`
	Status          string     `json:"status" gorm:"type:enum('pending','approved','rejected');default:'pending'"`
	ApplicationText string    `json:"application_text"`
	PortfolioURLs   string    `json:"portfolio_urls" gorm:"type:json"`
	ReviewerID      *uint64   `json:"reviewer_id"`
	ReviewNote      string    `json:"review_note"`
	ReviewedAt      *time.Time `json:"reviewed_at"`
	CreatedAt       time.Time  `json:"created_at"`

	// Associations for display
	User     *User `json:"user,omitempty" gorm:"foreignKey:UserID"`
	Reviewer *User `json:"reviewer,omitempty" gorm:"foreignKey:ReviewerID"`
}

// CreatorInvitation represents an invitation code for creator promotion.
type CreatorInvitation struct {
	ID        uint64     `json:"id" gorm:"primaryKey;autoIncrement"`
	Code      string     `json:"code" gorm:"uniqueIndex;size:32"`
	CreatedBy uint64     `json:"created_by"`
	UsedBy    *uint64    `json:"used_by"`
	MaxUses   int        `json:"max_uses" gorm:"default:1"`
	UseCount  int        `json:"use_count" gorm:"default:0"`
	ExpiresAt *time.Time `json:"expires_at"`
	CreatedAt time.Time  `json:"created_at"`
}

// Follow represents a follow relationship between two users.
type Follow struct {
	FollowerID  uint64    `json:"follower_id" gorm:"primaryKey"`
	FollowingID uint64    `json:"following_id" gorm:"primaryKey"`
	CreatedAt   time.Time `json:"created_at"`
}

// UserStats holds aggregated statistics for a user.
type UserStats struct {
	UserID             uint64    `json:"user_id" gorm:"primaryKey"`
	FollowerCount      int       `json:"follower_count" gorm:"default:0"`
	FollowingCount     int       `json:"following_count" gorm:"default:0"`
	PostCount          int       `json:"post_count" gorm:"default:0"`
	TotalLikesReceived int       `json:"total_likes_received" gorm:"default:0"`
	TotalViews         int       `json:"total_views" gorm:"default:0"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// User is a lightweight user model for associations (avoids circular import with auth package).
type User struct {
	ID          uint64 `json:"id" gorm:"primaryKey"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	AvatarURL   string `json:"avatar_url"`
}

// TableName overrides for GORM.
func (User) TableName() string              { return "users" }
func (CreatorApplication) TableName() string { return "creator_applications" }
func (CreatorInvitation) TableName() string  { return "creator_invitations" }
func (Follow) TableName() string             { return "follows" }
func (UserStats) TableName() string          { return "user_stats" }
