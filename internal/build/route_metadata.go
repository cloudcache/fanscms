package build

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type routeMetadataDocument struct {
	WorkspaceRevisionID *uint64              `json:"workspace_revision_id,omitempty"`
	GeneratedAt         time.Time            `json:"generated_at"`
	Routes              []routeMetadataEntry `json:"routes"`
}

type routeMetadataEntry struct {
	RoutePath              string   `json:"route_path"`
	RouteKind              string   `json:"route_kind"`
	ReservedRoute          bool     `json:"reserved_route"`
	LogicalPath            string   `json:"logical_path,omitempty"`
	SourcePath             string   `json:"source_path,omitempty"`
	SourceLayer            string   `json:"source_layer,omitempty"`
	ContractSource         string   `json:"contract_source,omitempty"`
	TemplateOrigin         string   `json:"template_origin,omitempty"`
	TemplateHitPath        string   `json:"template_hit_path,omitempty"`
	TemplateCandidates     []string `json:"template_candidates,omitempty"`
	ResolvedLayout         string   `json:"resolved_layout,omitempty"`
	TemplateResolutionMode string   `json:"template_resolution_mode,omitempty"`
	TemplateMetricMatched  bool     `json:"template_metric_matched"`
	TemplateMetricKey      string   `json:"template_metric_key,omitempty"`
	TemplateConfidence     string   `json:"template_confidence,omitempty"`
	TemplateRenderCount    int      `json:"template_render_count,omitempty"`
	TemplateCachedCount    int      `json:"template_cached_count,omitempty"`
	TemplateCachePotential int      `json:"template_cache_potential,omitempty"`
	VariantMode            string   `json:"variant_mode,omitempty"`
	PublicPath             string   `json:"public_path,omitempty"`
	BlurPath               string   `json:"blur_path,omitempty"`
	FullPath               string   `json:"full_path,omitempty"`
	PublicExists           bool     `json:"public_exists"`
	BlurExists             bool     `json:"blur_exists"`
	FullExists             bool     `json:"full_exists"`
}

type templateHit struct {
	Origin     string
	HitPath    string
	Candidates []string
}

type templateOriginResolver struct {
	projectLayouts map[string]bool
	activeLayouts  map[string]bool
	runtimeLayouts map[string]bool
}

func newTemplateOriginResolver(materializedDir string) templateOriginResolver {
	return templateOriginResolver{
		projectLayouts: scanThemeLayouts(materializedDir),
		activeLayouts:  scanThemeLayouts(filepath.Join(materializedDir, "themes", "active")),
		runtimeLayouts: scanThemeLayouts(filepath.Join(materializedDir, "themes", "cms-runtime")),
	}
}

func (r templateOriginResolver) resolveHome(layout string) string {
	return r.resolve(homeLayoutCandidates(layout)...)
}

func (r templateOriginResolver) resolveContent(layout, section, contentType string) string {
	return r.resolve(contentLayoutCandidates(layout, section, contentType)...)
}

func (r templateOriginResolver) inspectHome(layout string) templateHit {
	return r.inspect(homeLayoutCandidates(layout)...)
}

func (r templateOriginResolver) inspectContent(layout, section, contentType string) templateHit {
	return r.inspect(contentLayoutCandidates(layout, section, contentType)...)
}

func (r templateOriginResolver) resolve(candidates ...string) string {
	if hasAnyLayout(r.projectLayouts, candidates...) {
		return "tenant_override"
	}
	if hasAnyLayout(r.activeLayouts, candidates...) {
		return "active_theme"
	}
	if hasAnyLayout(r.runtimeLayouts, candidates...) {
		return "cms_runtime"
	}
	return ""
}

func (r templateOriginResolver) inspect(candidates ...string) templateHit {
	hit := templateHit{Candidates: uniqueStrings(candidates)}
	for _, candidate := range hit.Candidates {
		switch {
		case r.projectLayouts[candidate]:
			hit.Origin = "tenant_override"
			hit.HitPath = candidate
			return hit
		case r.activeLayouts[candidate]:
			hit.Origin = "active_theme"
			hit.HitPath = candidate
			return hit
		case r.runtimeLayouts[candidate]:
			hit.Origin = "cms_runtime"
			hit.HitPath = candidate
			return hit
		}
	}
	return hit
}

func hasAnyLayout(layouts map[string]bool, candidates ...string) bool {
	for _, candidate := range candidates {
		candidate = filepath.ToSlash(strings.TrimSpace(candidate))
		if candidate == "" {
			continue
		}
		if layouts[candidate] {
			return true
		}
	}
	return false
}

func contentLayoutCandidates(layout, section, contentType string) []string {
	section = strings.Trim(strings.TrimSpace(section), "/")
	contentType = strings.Trim(strings.TrimSpace(contentType), "/")
	candidates := make([]string, 0, 12)
	if layout = strings.TrimSpace(layout); layout != "" {
		name := layout + ".html"
		if section != "" {
			candidates = append(candidates, filepath.ToSlash(filepath.Join(section, name)))
		}
		if contentType != "" && contentType != section {
			candidates = append(candidates, filepath.ToSlash(filepath.Join(contentType, name)))
		}
		candidates = append(candidates,
			filepath.ToSlash(filepath.Join("_default", name)),
			name,
		)
	}
	for _, name := range []string{
		"_default/single.html",
		"_default/page.html",
		"page/single.html",
		"post/single.html",
		"posts/single.html",
		"article/single.html",
		"articles/single.html",
	} {
		candidates = append(candidates, name)
	}
	if section != "" {
		candidates = append(candidates, filepath.ToSlash(filepath.Join(section, "single.html")))
	}
	if contentType != "" && contentType != section {
		candidates = append(candidates, filepath.ToSlash(filepath.Join(contentType, "single.html")))
	}
	return uniqueStrings(candidates)
}

func layoutCandidatesForKind(kind urlKind) []string {
	switch kind {
	case urlKindHome:
		return homeLayoutCandidates("")
	case urlKindSection:
		return []string{"_default/list.html", "_default/section.html"}
	case urlKindTaxonomy:
		return []string{"_default/taxonomy.html", "_default/list.html"}
	case urlKindTerm:
		return []string{"_default/term.html", "_default/list.html"}
	case urlKindSingle:
		return []string{"_default/single.html", "page/single.html", "post/single.html", "posts/single.html"}
	default:
		return nil
	}
}

func homeLayoutCandidates(layout string) []string {
	candidates := make([]string, 0, 8)
	if layout = strings.TrimSpace(layout); layout != "" {
		name := layout + ".html"
		candidates = append(candidates, name, filepath.ToSlash(filepath.Join("_default", name)))
	}
	candidates = append(candidates,
		"index.html",
		"home.html",
		"_default/home.html",
		"_default/list.html",
		"_default/baseof.html",
	)
	return uniqueStrings(candidates)
}

func uniqueStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, item := range in {
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}

func buildRouteMetadata(plan *BuildWorkspacePlan, routesDoc routesDocument, accessDoc accessRulesDocument, templateMetrics []TemplateMetric) routeMetadataDocument {
	resolver := newTemplateOriginResolver(plan.MaterializedDir)
	metricLookup := newTemplateMetricLookup(templateMetrics)
	rulesByID := make(map[string]accessRuleRecord, len(accessDoc.Rules))
	rulesByPath := make(map[string]accessRuleRecord, len(accessDoc.Rules))
	for _, rule := range accessDoc.Rules {
		rulesByID[rule.RuleID] = rule
		rulesByPath[rule.RoutePath] = rule
	}
	routes := make([]routeMetadataEntry, 0, len(routesDoc.Routes))
	for _, route := range routesDoc.Routes {
		hit := templateHit{}
		switch route.RouteKind {
		case "content":
			hit = resolver.inspectContent(route.Layout, route.SectionPath, "")
		case "system":
			hit = resolver.inspectHome(route.Layout)
		}
		templateOrigin := route.TemplateOrigin
		if templateOrigin == "" {
			templateOrigin = hit.Origin
		}
		metric := metricLookup.find(hit.HitPath, hit.Candidates)
		rule, ok := rulesByID[route.RouteID]
		if !ok {
			rule = rulesByPath[route.RoutePath]
		}
		sourceLayer := detectRouteSourceLayer(plan, route)
		resolutionMode, confidence := resolveTemplateExplanation(route, hit, metric)
		routes = append(routes, routeMetadataEntry{
			RoutePath:              route.RoutePath,
			RouteKind:              route.RouteKind,
			ReservedRoute:          route.ReservedRoute,
			LogicalPath:            route.LogicalPath,
			SourcePath:             route.SourcePath,
			SourceLayer:            sourceLayer,
			ContractSource:         detectContractSource(plan, route, sourceLayer),
			TemplateOrigin:         templateOrigin,
			TemplateHitPath:        hit.HitPath,
			TemplateCandidates:     hit.Candidates,
			ResolvedLayout:         hit.HitPath,
			TemplateResolutionMode: resolutionMode,
			TemplateMetricMatched:  metric.Matched,
			TemplateMetricKey:      metric.MatchedKey,
			TemplateConfidence:     confidence,
			TemplateRenderCount:    metric.Metric.TotalCount,
			TemplateCachedCount:    metric.Metric.CachedCount,
			TemplateCachePotential: metric.Metric.CachePotential,
			VariantMode:            variantModeForRouteMetadata(route, rule),
			PublicPath:             route.PublicPath,
			BlurPath:               route.BlurPath,
			FullPath:               route.FullPath,
			PublicExists:           artifactExists(plan.FinalOutputDir, route.PublicPath),
			BlurExists:             artifactExists(plan.FinalOutputDir, route.BlurPath),
			FullExists:             artifactExists(plan.FinalOutputDir, route.FullPath),
		})
	}
	return routeMetadataDocument{
		WorkspaceRevisionID: plan.WorkspaceRevisionID,
		GeneratedAt:         time.Now(),
		Routes:              routes,
	}
}

func detectRouteSourceLayer(plan *BuildWorkspacePlan, route routeEntry) string {
	switch route.RouteKind {
	case "system":
		return "generated"
	}
	if route.ReservedRoute {
		return "runtime"
	}
	rel := strings.TrimSpace(route.SourcePath)
	if rel == "" || plan == nil {
		return ""
	}
	rel = filepath.FromSlash(rel)
	for _, entry := range []struct {
		layer string
		root  string
	}{
		{layer: "overlay", root: plan.OverlaySourceDir},
		{layer: "base", root: plan.BaseSourceDir},
		{layer: "runtime", root: plan.RuntimeSourceDir},
	} {
		if strings.TrimSpace(entry.root) == "" {
			continue
		}
		info, err := os.Stat(filepath.Join(entry.root, rel))
		if err == nil && !info.IsDir() {
			return entry.layer
		}
	}
	return ""
}

func detectContractSource(plan *BuildWorkspacePlan, route routeEntry, sourceLayer string) string {
	switch route.RouteKind {
	case "system":
		return "generated_system_route"
	}
	if route.ReservedRoute {
		return "generated_reserved_route"
	}
	if sourceLayer != "" {
		return "workspace_content_scan"
	}
	if normalizeBuildInputMode(plan.BuildInputMode) == BuildInputModeLegacy {
		return "legacy_prefetch"
	}
	return ""
}

func variantModeForRouteMetadata(route routeEntry, rule accessRuleRecord) string {
	if route.ReservedRoute {
		return ""
	}
	if !route.Protected {
		return string(variantModePublicOnly)
	}
	if rule.PageAccess.Mode == "mixed_blocks" {
		return string(variantModeMixedBlocks)
	}
	return string(variantModeFullPageBlur)
}

type templateMetricLookup struct {
	metrics []TemplateMetric
}

type resolvedTemplateMetric struct {
	Metric     TemplateMetric
	Matched    bool
	MatchedKey string
}

func newTemplateMetricLookup(metrics []TemplateMetric) templateMetricLookup {
	return templateMetricLookup{metrics: metrics}
}

func (l templateMetricLookup) find(hitPath string, candidates []string) resolvedTemplateMetric {
	keys := make([]string, 0, len(candidates)+1)
	if strings.TrimSpace(hitPath) != "" {
		keys = append(keys, normalizeTemplateMetricPath(hitPath))
	}
	for _, candidate := range candidates {
		keys = append(keys, normalizeTemplateMetricPath(candidate))
	}
	for _, key := range uniqueStrings(keys) {
		for _, metric := range l.metrics {
			normalized := normalizeTemplateMetricPath(metric.Template)
			if normalized == key || strings.HasSuffix(normalized, "/"+key) {
				return resolvedTemplateMetric{
					Metric:     metric,
					Matched:    true,
					MatchedKey: key,
				}
			}
		}
	}
	return resolvedTemplateMetric{}
}

func normalizeTemplateMetricPath(path string) string {
	path = filepath.ToSlash(strings.TrimSpace(path))
	path = strings.TrimPrefix(path, "layouts/")
	return path
}

func resolveTemplateExplanation(route routeEntry, hit templateHit, metric resolvedTemplateMetric) (string, string) {
	if strings.TrimSpace(hit.HitPath) == "" {
		if metric.Matched {
			return "metric_only", "low"
		}
		return "unresolved", "low"
	}
	hitKey := normalizeTemplateMetricPath(hit.HitPath)
	if metric.Matched && metric.MatchedKey == hitKey {
		return "lookup_and_metric_exact", "high"
	}
	if metric.Matched {
		return "lookup_and_metric_candidate", "medium"
	}
	if route.ReservedRoute || route.RouteKind == "system" {
		return "lookup_only_runtime", "medium"
	}
	return "lookup_only", "medium"
}

func summarizeRouteMetadata(plan *BuildWorkspacePlan, hugoCfg HugoConfig, metadata routeMetadataDocument, gatedPagesTotal, gatedBlocksTotal int, routesTotal, reservedRoutesTotal int) buildSummaryDocument {
	moduleFeatures := detectWorkspaceModuleFeatures(plan.MaterializedDir)
	frontendFeatures := detectFrontendPipelineFeatures(plan.MaterializedDir)
	frontendEnv := frontendBuildEnvironment{
		frontendPipelineFeatures: frontendFeatures,
		NodeModulesBinDir:        filepath.Join(plan.MaterializedDir, "node_modules", ".bin"),
		NPMCacheDir:              filepath.Join(plan.MaterializedDir, ".frontend-cache", "npm"),
		InstallStrategy:          detectFrontendInstallStrategy(plan.MaterializedDir),
	}
	frontendEnv.Prepared = pathExists(frontendEnv.NPMCacheDir)
	frontendEnv.InstallRequired = frontendFeatures.RequiresNode && !pathExists(filepath.Join(plan.MaterializedDir, "node_modules"))
	frontendPathEnv := joinEnvPath(frontendEnv.NodeModulesBinDir, os.Getenv("PATH"))
	frontendEnv.NodeBinaryAvailable = binaryExistsInEnv("node", map[string]string{"PATH": frontendPathEnv})
	frontendEnv.NPMBinaryAvailable = binaryExistsInEnv("npm", map[string]string{"PATH": frontendPathEnv})
	frontendEnv.PostCSSBinaryAvailable = binaryExistsInEnv("postcss", map[string]string{"PATH": frontendPathEnv})
	frontendEnv.TailwindBinaryAvailable = binaryExistsInEnv("tailwindcss", map[string]string{"PATH": frontendPathEnv})
	summary := buildSummaryDocument{
		PagesTotal:                  countContentRoutes(metadata.Routes),
		RoutesTotal:                 routesTotal,
		ReservedRoutesTotal:         reservedRoutesTotal,
		GatedPagesTotal:             gatedPagesTotal,
		GatedBlocksTotal:            gatedBlocksTotal,
		RequiresHugoModules:         moduleFeatures.RequiresHugoModules,
		RequiresModuleMounts:        moduleFeatures.RequiresModuleMounts,
		RequiresCustomOutputs:       moduleFeatures.RequiresCustomOutput,
		ModuleEnvironmentPrepared:   pathExists(filepath.Join(plan.MaterializedDir, ".hugo-mod", "gopath", "pkg", "mod")),
		GoProxyConfigured:           strings.TrimSpace(hugoCfg.GoProxy) != "",
		NPMRegistryConfigured:       strings.TrimSpace(hugoCfg.NPMRegistry) != "",
		RequiresNode:                frontendFeatures.RequiresNode,
		RequiresPostCSS:             frontendFeatures.RequiresPostCSS,
		RequiresTailwind:            frontendFeatures.RequiresTailwind,
		FrontendInstallRequired:     frontendEnv.InstallRequired,
		FrontendInstallStrategy:     frontendEnv.InstallStrategy,
		FrontendEnvironmentPrepared: frontendEnv.Prepared,
		NodeBinaryAvailable:         frontendEnv.NodeBinaryAvailable,
		NPMBinaryAvailable:          frontendEnv.NPMBinaryAvailable,
		PostCSSBinaryAvailable:      frontendEnv.PostCSSBinaryAvailable,
		TailwindBinaryAvailable:     frontendEnv.TailwindBinaryAvailable,
		MaterializedHash:            hashDir(plan.MaterializedDir),
	}
	for _, route := range metadata.Routes {
		switch route.TemplateOrigin {
		case "tenant_override":
			summary.TenantOverrideTemplatesUsed++
		case "active_theme":
			summary.ActiveThemeTemplatesUsed++
		case "cms_runtime":
			summary.CMSRuntimeTemplatesUsed++
			if !route.ReservedRoute {
				summary.FallbackHits++
			}
		}
	}
	return summary
}

func countContentRoutes(routes []routeMetadataEntry) int {
	total := 0
	for _, route := range routes {
		if route.RouteKind == "content" {
			total++
		}
	}
	return total
}

func routeSectionFromRoutePath(routePath string) string {
	path := strings.Trim(strings.TrimSpace(routePath), "/")
	if path == "" {
		return ""
	}
	parts := strings.Split(path, "/")
	if len(parts) < 2 {
		return ""
	}
	return parts[0]
}

func artifactExists(rootDir, rel string) bool {
	rel = strings.TrimSpace(rel)
	if rel == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(rootDir, filepath.FromSlash(rel)))
	return err == nil && !info.IsDir()
}

func hashDir(root string) string {
	if strings.TrimSpace(root) == "" {
		return ""
	}
	hasher := sha256.New()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return walkErr
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		hasher.Write([]byte(filepath.ToSlash(rel)))
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		hasher.Write(body)
		return nil
	})
	if err != nil {
		return ""
	}
	return hex.EncodeToString(hasher.Sum(nil))
}
