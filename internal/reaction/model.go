package reaction

import "time"

// Reaction represents a user's reaction (like/dislike) on a content item.
type Reaction struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	ContentID uint64    `json:"content_id"`
	UserID    uint64    `json:"user_id"`
	Type      string    `gorm:"type:varchar(10)" json:"type"` // like | dislike
	CreatedAt time.Time `json:"created_at"`
}

// ReactionCount stores aggregated reaction counts for a content item.
type ReactionCount struct {
	ContentID    uint64    `gorm:"primaryKey" json:"content_id"`
	LikeCount    int64     `gorm:"default:0" json:"like_count"`
	DislikeCount int64     `gorm:"default:0" json:"dislike_count"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// ToggleReactionRequest is the request body for toggling a reaction.
type ToggleReactionRequest struct {
	Type string `json:"type" binding:"required,oneof=like dislike"`
}
