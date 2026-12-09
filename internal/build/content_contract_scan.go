package build

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"cms/internal/block"
	"cms/internal/render"
	"gopkg.in/yaml.v3"
)

type scannedContentContract struct {
	ContentID         uint64
	RoutePath         string
	Language          string
	Layout            string
	SectionPath       string
	LogicalPath       string
	SourcePath        string
	Protected         bool
	Mode              string
	RequiredTierLevel uint
	RequiredPlanIDs   []uint64
	SupportsPaidOnce  bool
	BlockRules        []blockAccessRule
}

func (f *BuildFramework) buildContentContractsFromWorkspace(req FrameworkBuildRequest, plan *BuildWorkspacePlan) ([]scannedContentContract, bool, error) {
	if plan == nil {
		return nil, false, nil
	}
	roots := []string{
		filepath.Join(strings.TrimSpace(plan.BaseSourceDir), "content"),
		filepath.Join(strings.TrimSpace(plan.OverlaySourceDir), "content"),
	}
	contractsByRel := make(map[string]scannedContentContract)
	foundAnyRoot := false

	for _, contentRoot := range roots {
		if strings.TrimSpace(contentRoot) == "" {
			continue
		}
		info, err := os.Stat(contentRoot)
		if err != nil || !info.IsDir() {
			continue
		}
		foundAnyRoot = true
		err = filepath.WalkDir(contentRoot, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			lowerBase := strings.ToLower(filepath.Base(path))
			// Branch bundles (_index.md) are section/taxonomy metadata, not pages.
			if lowerBase == "_index.md" || lowerBase == "_index.markdown" {
				return nil
			}
			// Accept both leaf bundles (foo/index.md) and single files (foo.md).
			// Only scanning index.md would skip page-level access rules for
			// standalone markdown pages, leaking paid content.
			if !strings.HasSuffix(lowerBase, ".md") && !strings.HasSuffix(lowerBase, ".markdown") {
				return nil
			}
			rel, err := filepath.Rel(contentRoot, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			meta, body := parseContentContractFrontMatter(string(raw))
			contractsByRel[rel] = f.buildScannedContentContract(req, rel, meta, body)
			return nil
		})
		if err != nil {
			return nil, false, err
		}
	}
	if !foundAnyRoot {
		return nil, false, nil
	}
	contracts := make([]scannedContentContract, 0, len(contractsByRel))
	for _, contract := range contractsByRel {
		contracts = append(contracts, contract)
	}
	sort.Slice(contracts, func(i, j int) bool {
		return contracts[i].RoutePath < contracts[j].RoutePath
	})
	return contracts, len(contracts) > 0, nil
}

func workspaceContractFallbackAllowed(plan *BuildWorkspacePlan) bool {
	return normalizeBuildInputMode(strings.TrimSpace(plan.BuildInputMode)) == BuildInputModeLegacy
}

func workspaceContractScanRequired(plan *BuildWorkspacePlan) bool {
	return normalizeBuildInputMode(strings.TrimSpace(plan.BuildInputMode)) == BuildInputModeOverlay
}

func workspaceContractScanFailure(plan *BuildWorkspacePlan, contentCount int) error {
	if !workspaceContractScanRequired(plan) || contentCount == 0 {
		return nil
	}
	return fmt.Errorf("workspace contract scan found no content files under source/base or source/overlay for %d exported content records", contentCount)
}

func workspaceHomeLayout(plan *BuildWorkspacePlan) string {
	if plan == nil {
		return ""
	}
	layout := ""
	for _, contentRoot := range []string{
		filepath.Join(strings.TrimSpace(plan.BaseSourceDir), "content"),
		filepath.Join(strings.TrimSpace(plan.OverlaySourceDir), "content"),
	} {
		if strings.TrimSpace(contentRoot) == "" {
			continue
		}
		for _, name := range []string{"_index.md", "index.md"} {
			raw, err := os.ReadFile(filepath.Join(contentRoot, name))
			if err != nil {
				continue
			}
			meta, _ := parseContentContractFrontMatter(string(raw))
			if value := strings.TrimSpace(toStringValue(meta["layout"])); value != "" {
				layout = value
			}
		}
	}
	return layout
}

func (f *BuildFramework) buildScannedContentContract(req FrameworkBuildRequest, relPath string, meta map[string]interface{}, body string) scannedContentContract {
	relPath = filepath.ToSlash(strings.TrimSpace(relPath))
	base := strings.ToLower(filepath.Base(relPath))
	dir := filepath.ToSlash(filepath.Dir(relPath))
	if dir == "." {
		dir = ""
	}
	// Leaf bundles map to their directory (foo/index.md → /foo/); standalone
	// files map to their extension-less path (foo.md → /foo/).
	logicalPath := dir
	if base != "index.md" && base != "index.markdown" {
		logicalPath = strings.TrimSuffix(relPath, filepath.Ext(relPath))
	}
	logicalPath = strings.Trim(logicalPath, "/")
	routePath := routePathFromRel(filepath.ToSlash(filepath.Join(logicalPath, "index.html")))
	sectionPath := ""
	if logicalPath != "" {
		parts := strings.Split(logicalPath, "/")
		if len(parts) > 1 {
			sectionPath = parts[0]
		}
	}

	accessPolicy := strings.TrimSpace(toStringValue(meta["access_policy"]))
	requiredTier := strings.TrimSpace(toStringValue(meta["required_tier"]))
	requiredPlanSlugs := parsePlanIDValues(meta["plan_ids"])
	layout := strings.TrimSpace(toStringValue(meta["layout"]))
	language := strings.TrimSpace(toStringValue(meta["language"]))
	if language == "" {
		language = defaultLanguage(req.TenantCfg)
	}
	contentID := uint64FromValue(meta["content_id"])

	analysis := analyzeMarkdownAccess(body, req.PreFetched, contentID)
	requiredTierLevel := resolveTierLevelFromSlug(req.PreFetched, requiredTier)
	requiredPlanIDs := resolveRequiredPlanIDsBySlugs(req.PreFetched, requiredPlanSlugs)
	if analysis.MaxBlockTierLevel > requiredTierLevel {
		requiredTierLevel = analysis.MaxBlockTierLevel
	}

	protected := accessPolicy != "" && accessPolicy != "public"
	if analysis.HasPaidBlocks {
		protected = true
	}
	mode := accessPolicy
	if mode == "" || mode == "public" {
		if analysis.HasPaidBlocks {
			mode = "mixed_blocks"
		} else {
			mode = "public"
		}
	}

	return scannedContentContract{
		ContentID:         contentID,
		RoutePath:         routePath,
		Language:          language,
		Layout:            layout,
		SectionPath:       sectionPath,
		LogicalPath:       logicalPath,
		SourcePath:        filepath.ToSlash(filepath.Join("content", relPath)),
		Protected:         protected,
		Mode:              mode,
		RequiredTierLevel: requiredTierLevel,
		RequiredPlanIDs:   requiredPlanIDs,
		SupportsPaidOnce:  analysis.HasPaidOnceBlocks || mode == "paid_once",
		BlockRules:        analysis.BlockRules,
	}
}

func analyzeMarkdownAccess(markdown string, pf *render.PreFetchedData, contentID uint64) contentAccessAnalysis {
	if strings.TrimSpace(markdown) == "" {
		return contentAccessAnalysis{}
	}
	parsed := block.ParseAccessTags(normalizeMarkdownAccessTags(markdown))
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
		requiredTierLevel := resolveTierLevelFromSlug(pf, sec.Access.Tier)
		if requiredTierLevel > analysis.MaxBlockTierLevel {
			analysis.MaxBlockTierLevel = requiredTierLevel
		}
		mode := blockAccessMode(tagType, requiredTierLevel)
		supportsPaidOnce := tagType == "paid_once"
		analysis.BlockRules = append(analysis.BlockRules, blockAccessRule{
			BlockID:           "content-" + strconv.FormatUint(contentID, 10) + "-block-" + strconv.Itoa(idx+1),
			Scope:             "block",
			Mode:              mode,
			RequiresLogin:     true,
			RequiredTierLevel: requiredTierLevel,
			RequiredPlanIDs:   resolveRequiredPlanIDs(pf, mode, requiredTierLevel),
			SupportsPaidOnce:  supportsPaidOnce,
			CTAPolicy:         ctaPolicyForAccess(mode, supportsPaidOnce),
			TeaserMode:        "blur",
		})
	}
	return analysis
}

var (
	cmsPaidStartTagRE = regexp.MustCompile(`(?i)<cms-paid-start\b([^>]*)>\s*</cms-paid-start>`)
	cmsPaidEndTagRE   = regexp.MustCompile(`(?i)<cms-paid-end\b([^>]*)>\s*</cms-paid-end>`)
	htmlAttrRE        = regexp.MustCompile(`(\w+)="([^"]*)"`)
)

func normalizeMarkdownAccessTags(markdown string) string {
	markdown = cmsPaidStartTagRE.ReplaceAllStringFunc(markdown, func(match string) string {
		attrs := parseHTMLAttrMap(match)
		tagType := strings.TrimSpace(attrs["type"])
		if tagType == "" {
			tagType = "paid"
		}
		parts := []string{tagType}
		if tier := strings.TrimSpace(attrs["tier"]); tier != "" {
			parts = append(parts, "tier="+tier)
		}
		if ttl := strings.TrimSpace(attrs["ttl"]); ttl != "" {
			parts = append(parts, "ttl="+ttl)
		}
		return "<!-- " + strings.Join(parts, " ") + " -->"
	})
	markdown = cmsPaidEndTagRE.ReplaceAllStringFunc(markdown, func(match string) string {
		attrs := parseHTMLAttrMap(match)
		tagType := strings.TrimSpace(attrs["type"])
		if tagType == "" {
			tagType = "paid"
		}
		return "<!-- /" + tagType + " -->"
	})
	return markdown
}

func parseHTMLAttrMap(tag string) map[string]string {
	out := map[string]string{}
	for _, m := range htmlAttrRE.FindAllStringSubmatch(tag, -1) {
		if len(m) == 3 {
			out[strings.ToLower(strings.TrimSpace(m[1]))] = strings.TrimSpace(m[2])
		}
	}
	return out
}

func parseContentContractFrontMatter(raw string) (map[string]interface{}, string) {
	raw = strings.TrimLeft(raw, "\r\n")
	meta := map[string]interface{}{}
	if !strings.HasPrefix(raw, "---") {
		return meta, raw
	}
	rest := strings.TrimPrefix(raw, "---")
	rest = strings.TrimLeft(rest, "\r\n")
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return meta, raw
	}
	front := rest[:end]
	body := strings.TrimLeft(rest[end+4:], "\r\n")
	_ = yaml.Unmarshal([]byte(front), &meta)
	return meta, body
}

func parsePlanIDValues(raw interface{}) []string {
	switch v := raw.(type) {
	case []string:
		out := make([]string, 0, len(v))
		for _, item := range v {
			item = strings.TrimSpace(item)
			if item != "" {
				out = append(out, item)
			}
		}
		return out
	case []interface{}:
		out := make([]string, 0, len(v))
		for _, item := range v {
			s := strings.TrimSpace(toStringValue(item))
			if s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return nil
		}
		return []string{s}
	default:
		return nil
	}
}

func toStringValue(v interface{}) string {
	switch t := v.(type) {
	case string:
		return t
	default:
		return ""
	}
}

func uint64FromValue(v interface{}) uint64 {
	switch t := v.(type) {
	case int:
		if t >= 0 {
			return uint64(t)
		}
	case int64:
		if t >= 0 {
			return uint64(t)
		}
	case uint64:
		return t
	case uint:
		return uint64(t)
	case float64:
		if t >= 0 {
			return uint64(t)
		}
	case string:
		n, err := strconv.ParseUint(strings.TrimSpace(t), 10, 64)
		if err == nil {
			return n
		}
	}
	return 0
}
