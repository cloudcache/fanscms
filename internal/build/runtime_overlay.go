package build

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cms/internal/render"
	"cms/pkg/build/fallback"
	"gopkg.in/yaml.v3"
)

type runtimeAuthData struct {
	PlatformURL    string            `json:"platform_url"`
	CookieDomain   string            `json:"cookie_domain"`
	TenantSlug     string            `json:"tenant_slug"`
	LoginURL       string            `json:"login_url"`
	RegisterURL    string            `json:"register_url"`
	SubscribeURL   string            `json:"subscribe_url"`
	RechargeURL    string            `json:"recharge_url"`
	PurchaseURL    string            `json:"purchase_url"`
	AccountURL     string            `json:"account_url"`
	AccountSubsURL string            `json:"account_subscriptions_url"`
	AccountBuysURL string            `json:"account_purchases_url"`
	LogoutURL      string            `json:"logout_url"`
	ReservedRoutes map[string]string `json:"reserved_routes"`
}

type runtimeCommerceData struct {
	SubscribeURL string     `json:"subscribe_url"`
	RechargeURL  string     `json:"recharge_url"`
	PurchaseURL  string     `json:"purchase_url"`
	Tiers        []TierMeta `json:"tiers"`
}

type runtimeWorkspaceData struct {
	TenantID            uint64  `json:"tenant_id"`
	TenantSlug          string  `json:"tenant_slug"`
	WorkspaceRevisionID *uint64 `json:"workspace_revision_id,omitempty"`
	BuildInputMode      string  `json:"build_input_mode"`
	SiteURL             string  `json:"site_url,omitempty"`
	ThemeName           string  `json:"theme_name,omitempty"`
	DefaultLanguage     string  `json:"default_language"`
}

func (f *BuildFramework) writeRuntimeOverlayData(req FrameworkBuildRequest, plan *BuildWorkspacePlan, tiers []TierMeta, routesDoc routesDocument, accessDoc accessRulesDocument) error {
	if err := ensureRuntimeOverlayWritable(plan); err != nil {
		return err
	}
	rootDir := runtimeOverlayRootDir(plan)
	cmsDir := filepath.Join(rootDir, "data", "cms")
	if err := os.MkdirAll(cmsDir, 0o755); err != nil {
		return err
	}

	authDoc := runtimeAuthData{
		PlatformURL:    req.PlatformData.PlatformURL,
		CookieDomain:   req.PlatformData.CookieDomain,
		TenantSlug:     req.TenantSlug,
		LoginURL:       "/_cms/login",
		RegisterURL:    "/_cms/register",
		SubscribeURL:   "/_cms/subscribe",
		RechargeURL:    "/_cms/recharge",
		PurchaseURL:    "/_cms/purchase",
		AccountURL:     "/_cms/account",
		AccountSubsURL: "/_cms/account/subscriptions",
		AccountBuysURL: "/_cms/account/purchases",
		LogoutURL:      "/_cms/logout",
		ReservedRoutes: map[string]string{
			"login":                 "/_cms/login",
			"register":              "/_cms/register",
			"logout":                "/_cms/logout",
			"subscribe":             "/_cms/subscribe",
			"recharge":              "/_cms/recharge",
			"purchase":              "/_cms/purchase",
			"account":               "/_cms/account",
			"account_subscriptions": "/_cms/account/subscriptions",
			"account_purchases":     "/_cms/account/purchases",
		},
	}
	commerceDoc := runtimeCommerceData{
		SubscribeURL: "/_cms/subscribe",
		RechargeURL:  "/_cms/recharge",
		PurchaseURL:  "/_cms/purchase",
		Tiers:        tiers,
	}
	workspaceDoc := runtimeWorkspaceData{
		TenantID:            req.TenantID,
		TenantSlug:          req.TenantSlug,
		WorkspaceRevisionID: plan.WorkspaceRevisionID,
		BuildInputMode:      plan.BuildInputMode,
		SiteURL:             safeSiteURL(req.TenantCfg),
		ThemeName:           safeThemeName(req.TenantCfg),
		DefaultLanguage:     defaultLanguage(req.TenantCfg),
	}

	if err := writeArtifactJSON(filepath.Join(cmsDir, "auth.json"), authDoc); err != nil {
		return err
	}
	if err := writeArtifactJSON(filepath.Join(cmsDir, "commerce.json"), commerceDoc); err != nil {
		return err
	}
	if err := writeArtifactJSON(filepath.Join(cmsDir, "workspace.json"), workspaceDoc); err != nil {
		return err
	}
	if err := writeArtifactJSON(filepath.Join(cmsDir, "routes.json"), routesDoc); err != nil {
		return err
	}
	if err := writeArtifactJSON(filepath.Join(cmsDir, "access-rules.json"), accessDoc); err != nil {
		return err
	}
	if err := f.writeRuntimeOverlayScaffold(plan); err != nil {
		return err
	}
	if rootDir == plan.MaterializedDir && strings.TrimSpace(plan.RuntimeSourceDir) == "" {
		return ensureCMSRuntimeModuleImport(plan.MaterializedDir)
	}
	return nil
}

func (f *BuildFramework) buildContractDocuments(req FrameworkBuildRequest, plan *BuildWorkspacePlan, contents []render.ContentRecord) (routesDocument, accessRulesDocument, error) {
	templateOrigin := inferTemplateOrigin(safeThemeName(req.TenantCfg))
	scannedContracts, scanned, err := f.buildContentContractsFromWorkspace(req, plan)
	if err != nil {
		return routesDocument{}, accessRulesDocument{}, err
	}
	estimatedContentCount := 0
	if scanned {
		estimatedContentCount = len(scannedContracts)
	} else if workspaceContractFallbackAllowed(plan) {
		estimatedContentCount = len(contents)
	}
	routes := make([]routeEntry, 0, estimatedContentCount+1+len(defaultReservedRoutes))
	rules := make([]accessRuleRecord, 0, estimatedContentCount+1+len(defaultReservedRoutes))
	homeLayout := workspaceHomeLayout(plan)

	homeRuleID := routeRuleID(0, defaultLanguage(req.TenantCfg), "/")
	routes = append(routes, routeEntry{
		RouteID:        homeRuleID,
		RoutePath:      "/",
		CanonicalPath:  "/",
		Language:       defaultLanguage(req.TenantCfg),
		RouteKind:      "system",
		SourceKind:     "generated",
		RedirectFrom:   []string{},
		Public:         true,
		Protected:      false,
		Layout:         homeLayout,
		PublicPath:     filepath.ToSlash(filepath.Join("public", "index.html")),
		TemplateOrigin: templateOrigin,
	})
	rules = append(rules, accessRuleRecord{
		RuleID:    homeRuleID,
		RoutePath: "/",
		PageAccess: pageAccessRule{
			Scope:             "page",
			Mode:              "public",
			RequiresLogin:     false,
			RequiredTierLevel: 0,
			RequiredPlanIDs:   []uint64{},
			SupportsPaidOnce:  false,
			CTAPolicy:         "",
		},
	})

	contentContracts, err := f.buildContentContractList(req, plan, contents, scannedContracts, scanned)
	if err != nil {
		return routesDocument{}, accessRulesDocument{}, err
	}
	for _, contract := range contentContracts {
		ruleID := routeRuleID(contract.ContentID, contract.Language, contract.RoutePath)
		relPath := strings.TrimPrefix(contract.RoutePath, "/")
		relPath = strings.TrimSuffix(relPath, "/")
		relPath = filepath.ToSlash(filepath.Join(relPath, "index.html"))
		if relPath == "index.html" && contract.RoutePath == "/" {
			relPath = "index.html"
		}
		requiresLogin := contract.Mode != "public"
		routes = append(routes, routeEntry{
			RouteID:        ruleID,
			RoutePath:      contract.RoutePath,
			CanonicalPath:  contract.RoutePath,
			Language:       contract.Language,
			RouteKind:      "content",
			SourceKind:     "leaf_bundle",
			ContentID:      contract.ContentID,
			LogicalPath:    contract.LogicalPath,
			SourcePath:     contract.SourcePath,
			Layout:         contract.Layout,
			SectionPath:    contract.SectionPath,
			ReservedRoute:  false,
			RedirectFrom:   []string{},
			Public:         true,
			Protected:      contract.Protected,
			PublicPath:     filepath.ToSlash(filepath.Join("public", relPath)),
			BlurPath:       filepath.ToSlash(filepath.Join("protected", "blur", relPath)),
			FullPath:       filepath.ToSlash(filepath.Join("protected", "full", relPath)),
			TemplateOrigin: templateOrigin,
		})

		rules = append(rules, accessRuleRecord{
			RuleID:    ruleID,
			RoutePath: contract.RoutePath,
			ContentID: contract.ContentID,
			PageAccess: pageAccessRule{
				Scope:             "page",
				Mode:              contract.Mode,
				RequiresLogin:     requiresLogin,
				RequiredTierLevel: contract.RequiredTierLevel,
				RequiredPlanIDs:   requiredPlanIDsForContract(req.PreFetched, contract),
				SupportsPaidOnce:  contract.SupportsPaidOnce,
				CTAPolicy:         ctaPolicyForAccess(contract.Mode, contract.SupportsPaidOnce),
			},
			Blocks: contract.BlockRules,
		})
	}

	for _, rr := range defaultReservedRoutes {
		ruleID := routeRuleID(0, "", rr.Path)
		routes = append(routes, routeEntry{
			RouteID:        ruleID,
			RoutePath:      rr.Path,
			CanonicalPath:  rr.Path,
			RouteKind:      "reserved_platform",
			SourceKind:     "generated",
			ReservedRoute:  true,
			RedirectFrom:   []string{},
			Public:         true,
			Protected:      false,
			TemplateOrigin: "cms_runtime",
		})
		rules = append(rules, accessRuleRecord{
			RuleID:    ruleID,
			RoutePath: rr.Path,
			PageAccess: pageAccessRule{
				Scope:             "page",
				Mode:              "public",
				RequiresLogin:     false,
				RequiredTierLevel: 0,
				RequiredPlanIDs:   []uint64{},
				SupportsPaidOnce:  false,
				CTAPolicy:         "",
			},
		})
	}

	return routesDocument{
			WorkspaceRevisionID: plan.WorkspaceRevisionID,
			GeneratedAt:         time.Now(),
			Routes:              routes,
		}, accessRulesDocument{
			WorkspaceRevisionID: plan.WorkspaceRevisionID,
			Rules:               rules,
		}, nil
}

func (f *BuildFramework) buildContentContractList(req FrameworkBuildRequest, plan *BuildWorkspacePlan, contents []render.ContentRecord, scannedContracts []scannedContentContract, scanned bool) ([]scannedContentContract, error) {
	if scanned {
		return scannedContracts, nil
	}
	if err := workspaceContractScanFailure(plan, len(contents)); err != nil {
		return nil, err
	}
	if !workspaceContractFallbackAllowed(plan) {
		return nil, nil
	}
	out := make([]scannedContentContract, 0, len(contents))
	for _, c := range contents {
		section := resolveContentSection(c)
		relPath := strings.TrimPrefix(normalizeLogicalContentPath(c.LogicalPath, c.BundleKind), "content/")
		if relPath == "" {
			relPath = contentRelPath(section, c.Slug)
		}
		routePath := routePathFromRel(relPath)
		accessAnalysis := f.analyzeContentAccess(req, c)
		requiredTierLevel := f.resolveMaxTierLevel(c, req.PreFetched)
		if accessAnalysis.MaxBlockTierLevel > requiredTierLevel {
			requiredTierLevel = accessAnalysis.MaxBlockTierLevel
		}
		protected := isProtectedContent(c) || accessAnalysis.HasPaidBlocks
		mode := accessModeForContent(c, protected)
		out = append(out, scannedContentContract{
			ContentID:         c.ID,
			RoutePath:         routePath,
			Language:          contentLanguage(c, req.TenantCfg),
			Layout:            c.Layout,
			SectionPath:       section,
			LogicalPath:       strings.Trim(strings.TrimSpace(c.LogicalPath), "/"),
			SourcePath:        filepath.ToSlash(filepath.Join("content", relPath)),
			Protected:         protected,
			Mode:              mode,
			RequiredTierLevel: requiredTierLevel,
			RequiredPlanIDs:   resolveRequiredPlanIDsBySlugs(req.PreFetched, c.RequiredPlanSlugs),
			SupportsPaidOnce:  accessAnalysis.HasPaidOnceBlocks || mode == "paid_once",
			BlockRules:        accessAnalysis.BlockRules,
		})
	}
	return out, nil
}

func requiredPlanIDsForContract(pf *render.PreFetchedData, contract scannedContentContract) []uint64 {
	if len(contract.RequiredPlanIDs) > 0 {
		return contract.RequiredPlanIDs
	}
	return resolveRequiredPlanIDs(pf, contract.Mode, contract.RequiredTierLevel)
}

func safeSiteURL(cfg *render.TenantBuildConfig) string {
	if cfg == nil {
		return ""
	}
	return cfg.SiteURL
}

func safeThemeName(cfg *render.TenantBuildConfig) string {
	if cfg == nil {
		return ""
	}
	return cfg.ThemeName
}

func (f *BuildFramework) writeRuntimeOverlayScaffold(plan *BuildWorkspacePlan) error {
	rootDir := runtimeOverlayRootDir(plan)
	partials := map[string]string{
		filepath.Join(rootDir, "layouts", "partials", "cms", "auth_nav.html"):      authNavPartial,
		filepath.Join(rootDir, "layouts", "partials", "cms", "gate.html"):          gateDispatcherPartial,
		filepath.Join(rootDir, "layouts", "partials", "cms", "gate_page.html"):     gatePagePartial,
		filepath.Join(rootDir, "layouts", "partials", "cms", "gate_block.html"):    gateBlockPartial,
		filepath.Join(rootDir, "layouts", "partials", "cms", "login_cta.html"):     loginCTAPartial,
		filepath.Join(rootDir, "layouts", "partials", "cms", "subscribe_cta.html"): subscribeCTAPartial,
		filepath.Join(rootDir, "layouts", "partials", "cms", "purchase_cta.html"):  purchaseCTAPartial,
		filepath.Join(rootDir, "layouts", "partials", "cms", "account_links.html"): accountLinksPartial,
	}
	for path, body := range partials {
		if err := writeFile(path, []byte(body)); err != nil {
			return err
		}
	}

	shortcodes := map[string]string{
		filepath.Join(rootDir, "layouts", "shortcodes", "cms_gate.html"):          cmsGateShortcode,
		filepath.Join(rootDir, "layouts", "shortcodes", "cms_subscribe_cta.html"): cmsSubscribeCTAShortcode,
		filepath.Join(rootDir, "layouts", "shortcodes", "cms_purchase_cta.html"):  cmsPurchaseCTAShortcode,
	}
	for _, sc := range fallback.ShortcodeFiles {
		body, err := fs.ReadFile(fallback.FS, "layouts/shortcodes/"+sc)
		if err != nil {
			return fmt.Errorf("runtime overlay shortcode %s: %w", sc, err)
		}
		shortcodes[filepath.Join(rootDir, "layouts", "shortcodes", sc)] = string(body)
		shortcodes[filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "shortcodes", sc)] = string(body)
	}
	for path, body := range shortcodes {
		if err := writeFile(path, []byte(body)); err != nil {
			return err
		}
	}

	staticFiles := map[string]string{
		filepath.Join(rootDir, "static", "_cms", "css", "runtime.css"):     runtimeCSS,
		filepath.Join(rootDir, "static", "_cms", "js", "runtime.js"):       runtimeJS,
		filepath.Join(rootDir, "static", "assets", "blur-placeholder.svg"): runtimeBlurPlaceholderSVG,
	}
	for path, body := range staticFiles {
		if err := writeFile(path, []byte(body)); err != nil {
			return err
		}
	}

	themeFiles := map[string]string{
		filepath.Join(rootDir, "themes", "cms-runtime", "theme.toml"):                                            cmsRuntimeThemeTOML,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "index.html"):                                 runtimeThemeIndexLayout,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "_default", "baseof.html"):                    runtimeThemeBaseofLayout,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "_default", "single.html"):                    runtimeThemeSingleLayout,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "_default", "list.html"):                      runtimeThemeListLayout,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "_default", "taxonomy.html"):                  runtimeThemeTaxonomyLayout,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "_default", "term.html"):                      runtimeThemeTermLayout,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "_default", "404.html"):                       runtimeTheme404Layout,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "_default", "cms-login.html"):                 cmsLoginLayout,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "_default", "cms-register.html"):              cmsRegisterLayout,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "_default", "cms-subscribe.html"):             cmsSubscribeLayout,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "_default", "cms-recharge.html"):              cmsRechargeLayout,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "_default", "cms-purchase.html"):              cmsPurchaseLayout,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "_default", "cms-account.html"):               cmsAccountLayout,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "_default", "cms-account-subscriptions.html"): cmsAccountSubscriptionsLayout,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "_default", "cms-account-purchases.html"):     cmsAccountPurchasesLayout,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "partials", "cms", "auth_nav.html"):           authNavPartial,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "partials", "cms", "gate.html"):               gateDispatcherPartial,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "partials", "cms", "gate_page.html"):          gatePagePartial,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "partials", "cms", "gate_block.html"):         gateBlockPartial,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "partials", "cms", "login_cta.html"):          loginCTAPartial,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "partials", "cms", "subscribe_cta.html"):      subscribeCTAPartial,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "partials", "cms", "purchase_cta.html"):       purchaseCTAPartial,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "partials", "cms", "account_links.html"):      accountLinksPartial,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "shortcodes", "cms_gate.html"):                cmsGateShortcode,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "shortcodes", "cms_subscribe_cta.html"):       cmsSubscribeCTAShortcode,
		filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "shortcodes", "cms_purchase_cta.html"):        cmsPurchaseCTAShortcode,
		filepath.Join(rootDir, "themes", "cms-runtime", "data", "cms", "default-copies.yaml"):                    runtimeDefaultCopiesYAML,
		filepath.Join(rootDir, "themes", "cms-runtime", "i18n", "zh.yaml"):                                       runtimeI18NZH,
		filepath.Join(rootDir, "themes", "cms-runtime", "i18n", "en.yaml"):                                       runtimeI18NEN,
		filepath.Join(rootDir, "themes", "cms-runtime", "static", "assets", "blur-placeholder.svg"):              runtimeBlurPlaceholderSVG,
		filepath.Join(rootDir, "themes", "cms-runtime", "static", "_cms", "css", "auth-shell.css"):               runtimeAuthShellCSS,
		filepath.Join(rootDir, "themes", "cms-runtime", "static", "_cms", "css", "paywall.css"):                  runtimePaywallCSS,
		filepath.Join(rootDir, "themes", "cms-runtime", "static", "_cms", "js", "auth-bridge.js"):                runtimeAuthBridgeJS,
		filepath.Join(rootDir, "themes", "cms-runtime", "static", "_cms", "js", "gate-actions.js"):               runtimeGateActionsJS,
	}
	for path, body := range themeFiles {
		if err := writeFile(path, []byte(body)); err != nil {
			return err
		}
	}

	// Reserved runtime layouts are safe to expose at project-root priority because
	// their names are cms-namespaced and do not collide with user/theme layouts.
	projectRouteLayouts := map[string]string{
		filepath.Join(rootDir, "layouts", "_default", "cms-login.html"):                 cmsLoginLayout,
		filepath.Join(rootDir, "layouts", "_default", "cms-register.html"):              cmsRegisterLayout,
		filepath.Join(rootDir, "layouts", "_default", "cms-subscribe.html"):             cmsSubscribeLayout,
		filepath.Join(rootDir, "layouts", "_default", "cms-recharge.html"):              cmsRechargeLayout,
		filepath.Join(rootDir, "layouts", "_default", "cms-purchase.html"):              cmsPurchaseLayout,
		filepath.Join(rootDir, "layouts", "_default", "cms-account.html"):               cmsAccountLayout,
		filepath.Join(rootDir, "layouts", "_default", "cms-account-subscriptions.html"): cmsAccountSubscriptionsLayout,
		filepath.Join(rootDir, "layouts", "_default", "cms-account-purchases.html"):     cmsAccountPurchasesLayout,
	}
	for path, body := range projectRouteLayouts {
		if err := writeFile(path, []byte(body)); err != nil {
			return err
		}
	}

	return f.copyFallbackPartialsIntoRuntime(plan)
}

func runtimeOverlayRootDir(plan *BuildWorkspacePlan) string {
	if plan == nil {
		return ""
	}
	if strings.TrimSpace(plan.RuntimeSourceDir) != "" {
		return plan.RuntimeSourceDir
	}
	return plan.MaterializedDir
}

func ensureRuntimeOverlayWritable(plan *BuildWorkspacePlan) error {
	if plan == nil {
		return nil
	}
	if !usesWorkspaceOverlayMode(plan) {
		return nil
	}
	if err := validateWorkspaceSourcePlan(plan); err != nil {
		return err
	}
	rootDir := runtimeOverlayRootDir(plan)
	if strings.TrimSpace(rootDir) == "" {
		return fmt.Errorf("workspace overlay build requires runtime overlay root")
	}
	if filepath.Clean(rootDir) == filepath.Clean(plan.MaterializedDir) {
		return fmt.Errorf("workspace overlay build may not write runtime overlay directly into materialized workspace")
	}
	return nil
}

func loadRuntimeContractDocs(plan *BuildWorkspacePlan) (routesDocument, accessRulesDocument, error) {
	rootDir := runtimeOverlayRootDir(plan)
	return loadContractDocsFromRoot(rootDir)
}

func loadMaterializedContractDocs(plan *BuildWorkspacePlan) (routesDocument, accessRulesDocument, error) {
	if plan == nil {
		return routesDocument{}, accessRulesDocument{}, os.ErrNotExist
	}
	return loadContractDocsFromRoot(plan.MaterializedDir)
}

func loadContractDocsFromRoot(rootDir string) (routesDocument, accessRulesDocument, error) {
	cmsDir := filepath.Join(rootDir, "data", "cms")
	var routesDoc routesDocument
	var accessDoc accessRulesDocument
	if err := readArtifactJSON(filepath.Join(cmsDir, "routes.json"), &routesDoc); err != nil {
		return routesDocument{}, accessRulesDocument{}, err
	}
	if err := readArtifactJSON(filepath.Join(cmsDir, "access-rules.json"), &accessDoc); err != nil {
		return routesDocument{}, accessRulesDocument{}, err
	}
	return routesDoc, accessDoc, nil
}

func readArtifactJSON(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}

func (f *BuildFramework) copyFallbackPartialsIntoRuntime(plan *BuildWorkspacePlan) error {
	rootDir := runtimeOverlayRootDir(plan)
	layoutFS, err := fallback.Layouts()
	if err != nil {
		return err
	}
	for _, name := range fallback.PartialFiles {
		src := filepath.ToSlash(filepath.Join("partials", name))
		body, readErr := fs.ReadFile(layoutFS, src)
		if readErr != nil {
			return readErr
		}
		runtimeDst := filepath.Join(rootDir, "themes", "cms-runtime", "layouts", "partials", name)
		if err := writeFile(runtimeDst, body); err != nil {
			return err
		}
	}

	staticFS, err := fallback.Static()
	if err != nil {
		return err
	}
	for _, name := range []string{"css/cms-shell.css"} {
		body, readErr := fs.ReadFile(staticFS, filepath.ToSlash(name))
		if readErr != nil {
			return readErr
		}
		runtimeDst := filepath.Join(rootDir, "themes", "cms-runtime", "static", filepath.FromSlash(name))
		if err := writeFile(runtimeDst, body); err != nil {
			return err
		}
	}

	i18nFS, err := fallback.I18n()
	if err != nil {
		return err
	}
	for _, lang := range fallback.SupportedI18nLangs {
		name := lang + ".toml"
		body, readErr := fs.ReadFile(i18nFS, name)
		if readErr != nil {
			return readErr
		}
		runtimeDst := filepath.Join(rootDir, "themes", "cms-runtime", "i18n", name)
		if err := writeFile(runtimeDst, body); err != nil {
			return err
		}
	}
	return nil
}

const authNavPartial = `{{- $auth := .Site.Data.cms.auth -}}
<nav class="cms-auth-nav">
  <a href="{{ $auth.login_url | default "/_cms/login" }}">登录</a>
  <a href="{{ $auth.register_url | default "/_cms/register" }}">注册</a>
  <a href="{{ $auth.account_url | default "/_cms/account" }}">账户</a>
</nav>`

const gateDispatcherPartial = `{{- $scope := .Scope | default "page" -}}
{{- if eq $scope "block" -}}
  {{ partial "cms/gate_block.html" . }}
{{- else -}}
  {{ partial "cms/gate_page.html" . }}
{{- end -}}`

const gatePagePartial = `{{- $mode := .Mode | default "subscription_required" -}}
{{- $auth := .Site.Data.cms.auth -}}
{{- $commerce := .Site.Data.cms.commerce -}}
<section class="cms-gate cms-gate-page" data-mode="{{ $mode }}">
  <div class="cms-gate-inner">
    <h2>{{ .Title | default "此内容需要登录或订阅后查看" }}</h2>
    <p>{{ .Description | default "当前页面由平台接管访问控制，登录、订阅或购买后可查看完整内容。" }}</p>
    {{- if eq $mode "login_required" -}}
      {{ partial "cms/login_cta.html" (dict "Site" .Site "Page" .Page "auth" $auth "commerce" $commerce) }}
    {{- else if eq $mode "paid_once" -}}
      {{ partial "cms/purchase_cta.html" (dict "Site" .Site "Page" .Page "auth" $auth "commerce" $commerce) }}
    {{- else -}}
      {{ partial "cms/subscribe_cta.html" (dict "Site" .Site "Page" .Page "auth" $auth "commerce" $commerce) }}
    {{- end -}}
  </div>
</section>`

const gateBlockPartial = `{{- $mode := .Mode | default "subscription_required" -}}
{{- $auth := .Site.Data.cms.auth -}}
{{- $commerce := .Site.Data.cms.commerce -}}
<div class="cms-gate cms-gate-block" data-mode="{{ $mode }}">
  <div class="cms-gate-inner">
    <p>{{ .Description | default "以下区块需要解锁后查看。" }}</p>
    {{- if .Inner -}}<div class="cms-gate-teaser">{{ .Inner }}</div>{{- end -}}
    {{- if eq $mode "login_required" -}}
      {{ partial "cms/login_cta.html" (dict "Site" .Site "Page" .Page "auth" $auth "commerce" $commerce) }}
    {{- else if eq $mode "paid_once" -}}
      {{ partial "cms/purchase_cta.html" (dict "Site" .Site "Page" .Page "auth" $auth "commerce" $commerce) }}
    {{- else -}}
      {{ partial "cms/subscribe_cta.html" (dict "Site" .Site "Page" .Page "auth" $auth "commerce" $commerce) }}
    {{- end -}}
  </div>
</div>`

const loginCTAPartial = `{{- $auth := .auth | default .Site.Data.cms.auth -}}
<div class="cms-cta-row">
  <a class="cms-cta-button" href="{{ $auth.login_url | default "/_cms/login" }}">登录继续</a>
  <a class="cms-cta-link" href="{{ $auth.register_url | default "/_cms/register" }}">没有账号？注册</a>
</div>`

const subscribeCTAPartial = `{{- $auth := .auth | default .Site.Data.cms.auth -}}
{{- $commerce := .commerce | default .Site.Data.cms.commerce -}}
<div class="cms-cta-row">
  <a class="cms-cta-button" href="{{ $commerce.subscribe_url | default "/_cms/subscribe" }}">订阅解锁</a>
  <a class="cms-cta-link" href="{{ $auth.login_url | default "/_cms/login" }}">已有账号？登录</a>
</div>`

const purchaseCTAPartial = `{{- $auth := .auth | default .Site.Data.cms.auth -}}
{{- $commerce := .commerce | default .Site.Data.cms.commerce -}}
{{- $purchaseURL := $commerce.purchase_url | default "/_cms/purchase" -}}
{{- $contentID := .Page.Params.content_id -}}
{{- $returnTo := .Page.RelPermalink | default "/" -}}
<div class="cms-cta-row">
  <a class="cms-cta-button" href="{{ if $contentID }}{{ $purchaseURL }}?content_id={{ $contentID }}&return_to={{ $returnTo | urlquery }}{{ else }}{{ $purchaseURL }}{{ end }}">购买解锁</a>
  <a class="cms-cta-link" href="{{ ($auth.login_url | default "/_cms/login") }}?return_to={{ $returnTo | urlquery }}">已有账号？登录</a>
</div>`

const accountLinksPartial = `{{- $auth := .Site.Data.cms.auth -}}
{{- $commerce := .Site.Data.cms.commerce -}}
<div class="cms-account-links">
  <a href="{{ $auth.account_url | default "/_cms/account" }}">账户中心</a>
  <a href="{{ $auth.account_subscriptions_url | default "/_cms/account/subscriptions" }}">管理订阅</a>
  <a href="{{ $auth.recharge_url | default "/_cms/recharge" }}">充值</a>
  <a href="{{ $auth.account_purchases_url | default "/_cms/account/purchases" }}">购买记录</a>
  <a href="{{ $auth.logout_url | default "/_cms/logout" }}">退出登录</a>
</div>`

const cmsGateShortcode = `{{ partial "cms/gate_block.html" (dict "Mode" (.Get "mode") "Description" (.Get "description") "Inner" .Inner "Page" .Page "Site" .Site) }}`

const cmsSubscribeCTAShortcode = `{{ partial "cms/subscribe_cta.html" . }}`

const cmsPurchaseCTAShortcode = `{{ partial "cms/purchase_cta.html" . }}`

const runtimeCSS = `.cms-gate{margin:2rem 0;padding:1.5rem;border:1px solid #e8e8e8;border-radius:16px;background:#fafaf8}
.cms-gate-inner{max-width:48rem;margin:0 auto}
.cms-gate h2{margin:0 0 .5rem;font-size:1.25rem}
.cms-gate p{margin:0 0 1rem;color:#5f5f5f}
.cms-cta-row{display:flex;gap:.75rem;flex-wrap:wrap;align-items:center}
.cms-cta-button{display:inline-block;padding:.7rem 1.2rem;border-radius:999px;background:#111;color:#fff;text-decoration:none}
.cms-cta-link{color:#333;text-decoration:none}
.cms-gate-teaser{opacity:.85}`

const runtimeJS = `window.__CMS_RUNTIME__ = window.__CMS_RUNTIME__ || { ready: true };`

const cmsRuntimeThemeTOML = `name = "cms-runtime"
license = "Proprietary"
description = "Platform runtime fallback and reserved route theme."`

const runtimeThemeBaseofLayout = `<!doctype html>
<html lang="{{ with .Site.Language }}{{ .Lang }}{{ else }}zh{{ end }}">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>{{ if .Title }}{{ .Title }} | {{ end }}{{ .Site.Title }}</title>
  <link rel="stylesheet" href="/_cms/css/auth-shell.css">
  <link rel="stylesheet" href="/_cms/css/paywall.css">
</head>
<body class="cms-runtime-shell">
  {{ partial "cms/auth_nav.html" . }}
  <main class="cms-runtime-main">
    {{ block "main" . }}{{ end }}
  </main>
</body>
</html>`

const runtimeThemeSingleLayout = `{{ define "main" }}
<article class="cms-runtime-content">
  <header>
    <h1>{{ .Title }}</h1>
  </header>
  <div class="cms-runtime-body">
    {{ .Content }}
  </div>
</article>
{{ end }}`

const runtimeThemeListLayout = `{{ define "main" }}
<section class="cms-runtime-list">
  <header><h1>{{ .Title }}</h1></header>
  <div class="cms-runtime-body">{{ .Content }}</div>
  <ul>
    {{ range .Pages }}
      <li><a href="{{ .RelPermalink }}">{{ .Title }}</a></li>
    {{ end }}
  </ul>
</section>
{{ end }}`

const runtimeThemeTaxonomyLayout = `{{ define "main" }}
<section class="cms-runtime-list">
  <header><h1>{{ .Title }}</h1></header>
  <ul>
    {{ range .Pages }}
      <li><a href="{{ .RelPermalink }}">{{ .Title }}</a></li>
    {{ end }}
  </ul>
</section>
{{ end }}`

const runtimeThemeTermLayout = runtimeThemeTaxonomyLayout

const runtimeThemeIndexLayout = `{{ define "main" }}
<section class="cms-runtime-home">
  <header><h1>{{ .Site.Title }}</h1></header>
  <div class="cms-runtime-body">{{ .Content }}</div>
  {{ $pages := where (where site.RegularPages "Type" "in" (slice "post" "article" "posts" "articles")) "Draft" false }}
  {{ if not $pages }}{{ $pages = where site.RegularPages "Draft" false }}{{ end }}
  {{ if $pages }}
  {{ $paginator := .Paginate ($pages.ByDate.Reverse) 12 }}
  <ul>
    {{ range $paginator.Pages }}
      <li><a href="{{ .RelPermalink }}">{{ .Title }}</a></li>
    {{ end }}
  </ul>
  {{ end }}
</section>
{{ end }}`

const runtimeTheme404Layout = `{{ define "main" }}
<section class="cms-runtime-404">
  <h1>404</h1>
  <p>页面不存在。</p>
  <p><a href="/">返回首页</a></p>
</section>
{{ end }}`

var cmsLoginLayout = runtimePageLayout("登录", "此页面由 CMS runtime overlay 保留，用于接管租户站点登录入口。", "/_cms/register", "没有账号？注册")

var cmsRegisterLayout = runtimePageLayout("注册", "此页面由 CMS runtime overlay 保留，用于接管租户站点注册入口。", "/_cms/login", "已有账号？登录")

var cmsSubscribeLayout = runtimePageLayout("订阅", "此页面由 CMS runtime overlay 保留，用于接管租户站点订阅入口。", "/_cms/account", "查看账户")

var cmsRechargeLayout = runtimePageLayout("充值", "此页面由 CMS runtime overlay 保留，用于接管租户站点余额充值入口。", "/_cms/account", "查看账户")

var cmsPurchaseLayout = runtimePageLayout("购买", "此页面由 CMS runtime overlay 保留，用于接管单篇购买入口。", "/_cms/account", "查看账户")

var cmsAccountLayout = runtimePageLayout("账户", "此页面由 CMS runtime overlay 保留，用于接管账户与订阅状态入口。", "/_cms/logout", "退出登录")

var cmsAccountSubscriptionsLayout = runtimePageLayout("我的订阅", "此页面由 CMS runtime overlay 保留，用于接管租户站点订阅账户页。", "/_cms/account/purchases", "查看购买记录")

var cmsAccountPurchasesLayout = runtimePageLayout("购买记录", "此页面由 CMS runtime overlay 保留，用于接管租户站点购买记录页。", "/_cms/account", "返回账户")

func runtimePageLayout(title, description, linkURL, linkText string) string {
	return `<!doctype html>
<html lang="zh">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>` + title + `</title>
  <link rel="stylesheet" href="/_cms/css/runtime.css">
  <link rel="stylesheet" href="/_cms/css/auth-shell.css">
</head>
<body class="cms-runtime-page">
  <main class="cms-gate cms-gate-page">
    <div class="cms-gate-inner">
      <h1>` + title + `</h1>
      <p>` + description + `</p>
      <div class="cms-cta-row">
        <a class="cms-cta-button" href="` + linkURL + `">` + linkText + `</a>
      </div>
    </div>
  </main>
</body>
</html>`
}

const runtimeDefaultCopiesYAML = `login_title: "登录继续"
register_title: "创建账号"
subscribe_title: "订阅解锁"
recharge_title: "充值余额"
purchase_title: "购买解锁"
account_title: "账户中心"
gate_default_title: "此内容需要登录或订阅后查看"`

const runtimeI18NZH = `- id: cms_login
  translation: 登录
- id: cms_register
  translation: 注册
- id: cms_subscribe
  translation: 订阅
- id: cms_recharge
  translation: 充值
- id: cms_purchase
  translation: 购买
- id: cms_account
  translation: 账户`

const runtimeI18NEN = `- id: cms_login
  translation: Login
- id: cms_register
  translation: Register
- id: cms_subscribe
  translation: Subscribe
- id: cms_recharge
  translation: Recharge
- id: cms_purchase
  translation: Purchase
- id: cms_account
  translation: Account`

const runtimeAuthShellCSS = `.cms-runtime-shell{margin:0;background:#f7f5ef;color:#161514;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif}
.cms-runtime-main{max-width:64rem;margin:0 auto;padding:2rem 1.25rem}
.cms-auth-nav{display:flex;gap:1rem;padding:1rem 1.25rem;border-bottom:1px solid #e5dfd2;background:#fffdf8}
.cms-auth-nav a{color:#161514;text-decoration:none;font-weight:600}
.cms-account-links{display:flex;gap:1rem;flex-wrap:wrap}`

const runtimePaywallCSS = `.cms-runtime-content,.cms-runtime-list,.cms-runtime-home,.cms-runtime-404{background:#fff;border:1px solid #ece6d8;border-radius:20px;padding:1.5rem}
.cms-gate{box-shadow:0 8px 30px rgba(0,0,0,.04)}
.cms-runtime-body{margin-top:1rem}
.cms-runtime-list ul{padding-left:1.25rem}`

const runtimeAuthBridgeJS = `window.__CMS_AUTH__ = window.__CMS_AUTH__ || { managed: true };`

const runtimeGateActionsJS = `window.__CMS_GATE__ = window.__CMS_GATE__ || { managed: true };`

const runtimeBlurPlaceholderSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="675" viewBox="0 0 1200 675" fill="none">
  <rect width="1200" height="675" rx="32" fill="#F3F4F6"/>
  <rect x="84" y="84" width="1032" height="507" rx="24" fill="#E5E7EB"/>
  <rect x="132" y="132" width="936" height="411" rx="20" fill="#D1D5DB"/>
  <path d="M286 446l148-164 126 130 164-188 190 222" stroke="#9CA3AF" stroke-width="34" stroke-linecap="round" stroke-linejoin="round"/>
  <circle cx="416" cy="238" r="42" fill="#9CA3AF"/>
</svg>
`

func ensureCMSRuntimeModuleImport(materializedDir string) error {
	modulePath := filepath.Join(materializedDir, "config", "_default", "module.yaml")
	data, err := os.ReadFile(modulePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	var doc map[string]interface{}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return err
	}
	moduleRaw, ok := doc["module"].(map[string]interface{})
	if !ok {
		moduleRaw = map[string]interface{}{}
		doc["module"] = moduleRaw
	}

	imports := []map[string]interface{}{}
	if existing, ok := moduleRaw["imports"].([]interface{}); ok {
		for _, item := range existing {
			if asMap, ok := item.(map[string]interface{}); ok {
				imports = append(imports, asMap)
			}
		}
	}

	hasRuntime := false
	for _, item := range imports {
		if path, ok := item["path"].(string); ok && path == "cms-runtime" {
			hasRuntime = true
			break
		}
	}
	if !hasRuntime {
		imports = append(imports, map[string]interface{}{"path": "cms-runtime"})
	}
	moduleRaw["imports"] = imports
	if _, ok := moduleRaw["mounts"]; !ok {
		moduleRaw["mounts"] = []map[string]interface{}{}
	}

	out, err := yaml.Marshal(doc)
	if err != nil {
		return err
	}
	return os.WriteFile(modulePath, out, 0o644)
}
