package importer

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
)

var errDryRunTaxonomyBackfill = errors.New("import taxonomy backfill dry-run rollback")

type TaxonomyBackfillOptions struct {
	TenantID        uint64
	ArtifactID      uint64
	DryRun          bool
	ReplaceExisting bool
}

type TaxonomyBackfillReport struct {
	TenantID        uint64
	ArtifactID      uint64
	Entries         int
	Matched         int
	Changed         int
	MetadataChanged int
	SkippedExisting int
	SkippedNoSlug   int
	SkippedMissing  int
	DryRun          bool
}

func (s *Service) BackfillTaxonomiesFromArtifact(ctx context.Context, opts TaxonomyBackfillOptions) (*TaxonomyBackfillReport, error) {
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("import taxonomy backfill: service database is nil")
	}
	if opts.TenantID == 0 {
		return nil, fmt.Errorf("import taxonomy backfill: tenant id is required")
	}
	if opts.ArtifactID == 0 {
		return nil, fmt.Errorf("import taxonomy backfill: artifact id is required")
	}

	var artifact ImportArtifact
	if err := s.db.WithContext(ctx).Where("id = ?", opts.ArtifactID).First(&artifact).Error; err != nil {
		return nil, fmt.Errorf("load import artifact %d: %w", opts.ArtifactID, err)
	}
	parsed, err := parseImportArtifact(artifact.DetectedType, artifact.StoragePath)
	if err != nil {
		return nil, err
	}

	report := &TaxonomyBackfillReport{
		TenantID:   opts.TenantID,
		ArtifactID: opts.ArtifactID,
		Entries:    len(parsed.Entries),
		DryRun:     opts.DryRun,
	}
	sectionNames := buildSectionNameLookup(parsed.SectionMetas, parsed.Menus, parsed.Navigation)

	err = s.db.WithContext(ctx).Transaction(func(db *gorm.DB) error {
		for _, entry := range parsed.Entries {
			slug := normalizeSlug(entry.Slug)
			if slug == "" {
				slug = normalizeSlug(utilsFallbackSlug(entry.Title, entry.SourcePath))
			}
			if slug == "" {
				report.SkippedNoSlug++
				continue
			}
			row, findErr := s.findContentBySlug(ctx, db, opts.TenantID, slug)
			if findErr != nil {
				return findErr
			}
			if row == nil || row.DeletedAt.Valid {
				report.SkippedMissing++
				continue
			}
			report.Matched++

			taxonomyChanged := false
			if !opts.ReplaceExisting {
				hasRelations, relErr := contentHasTaxonomyRelations(ctx, db, row.ID)
				if relErr != nil {
					return relErr
				}
				if hasRelations {
					report.SkippedExisting++
				} else {
					if err := s.syncEntryTaxonomies(ctx, db, opts.TenantID, row.ID, entry, sectionNames); err != nil {
						return err
					}
					taxonomyChanged = true
				}
			} else {
				if err := s.syncEntryTaxonomies(ctx, db, opts.TenantID, row.ID, entry, sectionNames); err != nil {
					return err
				}
				taxonomyChanged = true
			}
			metaChanged, metaErr := s.syncEntryMetaJSON(ctx, db, row.ID, entry)
			if metaErr != nil {
				return metaErr
			}
			if metaChanged {
				report.MetadataChanged++
			}
			if taxonomyChanged || metaChanged {
				report.Changed++
			}
		}
		if opts.DryRun {
			return errDryRunTaxonomyBackfill
		}
		return nil
	})
	if err == errDryRunTaxonomyBackfill {
		return report, nil
	}
	if err != nil {
		return nil, err
	}
	return report, nil
}

func contentHasTaxonomyRelations(ctx context.Context, db *gorm.DB, contentID uint64) (bool, error) {
	var count int64
	if err := db.WithContext(ctx).Table("content_categories").Where("content_id = ?", contentID).Count(&count).Error; err != nil {
		return false, err
	}
	if count > 0 {
		return true, nil
	}
	if err := db.WithContext(ctx).Table("content_tags").Where("content_id = ?", contentID).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}
