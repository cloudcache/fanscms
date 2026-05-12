package build

import (
	"fmt"
	"strings"

	"cms/internal/block"
	"cms/internal/render"
)

type contentAccessAnalysis struct {
	HasPaidBlocks     bool
	HasPaidOnceBlocks bool
	MaxBlockTierLevel uint
	BlockRules        []blockAccessRule
}

func (f *BuildFramework) analyzeContentAccess(req FrameworkBuildRequest, c render.ContentRecord) contentAccessAnalysis {
	markdown := resolveBlockContent(c, f.cfg.ContentBase)
	if strings.TrimSpace(markdown) == "" {
		return contentAccessAnalysis{}
	}

	parsed := block.ParseAccessTags(markdown)
	if parsed == nil || len(parsed.Sections) == 0 {
		return contentAccessAnalysis{}
	}

	analysis := contentAccessAnalysis{
		BlockRules: make([]blockAccessRule, 0),
	}
	for idx, sec := range parsed.Sections {
		tagType := strings.TrimSpace(sec.Access.Type)
		if tagType != "paid" && tagType != "paid_once" {
			continue
		}

		analysis.HasPaidBlocks = true
		if tagType == "paid_once" {
			analysis.HasPaidOnceBlocks = true
		}

		requiredTierLevel := resolveTierLevelFromSlug(req.PreFetched, sec.Access.Tier)
		if requiredTierLevel > analysis.MaxBlockTierLevel {
			analysis.MaxBlockTierLevel = requiredTierLevel
		}

		mode := blockAccessMode(tagType, requiredTierLevel)
		supportsPaidOnce := tagType == "paid_once"
		analysis.BlockRules = append(analysis.BlockRules, blockAccessRule{
			BlockID:           fmt.Sprintf("content-%d-block-%d", c.ID, idx+1),
			Scope:             "block",
			Mode:              mode,
			RequiresLogin:     true,
			RequiredTierLevel: requiredTierLevel,
			RequiredPlanIDs:   resolveRequiredPlanIDs(req.PreFetched, mode, requiredTierLevel),
			SupportsPaidOnce:  supportsPaidOnce,
			CTAPolicy:         ctaPolicyForAccess(mode, supportsPaidOnce),
			TeaserMode:        "blur",
		})
	}

	return analysis
}

func resolveTierLevelFromSlug(pf *render.PreFetchedData, slug string) uint {
	slug = strings.TrimSpace(slug)
	if slug == "" || pf == nil || pf.TierLevels == nil {
		return 0
	}
	return pf.TierLevels[slug]
}

func blockAccessMode(tagType string, requiredTierLevel uint) string {
	switch strings.TrimSpace(tagType) {
	case "paid_once":
		return "paid_once"
	case "paid":
		if requiredTierLevel > 0 {
			return "tier_required"
		}
		return "subscription_required"
	default:
		return "subscription_required"
	}
}

func resolveRequiredPlanIDs(pf *render.PreFetchedData, mode string, requiredTierLevel uint) []uint64 {
	if pf == nil || len(pf.VisitorPlans) == 0 {
		return []uint64{}
	}
	mode = strings.TrimSpace(mode)
	planIDs := make([]uint64, 0, len(pf.VisitorPlans))
	for _, plan := range pf.VisitorPlans {
		switch mode {
		case "subscription_required":
			planIDs = append(planIDs, plan.ID)
		case "tier_required":
			if requiredTierLevel == 0 || plan.TierLevel >= requiredTierLevel {
				planIDs = append(planIDs, plan.ID)
			}
		case "mixed_blocks":
			if requiredTierLevel == 0 {
				planIDs = append(planIDs, plan.ID)
			} else if plan.TierLevel >= requiredTierLevel {
				planIDs = append(planIDs, plan.ID)
			}
		}
	}
	return planIDs
}
