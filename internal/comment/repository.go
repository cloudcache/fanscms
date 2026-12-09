package comment

import (
	"context"
	"time"

	"cms/internal/content"
	"cms/pkg/contentpolicy"

	"gorm.io/gorm"
)

// CommentRepository handles data access for comments.
type CommentRepository struct {
	db *gorm.DB
}

// NewCommentRepository creates a new CommentRepository.
func NewCommentRepository(db *gorm.DB) *CommentRepository {
	return &CommentRepository{db: db}
}

// WithContext returns a copy whose queries run under ctx (for tenant-isolation scoping).
func (r *CommentRepository) WithContext(ctx context.Context) *CommentRepository {
	return &CommentRepository{db: r.db.WithContext(ctx)}
}

// FindByID retrieves a comment by ID.
func (r *CommentRepository) FindByID(id uint64) (*Comment, error) {
	var c Comment
	if err := r.db.First(&c, id).Error; err != nil {
		return nil, err
	}
	return &c, nil
}

// ListByContentApproved returns approved comments for a content item.
func (r *CommentRepository) ListByContentApproved(contentID uint64) ([]Comment, error) {
	var comments []Comment
	if err := r.db.Where("content_id = ? AND status = ?", contentID, "approved").
		Order("created_at ASC").
		Find(&comments).Error; err != nil {
		return nil, err
	}
	return comments, nil
}

// ListWithFilters returns paginated comments with optional filters.
func (r *CommentRepository) ListWithFilters(params *CommentListParams) ([]Comment, int64, error) {
	query := r.db.Model(&Comment{})

	if params.ContentID > 0 {
		query = query.Where("content_id = ?", params.ContentID)
	}
	if params.Status != "" {
		query = query.Where("status = ?", params.Status)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var comments []Comment
	offset := (params.Page - 1) * params.PerPage
	if err := query.Offset(offset).Limit(params.PerPage).
		Order("created_at DESC").
		Find(&comments).Error; err != nil {
		return nil, 0, err
	}

	return comments, total, nil
}

// Create inserts a new comment.
func (r *CommentRepository) Create(c *Comment) error {
	return r.db.Create(c).Error
}

// UpdateStatus updates the status of a comment.
func (r *CommentRepository) UpdateStatus(id uint64, status string) error {
	return r.db.Model(&Comment{}).Where("id = ?", id).Update("status", status).Error
}

// Delete removes a comment by ID.
func (r *CommentRepository) Delete(id uint64) error {
	return r.db.Delete(&Comment{}, id).Error
}

// FindContentBySlug retrieves a publicly-visible content item by slug. Hidden,
// draft, scheduled-future and expired content must not be resolvable through the
// public comment endpoints (it would leak the existence of unpublished drafts).
func (r *CommentRepository) FindContentBySlug(slug string) (*content.Content, error) {
	var c content.Content
	now := time.Now()
	if err := r.db.
		Where("slug = ?", slug).
		Where(contentpolicy.SQLPredicate(""), now, now).
		First(&c).Error; err != nil {
		return nil, err
	}
	return &c, nil
}
