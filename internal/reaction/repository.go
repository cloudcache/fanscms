package reaction

import (
	"time"

	"cms/internal/content"
	"cms/pkg/contentpolicy"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ReactionRepository handles data access for reactions.
type ReactionRepository struct {
	db *gorm.DB
}

// NewReactionRepository creates a new ReactionRepository.
func NewReactionRepository(db *gorm.DB) *ReactionRepository {
	return &ReactionRepository{db: db}
}

// FindByContentAndUser retrieves a reaction by content ID and user ID.
func (r *ReactionRepository) FindByContentAndUser(contentID, userID uint64) (*Reaction, error) {
	var reaction Reaction
	if err := r.db.Where("content_id = ? AND user_id = ?", contentID, userID).
		First(&reaction).Error; err != nil {
		return nil, err
	}
	return &reaction, nil
}

// Create inserts a new reaction.
func (r *ReactionRepository) Create(reaction *Reaction) error {
	return r.db.Create(reaction).Error
}

// Update saves changes to a reaction.
func (r *ReactionRepository) Update(reaction *Reaction) error {
	return r.db.Save(reaction).Error
}

// Delete removes a reaction by ID.
func (r *ReactionRepository) Delete(id uint64) error {
	return r.db.Delete(&Reaction{}, id).Error
}

// UpsertCount upserts the reaction count for a content item.
func (r *ReactionRepository) UpsertCount(contentID uint64, likeDelta, dislikeDelta int64) error {
	return r.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "content_id"}},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"like_count":    gorm.Expr("like_count + ?", likeDelta),
			"dislike_count": gorm.Expr("dislike_count + ?", dislikeDelta),
			"updated_at":    gorm.Expr("NOW()"),
		}),
	}).Create(&ReactionCount{
		ContentID:    contentID,
		LikeCount:    maxZero(likeDelta),
		DislikeCount: maxZero(dislikeDelta),
	}).Error
}

// GetCount retrieves the reaction count for a content item.
func (r *ReactionRepository) GetCount(contentID uint64) (*ReactionCount, error) {
	var rc ReactionCount
	if err := r.db.Where("content_id = ?", contentID).First(&rc).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return &ReactionCount{ContentID: contentID}, nil
		}
		return nil, err
	}
	return &rc, nil
}

// FindContentBySlug retrieves a publicly-visible content item by slug.
func (r *ReactionRepository) FindContentBySlug(slug string) (*content.Content, error) {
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

// maxZero returns v if v > 0, otherwise 0.
func maxZero(v int64) int64 {
	if v > 0 {
		return v
	}
	return 0
}
