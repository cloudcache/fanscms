package build

// framework.go — BuildFramework: Plugin orchestration + runtime/materialize + variant synthesis
//
// Pipeline (per build)
// ────────────────────
//  1. ContentExport  → ExportToHugo writes Hugo-compatible workspace under WorkDir
//  2. Plugin.Build   → HugoPlugin (or GoEngine fallback) renders workspace → outputDir
//  3. LegacyPostProcess (legacy only) → HTML compatibility injections
//  4. VariantSynthesis               → public/<path> / protected/<path>
//  5. AtomicSwap                     → finalDir.staging → finalDir.live (rename, O(1))
//
// Paid-content split
// ──────────────────
// Hugo themes wrap gated blocks with HTML comment markers:
//
//   <!-- paid --> (or <!-- paid-content-start -->)
//   ...full paid block HTML…
//   <!-- /paid --> (or <!-- paid-content-end -->)
//
// For each HTML file that contains at least one such pair:
//   - A blurred copy (pkg/blur) is written to public/<rel>
//   - The original full copy is written to protected/<rel>
// Files without markers are written only to public/<rel>.
//
// The router (edge layer) checks session/tier and serves from public/ or
// protected/ accordingly.
//
// Integration with Executor
// ─────────────────────────
// Executor.runBuild calls BuildFramework.Run when the tenant's ThemeEngine is
// "hugo".  The existing SSGBuilder path (GoEngine) is unchanged.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	neturl "net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"cms/internal/render"
	"cms/internal/workspace"
	"cms/pkg/blur"
	"cms/pkg/contentpolicy"
	"cms/pkg/tenantfs"
)

// FrameworkConfig holds the global configuration for BuildFramework.
// Most fields map 1:1 to ExecutorConfig / SSGConfig fields.
type FrameworkConfig struct {
	// ContentBase is the base directory where block files (markdown) live.
	ContentBase string

	// ThemesDir is the directory containing all available themes.
	ThemesDir string

	// BaseURL is the canonical site root URL (e.g. "https://alice.263x.com").
	BaseURL string

	// PlatformURL is the platform frontend URL.
	PlatformURL string

	// CookieDomain is the cross-subdomain cookie domain (e.g. ".263x.com").
	CookieDomain string

	// HugoCfg holds Hugo-specific settings (binary path, extra args).
	// Forwarded to NewHugoPluginFromConfig when Plugins is nil.
	HugoCfg HugoConfig

	// Plugins is the ordered list of build plugins to try.
	// The first plugin whose Available() returns true is used.
	// If nil, a HugoPlugin built from HugoCfg is used as the default.
	Plugins []BuildPlugin

	// BlurConfig controls paid-content obfuscation.
	// Zero value → blur.DefaultConfig().
	BlurConfig blur.Config

	// TenantFS is used to resolve the theme directory with the correct priority:
	//   1. {TenantDataRoot}/{slug}/themes/{name}  (tenant's own installed copy)
	//   2. {ThemesDir}/{name}                     (platform fallback)
	// When nil, only the platform ThemesDir is used.
	TenantFS *tenantfs.Manager
}

// BuildFramework orchestrates the full build pipeline.
type BuildFramework struct {
	cfg     FrameworkConfig
	plugins []BuildPlugin
}

// NewBuildFramework creates a BuildFramework with the given config.
func NewBuildFramework(cfg FrameworkConfig) *BuildFramework {
	plugins := cfg.Plugins
	if len(plugins) == 0 {
		plugins = []BuildPlugin{NewHugoPluginFromConfig(cfg.HugoCfg)}
	}
	return &BuildFramework{cfg: cfg, plugins: plugins}
}

// FrameworkBuildRequest is the per-build input to BuildFramework.Run.
type FrameworkBuildRequest struct {
	// WorkDir is the checked-out repo / ephemeral workspace.
	// In workspace-aware mode the framework materializes the Hugo input under
	// tenantfs workspaces/revisions/<id>/materialized/.
	WorkDir string

	// TenantCfg is the tenant configuration resolved by the Executor.
	TenantCfg *render.TenantBuildConfig

	// PreFetched holds content + taxonomy data already loaded from the DB.
	// If nil, the framework falls back to the GoEngine SSGBuilder path.
	PreFetched *render.PreFetchedData

	// TenantID / TenantSlug for logging and path construction.
	TenantID   uint64
	TenantSlug string
	// WorkspaceRevisionID / BuildInputMode carry the active workspace build
	// context from build_jobs into the framework pipeline.
	WorkspaceRevisionID *uint64
	BuildInputMode      string
	BuildReason         string
	WorkspaceMode       string
	WorkspaceSourceType string

	// PlatformData is injected into data/platform.json.
	PlatformData PlatformData

	// Timeout limits plugin execution.
	Timeout time.Duration

	// Ctx carries cancellation.
	Ctx context.Context

	// Log receives real-time output lines from the plugin.
	// The executor wires this to its addLog function so lines appear
	// in the build log stored in build_jobs.error_log.
	// May be nil — the plugin must nil-check before calling.
	Log LogSink

	// Phase receives build lifecycle markers from the framework.
	// Used by the executor to advance workspace revision status.
	Phase BuildPhaseSink
}

// FrameworkBuildResult mirrors render.BuildResult so Executor can use it uniformly.
type FrameworkBuildResult struct {
	PagesBuilt   int
	SkippedPages int
	Duration     time.Duration
	Warnings     []string
	// OutputDir is the directory where final split output (public/ + protected/)
	// was written.  This is workDir/_output/ — the Executor performs the atomic
	// swap to the live directory after Run() returns.
	OutputDir string
}

// ---------------------------------------------------------------------------
// Run
// ---------------------------------------------------------------------------

// Run executes the full build pipeline for one tenant.
func (f *BuildFramework) Run(req FrameworkBuildRequest) (*FrameworkBuildResult, error) {
	start := time.Now()

	if req.Ctx == nil {
		req.Ctx = context.Background()
	}
	timeout := req.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}

	// Select the first available plugin.
	plugin := f.selectPlugin()
	if plugin == nil {
		return nil, fmt.Errorf("framework: no build plugin available (is hugo installed?)")
	}

	plan, err := f.resolveWorkspacePlan(req)
	if err != nil {
		return nil, fmt.Errorf("framework: resolve workspace plan: %w", err)
	}

	// ── 1. Content export ──────────────────────────────────────────────────
	hugoWorkspace := plan.MaterializedDir
	exportWorkspace := plan.OverlaySourceDir

	contents := f.extractContents(req.PreFetched)
	cats, tags := f.extractTaxonomy(req.PreFetched)
	tiers := f.extractTiers(req.PreFetched)
	routesDoc := routesDocument{}
	accessDoc := accessRulesDocument{}
	if err := resetGeneratedOverlaySource(plan); err != nil {
		return nil, fmt.Errorf("framework: reset overlay source: %w", err)
	}
	if err := resetGeneratedRuntimeSource(plan); err != nil {
		return nil, fmt.Errorf("framework: reset runtime source: %w", err)
	}

	exportOpts := ExportOptions{
		WorkDir:                    exportWorkspace,
		ContentBase:                f.cfg.ContentBase,
		TenantCfg:                  req.TenantCfg,
		Contents:                   contents,
		Categories:                 cats,
		Tags:                       tags,
		Tiers:                      tiers,
		PlatformData:               req.PlatformData,
		BuildReason:                req.BuildReason,
		CurrentWorkspaceRevisionID: req.WorkspaceRevisionID,
		BaseSourceDir:              plan.BaseSourceDir,
		BaseContentDir:             filepath.Join(plan.BaseSourceDir, "content"),
		BaseConfigDir:              filepath.Join(plan.BaseSourceDir, "config"),
	}
	if err := ExportToHugo(exportOpts); err != nil {
		return nil, fmt.Errorf("framework: export to hugo: %w", err)
	}

	// ── 1.4. Copy tenant-persisted static/ ────────────────────────────────
	// Files imported from a Hugo archive's static/ live in
	// data/tenants/<slug>/static/. Copy them into the workspace before
	// fallback injection so they're available to Hugo and don't get
	// overwritten by cms-shell.css (separate path, no collision).
	if f.cfg.TenantFS != nil && req.TenantSlug != "" {
		tenantStatic := filepath.Join(f.cfg.TenantFS.GetDataRoot(), req.TenantSlug, "static")
		if info, err := os.Stat(tenantStatic); err == nil && info.IsDir() {
			if err := copyDirContents(tenantStatic, filepath.Join(plan.OverlaySourceDir, "static")); err != nil {
				if req.Log != nil {
					req.Log(fmt.Sprintf("[framework] warn: tenant static copy: %v", err))
				}
			}
		}
	}

	{
		themeDirForInject := ""
		if workspaceOwnsThemeResolution(plan) {
			themeDirForInject = ""
		} else if req.TenantCfg != nil && req.TenantCfg.ThemeName != "" {
			if f.cfg.TenantFS != nil && req.TenantSlug != "" {
				themeDirForInject = f.cfg.TenantFS.ThemeDir(req.TenantSlug, req.TenantCfg.ThemeName)
			} else {
				themeDirForInject = filepath.Join(f.cfg.ThemesDir, req.TenantCfg.ThemeName)
			}
		}
		injectLog := func(format string, args ...any) {
			if req.Log != nil {
				req.Log(fmt.Sprintf("[fallback] "+format, args...))
			}
		}
		if err := syncBaseSourceFromTheme(plan, themeDirForInject, safeThemeName(req.TenantCfg)); err != nil {
			return nil, fmt.Errorf("framework: sync base source: %w", err)
		}

		// ── 1.6. Merge i18n dictionaries (CMS fallback ∪ theme) ────────────
		// The result feeds Hugo's {{ i18n "key" }} lookup. languages with
		// no theme support are recorded so the post-processor can inject
		// chrome-notice on those pages.
		siteLangs, _, _ := resolveSiteLanguages(req.TenantCfg, "")
		i18nReport, err := MergeI18n(I18nMergeOptions{
			WorkDir:   plan.RuntimeSourceDir,
			ThemeDir:  themeDirForInject,
			SiteLangs: siteLangs,
			Log:       injectLog,
		})
		if err != nil {
			return nil, fmt.Errorf("framework: i18n merge: %w", err)
		}

		// ── 1.7. Generate lang-fallback stubs for missing translations ─────
		_, defaultLang, langPrefix := resolveSiteLanguages(req.TenantCfg, "")
		if _, err := GenerateLangFallbackStubs(LangStubOptions{
			WorkDir:     plan.RuntimeSourceDir,
			SiteLangs:   siteLangs,
			DefaultLang: defaultLang,
			Contents:    contents,
			LangPrefix:  langPrefix,
		}); err != nil {
			return nil, fmt.Errorf("framework: lang stubs: %w", err)
		}

		// ── 1.8. Triad consistency check (home/list/menu reachability) ─────
		// Re-resolve menus to validate against the merged layout set.
		// Auto-built menus pointing nowhere → error; creator menus → warning.
		var triadDiags []Diagnostic
		{
			settings := ""
			if req.TenantCfg != nil {
				settings = req.TenantCfg.Settings
			}
			cats, _ := f.extractTaxonomy(req.PreFetched)
			hasCategories := len(cats) > 0
			var menuCats []CategoryMenuEntry
			for _, c := range cats {
				if c.ShowInMenu {
					menuCats = append(menuCats, CategoryMenuEntry{
						Name:         c.Name,
						Slug:         c.Slug,
						ContentCount: c.ContentCount,
					})
				}
			}
			menus, prov, _ := BuildAllMenus(settings, MenuBuildOptions{
				SiteLangs:             siteLangs,
				DefaultLang:           defaultLang,
				LangPrefix:            langPrefix,
				HasCategories:         hasCategories,
				Categories:            menuCats,
				InjectSystemMenuItems: true,
				LoginURL:              defaultPlatformURL(req.PlatformData.LoginURL, "/_cms/login"),
				RegisterURL:           defaultPlatformURL(req.PlatformData.RegisterURL, "/_cms/register"),
				AccountURL:            "/_cms/account",
			})
			workLayouts := scanThemeLayouts(plan.OverlaySourceDir)
			themeLayouts := scanThemeLayouts(themeDirForInject)
			runtimeLayouts := scanThemeLayouts(filepath.Join(plan.RuntimeSourceDir, "themes", "cms-runtime"))
			allLayouts := MergeLayoutSets(workLayouts, themeLayouts, runtimeLayouts)

			langPrefixes := map[string]string{}
			for _, l := range siteLangs {
				langPrefixes[l] = langPrefix(l)
			}
			triadDiags = ValidateMenuTriad(TriadCheckOptions{
				Menus:        menus,
				Provenance:   prov,
				Layouts:      allLayouts,
				LangPrefixes: langPrefixes,
			})
			for _, d := range triadDiags {
				if req.Log != nil {
					req.Log(fmt.Sprintf("[triad] %s: %s", d.Severity, d.Message))
				}
			}
		}

		// ── 1.9. Persist runtime data for templates and post-processor ─────
		// Runtime metadata must live under data/cms/* so runtime templates,
		// variant synthesis, and diagnostics all share one namespace.
		runtimeData := map[string]interface{}{
			"version":              "1.0",
			"partial_chrome_langs": i18nReport.PartialChromeLangs,
			"site_langs":           siteLangs,
			"default_lang":         defaultLang,
			"diagnostics":          triadDiags,
		}
		runtimeDir := filepath.Join(plan.RuntimeSourceDir, "data", "cms")
		if err := os.MkdirAll(runtimeDir, 0o755); err == nil {
			if data, err := json.MarshalIndent(runtimeData, "", "  "); err == nil {
				_ = os.WriteFile(filepath.Join(runtimeDir, "runtime.json"), data, 0o644)
			}
		}
		routesDoc, accessDoc, err = f.buildContractDocuments(req, plan, contents)
		if err != nil {
			return nil, fmt.Errorf("framework: build contract documents: %w", err)
		}
		if err := f.writeRuntimeOverlayData(req, plan, tiers, routesDoc, accessDoc); err != nil {
			return nil, fmt.Errorf("framework: runtime overlay data: %w", err)
		}
		if err := ensureCMSRuntimeModuleImport(plan.OverlaySourceDir); err != nil {
			return nil, fmt.Errorf("framework: ensure runtime module import in source overlay: %w", err)
		}
		if err := materializeWorkspaceFromSources(plan); err != nil {
			return nil, fmt.Errorf("framework: materialize workspace sources: %w", err)
		}
		routesDoc, accessDoc, err = loadRuntimeContractDocs(plan)
		if err != nil {
			return nil, fmt.Errorf("framework: load runtime contract docs: %w", err)
		}
		reportBuildPhase(req.Phase, workspace.RevisionStatusMaterialized)
	}

	// Diagnostic: log config.yaml content and workspace tree so operators can
	// verify the export without SSH-ing into the server.
	if req.Log != nil {
		req.Log(fmt.Sprintf("[framework] workspace_plan mode=%s revision_id=%v materialized=%s hugo_output=%s final_output=%s manifest_dir=%s",
			plan.BuildInputMode,
			plan.WorkspaceRevisionID,
			plan.MaterializedDir,
			plan.HugoOutputDir,
			plan.FinalOutputDir,
			plan.ManifestDir,
		))
		req.Log("[framework] --- config.yaml ---")
		if cfgBytes, err := os.ReadFile(filepath.Join(hugoWorkspace, "config.yaml")); err == nil {
			for _, line := range strings.Split(string(cfgBytes), "\n") {
				req.Log("[framework] cfg> " + line)
			}
		} else {
			req.Log("[framework] cfg> (not found: " + err.Error() + ")")
		}
		req.Log("[framework] --- config/_default/hugo.yaml ---")
		if cfgBytes, err := os.ReadFile(filepath.Join(hugoWorkspace, "config", "_default", "hugo.yaml")); err == nil {
			for _, line := range strings.Split(string(cfgBytes), "\n") {
				req.Log("[framework] hugo_cfg> " + line)
			}
		} else {
			req.Log("[framework] hugo_cfg> (not found: " + err.Error() + ")")
		}
		req.Log("[framework] --- config/_default/languages.yaml ---")
		if cfgBytes, err := os.ReadFile(filepath.Join(hugoWorkspace, "config", "_default", "languages.yaml")); err == nil {
			for _, line := range strings.Split(string(cfgBytes), "\n") {
				req.Log("[framework] lang_cfg> " + line)
			}
		} else {
			req.Log("[framework] lang_cfg> (not found: " + err.Error() + ")")
		}
		req.Log("[framework] --- workspace tree (depth 3) ---")
		logDirTree(req.Log, hugoWorkspace, hugoWorkspace, 0, 3)
	}

	// ── 2. Plugin.Build ────────────────────────────────────────────────────
	outputDir := plan.HugoOutputDir

	actualThemeName := ""
	themeName := ""
	themeDir := ""
	if !workspaceOwnsThemeResolution(plan) && req.TenantCfg != nil && req.TenantCfg.ThemeName != "" {
		actualThemeName = req.TenantCfg.ThemeName
		themeName = workspaceThemeName(actualThemeName)
		if f.cfg.TenantFS != nil && req.TenantSlug != "" {
			// Tenant copy takes priority; falls back to platform theme automatically.
			// data/tenants/{slug}/themes/{name}  →  themes/{name}
			themeDir = f.cfg.TenantFS.ThemeDir(req.TenantSlug, actualThemeName)
		} else {
			themeDir = filepath.Join(f.cfg.ThemesDir, actualThemeName)
		}
	}

	// Use the tenant's resolved site URL (custom domain or subdomain).
	// The Executor fills this in before calling Run(); fall back to the
	// framework-level BaseURL only if it was somehow left empty.
	baseURL := ""
	if req.TenantCfg != nil && req.TenantCfg.SiteURL != "" {
		baseURL = req.TenantCfg.SiteURL
	} else {
		baseURL = f.cfg.BaseURL
	}

	if req.Log != nil {
		absThemeDir, _ := filepath.Abs(themeDir)
		_, themeExists := os.Stat(absThemeDir)
		req.Log(fmt.Sprintf("[framework] workdir=%s", req.WorkDir))
		req.Log(fmt.Sprintf("[framework] hugo_workspace=%s", hugoWorkspace))
		req.Log(fmt.Sprintf("[framework] themes_dir=%s", f.cfg.ThemesDir))
		req.Log(fmt.Sprintf("[framework] theme_name=%q mounted_theme_name=%q theme_dir=%q theme_dir_abs=%q exists=%v",
			actualThemeName, themeName, themeDir, absThemeDir, themeExists == nil))
		req.Log(fmt.Sprintf("[framework] base_url=%q", baseURL))
	}

	pluginCtx, cancel := context.WithTimeout(req.Ctx, timeout)
	defer cancel()

	pluginResult, err := plugin.Build(PluginBuildContext{
		ContentDir: hugoWorkspace,
		ThemeDir:   themeDir,
		ThemeName:  themeName,
		OutputDir:  outputDir,
		BaseURL:    baseURL,
		TenantID:   req.TenantID,
		TenantSlug: req.TenantSlug,
		PerPage:    perPageOrDefault(req.TenantCfg),
		Timeout:    timeout,
		Ctx:        pluginCtx,
		Log:        req.Log, // thread real-time output back to the executor's addLog
	})
	if err != nil {
		return nil, fmt.Errorf("framework: plugin %q build: %w", plugin.Name(), err)
	}
	reportBuildPhase(req.Phase, workspace.RevisionStatusBuilt)

	// ── 2.5. Legacy HTML compatibility post-processing ─────────────────────
	// Only legacy db_export_legacy builds still rely on generic HTML injection.
	// workspace_overlay builds must expose runtime chrome through explicit
	// runtime overlay templates/components instead of post-build DOM mutation.
	if shouldRunLegacyPostProcess(plan) {
		siteTitle := ""
		if req.TenantCfg != nil {
			siteTitle = req.TenantCfg.Name
		}
		// Derive platform brand name from URL for the credit footer.
		// e.g. "https://app.263x.com" → "263x.com", fallback to "LookingGlass".
		platformName := extractDomainBrand(req.PlatformData.PlatformURL)
		if platformName == "" {
			platformName = "LookingGlass"
		}
		// Keep the pre-rendered notice map available for future opt-in use,
		// but do not inject it into theme HTML anymore.
		noticeByLang := map[string]string{}
		if rtBytes, err := os.ReadFile(filepath.Join(hugoWorkspace, "data", "cms", "runtime.json")); err == nil {
			var rt struct {
				PartialChromeLangs []string `json:"partial_chrome_langs"`
			}
			if json.Unmarshal(rtBytes, &rt) == nil {
				for _, l := range rt.PartialChromeLangs {
					msg := I18nLookup(hugoWorkspace, l, "chrome_partial_translation_notice")
					if msg == "" {
						msg = "The current theme does not fully support this language."
					}
					noticeByLang[l] = DefaultNoticeHTML(msg)
				}
			}
		}

		if _, err := PostProcess(PostProcessOptions{
			PublicDir: outputDir,
			// Menus, auth entrypoints, and language switches are now handed to
			// Hugo directly, so we no longer mutate theme HTML to inject an
			// auth bar, translation notice, or powered-by footer.
			InsertCredit:       false,
			CreditHTML:         DefaultCreditHTML(siteTitle, platformName, req.PlatformData.PlatformURL),
			InsertAuthBar:      false,
			AuthBarHTML:        DefaultAuthBarHTML(req.PlatformData.PlatformURL),
			InjectCSSFramework: true,
			ChromeLangs:        map[string]bool{},
			NoticeHTMLByLang:   noticeByLang,
			Log: func(format string, args ...any) {
				if req.Log != nil {
					req.Log(fmt.Sprintf("[postprocess] "+format, args...))
				}
			},
		}); err != nil {
			// Non-fatal: the build is otherwise complete. Log and continue.
			if req.Log != nil {
				req.Log(fmt.Sprintf("[postprocess] warn: %v", err))
			}
		}
	}

	// ── 3. Paid-content post-processing ────────────────────────────────────
	finalOutputDir := plan.FinalOutputDir
	paidPages, err := f.postProcessPaidContent(outputDir, finalOutputDir, routesDoc, accessDoc)
	if err != nil {
		return nil, fmt.Errorf("framework: paid-content post-process: %w", err)
	}
	if req.Log != nil && len(paidPages) > 0 {
		for p := range paidPages {
			req.Log(fmt.Sprintf("[framework] paid-page detected: %s", p))
		}
	}

	if req.TenantID > 0 {
		buildID := fmt.Sprintf("hugo-%d", time.Now().UnixMilli())
		finalRoutesDoc, finalAccessDoc, err := loadMaterializedContractDocs(plan)
		if err != nil {
			return nil, fmt.Errorf("framework: load materialized contract docs: %w", err)
		}
		if err := f.writeAccessArtifacts(req, plan, finalRoutesDoc, finalAccessDoc, themeName, buildID, pluginResult.TemplateMetrics); err != nil && req.Log != nil {
			req.Log(fmt.Sprintf("[framework] warn: write access artifacts: %v", err))
		}
	}
	reportBuildPhase(req.Phase, workspace.RevisionStatusVerified)

	return &FrameworkBuildResult{
		PagesBuilt:   pluginResult.PagesBuilt,
		SkippedPages: pluginResult.Quarantined,
		Duration:     time.Since(start),
		Warnings:     pluginResult.Warnings,
		OutputDir:    finalOutputDir,
	}, nil
}

func reportBuildPhase(sink BuildPhaseSink, phase string) {
	if sink == nil || strings.TrimSpace(phase) == "" {
		return
	}
	sink(phase)
}

func shouldRunLegacyPostProcess(plan *BuildWorkspacePlan) bool {
	if plan == nil {
		return true
	}
	return normalizeBuildInputMode(plan.BuildInputMode) == BuildInputModeLegacy
}

// ---------------------------------------------------------------------------
// Paid-content post-processing
// ---------------------------------------------------------------------------

// paidStartRE / paidEndRE mark the boundaries of gated content blocks.
// Primary markers: <cms-paid-start></cms-paid-start> / <cms-paid-end></cms-paid-end>
// (custom elements survive Hugo --minify which strips HTML comments).
// Also matches legacy HTML comment forms for backward compatibility.
var (
	paidStartRE = regexp.MustCompile(`(?i)(?:<cms-paid-start\b[^>]*>\s*</cms-paid-start>|<!--\s*(?:paid-content-start|paid(?:_once)?)(?:\s+\w+=\S+)*\s*-->)`)
	paidEndRE   = regexp.MustCompile(`(?i)(?:<cms-paid-end\b[^>]*>\s*</cms-paid-end>|<!--\s*/(?:paid(?:_once)?)\s*-->|<!--\s*(?:paid-content-end)\s*-->)`)
)

// postProcessPaidContent walks srcDir and writes the split output to dstDir:
//
//	dstDir/public/<rel>    ← all pages (paid blocks blurred)
//	dstDir/protected/<rel> ← pages that had paid blocks (full content)
//
// Pages without paid markers are written only to public/.
// postProcessPaidContent returns paidPages: a set of relative file paths
// (e.g. "posts/hello/index.html") that contained paid markers and were split
// into public (blurred) and protected (full) variants.
func (f *BuildFramework) postProcessPaidContent(srcDir, dstDir string, routes routesDocument, access accessRulesDocument) (paidPages map[string]bool, err error) {
	plan, err := buildVariantPlan(srcDir, routes, access)
	if err != nil {
		return nil, err
	}
	return f.synthesizeVariantPlan(srcDir, dstDir, plan)
}

func buildVariantPlan(srcDir string, routes routesDocument, access accessRulesDocument) (map[string]variantRoutePlan, error) {
	plan := make(map[string]variantRoutePlan)
	contractByRel := buildVariantContracts(routes, access)
	err := filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(strings.ToLower(path), ".html") {
			return nil
		}

		rel, relErr := filepath.Rel(srcDir, path)
		if relErr != nil {
			return relErr
		}
		relSlash := filepath.ToSlash(rel)
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}

		html := string(data)
		hasInlineMarkers := hasPaidMarkers(html)
		contract := contractByRel[relSlash]

		mode := variantModePublicOnly
		switch {
		case contract.Mode == variantModeFullPageBlur:
			mode = variantModeFullPageBlur
		case contract.Mode == variantModeMixedBlocks || hasInlineMarkers:
			mode = variantModeMixedBlocks
		}

		plan[relSlash] = variantRoutePlan{
			RelPath:             relSlash,
			Mode:                mode,
			ExpectedMode:        contract.Mode,
			AccessMode:          contract.AccessMode,
			HasInlineMarkers:    hasInlineMarkers,
			ExpectedBlockGating: contract.ExpectedBlockGating,
		}
		return nil
	})
	return plan, err
}

func (f *BuildFramework) synthesizeVariantPlan(srcDir, dstDir string, plan map[string]variantRoutePlan) (paidPages map[string]bool, err error) {
	publicDir := filepath.Join(dstDir, "public")
	protectedFullDir := filepath.Join(dstDir, "protected", "full")
	protectedBlurDir := filepath.Join(dstDir, "protected", "blur")

	blurCfg := f.cfg.BlurConfig
	if blurCfg.PreviewChars == 0 {
		blurCfg = blur.DefaultConfig()
	}

	paidPages = make(map[string]bool)

	walkErr := filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		rel, _ := filepath.Rel(srcDir, path)

		if d.IsDir() {
			if mkErr := os.MkdirAll(filepath.Join(publicDir, rel), 0o755); mkErr != nil {
				return mkErr
			}
			return nil
		}

		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}

		// Only post-process HTML files.
		if !strings.HasSuffix(strings.ToLower(path), ".html") {
			// Non-HTML (CSS, JS, images …) → copy to public only.
			return writeFile(filepath.Join(publicDir, rel), data)
		}

		html := string(data)
		relSlash := filepath.ToSlash(rel)
		routePlan, ok := plan[relSlash]
		if !ok || routePlan.Mode == variantModePublicOnly {
			// Fully public — publish as-is.
			return writeFile(filepath.Join(publicDir, rel), data)
		}

		// This page needs blur/full split.
		paidPages[relSlash] = true

		// Build the blurred version.
		var blurred string
		if routePlan.Mode == variantModeMixedBlocks {
			if routePlan.HasInlineMarkers {
				// Inline paid blocks → blur only the marked sections.
				blurred = splitAndBlur(html, blurCfg)
			} else {
				// Contract says this page has gated blocks, but the rendered HTML
				// lost the inline markers. Fail closed: blur the whole page rather
				// than leaking paid content into the public variant.
				blockCfg := blurCfg
				blockCfg.PreviewChars = 0
				blurred = blur.HTML(html, blockCfg)
			}
		} else {
			// DB-level protection (login_required / subscribers_only / tier_required)
			// → blur the entire article body with a preview.
			blurred = blur.HTML(html, blurCfg)
		}

		if err := writeFile(filepath.Join(publicDir, rel), []byte(blurred)); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(protectedBlurDir, filepath.Dir(rel)), 0o755); err != nil {
			return err
		}
		if err := writeFile(filepath.Join(protectedBlurDir, rel), []byte(blurred)); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(protectedFullDir, filepath.Dir(rel)), 0o755); err != nil {
			return err
		}
		return writeFile(filepath.Join(protectedFullDir, rel), data)
	})
	return paidPages, walkErr
}

type variantMode string

const (
	variantModePublicOnly   variantMode = "public_only"
	variantModeFullPageBlur variantMode = "full_page_blur"
	variantModeMixedBlocks  variantMode = "mixed_blocks"
)

type variantRoutePlan struct {
	RelPath             string
	Mode                variantMode
	ExpectedMode        variantMode
	AccessMode          string
	HasInlineMarkers    bool
	ExpectedBlockGating bool
}

type variantRouteContract struct {
	RelPath             string
	Mode                variantMode
	AccessMode          string
	ExpectedBlockGating bool
}

func buildVariantContracts(routes routesDocument, access accessRulesDocument) map[string]variantRouteContract {
	contracts := make(map[string]variantRouteContract, len(routes.Routes))
	rulesByID := make(map[string]accessRuleRecord, len(access.Rules))
	rulesByPath := make(map[string]accessRuleRecord, len(access.Rules))
	for _, rule := range access.Rules {
		rulesByID[rule.RuleID] = rule
		rulesByPath[rule.RoutePath] = rule
	}
	for _, route := range routes.Routes {
		if route.RouteKind != "content" || strings.TrimSpace(route.PublicPath) == "" {
			continue
		}
		relPath := strings.TrimPrefix(filepath.ToSlash(route.PublicPath), "public/")
		rule, ok := rulesByID[route.RouteID]
		if !ok {
			rule = rulesByPath[route.RoutePath]
		}
		contractMode := variantModePublicOnly
		switch rule.PageAccess.Mode {
		case "login_required", "subscription_required", "tier_required", "paid_once":
			contractMode = variantModeFullPageBlur
		case "mixed_blocks":
			contractMode = variantModeMixedBlocks
		}
		contracts[relPath] = variantRouteContract{
			RelPath:             relPath,
			Mode:                contractMode,
			AccessMode:          rule.PageAccess.Mode,
			ExpectedBlockGating: len(rule.Blocks) > 0,
		}
	}
	return contracts
}

// hasPaidMarkers returns true when the HTML contains at least one paid block.
func hasPaidMarkers(html string) bool {
	return paidStartRE.MatchString(html) && paidEndRE.MatchString(html)
}

// splitAndBlur replaces every paid block with its blurred equivalent
// and appends a CTA overlay prompting login/subscribe.
// Content outside paid markers is preserved verbatim.
func splitAndBlur(html string, blurCfg blur.Config) string {
	var buf bytes.Buffer
	rest := html
	for {
		startLoc := paidStartRE.FindStringIndex(rest)
		if startLoc == nil {
			buf.WriteString(rest)
			break
		}
		// Write content before marker (including the marker itself).
		buf.WriteString(rest[:startLoc[1]])
		rest = rest[startLoc[1]:]

		endLoc := paidEndRE.FindStringIndex(rest)
		if endLoc == nil {
			// Unclosed marker — write remaining as-is.
			buf.WriteString(rest)
			break
		}
		// Blur the paid block content.
		// Use PreviewChars=0: the free preview is the content *before* the
		// paid marker; everything inside the marker must be fully obfuscated.
		paidBlock := rest[:endLoc[0]]
		blockCfg := blurCfg
		blockCfg.PreviewChars = 0
		buf.WriteString(blur.HTML(paidBlock, blockCfg))
		// Inject CTA overlay after the blurred content, before the end marker.
		buf.WriteString(paidBlockCTA)
		// Write closing marker and advance.
		buf.WriteString(rest[endLoc[0]:endLoc[1]])
		rest = rest[endLoc[1]:]
	}
	return buf.String()
}

// paidBlockCTA is the HTML snippet injected after blurred paid content.
// Uses relative URLs so the router's auth pages handle it on any domain.
// Self-contained CSS — no dependency on the theme's stylesheet.
const paidBlockCTA = `<div class="cms-paid-cta" style="position:relative;text-align:center;padding:2.5rem 1rem 2rem;margin:1rem 0;background:linear-gradient(180deg,rgba(255,255,255,0) 0%,rgba(255,255,255,.95) 30%,#fff 100%)">
  <div style="display:inline-flex;align-items:center;gap:.5rem;margin-bottom:1rem;color:#6b6b6b;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif">
    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="11" width="18" height="11" rx="2" ry="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/></svg>
    <span style="font-size:.85rem">以下内容需要订阅后查看</span>
  </div>
  <div style="display:flex;gap:.75rem;justify-content:center;flex-wrap:wrap;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif">
    <a href="/_cms/subscribe" style="display:inline-block;padding:.6rem 1.75rem;background:#1a8917;color:#fff;border-radius:99px;text-decoration:none;font-size:.9rem;font-weight:600;transition:background .15s">订阅解锁</a>
    <a href="/_cms/login" style="display:inline-block;padding:.6rem 1.75rem;background:transparent;color:#292929;border:1px solid #e6e6e6;border-radius:99px;text-decoration:none;font-size:.9rem;font-weight:500;transition:border-color .15s">已有账号？登录</a>
  </div>
</div>`

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// selectPlugin returns the first available plugin, or nil.
func (f *BuildFramework) selectPlugin() BuildPlugin {
	for _, p := range f.plugins {
		if p.Available() {
			return p
		}
	}
	return nil
}

// extractContents converts PreFetchedData into render.ContentRecord slice.
func (f *BuildFramework) extractContents(pf *render.PreFetchedData) []render.ContentRecord {
	if pf == nil {
		return nil
	}
	return pf.Contents
}

// extractTaxonomy extracts category and tag metadata from pre-fetched data.
func (f *BuildFramework) extractTaxonomy(pf *render.PreFetchedData) ([]CategoryMeta, []TagMeta) {
	if pf == nil {
		return nil, nil
	}
	cats := make([]CategoryMeta, 0, len(pf.Categories))
	for _, c := range pf.Categories {
		cats = append(cats, CategoryMeta{Name: c.Name, Slug: c.Slug, ContentCount: c.Count, ShowInMenu: c.ShowInMenu})
	}
	tags := make([]TagMeta, 0, len(pf.Tags))
	for _, t := range pf.Tags {
		tags = append(tags, TagMeta{Name: t.Name, Slug: t.Slug})
	}
	return cats, tags
}

// extractTiers converts TierLevels map into a sorted TierMeta slice for tiers.json.
func (f *BuildFramework) extractTiers(pf *render.PreFetchedData) []TierMeta {
	if pf == nil || len(pf.TierLevels) == 0 {
		return []TierMeta{}
	}
	tiers := make([]TierMeta, 0, len(pf.TierLevels))
	for slug, level := range pf.TierLevels {
		tiers = append(tiers, TierMeta{
			Slug:      slug,
			Name:      slug, // display name not in PreFetchedData; slug is the fallback
			TierLevel: level,
		})
	}
	return tiers
}

// isProtectedContent returns true when the content record requires access
// control — i.e. the router must gate it behind an auth/subscription check.
func isProtectedContent(c render.ContentRecord) bool {
	return contentpolicy.ProtectionFor(c.Visibility).Protected || c.RequiredTier != ""
}

// resolveMaxTierLevel looks up the numeric tier level for c.RequiredTier in
// the pre-fetched tier map. Falls back to 1 (any paid tier) when the tier
// is not found, to fail safe (over-protect rather than under-protect).
func (f *BuildFramework) resolveMaxTierLevel(c render.ContentRecord, pf *render.PreFetchedData) uint {
	if c.RequiredTier == "" || pf == nil {
		return 0
	}
	if level, ok := pf.TierLevels[c.RequiredTier]; ok {
		return level
	}
	return 1 // unknown tier — default to first paid level
}

func perPageOrDefault(tc *render.TenantBuildConfig) int {
	if tc != nil && tc.PerPage > 0 {
		return tc.PerPage
	}
	return 10
}

// writeFile writes data to path, creating parent directories as needed.
func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// copyDirContents recursively copies srcDir's contents into dstDir,
// preserving directory structure. Existing destination files are
// overwritten so re-imports don't leave stale artefacts.
//
// Used for tenant static/ injection (build pipeline §1.4).
func copyDirContents(srcDir, dstDir string) error {
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return err
	}
	return filepath.WalkDir(srcDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, relErr := filepath.Rel(srcDir, path)
		if relErr != nil {
			return relErr
		}
		dst := filepath.Join(dstDir, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		return os.WriteFile(dst, body, 0o644)
	})
}

// logDirTree writes a lightweight directory tree (up to maxDepth levels) to log.
// root is stripped from printed paths for readability.
func logDirTree(log LogSink, root, dir string, depth, maxDepth int) {
	if depth >= maxDepth {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	indent := strings.Repeat("  ", depth)
	for _, e := range entries {
		rel, _ := filepath.Rel(root, filepath.Join(dir, e.Name()))
		if e.IsDir() {
			log("[framework] tree  " + indent + rel + "/")
			logDirTree(log, root, filepath.Join(dir, e.Name()), depth+1, maxDepth)
		} else {
			info, _ := e.Info()
			size := int64(0)
			if info != nil {
				size = info.Size()
			}
			log(fmt.Sprintf("[framework] tree  %s%s (%d B)", indent, rel, size))
		}
	}
}

// extractDomainBrand extracts the registrable domain from a URL for
// display as a brand name.  "https://app.263x.com/foo" → "263x.com".
func extractDomainBrand(rawURL string) string {
	if rawURL == "" {
		return ""
	}
	u, err := neturl.Parse(rawURL)
	if err != nil || u.Host == "" {
		return ""
	}
	host := u.Hostname() // strip port
	parts := strings.Split(host, ".")
	if len(parts) <= 2 {
		return host // e.g. "263x.com"
	}
	// strip subdomain: "app.263x.com" → "263x.com"
	return strings.Join(parts[len(parts)-2:], ".")
}
