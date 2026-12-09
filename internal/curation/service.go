package curation

import (
	"context"
	"errors"
)

// Service holds curation business logic.
type Service struct {
	repo *Repository
}

// NewService creates a new curation Service.
func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// WithContext binds the service to a request context for tenant isolation.
func (s *Service) WithContext(ctx context.Context) *Service {
	return &Service{repo: s.repo.WithContext(ctx)}
}

var (
	errBadKind  = errors.New("invalid curation kind")
	errBadScope = errors.New("invalid scope type")
	errScopeRef = errors.New("category/tag scope requires scope reference")
)

func validKind(k string) bool {
	return k == KindFeatured || k == KindRecommended || k == KindPinned
}

func validScope(s string) bool {
	return s == ScopeGlobal || s == ScopeCategory || s == ScopeTag
}

// validateItem checks an item and that the scope reference is present for the owner.
func validateItem(ownerType string, it CurationItem) error {
	if !validKind(it.Kind) {
		return errBadKind
	}
	if !validScope(it.ScopeType) {
		return errBadScope
	}
	if it.ScopeType != ScopeGlobal {
		if ownerType == OwnerPlatform {
			if it.ScopeKey == "" {
				return errScopeRef
			}
		} else if it.ScopeID == 0 {
			return errScopeRef
		}
	}
	return nil
}

// ResolveContentID maps a content UUID to its numeric id, optionally tenant-scoped.
func (s *Service) ResolveContentID(uuid string, tenantID uint64) (uint64, error) {
	return s.repo.ResolveContentID(uuid, tenantID)
}

// GetForContent returns curations for a content item.
func (s *Service) GetForContent(ownerType string, tenantID, contentID uint64) ([]ContentCuration, error) {
	return s.repo.ListByContent(ownerType, tenantID, contentID)
}

// SetForContent replaces the full curation set for a content item.
func (s *Service) SetForContent(ownerType string, tenantID, contentID, userID uint64, req *SetCurationsRequest) error {
	rows := make([]ContentCuration, 0, len(req.Items))
	for _, it := range req.Items {
		if err := validateItem(ownerType, it); err != nil {
			return err
		}
		row := ContentCuration{
			ContentID: contentID,
			OwnerType: ownerType,
			TenantID:  tenantID,
			Kind:      it.Kind,
			ScopeType: it.ScopeType,
			SortOrder: it.SortOrder,
			CreatedBy: userID,
		}
		if it.ScopeType != ScopeGlobal {
			row.ScopeID = it.ScopeID
			row.ScopeKey = it.ScopeKey
		}
		// Platform rows do not pin to a local scope_id.
		if ownerType == OwnerPlatform {
			row.ScopeID = 0
		}
		rows = append(rows, row)
	}
	return s.repo.ReplaceForContent(ownerType, tenantID, contentID, rows)
}

// ListScope lists a (kind, scope) bucket for the reorder panel.
func (s *Service) ListScope(ownerType string, tenantID uint64, kind, scopeType string, scopeID uint, scopeKey string) ([]ContentCuration, error) {
	if !validKind(kind) || !validScope(scopeType) {
		return nil, errBadScope
	}
	return s.repo.ListByScope(ownerType, tenantID, kind, scopeType, scopeID, scopeKey)
}

// Reorder applies a new ordering to a (kind, scope) bucket.
func (s *Service) Reorder(ownerType string, tenantID uint64, req *ReorderRequest) error {
	if !validKind(req.Kind) || !validScope(req.ScopeType) {
		return errBadScope
	}
	for i, cid := range req.OrderedContentID {
		order := (i + 1) * 10
		if err := s.repo.UpdateSortOrder(ownerType, tenantID, cid, req.Kind, req.ScopeType, req.ScopeID, req.ScopeKey, order); err != nil {
			return err
		}
	}
	return nil
}

// ListForTenantBuild exposes creator curations to the build pipeline.
func (s *Service) ListForTenantBuild(tenantID uint64) ([]ContentCuration, error) {
	return s.repo.ListForTenantBuild(tenantID)
}

// ListPlatformBuild exposes platform curations to the aggregate build.
func (s *Service) ListPlatformBuild() ([]ContentCuration, error) {
	return s.repo.ListPlatformBuild()
}
