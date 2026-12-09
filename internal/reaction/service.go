package reaction

import (
	"errors"
	"fmt"

	"gorm.io/gorm"
)

// ReactionService provides business logic for reactions.
type ReactionService struct {
	repo *ReactionRepository
	db   *gorm.DB
}

// NewReactionService creates a new ReactionService.
func NewReactionService(repo *ReactionRepository, db *gorm.DB) *ReactionService {
	return &ReactionService{repo: repo, db: db}
}

// GetContentIDBySlug resolves a content slug to its internal ID.
func (s *ReactionService) GetContentIDBySlug(slug string) (uint64, error) {
	c, err := s.repo.FindContentBySlug(slug)
	if err != nil {
		return 0, errors.New("content not found")
	}
	return c.ID, nil
}

// ToggleReaction handles idempotent reaction toggling.
// Same type as existing = cancel. Different type = switch.
func (s *ReactionService) ToggleReaction(contentID, userID uint64, reactionType string) (*Reaction, bool, error) {
	existing, err := s.repo.FindByContentAndUser(contentID, userID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, fmt.Errorf("failed to find reaction: %w", err)
	}

	// Case 1: Existing reaction with same type -> cancel
	if existing != nil && existing.Type == reactionType {
		if err := s.cancelReactionWithCount(existing); err != nil {
			return nil, false, err
		}
		return nil, true, nil // cancelled
	}

	// Case 2: Existing reaction with different type -> switch
	if existing != nil {
		oldType := existing.Type
		existing.Type = reactionType

		if err := s.db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Save(existing).Error; err != nil {
				return err
			}
			// Decrement old, increment new
			var likeDelta, dislikeDelta int64
			if oldType == "like" {
				likeDelta = -1
			} else {
				dislikeDelta = -1
			}
			if reactionType == "like" {
				likeDelta++
			} else {
				dislikeDelta++
			}
			return s.upsertCountInTx(tx, contentID, likeDelta, dislikeDelta)
		}); err != nil {
			return nil, false, fmt.Errorf("failed to switch reaction: %w", err)
		}
		return existing, false, nil
	}

	// Case 3: No existing reaction -> create
	newReaction := &Reaction{
		ContentID: contentID,
		UserID:    userID,
		Type:      reactionType,
	}

	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(newReaction).Error; err != nil {
			return err
		}
		var likeDelta, dislikeDelta int64
		if reactionType == "like" {
			likeDelta = 1
		} else {
			dislikeDelta = 1
		}
		return s.upsertCountInTx(tx, contentID, likeDelta, dislikeDelta)
	}); err != nil {
		return nil, false, fmt.Errorf("failed to create reaction: %w", err)
	}
	return newReaction, false, nil
}

// CancelReaction removes the user's reaction on a content item.
func (s *ReactionService) CancelReaction(contentID, userID uint64) error {
	existing, err := s.repo.FindByContentAndUser(contentID, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("no reaction to cancel")
		}
		return fmt.Errorf("failed to find reaction: %w", err)
	}
	return s.cancelReactionWithCount(existing)
}

// GetCounts returns the aggregated like/dislike counts for a content item.
func (s *ReactionService) GetCounts(contentID uint64) (*ReactionCount, error) {
	return s.repo.GetCount(contentID)
}

// GetMyReaction returns the user's current reaction on a content item.
func (s *ReactionService) GetMyReaction(contentID, userID uint64) (*Reaction, error) {
	r, err := s.repo.FindByContentAndUser(contentID, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get reaction: %w", err)
	}
	return r, nil
}

// cancelReactionWithCount deletes a reaction and decrements the count atomically.
func (s *ReactionService) cancelReactionWithCount(r *Reaction) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&Reaction{}, r.ID).Error; err != nil {
			return err
		}
		var likeDelta, dislikeDelta int64
		if r.Type == "like" {
			likeDelta = -1
		} else {
			dislikeDelta = -1
		}
		return s.upsertCountInTx(tx, r.ContentID, likeDelta, dislikeDelta)
	})
}

// upsertCountInTx upserts reaction counts within a transaction.
func (s *ReactionService) upsertCountInTx(tx *gorm.DB, contentID uint64, likeDelta, dislikeDelta int64) error {
	// First try to update existing record
	result := tx.Model(&ReactionCount{}).
		Where("content_id = ?", contentID).
		Updates(map[string]interface{}{
			"like_count":    gorm.Expr("GREATEST(like_count + ?, 0)", likeDelta),
			"dislike_count": gorm.Expr("GREATEST(dislike_count + ?, 0)", dislikeDelta),
			"updated_at":    gorm.Expr("NOW()"),
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		// No existing record, create one
		return tx.Create(&ReactionCount{
			ContentID:    contentID,
			LikeCount:    maxZeroLocal(likeDelta),
			DislikeCount: maxZeroLocal(dislikeDelta),
		}).Error
	}
	return nil
}

// maxZeroLocal returns v if v > 0, otherwise 0.
func maxZeroLocal(v int64) int64 {
	if v > 0 {
		return v
	}
	return 0
}
