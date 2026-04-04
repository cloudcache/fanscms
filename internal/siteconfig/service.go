package siteconfig

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"gorm.io/gorm"
)

// UpdateConfigRequest holds fields for updating a site configuration value.
type UpdateConfigRequest struct {
	ConfigValue string `json:"config_value" binding:"required"`
	Description string `json:"description"`
}

// Service error sentinels.
var (
	ErrConfigNotFound  = errors.New("config not found")
	ErrInvalidValue    = errors.New("invalid value for config type")
)

// Service provides site configuration operations.
type Service struct {
	db *gorm.DB
}

// NewService creates a new siteconfig Service.
func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

// List retrieves all site configuration entries.
func (s *Service) List(_ context.Context) ([]SiteConfig, error) {
	var configs []SiteConfig
	if err := s.db.Order("config_key ASC").Find(&configs).Error; err != nil {
		return nil, err
	}
	return configs, nil
}

// Update modifies an existing site configuration entry, validating the value type.
func (s *Service) Update(_ context.Context, key string, req *UpdateConfigRequest, operatorID uint64) (*SiteConfig, error) {
	var cfg SiteConfig
	if err := s.db.Where("config_key = ?", key).First(&cfg).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrConfigNotFound
		}
		return nil, err
	}

	// Validate value against the declared type
	if err := validateConfigValue(cfg.ValueType, req.ConfigValue); err != nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalidValue, err.Error())
	}

	cfg.ConfigValue = req.ConfigValue
	cfg.UpdatedBy = &operatorID

	if req.Description != "" {
		cfg.Description = &req.Description
	}

	if err := s.db.Save(&cfg).Error; err != nil {
		return nil, fmt.Errorf("failed to update config: %w", err)
	}
	return &cfg, nil
}

// GetBool retrieves a boolean config value by key. Returns the fallback if not found.
func (s *Service) GetBool(_ context.Context, key string, fallback bool) bool {
	var cfg SiteConfig
	if err := s.db.Where("config_key = ?", key).First(&cfg).Error; err != nil {
		return fallback
	}
	v, err := strconv.ParseBool(cfg.ConfigValue)
	if err != nil {
		return fallback
	}
	return v
}

// validateConfigValue checks that the raw string value conforms to the expected type.
func validateConfigValue(valueType, value string) error {
	switch valueType {
	case "int":
		if _, err := strconv.ParseInt(value, 10, 64); err != nil {
			return fmt.Errorf("expected integer value")
		}
	case "bool":
		if _, err := strconv.ParseBool(value); err != nil {
			return fmt.Errorf("expected boolean value (true/false)")
		}
	case "json":
		if !json.Valid([]byte(value)) {
			return fmt.Errorf("expected valid JSON")
		}
	case "string":
		// any string is valid
	default:
		// treat unknown types as string
	}
	return nil
}
