package audit

import (
	"context"

	"gorm.io/gorm"
)

// ListParams holds query parameters for listing audit logs.
type ListParams struct {
	Page         int    `form:"page,default=1"`
	PerPage      int    `form:"per_page,default=20"`
	Action       string `form:"action"`
	ResourceType string `form:"resource_type"`
}

// Service provides audit logging operations.
type Service struct {
	db *gorm.DB
}

// NewService creates a new audit Service.
func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

// Log records an audit event.
func (s *Service) Log(
	_ context.Context,
	operatorID *uint64,
	action string,
	resourceType string,
	resourceID string,
	oldValue *string,
	newValue *string,
	ip *string,
	ua *string,
) error {
	entry := &AuditLog{
		OperatorID:   operatorID,
		Action:       action,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		OldValue:     oldValue,
		NewValue:     newValue,
		IPAddress:    ip,
		UserAgent:    ua,
	}
	return s.db.Create(entry).Error
}

// List retrieves a paginated list of audit logs with optional filters.
func (s *Service) List(_ context.Context, params ListParams) ([]AuditLog, int64, error) {
	if params.Page < 1 {
		params.Page = 1
	}
	if params.PerPage < 1 || params.PerPage > 100 {
		params.PerPage = 20
	}

	query := s.db.Model(&AuditLog{})

	if params.Action != "" {
		query = query.Where("action = ?", params.Action)
	}
	if params.ResourceType != "" {
		query = query.Where("resource_type = ?", params.ResourceType)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var logs []AuditLog
	offset := (params.Page - 1) * params.PerPage
	if err := query.Offset(offset).Limit(params.PerPage).Order("created_at DESC").Find(&logs).Error; err != nil {
		return nil, 0, err
	}

	return logs, total, nil
}
