package build

import (
	"cms/internal/render"
	tmpl "cms/internal/template"
	"cms/internal/workspace"
	"cms/pkg/gitrepo"
	"cms/pkg/mq"
	"cms/pkg/tenantfs"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/go-git/go-git/v5/plumbing"
	gittransport "github.com/go-git/go-git/v5/plumbing/transport"
	"gorm.io/gorm"
)

// Executor handles a single build job.
type Executor struct {
	db             *gorm.DB
	repoBasePath   string
	outputBase     string
	contentBase    string
	themesDir      string
	baseURL        string // platform site root URL (e.g. "https://example.com")
	siteScheme     string // "https" or "http" — derived from baseURL
	platformURL    string // platform frontend URL (e.g. "https://app.example.com")
	platformDomain string // raw root domain, e.g. "263x.com"
	cookieDomain   string // cookie Domain attr for cross-subdomain auth (e.g. ".263x.com")
	buildTimeout   time.Duration
	workerID       string
	notifier       *Notifier
	tenantFS       *tenantfs.Manager
	workspaceSvc   *workspace.Service
	// framework is the plugin-based build pipeline used when ThemeEngine == "hugo".
	// It is lazily created on first use so the Hugo binary check happens at build
	// time, not at startup.
	framework *BuildFramework
}

// ExecutorConfig holds configuration for the Executor.
type ExecutorConfig struct {
	DB             *gorm.DB
	RepoBasePath   string
	OutputBase     string
	ContentBase    string
	ThemesDir      string
	BaseURL        string // site root URL — passed through to SSG builder
	PlatformURL    string // platform frontend URL — passed through to SSG builder
	PlatformDomain string // root domain for cross-subdomain cookie sharing, e.g. "example.com"
	BuildTimeout   time.Duration
	WorkerID       string
	TenantFS       *tenantfs.Manager
	WorkspaceSvc   *workspace.Service
	// Hugo holds configuration for the Hugo build plugin.
	// Zero value uses defaults (hugo resolved via $PATH, no extra args).
	Hugo HugoConfig
}

// NewExecutor creates a new Executor.
func NewExecutor(cfg ExecutorConfig) *Executor {
	contentBase := cfg.ContentBase
	if strings.TrimSpace(contentBase) == "" {
		contentBase = "./content-files"
	}

	// Derive cookie domain: ".example.com" so all platform subdomains share the auth cookie.
	rawPlatformDomain := strings.ToLower(strings.TrimSpace(cfg.PlatformDomain))
	cookieDomain := ""
	if rawPlatformDomain != "" {
		cookieDomain = "." + rawPlatformDomain
	}

	// Extract URL scheme from BaseURL so we can build tenant subdomain URLs.
	siteScheme := "https"
	if strings.HasPrefix(strings.ToLower(cfg.BaseURL), "http://") {
		siteScheme = "http"
	}

	framework := NewBuildFramework(FrameworkConfig{
		ContentBase:  contentBase,
		ThemesDir:    cfg.ThemesDir,
		BaseURL:      cfg.BaseURL,
		PlatformURL:  cfg.PlatformURL,
		CookieDomain: cookieDomain,
		HugoCfg:      cfg.Hugo,
		TenantFS:     cfg.TenantFS,
	})

	return &Executor{
		db:             cfg.DB,
		repoBasePath:   cfg.RepoBasePath,
		outputBase:     cfg.OutputBase,
		contentBase:    contentBase,
		themesDir:      cfg.ThemesDir,
		baseURL:        cfg.BaseURL,
		siteScheme:     siteScheme,
		platformURL:    cfg.PlatformURL,
		platformDomain: rawPlatformDomain,
		cookieDomain:   cookieDomain,
		buildTimeout:   cfg.BuildTimeout,
		workerID:       cfg.WorkerID,
		notifier:       NewNotifier(cfg.DB),
		tenantFS:       cfg.TenantFS,
		workspaceSvc:   cfg.WorkspaceSvc,
		framework:      framework,
	}
}

// Execute runs a single build job.
func (e *Executor) Execute(ctx context.Context, msg mq.BuildMessage) error {
	start := time.Now()
	buildLogs := make([]string, 0, 24)
	previewBuild := strings.EqualFold(strings.TrimSpace(msg.Reason), "preview")
	addLog := func(format string, args ...interface{}) {
		line := fmt.Sprintf(format, args...)
		ts := time.Now().Format("2006-01-02 15:04:05")
		buildLogs = append(buildLogs, fmt.Sprintf("[%s] %s", ts, line))
	}

	// Update DB status to running
	dbRes := e.db.Model(&BuildJob{}).Where("id = ?", msg.BuildJobID).Updates(map[string]interface{}{
		"status":     StatusRunning,
		"worker_id":  e.workerID,
		"started_at": time.Now(),
		"error_log":  "",
		"error_file": nil,
		"error_line": nil,
	})
	if dbRes.Error != nil {
		log.Printf("[build] WARNING: failed to set job %d to running: %v", msg.BuildJobID, dbRes.Error)
	} else if dbRes.RowsAffected == 0 {
		log.Printf("[build] WARNING: job %d not found in DB (0 rows updated for running status)", msg.BuildJobID)
	}
	addLog("build started: tenant=%d reason=%s full_rebuild=%v content_ids=%d", msg.TenantID, msg.Reason, msg.FullRebuild, len(msg.ContentIDs))
	if err := e.hydrateBuildMessage(&msg); err != nil {
		addLog("build context hydrate failed: %v", err)
		return e.fail(msg, start, fmt.Errorf("加载构建上下文失败: %w", err), buildLogs)
	}
	// Serialize builds that share the same revision directory. Without this,
	// concurrent builds of one revision delete/recreate materialized/ and overlay
	// dirs under each other. Different revisions still run in parallel.
	buildLockKey := fmt.Sprintf("tenant-%d", msg.TenantID)
	if msg.WorkspaceRevisionID != nil && *msg.WorkspaceRevisionID > 0 {
		buildLockKey = fmt.Sprintf("revision-%d", *msg.WorkspaceRevisionID)
	}
	unlockBuild, lockErr := e.lockBuild(buildLockKey)
	if lockErr != nil {
		return e.fail(msg, start, fmt.Errorf("获取构建锁失败: %w", lockErr), buildLogs)
	}
	defer unlockBuild()
	if err := e.updateWorkspaceRevisionStatus(ctx, msg.WorkspaceRevisionID, workspace.RevisionStatusBuilding); err != nil {
		addLog("workspace revision status update failed: %v", err)
	}

	// Load tenant config — prefer pre-fetched payload (no DB query needed).
	var tenantCfg *render.TenantBuildConfig
	if msg.Payload != nil && msg.Payload.Tenant != nil {
		t := msg.Payload.Tenant
		tenantCfg = &render.TenantBuildConfig{
			TenantID: t.TenantID, Slug: t.Slug, Name: t.Name, Tagline: t.Tagline,
			Description: t.Description, LogoURL: t.LogoURL, FaviconURL: t.FaviconURL,
			CoverURL: t.CoverURL, AccentColor: t.AccentColor, Language: t.Language,
			PerPage: t.PerPage, ThemeMode: t.ThemeMode, ThemeEngine: t.ThemeEngine,
			ThemeName: t.ThemeName, ThemeID: t.ThemeID, ThemeParams: t.ThemeParams,
			CustomCSS: t.CustomCSS, Settings: t.Settings, SiteURL: t.SiteURL,
		}
		addLog("tenant config from payload: slug=%s theme=%s per_page=%d", tenantCfg.Slug, tenantCfg.ThemeName, tenantCfg.PerPage)
	} else {
		var err error
		tenantCfg, err = e.loadTenantConfig(msg.TenantID)
		if err != nil {
			return e.fail(msg, start, fmt.Errorf("加载租户配置失败: %w", err), buildLogs)
		}
		addLog("tenant config from db: slug=%s theme=%s per_page=%d", tenantCfg.Slug, tenantCfg.ThemeName, tenantCfg.PerPage)
	}
	// Resolve SiteURL: the canonical URL Hugo will use as --baseURL.
	// Priority: (1) active primary custom domain from DB, (2) platform subdomain,
	// (3) leave empty — Hugo will default to "/" (relative URLs).
	//
	// NOTE: do NOT fall back to "/@slug" — Hugo requires an absolute URL or "/".
	// The "/@slug" prefix is a reverse-proxy routing concern; Hugo must not know
	// about it. Configure platform_domain in server config to get proper subdomains.
	siteURLSource := "db:custom_domain"
	if tenantCfg.SiteURL == "" && tenantCfg.Slug != "" {
		if e.platformDomain != "" {
			tenantCfg.SiteURL = e.siteScheme + "://" + tenantCfg.Slug + "." + e.platformDomain
			siteURLSource = "subdomain:" + e.platformDomain
		} else {
			// PlatformDomain not configured; leave SiteURL empty.
			// Hugo will use "/" (relative) so internal links still work.
			// Set platform_domain in server config to get absolute subdomain URLs.
			siteURLSource = "fallback:empty(configure platform_domain)"
		}
	}
	addLog("tenant site_url=%q (source=%s)", tenantCfg.SiteURL, siteURLSource)
	addLog("build paths: output_base=%s content_base=%s", e.outputBase, e.contentBase)

	workDir, cleanup, err := e.prepareWorkDir(msg, addLog)
	if err != nil {
		return e.fail(msg, start, err, buildLogs)
	}
	defer cleanup()

	// Build SSG with timeout and panic recovery
	buildCtx, buildCancel := context.WithTimeout(ctx, e.buildTimeout)
	defer buildCancel()
	addLog("ssg build started")

	result, err := e.runBuild(buildCtx, workDir, msg, tenantCfg, addLog)
	if err != nil {
		return e.fail(msg, start, err, buildLogs)
	}
	if result != nil && len(result.Errors) > 0 {
		for _, w := range result.Errors {
			addLog("build warning: %s", w)
		}
	}
	addLog("ssg build finished")

	// Atomic swap output directory
	buildOutputRoot := workDir
	if result != nil && strings.TrimSpace(result.OutputDir) != "" {
		buildOutputRoot = result.OutputDir
	}
	buildArtifacts, artifactsErr := e.readBuildArtifacts(buildOutputRoot)
	if artifactsErr != nil {
		addLog("build artifacts read failed: %v", artifactsErr)
	}
	// Safety valve: never deploy a site whose content set collapsed to zero while
	// the tenant still has published articles. A revision/scope bug must not be
	// able to replace a working site with an empty one (which turns every list
	// page into a 404).
	if !previewBuild && msg.TenantID > 0 && msg.Payload != nil && len(msg.Payload.Contents) == 0 && e.tenantHasPublishedContent(ctx, msg.TenantID) {
		return e.fail(msg, start, fmt.Errorf("拒绝部署空站点：构建内容数为 0，但该站点仍有已发布文章（可能是 revision 作用域异常）"), buildLogs)
	}
	// Collapse guard: a build that renders only a fraction of the expected pages
	// (e.g. 10 articles collapse to 1) is as broken as an empty site. Refuse to
	// swap it live instead of deleting most of the site.
	if !previewBuild && msg.TenantID > 0 && msg.Payload != nil {
		expected := len(msg.Payload.Contents)
		skipped := 0
		if result != nil {
			skipped = result.SkippedPages
		}
		if expected >= 2 && skipped > 0 && skipped*2 >= expected {
			return e.fail(msg, start, fmt.Errorf(
				"拒绝部署内容严重缺失的站点：%d 篇已发布内容中 %d 篇渲染失败被跳过", expected, skipped), buildLogs)
		}
	}

	// If a newer revision/generation already went live while this build was
	// running, do not overwrite it with older output (concurrent builds finish out
	// of order). The superseded check, the atomic swap and the revision pointer
	// update are serialized under one per-site lock so the on-disk output and the
	// active_revision_id can never diverge.
	superseded := false
	if !previewBuild {
		unlock, lockErr := e.lockOutputSwap(tenantCfg.Slug)
		if lockErr != nil {
			return e.fail(msg, start, fmt.Errorf("获取发布锁失败: %w", lockErr), buildLogs)
		}
		defer unlock()

		superseded = e.revisionSuperseded(ctx, msg.TenantID, msg.WorkspaceRevisionID) || e.buildSuperseded(msg)
		if superseded {
			addLog("build superseded: a newer revision/generation is already live; skipping output swap and publish")
		} else if err := e.atomicSwapLocked(tenantCfg.Slug, buildOutputRoot); err != nil {
			return e.fail(msg, start, fmt.Errorf("输出目录替换失败: %w", err), buildLogs)
		} else {
			addLog("output swap completed")
		}
	} else {
		if err := e.persistPreviewOutput(tenantCfg.Slug, buildOutputRoot, msg.WorkspaceRevisionID); err != nil {
			addLog("preview output persist failed: %v", err)
			return e.fail(msg, start, fmt.Errorf("预览输出持久化失败: %w", err), buildLogs)
		}
		addLog("preview build: skipped live output swap")
	}

	// If this build was cancelled, or a newer generation has been enqueued, do
	// not mark the job successful: leaving it non-terminal lets the newer message
	// run (marking success here would make that newer message look like a
	// duplicate and be skipped).
	if !previewBuild {
		if status, gen, ok := e.buildJobMeta(msg); ok {
			if status == StatusCancelled {
				addLog("build cancelled during execution; not marking success")
				return nil
			}
			if msg.Generation > 0 && gen > msg.Generation && status != StatusSuccess {
				addLog("build superseded by newer generation %d; leaving job for the newer message", gen)
				return nil
			}
		}
	}

	// Mark success
	duration := time.Since(start)
	durationMs := uint(duration.Milliseconds())
	now := time.Now()
	commitHash := msg.CommitHash
	pagesBuilt := 0
	if result != nil {
		pagesBuilt = result.PagesBuilt
	}
	addLog("build success: pages=%d duration_ms=%d", pagesBuilt, durationMs)
	updates := map[string]interface{}{
		"status":           StatusSuccess,
		"manifest_version": 2,
		"pages_built":      pagesBuilt,
		"output_commit":    commitHash,
		"duration_ms":      durationMs,
		"finished_at":      now,
		"error_log":        strings.Join(buildLogs, "\n"),
	}
	if buildArtifacts != nil {
		if buildArtifacts.SummaryJSON != nil {
			updates["render_summary_json"] = *buildArtifacts.SummaryJSON
		}
		if buildArtifacts.WorkspaceHash != nil {
			updates["workspace_hash"] = *buildArtifacts.WorkspaceHash
		}
	}
	dbRes2 := e.db.Model(&BuildJob{}).Where("id = ?", msg.BuildJobID).Updates(updates)
	if dbRes2.Error != nil {
		log.Printf("[build] WARNING: failed to mark job %d as success: %v", msg.BuildJobID, dbRes2.Error)
	} else if dbRes2.RowsAffected == 0 {
		log.Printf("[build] WARNING: job %d not found in DB (0 rows updated for success status)", msg.BuildJobID)
	}
	if err := e.updateWorkspaceRevisionArtifacts(ctx, msg.WorkspaceRevisionID, buildArtifacts); err != nil {
		addLog("workspace revision artifact update failed: %v", err)
	}
	if !superseded {
		finalRevisionStatus := workspace.RevisionStatusPublished
		if previewBuild {
			finalRevisionStatus = workspace.RevisionStatusPreviewed
		}
		if err := e.updateWorkspaceRevisionStatus(ctx, msg.WorkspaceRevisionID, finalRevisionStatus); err != nil {
			addLog("workspace revision final status update failed (%s): %v", finalRevisionStatus, err)
		}
	} else if err := e.updateWorkspaceRevisionStatus(ctx, msg.WorkspaceRevisionID, workspace.RevisionStatusBuilt); err != nil {
		// Leave the superseded revision in a terminal built state, not "building".
		addLog("workspace revision superseded status update failed: %v", err)
	}
	if err := e.syncImportExecutionSuccess(ctx, msg, buildArtifacts); err != nil {
		addLog("import execution success sync failed: %v", err)
	}

	e.notifier.NotifySuccess(msg.TenantID, msg.BuildJobID, uint(pagesBuilt), durationMs)
	log.Printf("[build] job %d tenant %d success: %d pages in %v", msg.BuildJobID, msg.TenantID, pagesBuilt, duration)

	return nil
}

func (e *Executor) runBuild(ctx context.Context, workDir string, msg mq.BuildMessage, tenantCfg *render.TenantBuildConfig, addLog func(string, ...interface{})) (result *render.BuildResult, err error) {
	// Route Hugo-engine tenants through the plugin framework.
	if tenantCfg != nil && tenantCfg.ThemeEngine == "hugo" {
		return e.runBuildFramework(ctx, workDir, msg, tenantCfg, addLog)
	}

	// ── GoEngine (SSGBuilder) path ─────────────────────────────────────────
	type buildOut struct {
		result *render.BuildResult
		err    error
	}

	ch := make(chan buildOut, 1)

	go func() {
		defer func() {
			if r := recover(); r != nil {
				ch <- buildOut{nil, fmt.Errorf("构建过程发生严重错误: %v", r)}
			}
		}()

		// Determine themes dir: use repo templates if they exist, otherwise global themes
		templatesDir := filepath.Join(workDir, "templates")
		if _, statErr := os.Stat(templatesDir); os.IsNotExist(statErr) {
			templatesDir = e.themesDir
		}

		outputDir := filepath.Join(workDir, "_output")
		if err := os.MkdirAll(outputDir, 0o755); err != nil {
			ch <- buildOut{nil, fmt.Errorf("create output dir: %w", err)}
			return
		}

		// Convert MQ payload to render.PreFetchedData so the SSGBuilder does
		// not need any DB queries for content, categories, tags or tier info.
		var preFetched *render.PreFetchedData
		if msg.Payload != nil {
			preFetched = mqPayloadToPreFetched(msg.Payload)
			e.applyCurationParams(preFetched, msg.TenantID)
		}

		// BaseURL is the site root (e.g. "https://example.com"); SSGBuilder
		// appends "/@<slug>" to produce the final tenant-scoped URL.
		ssgCfg := &render.SSGConfig{
			ThemesDir:    templatesDir,
			ActiveTheme:  tenantCfg.ThemeName,
			OutputDir:    outputDir,
			BaseURL:      e.baseURL,
			PlatformURL:  e.platformURL,
			CookieDomain: e.cookieDomain,
			ContentDir:   e.contentBase,
			PerPage:      tenantCfg.PerPage,
			TenantID:     msg.TenantID,
			TenantSlug:   tenantCfg.Slug,
			TenantFS:     e.tenantFS,
			TenantCfg:    tenantCfg,
			PreFetched:   preFetched,
		}

		builder := render.NewSSGBuilder(e.db, ssgCfg)
		res, buildErr := builder.Build(render.BuildRequest{
			TenantID:    msg.TenantID,
			ContentIDs:  msg.ContentIDs,
			FullRebuild: msg.FullRebuild,
		})

		ch <- buildOut{res, buildErr}
	}()

	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("构建超时 (超过 %v)", e.buildTimeout)
	case r := <-ch:
		return r.result, r.err
	}
}

// runBuildFramework dispatches a build to the BuildFramework (Hugo plugin path).
// It adapts the result to *render.BuildResult so the rest of Execute() is unchanged.
// addLog is the executor's timestamped log sink — Hugo's stderr is streamed into
// it line-by-line via LogSink so every line appears in build_jobs.error_log.
func (e *Executor) runBuildFramework(ctx context.Context, workDir string, msg mq.BuildMessage, tenantCfg *render.TenantBuildConfig, addLog func(string, ...interface{})) (*render.BuildResult, error) {
	var preFetched *render.PreFetchedData
	if msg.Payload != nil {
		preFetched = mqPayloadToPreFetched(msg.Payload)
		e.applyCurationParams(preFetched, msg.TenantID)
	}

	platformData := PlatformData{
		PlatformURL:  e.platformURL,
		LoginURL:     "/_cms/login",
		RegisterURL:  "/_cms/register",
		SubscribeURL: "/_cms/subscribe",
		CookieDomain: e.cookieDomain,
		TenantSlug:   tenantCfg.Slug,
	}

	// Wrap addLog as a LogSink so Hugo's stdout/stderr streams into the build log.
	logSink := LogSink(func(line string) {
		addLog("%s", line)
	})
	phaseSink := BuildPhaseSink(func(phase string) {
		if err := e.updateWorkspaceRevisionStatus(ctx, msg.WorkspaceRevisionID, phase); err != nil {
			addLog("workspace revision phase update failed (%s): %v", phase, err)
			return
		}
		addLog("workspace revision phase -> %s", phase)
	})
	workspaceMode, workspaceSourceType, workspaceErr := e.lookupWorkspaceBuildContext(ctx, msg.TenantID, msg.WorkspaceRevisionID)
	if workspaceErr != nil {
		addLog("workspace build context lookup failed: %v", workspaceErr)
	}

	fwReq := FrameworkBuildRequest{
		WorkDir:             workDir,
		TenantCfg:           tenantCfg,
		PreFetched:          preFetched,
		TenantID:            msg.TenantID,
		TenantSlug:          tenantCfg.Slug,
		WorkspaceRevisionID: msg.WorkspaceRevisionID,
		BuildInputMode:      msg.BuildInputMode,
		BuildReason:         msg.Reason,
		WorkspaceMode:       workspaceMode,
		WorkspaceSourceType: workspaceSourceType,
		PlatformData:        platformData,
		Timeout:             e.buildTimeout,
		Ctx:                 ctx,
		Log:                 logSink,
		Phase:               phaseSink,
	}

	type buildOut struct {
		result *FrameworkBuildResult
		err    error
	}
	ch := make(chan buildOut, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				ch <- buildOut{nil, fmt.Errorf("构建过程发生严重错误 (hugo): %v", r)}
			}
		}()
		res, err := e.framework.Run(fwReq)
		ch <- buildOut{res, err}
	}()

	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("构建超时 (超过 %v)", e.buildTimeout)
	case out := <-ch:
		if out.err != nil {
			return nil, out.err
		}
		// Convert to render.BuildResult for uniform handling by Execute().
		// Warnings (Hugo WARN lines) become non-fatal Errors visible in the build log.
		return &render.BuildResult{
			PagesBuilt:   out.result.PagesBuilt,
			SkippedPages: out.result.SkippedPages,
			Duration:     out.result.Duration,
			OutputDir:    out.result.OutputDir,
			Errors:       out.result.Warnings,
		}, nil
	}
}

func (e *Executor) lookupWorkspaceBuildContext(ctx context.Context, tenantID uint64, revisionID *uint64) (string, string, error) {
	if e.db == nil || tenantID == 0 {
		return "", "", nil
	}
	type workspaceBuildContext struct {
		Mode       string `gorm:"column:mode"`
		SourceType string `gorm:"column:source_type"`
	}
	var row workspaceBuildContext
	var err error
	if revisionID != nil && *revisionID > 0 {
		err = e.db.WithContext(ctx).Raw(`
			SELECT w.mode, w.source_type
			FROM tenant_site_workspaces w
			JOIN tenant_workspace_revisions r ON r.workspace_id = w.id
			WHERE r.id = ?
			LIMIT 1
		`, *revisionID).Scan(&row).Error
	} else {
		err = e.db.WithContext(ctx).Raw(`
			SELECT mode, source_type
			FROM tenant_site_workspaces
			WHERE tenant_id = ?
			LIMIT 1
		`, tenantID).Scan(&row).Error
	}
	if err != nil {
		if isMissingWorkspaceTableErrForExecutor(err) {
			return "", "", nil
		}
		return "", "", err
	}
	return strings.TrimSpace(row.Mode), strings.TrimSpace(row.SourceType), nil
}

func (e *Executor) prepareWorkDir(msg mq.BuildMessage, addLog func(format string, args ...interface{})) (string, func(), error) {
	gitCfg := gitrepo.TenantConfig{
		ID:             msg.TenantID,
		GitSyncEnabled: msg.GitMode == "remote",
		GitRepoURL:     msg.GitRepoURL,
		GitBranch:      msg.GitBranch,
	}
	provider, err := gitrepo.NewProvider(gitCfg, e.repoBasePath)
	if err != nil {
		return "", nil, fmt.Errorf("初始化 git provider 失败: %w", err)
	}
	addLog("git provider ready: mode=%s", msg.GitMode)

	workDir, cleanup, err := provider.Checkout(msg.CommitHash)
	if err == nil {
		addLog("checkout finished: workdir=%s", workDir)
		return workDir, cleanup, nil
	}

	if shouldBypassCheckout(msg, err) {
		addLog("git checkout skipped: local repo is empty and no commit specified")
		workDir, cleanup, tmpErr := newEphemeralWorkDir(msg.TenantID)
		if tmpErr != nil {
			return "", nil, fmt.Errorf("创建临时构建目录失败: %w", tmpErr)
		}
		addLog("temporary workdir created: workdir=%s", workDir)
		return workDir, cleanup, nil
	}

	return "", nil, fmt.Errorf("git checkout 失败: %w", err)
}

func shouldBypassCheckout(msg mq.BuildMessage, checkoutErr error) bool {
	if msg.GitMode != "local" {
		return false
	}
	if strings.TrimSpace(msg.CommitHash) != "" {
		return false
	}
	// Accept both the old PlainClone-based error (ErrEmptyRemoteRepository) and
	// the new tree-extract-based error (ErrReferenceNotFound / "head: …") so that
	// an empty local repo still triggers the ephemeral-workdir fallback correctly.
	if errors.Is(checkoutErr, gittransport.ErrEmptyRemoteRepository) {
		return true
	}
	if errors.Is(checkoutErr, plumbing.ErrReferenceNotFound) {
		return true
	}
	// "head: reference not found" wrapped string form from p.repo.Head()
	return strings.Contains(checkoutErr.Error(), "reference not found")
}

func newEphemeralWorkDir(tenantID uint64) (string, func(), error) {
	tmpDir, err := os.MkdirTemp("", fmt.Sprintf("build-tenant-%d-nogit-*", tenantID))
	if err != nil {
		return "", nil, err
	}
	return tmpDir, func() { os.RemoveAll(tmpDir) }, nil
}

func (e *Executor) atomicSwap(slug string, buildOutputRoot string) error {
	if err := os.MkdirAll(e.outputBase, 0o755); err != nil {
		return fmt.Errorf("mkdir output base: %w", err)
	}
	unlock, err := e.lockOutputSwap(slug)
	if err != nil {
		return err
	}
	defer unlock()
	return e.atomicSwapLocked(slug, buildOutputRoot)
}

// atomicSwapLocked performs the swap assuming the caller already holds
// lockOutputSwap for the slug (so the superseded check, swap and revision
// pointer update can be serialized as one critical section).
func (e *Executor) atomicSwapLocked(slug string, buildOutputRoot string) error {
	liveDir := filepath.Join(e.outputBase, "@"+slug)
	stagingDir := liveDir + ".staging"
	oldDir := liveDir + ".old"

	if err := os.MkdirAll(e.outputBase, 0o755); err != nil {
		return fmt.Errorf("mkdir output base: %w", err)
	}

	// Clean up any leftover staging/old dirs
	if err := os.RemoveAll(stagingDir); err != nil {
		return fmt.Errorf("clean staging dir: %w", err)
	}
	if err := os.RemoveAll(oldDir); err != nil {
		return fmt.Errorf("clean old dir: %w", err)
	}

	// Move build output to staging.
	// Some build paths already include tenant slug (e.g. _output/@platform),
	// so we normalize it here to avoid public/@slug/@slug nesting.
	buildOutput, err := e.resolveBuildOutputDir(buildOutputRoot, slug)
	if err != nil {
		return fmt.Errorf("build output not found: %w", err)
	}
	if err := os.Rename(buildOutput, stagingDir); err != nil {
		if strings.Contains(err.Error(), "cross-device link") {
			if copyErr := copyDir(buildOutput, stagingDir); copyErr != nil {
				return fmt.Errorf("move to staging (cross-device copy failed): %w", copyErr)
			}
			os.RemoveAll(buildOutput)
		} else {
			return fmt.Errorf("move to staging: %w", err)
		}
	}

	// Swap: live → old, staging → live
	if _, err := os.Stat(liveDir); err == nil {
		if err := os.Rename(liveDir, oldDir); err != nil {
			// Restore staging
			os.Rename(stagingDir, buildOutput)
			return fmt.Errorf("move live to old: %w", err)
		}
	}

	if err := os.Rename(stagingDir, liveDir); err != nil {
		// Try to restore
		os.Rename(oldDir, liveDir)
		return fmt.Errorf("move staging to live: %w", err)
	}
	if err := ensurePublicVariantRootCompat(liveDir); err != nil {
		return fmt.Errorf("ensure public variant compatibility: %w", err)
	}

	// Clean up old
	os.RemoveAll(oldDir)
	return nil
}

func ensurePublicVariantRootCompat(root string) error {
	publicDir := filepath.Join(root, "public")
	entries, err := os.ReadDir(publicDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if name == "" || name == "." || name == ".." {
			continue
		}
		dst := filepath.Join(root, name)
		if _, statErr := os.Lstat(dst); statErr == nil {
			continue
		} else if !os.IsNotExist(statErr) {
			return statErr
		}
		if err := os.Symlink(filepath.Join("public", name), dst); err != nil {
			return err
		}
	}
	return nil
}

// lockBuild serializes builds for the same tenant/revision across worker processes.
// The lock file lives under the shared output base (same filesystem as the build
// dirs it protects) and is released by closing the fd.
func (e *Executor) lockBuild(key string) (func(), error) {
	if e.outputBase == "" {
		return func() {}, nil
	}
	if err := os.MkdirAll(e.outputBase, 0o755); err != nil {
		return nil, fmt.Errorf("mkdir output base: %w", err)
	}
	lockPath := filepath.Join(e.outputBase, ".build-"+key+".lock")
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open build lock: %w", err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, fmt.Errorf("lock build: %w", err)
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}

// buildJobMeta reads the current status/generation of a build job.
func (e *Executor) buildJobMeta(msg mq.BuildMessage) (string, uint64, bool) {
	if e.db == nil || msg.BuildJobID == 0 {
		return "", 0, false
	}
	var row struct {
		Status     string `gorm:"column:status"`
		Generation uint64 `gorm:"column:generation"`
	}
	if err := e.db.Table("build_jobs").Select("status, generation").
		Where("id = ?", msg.BuildJobID).Scan(&row).Error; err != nil {
		return "", 0, false
	}
	return row.Status, row.Generation, true
}

// buildSuperseded reports whether this message's job was cancelled or has since
// advanced to a newer generation (payload is stale).
func (e *Executor) buildSuperseded(msg mq.BuildMessage) bool {
	status, gen, ok := e.buildJobMeta(msg)
	if !ok {
		return false
	}
	if status == StatusCancelled {
		return true
	}
	return msg.Generation > 0 && gen > msg.Generation
}

// revisionSuperseded reports whether the workspace's active revision is newer than
// the revision being built, so output from this (older) build must not go live.
func (e *Executor) revisionSuperseded(ctx context.Context, tenantID uint64, revisionID *uint64) bool {
	if e.db == nil || tenantID == 0 || revisionID == nil || *revisionID == 0 {
		return false
	}
	var ws struct {
		ActiveRevisionID *uint64 `gorm:"column:active_revision_id"`
	}
	if err := e.db.WithContext(ctx).Table("tenant_site_workspaces").
		Select("active_revision_id").Where("tenant_id = ?", tenantID).Take(&ws).Error; err != nil {
		return false
	}
	if ws.ActiveRevisionID == nil || *ws.ActiveRevisionID == 0 || *ws.ActiveRevisionID == *revisionID {
		return false
	}
	var activeNo, revNo int
	if err := e.db.WithContext(ctx).Table("tenant_workspace_revisions").
		Where("id = ?", *ws.ActiveRevisionID).Pluck("revision_no", &activeNo).Error; err != nil {
		return false
	}
	if err := e.db.WithContext(ctx).Table("tenant_workspace_revisions").
		Where("id = ?", *revisionID).Pluck("revision_no", &revNo).Error; err != nil {
		return false
	}
	return activeNo > revNo
}

func (e *Executor) lockOutputSwap(slug string) (func(), error) {
	if err := os.MkdirAll(e.outputBase, 0o755); err != nil {
		return nil, fmt.Errorf("mkdir output base: %w", err)
	}
	lockPath := filepath.Join(e.outputBase, ".@"+slug+".publish.lock")
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open output swap lock: %w", err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, fmt.Errorf("lock output swap: %w", err)
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}

func (e *Executor) resolveBuildOutputDir(buildOutputRoot, slug string) (string, error) {
	baseOutput := buildOutputRoot
	if filepath.Base(buildOutputRoot) != "_output" {
		baseOutput = filepath.Join(buildOutputRoot, "_output")
	}
	slugOutput := filepath.Join(baseOutput, "@"+slug)

	// Prefer tenant-scoped output when it exists.
	if st, err := os.Stat(slugOutput); err == nil && st.IsDir() {
		return slugOutput, nil
	}

	st, err := os.Stat(baseOutput)
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		return "", fmt.Errorf("%s is not a directory", baseOutput)
	}
	return baseOutput, nil
}

func (e *Executor) persistPreviewOutput(slug string, buildOutputRoot string, revisionID *uint64) error {
	if e.tenantFS == nil || strings.TrimSpace(slug) == "" || revisionID == nil || *revisionID == 0 {
		return nil
	}
	root, err := e.resolveBuildOutputDir(buildOutputRoot, slug)
	if err != nil {
		return err
	}
	previewDir := e.tenantFS.WorkspacePreviewDir(slug, *revisionID)
	if err := os.RemoveAll(previewDir); err != nil {
		return err
	}
	if err := os.MkdirAll(previewDir, 0o755); err != nil {
		return err
	}
	return copyDir(root, previewDir)
}

func (e *Executor) hydrateBuildMessage(msg *mq.BuildMessage) error {
	if msg == nil || msg.BuildJobID == 0 {
		return nil
	}

	if msg.WorkspaceRevisionID != nil && strings.TrimSpace(msg.BuildInputMode) != "" {
		return nil
	}

	var job BuildJob
	if err := e.db.
		Select("workspace_revision_id", "build_input_mode").
		Where("id = ?", msg.BuildJobID).
		First(&job).Error; err != nil {
		return err
	}

	if msg.WorkspaceRevisionID == nil && job.WorkspaceRevisionID != nil {
		msg.WorkspaceRevisionID = job.WorkspaceRevisionID
	}
	if strings.TrimSpace(msg.BuildInputMode) == "" && job.BuildInputMode != nil {
		msg.BuildInputMode = strings.TrimSpace(*job.BuildInputMode)
	}
	if strings.TrimSpace(msg.BuildInputMode) == "" {
		msg.BuildInputMode = BuildInputModeLegacy
	}

	return nil
}

func (e *Executor) fail(msg mq.BuildMessage, start time.Time, buildErr error, logs []string) error {
	duration := time.Since(start)
	durationMs := uint(duration.Milliseconds())
	now := time.Now()
	logs = append(logs, fmt.Sprintf("[%s] build failed: %s", time.Now().Format("2006-01-02 15:04:05"), buildErr.Error()))
	errLog := strings.Join(logs, "\n")

	friendly := ParseBuildError(buildErr)

	updates := map[string]interface{}{
		"status":      StatusFailed,
		"error_log":   errLog,
		"duration_ms": durationMs,
		"finished_at": now,
	}
	if friendly.File != "" {
		updates["error_file"] = friendly.File
	}
	if friendly.Line > 0 {
		line := uint(friendly.Line)
		updates["error_line"] = line
	}

	e.db.Model(&BuildJob{}).Where("id = ?", msg.BuildJobID).Updates(updates)
	_ = e.updateWorkspaceRevisionStatus(context.Background(), msg.WorkspaceRevisionID, workspace.RevisionStatusFailed)
	// A failed publish build must not leave published articles pinned to the failed
	// draft revision: the next full rebuild of the active revision would then either
	// drop them or fail the freshness check.
	e.releaseContentFromFailedRevision(context.Background(), msg.WorkspaceRevisionID)
	_ = e.syncImportExecutionFailure(context.Background(), msg, buildErr)
	e.notifier.NotifyFailure(msg.TenantID, msg.BuildJobID, buildErr)

	log.Printf("[build] job %d tenant %d failed: %s", msg.BuildJobID, msg.TenantID, errLog)
	return buildErr
}

// releaseContentFromFailedRevision moves published content pinned to a failed
// revision back to that revision's parent (the previously active revision), so the
// site remains buildable and the articles stay in the active chain. No-op when the
// failed revision is itself active or has no parent.
// tenantHasPublishedContent reports whether the tenant still has published
// articles; used to refuse deploying an accidentally-empty build.
func (e *Executor) tenantHasPublishedContent(ctx context.Context, tenantID uint64) bool {
	if e.db == nil || tenantID == 0 {
		return false
	}
	var n int64
	if err := e.db.WithContext(ctx).Table("contents").
		Where("tenant_id = ? AND status = 'published' AND deleted_at IS NULL", tenantID).
		Count(&n).Error; err != nil {
		return false
	}
	return n > 0
}

func (e *Executor) releaseContentFromFailedRevision(ctx context.Context, revisionID *uint64) {
	if e.db == nil || revisionID == nil || *revisionID == 0 {
		return
	}
	var rev struct {
		TenantID         uint64
		ParentRevisionID *uint64
	}
	if err := e.db.WithContext(ctx).Table("tenant_workspace_revisions").
		Select("tenant_id, parent_revision_id").Where("id = ?", *revisionID).Take(&rev).Error; err != nil {
		return
	}
	if rev.TenantID == 0 || rev.ParentRevisionID == nil || *rev.ParentRevisionID == 0 {
		return
	}
	var active *uint64
	if err := e.db.WithContext(ctx).Table("tenant_site_workspaces").
		Select("active_revision_id").Where("tenant_id = ?", rev.TenantID).Scan(&active).Error; err != nil {
		return
	}
	if active != nil && *active == *revisionID {
		return
	}
	e.db.WithContext(ctx).Table("contents").
		Where("tenant_id = ? AND workspace_revision_id = ? AND status = 'published' AND deleted_at IS NULL",
			rev.TenantID, *revisionID).
		Update("workspace_revision_id", *rev.ParentRevisionID)
}

func (e *Executor) updateWorkspaceRevisionStatus(ctx context.Context, revisionID *uint64, status string) error {
	if e.workspaceSvc != nil {
		switch status {
		case workspace.RevisionStatusBuilding:
			return e.workspaceSvc.MarkRevisionBuilding(ctx, revisionID)
		case workspace.RevisionStatusMaterialized:
			return e.workspaceSvc.MarkRevisionMaterialized(ctx, revisionID)
		case workspace.RevisionStatusBuilt:
			return e.workspaceSvc.MarkRevisionBuilt(ctx, revisionID)
		case workspace.RevisionStatusVerified:
			return e.workspaceSvc.MarkRevisionVerified(ctx, revisionID)
		case workspace.RevisionStatusPreviewed:
			return e.workspaceSvc.MarkRevisionPreviewed(ctx, revisionID)
		case workspace.RevisionStatusFailed:
			return e.workspaceSvc.MarkRevisionFailed(ctx, revisionID)
		case workspace.RevisionStatusPublished:
			return e.workspaceSvc.PublishRevision(ctx, revisionID, nil)
		}
	}
	if revisionID == nil || *revisionID == 0 || strings.TrimSpace(status) == "" {
		return nil
	}
	err := e.db.Table("tenant_workspace_revisions").
		Where("id = ?", *revisionID).
		Update("status", status).Error
	if isMissingWorkspaceRevisionTableErr(err) {
		return nil
	}
	return err
}

type buildArtifacts struct {
	SummaryJSON   *string
	ManifestJSON  *string
	WorkspaceHash *string
}

func (e *Executor) readBuildArtifacts(buildOutputRoot string) (*buildArtifacts, error) {
	root := buildOutputRoot
	if filepath.Base(buildOutputRoot) != "_output" {
		root = filepath.Join(buildOutputRoot, "_output")
	}
	artifacts := &buildArtifacts{}

	if summary, err := os.ReadFile(filepath.Join(root, "build-summary.json")); err == nil {
		value := string(summary)
		artifacts.SummaryJSON = &value
		hash := sha256.Sum256(summary)
		hashValue := hex.EncodeToString(hash[:])
		artifacts.WorkspaceHash = &hashValue
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	if manifestV2, err := os.ReadFile(filepath.Join(root, "manifest.v2.json")); err == nil {
		value := string(manifestV2)
		artifacts.ManifestJSON = &value
		if artifacts.WorkspaceHash == nil {
			hash := sha256.Sum256(manifestV2)
			hashValue := hex.EncodeToString(hash[:])
			artifacts.WorkspaceHash = &hashValue
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	if artifacts.SummaryJSON == nil && artifacts.ManifestJSON == nil {
		return nil, nil
	}
	return artifacts, nil
}

func (e *Executor) updateWorkspaceRevisionArtifacts(ctx context.Context, revisionID *uint64, artifacts *buildArtifacts) error {
	if revisionID == nil || *revisionID == 0 || artifacts == nil {
		return nil
	}
	if e.workspaceSvc != nil {
		return e.workspaceSvc.UpdateRevisionArtifacts(ctx, revisionID, &workspace.RevisionArtifacts{
			SummaryJSON:   artifacts.SummaryJSON,
			ManifestJSON:  artifacts.ManifestJSON,
			WorkspaceHash: artifacts.WorkspaceHash,
		})
	}
	updates := map[string]interface{}{}
	if artifacts.SummaryJSON != nil {
		updates["summary_json"] = *artifacts.SummaryJSON
	}
	if artifacts.ManifestJSON != nil {
		updates["manifest_json"] = *artifacts.ManifestJSON
	}
	if artifacts.WorkspaceHash != nil {
		updates["workspace_hash"] = *artifacts.WorkspaceHash
	}
	if len(updates) == 0 {
		return nil
	}
	err := e.db.Table("tenant_workspace_revisions").
		Where("id = ?", *revisionID).
		Updates(updates).Error
	if isMissingWorkspaceRevisionTableErr(err) {
		return nil
	}
	return err
}

func isMissingWorkspaceRevisionTableErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "tenant_workspace_revisions") &&
		(strings.Contains(msg, "no such table") || strings.Contains(msg, "doesn't exist"))
}

func (e *Executor) syncImportExecutionSuccess(ctx context.Context, msg mq.BuildMessage, artifacts *buildArtifacts) error {
	if e.db == nil || !strings.EqualFold(strings.TrimSpace(msg.Reason), "import_execute") || msg.WorkspaceRevisionID == nil || *msg.WorkspaceRevisionID == 0 {
		return nil
	}
	return e.syncImportExecutionState(ctx, msg, "completed", "published", artifacts, nil)
}

func (e *Executor) syncImportExecutionFailure(ctx context.Context, msg mq.BuildMessage, buildErr error) error {
	if e.db == nil || !strings.EqualFold(strings.TrimSpace(msg.Reason), "import_execute") || msg.WorkspaceRevisionID == nil || *msg.WorkspaceRevisionID == 0 {
		return nil
	}
	return e.syncImportExecutionState(ctx, msg, "failed", "build_failed", nil, buildErr)
}

func (e *Executor) syncImportExecutionState(ctx context.Context, msg mq.BuildMessage, importStatus string, buildStage string, artifacts *buildArtifacts, buildErr error) error {
	type importJobRow struct {
		ID          uint64  `gorm:"column:id"`
		SummaryJSON *string `gorm:"column:summary_json"`
	}
	var job importJobRow
	err := e.db.WithContext(ctx).
		Raw(`SELECT id, summary_json
		     FROM import_jobs
		     WHERE tenant_id = ? AND workspace_revision_id = ?
		     ORDER BY id DESC
		     LIMIT 1`, msg.TenantID, *msg.WorkspaceRevisionID).
		Scan(&job).Error
	if err != nil {
		if isMissingImportJobTableErr(err) {
			return nil
		}
		return err
	}
	if job.ID == 0 {
		return nil
	}

	summary := map[string]interface{}{}
	if job.SummaryJSON != nil && strings.TrimSpace(*job.SummaryJSON) != "" {
		_ = json.Unmarshal([]byte(*job.SummaryJSON), &summary)
	}
	buildSummary := map[string]interface{}{}
	if raw, ok := summary["build"].(map[string]interface{}); ok {
		buildSummary = raw
	}
	buildSummary["stage"] = buildStage
	buildSummary["status"] = importStatus
	buildSummary["build_job_id"] = msg.BuildJobID
	buildSummary["workspace_revision_id"] = *msg.WorkspaceRevisionID
	buildSummary["finished_at"] = time.Now().UTC().Format(time.RFC3339)
	if artifacts != nil && artifacts.WorkspaceHash != nil {
		buildSummary["workspace_hash"] = *artifacts.WorkspaceHash
	}
	if buildErr != nil {
		buildSummary["error"] = buildErr.Error()
	}
	if importStatus == "completed" {
		if activeRevisionID, err := e.lookupActiveWorkspaceRevision(ctx, msg.TenantID); err == nil && activeRevisionID != nil {
			buildSummary["active_revision_id"] = *activeRevisionID
		}
	}
	summary["build"] = buildSummary
	summaryBytes, _ := json.Marshal(summary)
	updates := map[string]interface{}{
		"status":       importStatus,
		"summary_json": string(summaryBytes),
		"finished_at":  time.Now(),
	}
	if buildErr == nil {
		updates["error_message"] = nil
	} else {
		updates["error_message"] = buildErr.Error()
	}
	if err := e.db.WithContext(ctx).Table("import_jobs").Where("id = ?", job.ID).Updates(updates).Error; err != nil {
		if isMissingImportJobTableErr(err) {
			return nil
		}
		return err
	}

	workspaceStatus := workspace.WorkspaceStatusActive
	if importStatus != "completed" {
		workspaceStatus = workspace.WorkspaceStatusBroken
	}
	if err := e.db.WithContext(ctx).Exec(`
		UPDATE tenant_site_workspaces
		SET workspace_status = ?
		WHERE tenant_id = ? AND active_revision_id IS NOT NULL
	`, workspaceStatus, msg.TenantID).Error; err != nil && !isMissingWorkspaceTableErrForExecutor(err) {
		return err
	}
	return nil
}

func (e *Executor) lookupActiveWorkspaceRevision(ctx context.Context, tenantID uint64) (*uint64, error) {
	if e.db == nil || tenantID == 0 {
		return nil, nil
	}
	var revisionID *uint64
	err := e.db.WithContext(ctx).
		Raw(`SELECT active_revision_id FROM tenant_site_workspaces WHERE tenant_id = ? LIMIT 1`, tenantID).
		Scan(&revisionID).Error
	if err != nil {
		if isMissingWorkspaceTableErrForExecutor(err) {
			return nil, nil
		}
		return nil, err
	}
	return revisionID, nil
}

func isMissingImportJobTableErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "import_jobs") &&
		(strings.Contains(msg, "no such table") || strings.Contains(msg, "doesn't exist"))
}

func isMissingWorkspaceTableErrForExecutor(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "tenant_site_workspaces") &&
		(strings.Contains(msg, "no such table") || strings.Contains(msg, "doesn't exist"))
}

// loadTenantConfig delegates to render.LoadTenantBuildConfig which queries
// the full tenant + tenant_theme_config JOIN. The result is passed into
// SSGConfig.TenantCfg so SSGBuilder does not query the DB again.
// Only called when the MQ message has no pre-fetched payload.
func (e *Executor) loadTenantConfig(tenantID uint64) (*render.TenantBuildConfig, error) {
	return render.LoadTenantBuildConfig(e.db, tenantID)
}

// applyCurationParams stamps editorial curation (weight + featured/recommended/
// pinned) onto prefetched content records, so both the GoEngine and the Hugo
// content exporter emit the same params/weight. The MQ payload carries no
// curation, so this queries the DB (report 11 §C).
func (e *Executor) applyCurationParams(pf *render.PreFetchedData, tenantID uint64) {
	if pf == nil || e.db == nil || tenantID == 0 {
		return
	}
	params := render.LoadContentCurationParams(e.db, tenantID)
	if len(params) == 0 {
		return
	}
	for i := range pf.Contents {
		if p, ok := params[pf.Contents[i].ID]; ok {
			pf.Contents[i].Weight = p.Weight
			pf.Contents[i].Featured = p.Featured
			pf.Contents[i].Recommended = p.Recommended
			pf.Contents[i].Pinned = p.Pinned
		}
	}
}

// mqPayloadToPreFetched converts an mq.BuildPayload into the render package's
// PreFetchedData so the SSGBuilder can work without any DB queries.
func mqPayloadToPreFetched(p *mq.BuildPayload) *render.PreFetchedData {
	if p == nil {
		return nil
	}

	// Convert contents
	contents := make([]render.ContentRecord, 0, len(p.Contents))
	for _, c := range p.Contents {
		cr := render.ContentRecord{
			ID:                  c.ID,
			Title:               c.Title,
			Slug:                c.Slug,
			Type:                c.Type,
			ContentKind:         c.ContentKind,
			Excerpt:             c.Excerpt,
			CoverImage:          c.CoverImage,
			AuthorID:            c.AuthorID,
			AuthorName:          c.AuthorName,
			AuthorAvatar:        c.AuthorAvatar,
			Status:              c.Status,
			Visibility:          c.Visibility,
			RequiredTier:        c.RequiredTier,
			RequiredPlanSlugs:   append([]string(nil), c.RequiredPlanSlugs...),
			Language:            c.Language,
			Layout:              c.Layout,
			MetaJSON:            c.MetaJSON,
			SourcePath:          c.SourcePath,
			LogicalPath:         c.LogicalPath,
			BundleKind:          c.BundleKind,
			SectionPath:         c.SectionPath,
			SourceFormat:        c.SourceFormat,
			WorkspaceRevisionID: c.WorkspaceRevisionID,
			Version:             c.Version,
			PublishedAt:         c.PublishedAt,
			UpdatedAt:           c.UpdatedAt,
			BlockFilePath:       c.BlockFilePath,
			CommentCount:        c.CommentCount,
			Reactions: tmpl.ReactionCounts{
				Like:    c.LikeCount,
				Dislike: c.DislikeCount,
			},
		}
		for _, cat := range c.Categories {
			catCtx := tmpl.CategoryContext{
				ID: uint(cat.ID), Name: cat.Name, Slug: cat.Slug,
			}
			if cat.ParentID > 0 {
				pid := uint(cat.ParentID)
				catCtx.ParentID = &pid
			}
			cr.Categories = append(cr.Categories, catCtx)
		}
		for _, tag := range c.Tags {
			cr.Tags = append(cr.Tags, tmpl.TagContext{
				ID: uint(tag.ID), Name: tag.Name, Slug: tag.Slug,
			})
		}
		contents = append(contents, cr)
	}

	// Convert site categories
	categories := make([]tmpl.CategoryContext, 0, len(p.Categories))
	for _, c := range p.Categories {
		catCtx := tmpl.CategoryContext{
			ID: uint(c.ID), Name: c.Name, Slug: c.Slug, Count: c.Count,
		}
		if c.ParentID > 0 {
			pid := uint(c.ParentID)
			catCtx.ParentID = &pid
		}
		categories = append(categories, catCtx)
	}

	// Convert site tags
	tags := make([]tmpl.TagContext, 0, len(p.Tags))
	for _, t := range p.Tags {
		tags = append(tags, tmpl.TagContext{
			ID: uint(t.ID), Name: t.Name, Slug: t.Slug, Count: t.Count,
		})
	}

	return &render.PreFetchedData{
		Contents:   contents,
		Categories: categories,
		Tags:       tags,
		TierLevels: p.TierLevels,
		VisitorPlans: func() []render.VisitorPlanRecord {
			plans := make([]render.VisitorPlanRecord, 0, len(p.VisitorPlans))
			for _, vp := range p.VisitorPlans {
				plans = append(plans, render.VisitorPlanRecord{
					ID:        vp.ID,
					Slug:      vp.Slug,
					TierLevel: vp.TierLevel,
				})
			}
			return plans
		}(),
	}
}

func copyDir(src string, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		relPath, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		targetPath := filepath.Join(dst, relPath)

		if info.IsDir() {
			return os.MkdirAll(targetPath, info.Mode())
		}

		srcFile, err := os.Open(path)
		if err != nil {
			return err
		}
		defer srcFile.Close()

		dstFile, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode())
		if err != nil {
			return err
		}
		defer dstFile.Close()

		_, err = io.Copy(dstFile, srcFile)
		return err
	})
}
