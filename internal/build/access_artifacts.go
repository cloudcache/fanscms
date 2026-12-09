package build

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cms/internal/render"
	"cms/pkg/contentpolicy"
	"cms/pkg/manifest"
)

type manifestV2Document struct {
	TenantID            uint64                 `json:"tenant_id"`
	WorkspaceRevisionID *uint64                `json:"workspace_revision_id,omitempty"`
	BuildID             string                 `json:"build_id"`
	ManifestVersion     int                    `json:"manifest_version"`
	ThemeChain          []string               `json:"theme_chain"`
	Entries             []manifestV2Entry      `json:"entries"`
	ReservedRoutes      []manifestV2RouteEntry `json:"reserved_routes"`
}

type manifestV2Entry struct {
	RoutePath         string `json:"route_path"`
	RouteKind         string `json:"route_kind"`
	ContentID         uint64 `json:"content_id,omitempty"`
	Language          string `json:"language,omitempty"`
	Layout            string `json:"layout,omitempty"`
	TemplateOrigin    string `json:"template_origin,omitempty"`
	VariantMode       string `json:"variant_mode,omitempty"`
	PublicPath        string `json:"public_path,omitempty"`
	BlurPath          string `json:"blur_path,omitempty"`
	FullPath          string `json:"full_path,omitempty"`
	Visibility        string `json:"visibility,omitempty"`
	RequiresLogin     bool   `json:"requires_login,omitempty"`
	RequiredTierLevel uint   `json:"required_tier_level,omitempty"`
	SupportsPaidOnce  bool   `json:"supports_paid_once,omitempty"`
	TeaserAvailable   bool   `json:"teaser_available,omitempty"`
	GateTemplate      string `json:"gate_template,omitempty"`
	ReservedRoute     bool   `json:"reserved_route"`
	RuleID            string `json:"rule_id,omitempty"`
	RuleHash          string `json:"rule_hash,omitempty"`
}

type manifestV2RouteEntry struct {
	RoutePath      string `json:"route_path"`
	RouteKind      string `json:"route_kind"`
	TemplateOrigin string `json:"template_origin,omitempty"`
	ReservedRoute  bool   `json:"reserved_route"`
}

type routesDocument struct {
	WorkspaceRevisionID *uint64      `json:"workspace_revision_id,omitempty"`
	GeneratedAt         time.Time    `json:"generated_at"`
	Routes              []routeEntry `json:"routes"`
}

type routeEntry struct {
	RouteID        string   `json:"route_id"`
	RoutePath      string   `json:"route_path"`
	CanonicalPath  string   `json:"canonical_path"`
	Language       string   `json:"language,omitempty"`
	RouteKind      string   `json:"route_kind"`
	SourceKind     string   `json:"source_kind"`
	ContentID      uint64   `json:"content_id,omitempty"`
	LogicalPath    string   `json:"logical_path,omitempty"`
	SourcePath     string   `json:"source_path,omitempty"`
	Layout         string   `json:"layout,omitempty"`
	SectionPath    string   `json:"section_path,omitempty"`
	ReservedRoute  bool     `json:"reserved_route"`
	RedirectFrom   []string `json:"redirect_from"`
	Public         bool     `json:"public"`
	Protected      bool     `json:"protected"`
	PublicPath     string   `json:"public_path,omitempty"`
	BlurPath       string   `json:"blur_path,omitempty"`
	FullPath       string   `json:"full_path,omitempty"`
	TemplateOrigin string   `json:"template_origin,omitempty"`
}

type accessRulesDocument struct {
	WorkspaceRevisionID *uint64            `json:"workspace_revision_id,omitempty"`
	Rules               []accessRuleRecord `json:"rules"`
}

type templateHitsDocument struct {
	WorkspaceRevisionID *uint64          `json:"workspace_revision_id,omitempty"`
	GeneratedAt         time.Time        `json:"generated_at"`
	Templates           []TemplateMetric `json:"templates"`
}

type accessRuleRecord struct {
	RuleID     string            `json:"rule_id"`
	RoutePath  string            `json:"route_path"`
	ContentID  uint64            `json:"content_id,omitempty"`
	PageAccess pageAccessRule    `json:"page_access"`
	Blocks     []blockAccessRule `json:"blocks"`
}

type pageAccessRule struct {
	Scope             string   `json:"scope"`
	Mode              string   `json:"mode"`
	RequiresLogin     bool     `json:"requires_login"`
	RequiredTierLevel uint     `json:"required_tier_level"`
	RequiredPlanIDs   []uint64 `json:"required_plan_ids"`
	SupportsPaidOnce  bool     `json:"supports_paid_once"`
	CTAPolicy         string   `json:"cta_policy"`
}

type blockAccessRule struct {
	BlockID           string   `json:"block_id"`
	Scope             string   `json:"scope"`
	Mode              string   `json:"mode"`
	RequiresLogin     bool     `json:"requires_login"`
	RequiredTierLevel uint     `json:"required_tier_level"`
	RequiredPlanIDs   []uint64 `json:"required_plan_ids"`
	SupportsPaidOnce  bool     `json:"supports_paid_once"`
	CTAPolicy         string   `json:"cta_policy"`
	TeaserMode        string   `json:"teaser_mode"`
}

type buildSummaryDocument struct {
	PagesTotal                  int    `json:"pages_total"`
	RoutesTotal                 int    `json:"routes_total"`
	ReservedRoutesTotal         int    `json:"reserved_routes_total"`
	GatedPagesTotal             int    `json:"gated_pages_total"`
	GatedBlocksTotal            int    `json:"gated_blocks_total"`
	RequiresHugoModules         bool   `json:"requires_hugo_modules"`
	RequiresModuleMounts        bool   `json:"requires_module_mounts"`
	RequiresCustomOutputs       bool   `json:"requires_custom_outputs"`
	ModuleEnvironmentPrepared   bool   `json:"module_environment_prepared"`
	GoProxyConfigured           bool   `json:"go_proxy_configured"`
	NPMRegistryConfigured       bool   `json:"npm_registry_configured"`
	RequiresNode                bool   `json:"requires_node"`
	RequiresPostCSS             bool   `json:"requires_postcss"`
	RequiresTailwind            bool   `json:"requires_tailwind"`
	FrontendInstallRequired     bool   `json:"frontend_install_required"`
	FrontendInstallStrategy     string `json:"frontend_install_strategy,omitempty"`
	FrontendEnvironmentPrepared bool   `json:"frontend_environment_prepared"`
	NodeBinaryAvailable         bool   `json:"node_binary_available"`
	NPMBinaryAvailable          bool   `json:"npm_binary_available"`
	PostCSSBinaryAvailable      bool   `json:"postcss_binary_available"`
	TailwindBinaryAvailable     bool   `json:"tailwind_binary_available"`
	ActiveThemeTemplatesUsed    int    `json:"active_theme_templates_used"`
	CMSRuntimeTemplatesUsed     int    `json:"cms_runtime_templates_used"`
	TenantOverrideTemplatesUsed int    `json:"tenant_override_templates_used"`
	FallbackHits                int    `json:"fallback_hits"`
	ConfigConflicts             int    `json:"config_conflicts"`
	MaterializedHash            string `json:"materialized_hash,omitempty"`
}

func (f *BuildFramework) writeAccessArtifacts(req FrameworkBuildRequest, plan *BuildWorkspacePlan, routesDoc routesDocument, accessDoc accessRulesDocument, themeName, buildID string, templateHits []TemplateMetric) error {
	resolver := newTemplateOriginResolver(plan.MaterializedDir)
	routes := make([]routeEntry, 0, len(routesDoc.Routes)+1)

	for _, route := range routesDoc.Routes {
		if route.ReservedRoute {
			routes = append(routes, route)
			continue
		}
		templateOrigin := route.TemplateOrigin
		switch route.RouteKind {
		case "content":
			templateOrigin = resolver.resolveContent(route.Layout, route.SectionPath, "")
		case "system":
			templateOrigin = resolver.resolveHome(route.Layout)
		}
		if templateOrigin == "" {
			templateOrigin = inferTemplateOrigin(themeName)
		}

		enrichedRoute := route
		enrichedRoute.TemplateOrigin = templateOrigin
		routes = append(routes, enrichedRoute)
	}
	routes = hydrateRoutesFromBuiltArtifacts(plan.FinalOutputDir, routes)
	// Drop content routes whose page artifact was never produced (e.g. Hugo
	// quarantined a malformed article). Otherwise routes.json/manifest/access-rules
	// advertise a URL that 404s on the live site.
	routes = pruneMissingContentRoutes(plan.FinalOutputDir, routes)
	if len(accessDoc.Rules) > 0 {
		liveRoutes := make(map[string]bool, len(routes))
		for _, route := range routes {
			liveRoutes[route.RoutePath] = true
		}
		filtered := make([]accessRuleRecord, 0, len(accessDoc.Rules))
		for _, rule := range accessDoc.Rules {
			if rule.RoutePath == "" || liveRoutes[rule.RoutePath] {
				filtered = append(filtered, rule)
			}
		}
		accessDoc.Rules = filtered
	}
	routeDoc := routesDocument{
		WorkspaceRevisionID: plan.WorkspaceRevisionID,
		GeneratedAt:         time.Now(),
		Routes:              routes,
	}
	accessDoc.WorkspaceRevisionID = plan.WorkspaceRevisionID
	templateHitsDoc := templateHitsDocument{
		WorkspaceRevisionID: plan.WorkspaceRevisionID,
		GeneratedAt:         time.Now(),
		Templates:           templateHits,
	}
	if err := writeWorkspaceContractArtifactSet(plan.FinalOutputDir, routeDoc, accessDoc, templateHitsDoc); err != nil {
		return err
	}
	loadedRouteDoc, loadedAccessDoc, err := loadWorkspaceContractArtifacts(plan.FinalOutputDir)
	if err != nil {
		return err
	}
	loadedTemplateHitsDoc, err := loadWorkspaceTemplateHitsArtifact(plan.FinalOutputDir)
	if err != nil {
		return err
	}
	legacyManifest := buildLegacyManifestFromContracts(req, loadedRouteDoc, loadedAccessDoc, themeName, buildID)
	manifestV2 := buildManifestV2FromContracts(req, plan, loadedRouteDoc, loadedAccessDoc, themeName, buildID)
	metadataDoc := buildRouteMetadata(plan, loadedRouteDoc, loadedAccessDoc, loadedTemplateHitsDoc.Templates)
	summaryDoc := summarizeRouteMetadata(
		plan,
		f.cfg.HugoCfg,
		metadataDoc,
		countProtectedRoutes(loadedRouteDoc.Routes),
		countGatedBlocks(loadedAccessDoc.Rules),
		len(loadedRouteDoc.Routes),
		countReservedRoutes(loadedRouteDoc.Routes),
	)
	if err := writeWorkspaceDerivedArtifactSet(plan.FinalOutputDir, metadataDoc, summaryDoc); err != nil {
		return err
	}
	if err := writeLegacyManifestArtifact(plan.FinalOutputDir, legacyManifest); err != nil {
		return err
	}
	if err := writeWorkspaceManifestArtifact(plan.FinalOutputDir, manifestV2); err != nil {
		return err
	}
	if plan.ManifestDir != "" && plan.ManifestDir != plan.FinalOutputDir {
		if err := writeWorkspaceContractArtifactSet(plan.ManifestDir, routeDoc, accessDoc, templateHitsDoc); err != nil {
			return err
		}
		if err := writeWorkspaceDerivedArtifactSet(plan.ManifestDir, metadataDoc, summaryDoc); err != nil {
			return err
		}
		if err := writeLegacyManifestArtifact(plan.ManifestDir, legacyManifest); err != nil {
			return err
		}
		if err := writeWorkspaceManifestArtifact(plan.ManifestDir, manifestV2); err != nil {
			return err
		}
	}
	return nil
}

type reservedRoute struct {
	Path string
}

var defaultReservedRoutes = []reservedRoute{
	{Path: "/_cms/login"},
	{Path: "/_cms/register"},
	{Path: "/_cms/logout"},
	{Path: "/_cms/subscribe"},
	{Path: "/_cms/recharge"},
	{Path: "/_cms/purchase"},
	{Path: "/_cms/account"},
	{Path: "/_cms/account/subscriptions"},
	{Path: "/_cms/account/purchases"},
}

func writeWorkspaceContractArtifactSet(dir string, routes routesDocument, access accessRulesDocument, templateHits templateHitsDocument) error {
	if err := writeArtifactJSON(filepath.Join(dir, "routes.json"), routes); err != nil {
		return err
	}
	if err := writeArtifactJSON(filepath.Join(dir, "access-rules.json"), access); err != nil {
		return err
	}
	if err := writeArtifactJSON(filepath.Join(dir, "template-hits.json"), templateHits); err != nil {
		return err
	}
	return nil
}

func writeWorkspaceManifestArtifact(dir string, manifestV2 manifestV2Document) error {
	return writeArtifactJSON(filepath.Join(dir, "manifest.v2.json"), manifestV2)
}

func writeLegacyManifestArtifact(dir string, doc manifest.Manifest) error {
	data, err := json.MarshalIndent(&doc, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "manifest.json"), data, 0o644)
}

func writeWorkspaceDerivedArtifactSet(dir string, metadata routeMetadataDocument, summary buildSummaryDocument) error {
	if err := writeArtifactJSON(filepath.Join(dir, "route-metadata.json"), metadata); err != nil {
		return err
	}
	return writeArtifactJSON(filepath.Join(dir, "build-summary.json"), summary)
}

func loadWorkspaceContractArtifacts(dir string) (routesDocument, accessRulesDocument, error) {
	var routesDoc routesDocument
	var accessDoc accessRulesDocument
	if err := readArtifactJSON(filepath.Join(dir, "routes.json"), &routesDoc); err != nil {
		return routesDocument{}, accessRulesDocument{}, err
	}
	if err := readArtifactJSON(filepath.Join(dir, "access-rules.json"), &accessDoc); err != nil {
		return routesDocument{}, accessRulesDocument{}, err
	}
	return routesDoc, accessDoc, nil
}

func loadWorkspaceTemplateHitsArtifact(dir string) (templateHitsDocument, error) {
	var doc templateHitsDocument
	if err := readArtifactJSON(filepath.Join(dir, "template-hits.json"), &doc); err != nil {
		return templateHitsDocument{}, err
	}
	return doc, nil
}

func buildManifestV2FromContracts(req FrameworkBuildRequest, plan *BuildWorkspacePlan, routesDoc routesDocument, accessDoc accessRulesDocument, themeName, buildID string) manifestV2Document {
	themeChain := []string{"cms-runtime"}
	if strings.TrimSpace(themeName) != "" {
		themeChain = []string{"active", "cms-runtime"}
	}
	rulesByID := make(map[string]accessRuleRecord, len(accessDoc.Rules))
	rulesByPath := make(map[string]accessRuleRecord, len(accessDoc.Rules))
	for _, rule := range accessDoc.Rules {
		rulesByID[rule.RuleID] = rule
		rulesByPath[rule.RoutePath] = rule
	}
	entries := make([]manifestV2Entry, 0, len(routesDoc.Routes))
	reservedRoutes := make([]manifestV2RouteEntry, 0, len(routesDoc.Routes))
	for _, route := range routesDoc.Routes {
		rule, ok := rulesByID[route.RouteID]
		if !ok {
			rule = rulesByPath[route.RoutePath]
		}
		mode := rule.PageAccess.Mode
		requiresLogin := rule.PageAccess.RequiresLogin
		requiredTierLevel := rule.PageAccess.RequiredTierLevel
		supportsPaidOnce := rule.PageAccess.SupportsPaidOnce
		ruleHash := routeRuleHash(route.RouteID, route.RoutePath, mode, requiresLogin, requiredTierLevel, supportsPaidOnce)
		variantMode := variantModeForRouteMetadata(route, rule)
		if route.ReservedRoute {
			reservedRoutes = append(reservedRoutes, manifestV2RouteEntry{
				RoutePath:      route.RoutePath,
				RouteKind:      route.RouteKind,
				TemplateOrigin: route.TemplateOrigin,
				ReservedRoute:  route.ReservedRoute,
			})
			continue
		}
		entry := manifestV2Entry{
			RoutePath:         route.RoutePath,
			RouteKind:         route.RouteKind,
			ContentID:         route.ContentID,
			Language:          route.Language,
			Layout:            route.Layout,
			TemplateOrigin:    route.TemplateOrigin,
			VariantMode:       variantMode,
			PublicPath:        route.PublicPath,
			BlurPath:          route.BlurPath,
			FullPath:          route.FullPath,
			Visibility:        mode,
			RequiresLogin:     requiresLogin,
			RequiredTierLevel: requiredTierLevel,
			SupportsPaidOnce:  supportsPaidOnce,
			TeaserAvailable:   route.RouteKind == "content" && route.Protected,
			GateTemplate:      gateTemplateForAccess(mode, route.Protected),
			ReservedRoute:     route.ReservedRoute,
			RuleID:            route.RouteID,
			RuleHash:          ruleHash,
		}
		entries = append(entries, entry)
	}
	return manifestV2Document{
		TenantID:            req.TenantID,
		WorkspaceRevisionID: plan.WorkspaceRevisionID,
		BuildID:             buildID,
		ManifestVersion:     2,
		ThemeChain:          themeChain,
		Entries:             entries,
		ReservedRoutes:      reservedRoutes,
	}
}

func buildLegacyManifestFromContracts(req FrameworkBuildRequest, routesDoc routesDocument, accessDoc accessRulesDocument, themeName, buildID string) manifest.Manifest {
	rulesByID := make(map[string]accessRuleRecord, len(accessDoc.Rules))
	rulesByPath := make(map[string]accessRuleRecord, len(accessDoc.Rules))
	for _, rule := range accessDoc.Rules {
		rulesByID[rule.RuleID] = rule
		rulesByPath[rule.RoutePath] = rule
	}

	doc := manifest.Manifest{
		TenantID: req.TenantID,
		Slug:     req.TenantSlug,
		BuildID:  buildID,
		BuiltAt:  time.Now(),
		Theme:    themeName,
		Entries:  make(map[string]manifest.Entry, len(routesDoc.Routes)),
		Assets:   []string{},
	}

	for _, route := range routesDoc.Routes {
		if route.ReservedRoute {
			continue
		}
		rule, ok := rulesByID[route.RouteID]
		if !ok {
			rule = rulesByPath[route.RoutePath]
		}
		relPath := legacyManifestRelPath(route)
		if relPath == "" {
			continue
		}
		doc.Entries[relPath] = manifest.Entry{
			Protected:         route.RouteKind == "content" && route.Protected,
			ContentID:         route.ContentID,
			Visibility:        rule.PageAccess.Mode,
			RequiredTierLevel: rule.PageAccess.RequiredTierLevel,
			HasPaidBlocks:     len(rule.Blocks) > 0 || rule.PageAccess.Mode == "mixed_blocks",
			HasPaidOnceBlocks: rule.PageAccess.SupportsPaidOnce,
		}
	}

	return doc
}

func legacyManifestRelPath(route routeEntry) string {
	candidate := strings.TrimSpace(route.PublicPath)
	if candidate == "" {
		candidate = strings.TrimSpace(route.FullPath)
	}
	if candidate == "" {
		candidate = strings.TrimSpace(route.BlurPath)
	}
	if candidate == "" {
		return ""
	}
	candidate = filepath.ToSlash(candidate)
	candidate = strings.TrimPrefix(candidate, "public/")
	candidate = strings.TrimPrefix(candidate, "protected/full/")
	candidate = strings.TrimPrefix(candidate, "protected/blur/")
	return strings.TrimPrefix(candidate, "/")
}

func writeArtifactJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func accessModeForContent(c render.ContentRecord, protected bool) string {
	if p := contentpolicy.ProtectionFor(c.Visibility); p.Protected {
		return p.Mode
	}
	if protected {
		return "mixed_blocks"
	}
	return "public"
}

func ctaPolicyForAccess(mode string, supportsPaidOnce bool) string {
	switch mode {
	case "login_required":
		return "login_first"
	case "subscription_required", "tier_required":
		if supportsPaidOnce {
			return "mixed"
		}
		return "subscribe_first"
	case "paid_once":
		return "purchase_first"
	case "mixed_blocks":
		if supportsPaidOnce {
			return "mixed"
		}
		return "subscribe_first"
	default:
		return ""
	}
}

func gateTemplateForAccess(mode string, protected bool) string {
	if !protected {
		return ""
	}
	switch mode {
	case "mixed_blocks":
		return "cms/gate_block"
	default:
		return "cms/gate_page"
	}
}

func inferTemplateOrigin(themeName string) string {
	if strings.TrimSpace(themeName) != "" {
		return "active_theme"
	}
	return "cms_runtime"
}

func countGatedBlocks(rules []accessRuleRecord) int {
	total := 0
	for _, rule := range rules {
		total += len(rule.Blocks)
	}
	return total
}

func countReservedRoutes(routes []routeEntry) int {
	total := 0
	for _, route := range routes {
		if route.ReservedRoute {
			total++
		}
	}
	return total
}

func countProtectedRoutes(routes []routeEntry) int {
	total := 0
	for _, route := range routes {
		if route.RouteKind == "content" && route.Protected {
			total++
		}
	}
	return total
}

func hydrateRoutesFromBuiltArtifacts(outputRoot string, routes []routeEntry) []routeEntry {
	hydrated := make([]routeEntry, len(routes))
	copy(hydrated, routes)
	for i := range hydrated {
		route := &hydrated[i]
		if route.RouteKind != "content" {
			continue
		}
		hasBlur := artifactExists(outputRoot, route.BlurPath)
		hasFull := artifactExists(outputRoot, route.FullPath)
		route.Protected = hasBlur || hasFull
		if !route.Protected {
			route.BlurPath = ""
			route.FullPath = ""
		}
	}
	return hydrated
}

// pruneMissingContentRoutes removes content routes whose built page artifact is
// absent. A quarantined/skipped article must not appear in routes.json, the
// legacy manifest, or access-rules.json.
func pruneMissingContentRoutes(outputRoot string, routes []routeEntry) []routeEntry {
	if len(routes) == 0 {
		return routes
	}
	kept := make([]routeEntry, 0, len(routes))
	for _, route := range routes {
		if route.RouteKind != "content" || routeArtifactBuilt(outputRoot, route) {
			kept = append(kept, route)
		}
	}
	return kept
}

func routeArtifactBuilt(outputRoot string, route routeEntry) bool {
	if route.Protected {
		return artifactExists(outputRoot, route.BlurPath) || artifactExists(outputRoot, route.FullPath)
	}
	if artifactExists(outputRoot, route.PublicPath) {
		return true
	}
	rel := strings.Trim(strings.TrimSpace(route.RoutePath), "/")
	if rel == "" {
		return artifactExists(outputRoot, "index.html") ||
			artifactExists(outputRoot, "public/index.html")
	}
	rel = filepath.ToSlash(filepath.Join(rel, "index.html"))
	return artifactExists(outputRoot, rel) || artifactExists(outputRoot, filepath.ToSlash(filepath.Join("public", rel)))
}

func contentRelPath(section, slug string) string {
	slug = strings.Trim(strings.TrimSpace(slug), "/")
	if section != "" {
		return filepath.ToSlash(filepath.Join(section, slug, "index.html"))
	}
	return filepath.ToSlash(filepath.Join(slug, "index.html"))
}

func routePathFromRel(rel string) string {
	rel = filepath.ToSlash(strings.TrimSpace(rel))
	rel = strings.TrimSuffix(rel, "index.html")
	rel = strings.TrimSuffix(rel, "/")
	if rel == "" {
		return "/"
	}
	return "/" + strings.Trim(rel, "/") + "/"
}

func contentLanguage(c render.ContentRecord, cfg *render.TenantBuildConfig) string {
	if strings.TrimSpace(c.Language) != "" {
		return strings.TrimSpace(c.Language)
	}
	return defaultLanguage(cfg)
}

func defaultLanguage(cfg *render.TenantBuildConfig) string {
	if cfg != nil && strings.TrimSpace(cfg.Language) != "" {
		return strings.TrimSpace(cfg.Language)
	}
	return "zh"
}

func routeRuleID(contentID uint64, language, routePath string) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d|%s|%s", contentID, language, routePath)))
	return "route-" + hex.EncodeToString(sum[:8])
}

func routeRuleHash(ruleID, routePath, mode string, requiresLogin bool, requiredTierLevel uint, supportsPaidOnce bool) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%t|%d|%t", ruleID, routePath, mode, requiresLogin, requiredTierLevel, supportsPaidOnce)))
	return "sha256:" + hex.EncodeToString(sum[:])
}
