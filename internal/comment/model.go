package comment

import "time"

// Comment represents a user or guest comment on a content item.
type Comment struct {
	ID         uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID   uint64    `gorm:"index;default:0" json:"-"`
	ContentID  uint64    `json:"content_id"`
	UserID     *uint64   `json:"user_id,omitempty"`
	GuestName  *string   `gorm:"type:varchar(128)" json:"guest_name,omitempty"`
	GuestEmail *string   `gorm:"type:varchar(255)" json:"guest_email,omitempty"`
	Body       string    `gorm:"type:text" json:"body"`
	Status     string    `gorm:"type:varchar(20);default:pending" json:"status"`
	ParentID   *uint64   `json:"parent_id,omitempty"`
	IPAddress  *string   `gorm:"type:varchar(64)" json:"-"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// TenantScopedModel opts Comment into automatic tenant isolation (gormtenant plugin).
func (Comment) TenantScopedModel() {}

// CreateCommentRequest is the request body for creating a comment.
type CreateCommentRequest struct {
	Body       string `json:"body" binding:"required,min=1,max=2000"`
	GuestName  string `json:"guest_name"`
	GuestEmail string `json:"guest_email"`
}

// UpdateStatusRequest is the request body for updating comment status.
type UpdateStatusRequest struct {
	Status string `json:"status" binding:"required,oneof=approved rejected spam"`
}

// BatchUpdateStatusRequest is the request body for batch comment status updates.
type BatchUpdateStatusRequest struct {
	IDs    []uint64 `json:"ids" binding:"required,min=1,dive,required"`
	Status string   `json:"status" binding:"required,oneof=approved rejected spam"`
}

// BatchDeleteRequest is the request body for batch comment deletion.
type BatchDeleteRequest struct {
	IDs []uint64 `json:"ids" binding:"required,min=1,dive,required"`
}

// CommentListParams holds query parameters for listing admin comments.
type CommentListParams struct {
	Page      int    `form:"page,default=1"`
	PerPage   int    `form:"per_page,default=20"`
	ContentID uint64 `form:"content_id"`
	Status    string `form:"status"`
}
