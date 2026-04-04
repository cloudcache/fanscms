package build

import (
	"cms/internal/render"
	"cms/pkg/gitrepo"
	"cms/pkg/mq"
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"gorm.io/gorm"
)

// Executor handles a single build job.
type Executor struct {
	db           *gorm.DB
	repoBasePath string
	outputBase   string
	themesDir    string
	buildTimeout time.Duration
	workerID     string
	notifier     *Notifier
}

// ExecutorConfig holds configuration for the Executor.
type ExecutorConfig struct {
	DB           *gorm.DB
	RepoBasePath string
	OutputBase   string
	ThemesDir    string
	BuildTimeout time.Duration
	WorkerID     string
}

// NewExecutor creates a new Executor.
func NewExecutor(cfg ExecutorConfig) *Executor {
	return &Executor{
		db:           cfg.DB,
		repoBasePath: cfg.RepoBasePath,
		outputBase:   cfg.OutputBase,
		themesDir:    cfg.ThemesDir,
		buildTimeout: cfg.BuildTimeout,
		workerID:     cfg.WorkerID,
		notifier:     NewNotifier(cfg.DB),
	}
}

// Execute runs a single build job.
func (e *Executor) Execute(ctx context.Context, msg mq.BuildMessage) error {
	start := time.Now()

	// Update DB status to running
	e.db.Model(&BuildJob{}).Where("id = ?", msg.BuildJobID).Updates(map[string]interface{}{
		"status":    StatusRunning,
		"worker_id": e.workerID,
		"started_at": time.Now(),
	})

	// Load tenant config
	tenantCfg, err := e.loadTenantConfig(msg.TenantID)
	if err != nil {
		return e.fail(msg, start, fmt.Errorf("加载租户配置失败: %w", err))
	}

	// Get git provider
	gitCfg := gitrepo.TenantConfig{
		ID:             msg.TenantID,
		GitSyncEnabled: msg.GitMode == "remote",
		GitRepoURL:     msg.GitRepoURL,
		GitBranch:      msg.GitBranch,
	}
	provider, err := gitrepo.NewProvider(gitCfg, e.repoBasePath)
	if err != nil {
		return e.fail(msg, start, fmt.Errorf("初始化 git provider 失败: %w", err))
	}

	// Checkout to work directory
	workDir, cleanup, err := provider.Checkout(msg.CommitHash)
	if err != nil {
		return e.fail(msg, start, fmt.Errorf("git checkout 失败: %w", err))
	}
	defer cleanup()

	// Build SSG with timeout and panic recovery
	buildCtx, buildCancel := context.WithTimeout(ctx, e.buildTimeout)
	defer buildCancel()

	result, err := e.runBuild(buildCtx, workDir, msg, tenantCfg)
	if err != nil {
		return e.fail(msg, start, err)
	}

	// Atomic swap output directory
	if err := e.atomicSwap(tenantCfg.Slug, workDir); err != nil {
		return e.fail(msg, start, fmt.Errorf("输出目录替换失败: %w", err))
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
	e.db.Model(&BuildJob{}).Where("id = ?", msg.BuildJobID).Updates(map[string]interface{}{
		"status":        StatusSuccess,
		"pages_built":   pagesBuilt,
		"output_commit": commitHash,
		"duration_ms":   durationMs,
		"finished_at":   now,
	})

	e.notifier.NotifySuccess(msg.TenantID, msg.BuildJobID, uint(pagesBuilt), durationMs)
	log.Printf("[build] job %d tenant %d success: %d pages in %v", msg.BuildJobID, msg.TenantID, pagesBuilt, duration)

	return nil
}

func (e *Executor) runBuild(ctx context.Context, workDir string, msg mq.BuildMessage, tenantCfg *tenantConfig) (result *render.BuildResult, err error) {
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
		os.MkdirAll(outputDir, 0o755)

		ssgCfg := &render.SSGConfig{
			ThemesDir:   templatesDir,
			ActiveTheme: tenantCfg.ThemeName,
			OutputDir:   outputDir,
			BaseURL:     tenantCfg.BaseURL,
			PerPage:     tenantCfg.PerPage,
			TenantID:    msg.TenantID,
			TenantSlug:  tenantCfg.Slug,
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

func (e *Executor) atomicSwap(slug string, workDir string) error {
	liveDir := filepath.Join(e.outputBase, "@"+slug)
	stagingDir := liveDir + ".staging"
	oldDir := liveDir + ".old"

	// Clean up any leftover staging/old dirs
	os.RemoveAll(stagingDir)
	os.RemoveAll(oldDir)

	// Move build output to staging
	buildOutput := filepath.Join(workDir, "_output")
	if err := os.Rename(buildOutput, stagingDir); err != nil {
		return fmt.Errorf("move to staging: %w", err)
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

	// Clean up old
	os.RemoveAll(oldDir)
	return nil
}

func (e *Executor) fail(msg mq.BuildMessage, start time.Time, buildErr error) error {
	duration := time.Since(start)
	durationMs := uint(duration.Milliseconds())
	now := time.Now()
	errLog := buildErr.Error()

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
	e.notifier.NotifyFailure(msg.TenantID, msg.BuildJobID, buildErr)

	log.Printf("[build] job %d tenant %d failed: %s", msg.BuildJobID, msg.TenantID, errLog)
	return buildErr
}

type tenantConfig struct {
	Slug      string
	ThemeName string
	BaseURL   string
	PerPage   int
}

func (e *Executor) loadTenantConfig(tenantID uint64) (*tenantConfig, error) {
	var result struct {
		Slug      string
		ThemeName string `gorm:"column:theme_name"`
		PerPage   int    `gorm:"column:per_page"`
	}
	err := e.db.Table("tenants").
		Select("slug, theme_name, per_page").
		Where("id = ? AND deleted_at IS NULL", tenantID).
		Scan(&result).Error
	if err != nil {
		return nil, err
	}
	if result.Slug == "" {
		return nil, fmt.Errorf("tenant %d not found", tenantID)
	}

	themeName := result.ThemeName
	if themeName == "" {
		themeName = "default"
	}
	perPage := result.PerPage
	if perPage == 0 {
		perPage = 10
	}

	return &tenantConfig{
		Slug:      result.Slug,
		ThemeName: themeName,
		BaseURL:   fmt.Sprintf("/@%s", result.Slug),
		PerPage:   perPage,
	}, nil
}
