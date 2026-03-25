package comment

import (
	"errors"
	"fmt"

	"cms/internal/config"
)

// CommentService provides business logic for comments.
type CommentService struct {
	repo *CommentRepository
	cfg  *config.CommentConfig
}

// NewCommentService creates a new CommentService.
func NewCommentService(repo *CommentRepository, cfg *config.CommentConfig) *CommentService {
	return &CommentService{repo: repo, cfg: cfg}
}

// GetContentIDBySlug resolves a content slug to its internal ID.
func (s *CommentService) GetContentIDBySlug(slug string) (uint64, error) {
	c, err := s.repo.FindContentBySlug(slug)
	if err != nil {
		return 0, errors.New("content not found")
	}
	return c.ID, nil
}

// ListPublicComments returns approved comments for a content slug.
func (s *CommentService) ListPublicComments(contentID uint64) ([]Comment, error) {
	comments, err := s.repo.ListByContentApproved(contentID)
	if err != nil {
		return nil, fmt.Errorf("failed to list comments: %w", err)
	}
	return comments, nil
}

// CreateComment creates a new comment.
// If moderation is required, the status is set to "pending"; otherwise "approved".
func (s *CommentService) CreateComment(contentID uint64, userID *uint64, req *CreateCommentRequest, ipAddress string) (*Comment, error) {
	status := "approved"
	if s.cfg.ModerationRequired {
		status = "pending"
	}

	var guestName, guestEmail, ip *string
	if req.GuestName != "" {
		guestName = &req.GuestName
	}
	if req.GuestEmail != "" {
		guestEmail = &req.GuestEmail
	}
	if ipAddress != "" {
		ip = &ipAddress
	}

	c := &Comment{
		ContentID:  contentID,
		UserID:     userID,
		GuestName:  guestName,
		GuestEmail: guestEmail,
		Body:       req.Body,
		Status:     status,
		IPAddress:  ip,
	}

	if err := s.repo.Create(c); err != nil {
		return nil, fmt.Errorf("failed to create comment: %w", err)
	}
	return c, nil
}

// ListAdminComments returns paginated comments with optional filters.
func (s *CommentService) ListAdminComments(params *CommentListParams) ([]Comment, int64, error) {
	if params.Page < 1 {
		params.Page = 1
	}
	if params.PerPage < 1 || params.PerPage > 100 {
		params.PerPage = 20
	}
	return s.repo.ListWithFilters(params)
}

// UpdateCommentStatus updates the moderation status of a comment.
func (s *CommentService) UpdateCommentStatus(id uint64, status string) error {
	if _, err := s.repo.FindByID(id); err != nil {
		return errors.New("comment not found")
	}
	return s.repo.UpdateStatus(id, status)
}

// DeleteComment deletes a comment.
func (s *CommentService) DeleteComment(id uint64) error {
	if _, err := s.repo.FindByID(id); err != nil {
		return errors.New("comment not found")
	}
	return s.repo.Delete(id)
}
