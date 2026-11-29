package importer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"cms/internal/block"
	"cms/internal/build"
	"cms/internal/plangate"
	"cms/internal/tenant"
	"cms/internal/workspace"
	"cms/pkg/tenantfs"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// defaultMaxImportSizeMB is the compile-time fallback used when neither the
// site_configs key nor the per-plan override is set.
const defaultMaxImportSizeMB = 50

type Service struct {
	db             *gorm.DB
	tenantService  *tenant.Service
	buildPublisher *build.BuildPublisher
	workspaceSvc   *workspace.Service
	builderHugoCfg *build.HugoConfig
	uploadDir      string
	contentDir     string
	// tenantFS is optional: when set, full-site imports persist static/
	// files into data/tenants/<slug>/static/ for the build pipeline to
	// pick up. When nil, static files are silently skipped (with a
	// warning recorded in job summary).
	tenantFS *tenantfs.Manager
}

func NewService(db *gorm.DB, tenantService *tenant.Service, buildPublisher *build.BuildPublisher, uploadDir string, contentDir string) *Service {
	if strings.TrimSpace(uploadDir) == "" {
		uploadDir = "./storage/imports"
	}
	// contentDir must match cfg.ContentFile.BasePath so imported files can be
	// read by the editor and SSG without path mismatch.
	if strings.TrimSpace(contentDir) == "" {
		contentDir = "./content-files"
	}
	return &Service{
		db:             db,
		tenantService:  tenantService,
		buildPublisher: buildPublisher,
		uploadDir:      uploadDir,
		contentDir:     contentDir,
	}
}

// SetTenantFS attaches a tenant filesystem manager so imports can persist
// static/ files into the tenant's data directory.  Called by the wiring
// code in cmd/server/main.go.
func (s *Service) SetTenantFS(m *tenantfs.Manager) { s.tenantFS = m }

func (s *Service) SetWorkspaceService(ws *workspace.Service) { s.workspaceSvc = ws }

func (s *Service) SetBuilderHugoConfig(cfg build.HugoConfig) {
	cfgCopy := cfg
	s.builderHugoCfg = &cfgCopy
}

func (s *Service) ResolveTenantByCreator(ctx context.Context, userID uint64) (*tenant.Tenant, error) {
	return s.tenantService.GetByCreatorID(ctx, userID)
}

func (s *Service) UploadArtifact(ctx context.Context, tenantID uint64, file *multipart.FileHeader, sourceType string) (*ImportArtifact, error) {
	if file == nil {
		return nil, errors.New("文件不能为空")
	}
	src, err := file.Open()
	if err != nil {
		return nil, fmt.Errorf("打开上传文件失败: %w", err)
	}
	defer src.Close()

	if err := os.MkdirAll(filepath.Join(s.uploadDir, fmt.Sprintf("%d", tenantID)), 0o755); err != nil {
		return nil, fmt.Errorf("创建导入目录失败: %w", err)
	}

	ext := strings.ToLower(filepath.Ext(file.Filename))
	if ext == "" {
		ext = ".bin"
	}
	name := fmt.Sprintf("%s%s", uuid.New().String(), ext)
	storagePath := filepath.Join(s.uploadDir, fmt.Sprintf("%d", tenantID), name)

	dst, err := os.Create(storagePath)
	if err != nil {
		return nil, fmt.Errorf("保存导入文件失败: %w", err)
	}
	defer dst.Close()

	hasher := sha256.New()
	w := io.MultiWriter(dst, hasher)
	size, err := io.Copy(w, src)
	if err != nil {
		return nil, fmt.Errorf("写入导入文件失败: %w", err)
	}

	detected := detectSourceType(file.Filename, sourceType)
	var mimePtr *string
	if file.Header.Get("Content-Type") != "" {
		m := file.Header.Get("Content-Type")
		mimePtr = &m
	}

	artifact := &ImportArtifact{
		StoragePath:  storagePath,
		OriginalName: file.Filename,
		MimeType:     mimePtr,
		SizeBytes:    uint64(size),
		SHA256:       hex.EncodeToString(hasher.Sum(nil)),
		DetectedType: detected,
	}
	if err := s.db.WithContext(ctx).Create(artifact).Error; err != nil {
		return nil, err
	}
	return artifact, nil
}

// GetMaxUploadSizeBytes returns the effective import upload size limit (in bytes)
// for the given tenant. Resolution order:
//  1. Per-plan feature max_import_size_mb (0 = skip, -1 = unlimited → returns 0).
//  2. Global site_config platform.import.max_file_size_mb.
//  3. Compile-time defaultMaxImportSizeMB (50 MB).
//
// A return value of 0 means no limit is enforced.
func (s *Service) GetMaxUploadSizeBytes(ctx context.Context, tenantID uint64) int64 {
	// Resolve per-plan limit.
	gate := plangate.NewGate(s.db)
	if plan, err := gate.GetTenantPlan(ctx, tenantID); err == nil {
		features, ferr := plangate.ParseFeatures(plan.Features)
		if ferr == nil {
			switch features.MaxImportSizeMB {
			case -1:
				return 0 // unlimited
			case 0:
				// fall through to global config
			default:
				return int64(features.MaxImportSizeMB) * 1024 * 1024
			}
		}
	}

	// Resolve global config from site_configs.
	var val string
	s.db.WithContext(ctx).
		Raw(`SELECT config_value FROM site_configs WHERE config_key = 'platform.import.max_file_size_mb' LIMIT 1`).
		Scan(&val)
	if mb, err := strconv.Atoi(val); err == nil && mb > 0 {
		return int64(mb) * 1024 * 1024
	}

	return int64(defaultMaxImportSizeMB) * 1024 * 1024
}

func (s *Service) CreateJob(ctx context.Context, tenantID uint64, userID uint64, req *CreateJobRequest) (*ImportJob, error) {
	if req.SourceMode == "upload_file" && req.ArtifactID == nil {
		return nil, errors.New("upload_file 模式必须提供 artifact_id")
	}
	importMode := resolveImportMode(req.ImportMode)
	targetMode := resolveTargetMode(req.TargetMode, importMode)

	var optionsPtr *string
	if req.Options != nil {
		b, _ := json.Marshal(req.Options)
		v := string(b)
		optionsPtr = &v
	}

	job := &ImportJob{
		TenantID:    tenantID,
		SourceType:  req.SourceType,
		SourceMode:  req.SourceMode,
		Status:      "draft",
		ArtifactID:  req.ArtifactID,
		ImportMode:  stringPtrOrNil(importMode),
		TargetMode:  stringPtrOrNil(targetMode),
		OptionsJSON: optionsPtr,
		CreatedBy:   userID,
	}
	if err := s.db.WithContext(ctx).Create(job).Error; err != nil {
		return nil, err
	}
	if req.ArtifactID != nil {
		s.db.WithContext(ctx).Model(&ImportArtifact{}).Where("id = ?", *req.ArtifactID).Update("job_id", job.ID)
	}
	return job, nil
}

func (s *Service) ListJobs(ctx context.Context, tenantID uint64, page, perPage int, status, sourceType string) ([]ImportJob, int64, error) {
	q := s.db.WithContext(ctx).Model(&ImportJob{}).Where("tenant_id = ?", tenantID)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if sourceType != "" {
		q = q.Where("source_type = ?", sourceType)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var jobs []ImportJob
	if err := q.Order("id DESC").Offset((page - 1) * perPage).Limit(perPage).Find(&jobs).Error; err != nil {
		return nil, 0, err
	}
	return jobs, total, nil
}

func (s *Service) GetJob(ctx context.Context, tenantID uint64, id uint64) (*ImportJob, error) {
	var job ImportJob
	tx := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", id, tenantID).Limit(1).Find(&job)
	if tx.Error != nil {
		return nil, tx.Error
	}
	if tx.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return &job, nil
}

func (s *Service) Preflight(ctx context.Context, tenantID uint64, id uint64, req *PreflightRequest) (map[string]interface{}, error) {
	job, err := s.GetJob(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}

	_ = s.db.WithContext(ctx).Model(&ImportJob{}).Where("id = ?", job.ID).Update("status", "preflight_running").Error

	parsed, err := s.loadAndParse(ctx, job)
	if err != nil {
		msg := err.Error()
		_ = s.db.WithContext(ctx).Model(&ImportJob{}).Where("id = ?", job.ID).Updates(map[string]interface{}{
			"status":        "preflight_failed",
			"error_message": msg,
		}).Error
		return nil, err
	}

	if err := s.replaceWarnings(ctx, job.ID, parsed.Warnings); err != nil {
		return nil, err
	}

	confirmToken := uuid.New().String()
	stats := map[string]int{
		"posts":      0,
		"pages":      0,
		"categories": 0,
		"tags":       0,
		"media":      0,
		"menus":      len(parsed.Navigation),
	}
	for _, e := range parsed.Entries {
		if e.Type == "page" {
			stats["pages"]++
		} else {
			stats["posts"]++
		}
	}
	importMode := resolveImportMode(firstNonEmptyString(job.ImportMode, ""))
	targetMode := resolveTargetMode(firstNonEmptyString(job.TargetMode, ""), importMode)
	report := buildPreflightReport(parsed, importMode, targetMode, s.builderHugoCfg)

	summary := map[string]interface{}{
		"detected_type":        parsed.SourceType,
		"can_execute":          len(parsed.Entries) > 0,
		"can_queue_build":      report["build_ready_in_current_builder"],
		"import_mode":          importMode,
		"target_mode":          targetMode,
		"stats":                stats,
		"languages":            parsed.LanguageCounts,
		"is_multilingual":      len(parsed.LanguageCounts) > 1,
		"language_suggestions": keysOfStringIntMap(parsed.LanguageCounts),
		"warnings":             parsed.Warnings,
		"confirm_token":        confirmToken,
		"scan": map[string]bool{
			"navigation":  req.ScanNavigation,
			"media_links": req.ScanMediaLinks,
			"shortcodes":  req.ScanShortcodes,
		},
		"workspace": report,
	}
	sb, _ := json.Marshal(summary)
	summaryStr := string(sb)
	reportBytes, _ := json.Marshal(report)
	reportStr := string(reportBytes)

	opts := map[string]interface{}{}
	if job.OptionsJSON != nil && *job.OptionsJSON != "" {
		_ = json.Unmarshal([]byte(*job.OptionsJSON), &opts)
	}
	opts["confirm_token"] = confirmToken
	ob, _ := json.Marshal(opts)
	optionsStr := string(ob)

	if err := s.db.WithContext(ctx).Model(&ImportJob{}).Where("id = ?", job.ID).Updates(map[string]interface{}{
		"status":                "ready",
		"summary_json":          summaryStr,
		"options_json":          optionsStr,
		"import_mode":           importMode,
		"target_mode":           targetMode,
		"preflight_report_json": reportStr,
	}).Error; err != nil {
		return nil, err
	}
	return summary, nil
}

func (s *Service) Execute(ctx context.Context, tenantID uint64, id uint64, req *ExecuteRequest) (*ImportJob, error) {
	job, err := s.GetJob(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}

	opts := map[string]interface{}{}
	if job.OptionsJSON != nil && *job.OptionsJSON != "" {
		_ = json.Unmarshal([]byte(*job.OptionsJSON), &opts)
	}
	if token, _ := opts["confirm_token"].(string); token != "" && req.ConfirmToken != token {
		return nil, errors.New("confirm_token 无效")
	}

	now := time.Now()
	if err := s.db.WithContext(ctx).Model(&ImportJob{}).Where("id = ?", job.ID).Updates(map[string]interface{}{
		"status":     "running",
		"started_at": now,
	}).Error; err != nil {
		return nil, err
	}

	parsed, err := s.loadAndParse(ctx, job)
	if err != nil {
		msg := err.Error()
		_ = s.db.WithContext(ctx).Model(&ImportJob{}).Where("id = ?", job.ID).Updates(map[string]interface{}{
			"status":        "failed",
			"error_message": msg,
			"finished_at":   time.Now(),
		}).Error
		return nil, err
	}

	site, err := s.tenantService.GetByID(ctx, tenantID)
	if err != nil {
		msg := "获取站点信息失败"
		_ = s.db.WithContext(ctx).Model(&ImportJob{}).Where("id = ?", job.ID).Updates(map[string]interface{}{
			"status":        "failed",
			"error_message": msg,
			"finished_at":   time.Now(),
		}).Error
		return nil, errors.New(msg)
	}

	slugStrategy := resolveStringOption(req.SlugStrategy, opts, "slug_strategy", "suffix")
	navigationMode := resolveStringOption(req.NavigationMode, opts, "navigation_mode", "replace")
	languageStrategy := resolveStringOption(req.LanguageStrategy, opts, "language_strategy", "keep_source")
	defaultLanguage := normalizeLanguage(resolveStringOption(req.DefaultLanguage, opts, "default_language", site.Language))
	if defaultLanguage == "" {
		defaultLanguage = "zh"
	}
	importMode := resolveImportMode(firstNonEmpty(req.ImportMode, firstNonEmptyString(job.ImportMode, "")))
	targetMode := resolveTargetMode(firstNonEmpty(req.TargetMode, firstNonEmptyString(job.TargetMode, "")), importMode)
	languageMap := resolveLanguageMap(req.LanguageMap, opts)
	var workspaceRevisionID *uint64
	if !req.DryRun && s.workspaceSvc != nil {
		_, draftRevision, draftErr := s.workspaceSvc.CreateDraftRevisionForTenant(
			ctx,
			tenantID,
			workspace.RevisionSourceImport,
			&job.CreatedBy,
		)
		if draftErr != nil {
			msg := "创建导入 revision 失败: " + draftErr.Error()
			_ = s.db.WithContext(ctx).Model(&ImportJob{}).Where("id = ?", job.ID).Updates(map[string]interface{}{
				"status":        "failed",
				"error_message": msg,
				"finished_at":   time.Now(),
			}).Error
			return nil, errors.New(msg)
		}
		if draftRevision != nil {
			workspaceRevisionID = &draftRevision.ID
			job.WorkspaceRevisionID = workspaceRevisionID
			if err := s.db.WithContext(ctx).Model(&ImportJob{}).Where("id = ?", job.ID).Update("workspace_revision_id", draftRevision.ID).Error; err != nil {
				return nil, err
			}
		}
	}

	execSummary := map[string]interface{}{
		"detected_type":     parsed.SourceType,
		"import_mode":       importMode,
		"target_mode":       targetMode,
		"languages":         parsed.LanguageCounts,
		"is_multilingual":   len(parsed.LanguageCounts) > 1,
		"dry_run":           req.DryRun,
		"slug_strategy":     slugStrategy,
		"navigation_mode":   navigationMode,
		"language_strategy": languageStrategy,
		"default_language":  defaultLanguage,
	}
	execReport := buildPreflightReport(parsed, importMode, targetMode, s.builderHugoCfg)
	reportBytes, _ := json.Marshal(execReport)
	reportStr := string(reportBytes)
	buildReady := reportBool(execReport, "build_ready_in_current_builder")
	buildBlockers := reportStringSlice(execReport, "hard_build_blockers")

	type importResult struct {
		Created         int `json:"created"`
		Updated         int `json:"updated"`
		Skipped         int `json:"skipped"`
		NavigationItems int `json:"navigation_items"`
	}
	var result importResult

	// Build section name lookup: section slug → display name.
	// Priority: 1) config menu name matching URL  2) _index.md title  3) slug
	sectionNames := buildSectionNameLookup(parsed.SectionMetas, parsed.Menus, parsed.Navigation)

	if !req.DryRun {
		if workspaceRevisionID != nil && s.tenantFS != nil && importMode != ImportModeContentOnly {
			preserved, persistErr := s.persistWorkspaceBase(site.Slug, *workspaceRevisionID, importMode, parsed)
			if persistErr != nil {
				msg := "写入站点工作区失败: " + persistErr.Error()
				_ = s.db.WithContext(ctx).Model(&ImportJob{}).Where("id = ?", job.ID).Updates(map[string]interface{}{
					"status":        "failed",
					"error_message": msg,
					"finished_at":   time.Now(),
				}).Error
				return nil, errors.New(msg)
			}
			execSummary["workspace_base"] = preserved
		}
		workspaceStatus := workspace.WorkspaceStatusActive
		if !buildReady && importMode != ImportModeContentOnly {
			workspaceStatus = workspace.WorkspaceStatusLocked
		}
		if workspaceRevisionID != nil && *workspaceRevisionID > 0 && importMode != ImportModeContentOnly {
			if err := s.syncWorkspaceImportMetadata(ctx, *workspaceRevisionID, job.ArtifactID, reportStr, workspaceStatus); err != nil {
				msg := "更新工作区导入元数据失败: " + err.Error()
				_ = s.db.WithContext(ctx).Model(&ImportJob{}).Where("id = ?", job.ID).Updates(map[string]interface{}{
					"status":        "failed",
					"error_message": msg,
					"finished_at":   time.Now(),
				}).Error
				return nil, errors.New(msg)
			}
		}
		err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			for _, entry := range parsed.Entries {
				entry.Language = resolveEntryLanguage(entry.Language, languageStrategy, defaultLanguage, languageMap)
				act, targetID, targetSlug, procErr := s.importOneEntry(ctx, tx, job, tenantID, slugStrategy, entry, sectionNames, workspaceRevisionID)
				if procErr != nil {
					return procErr
				}
				switch act {
				case "created":
					result.Created++
				case "updated":
					result.Updated++
				case "skipped":
					result.Skipped++
				}
				if err := s.upsertMapping(ctx, tx, job.ID, entry, "contents", targetID, targetSlug, act, ""); err != nil {
					return err
				}
			}

			if navigationMode != "skip" {
				navCount, navErr := s.applyNavigation(ctx, tx, tenantID, navigationMode, parsed.Navigation, parsed.Menus)
				if navErr != nil {
					return navErr
				}
				result.NavigationItems = navCount
			}

			// Static files & theme params are best-effort: failures are
			// logged into job summary as warnings, never block the import.
			if importMode == ImportModeContentOnly && len(parsed.StaticFiles) > 0 {
				if cnt, err := s.applyStaticFiles(tenantID, parsed.StaticFiles); err != nil {
					execSummary["static_warning"] = err.Error()
				} else {
					execSummary["static_files"] = cnt
				}
			}
			if importMode == ImportModeContentOnly && (parsed.ThemeName != "" || len(parsed.ThemeParams) > 0) {
				applied, err := s.applyThemeFromImport(ctx, tx, tenantID, parsed.ThemeName, parsed.ThemeParams)
				if err != nil {
					execSummary["theme_warning"] = err.Error()
				} else if applied {
					execSummary["theme_applied"] = parsed.ThemeName
				}
			}
			return nil
		})
		if err != nil {
			msg := err.Error()
			_ = s.db.WithContext(ctx).Model(&ImportJob{}).Where("id = ?", job.ID).Updates(map[string]interface{}{
				"status":        "failed",
				"error_message": msg,
				"finished_at":   time.Now(),
			}).Error
			return nil, err
		}
	}

	execSummary["result"] = result

	finalStatus := "completed"
	if req.DryRun {
		finalStatus = "ready"
	}
	if !req.DryRun && finalStatus == "completed" && !buildReady {
		execSummary["build"] = map[string]interface{}{
			"stage":             "build_blocked",
			"status":            "blocked",
			"reason":            "external_dependencies_unresolved",
			"build_input_mode":  build.BuildInputModeOverlay,
			"workspace_blocked": true,
			"blockers":          buildBlockers,
		}
		if workspaceRevisionID != nil && *workspaceRevisionID > 0 {
			execSummary["build"].(map[string]interface{})["workspace_revision_id"] = *workspaceRevisionID
		}
	} else if !req.DryRun && finalStatus == "completed" && s.buildPublisher != nil {
		options := []build.BuildOption{build.WithFullRebuild()}
		if workspaceRevisionID != nil && *workspaceRevisionID > 0 {
			options = append(options,
				build.WithWorkspaceRevision(*workspaceRevisionID),
				build.WithBuildInputMode(build.BuildInputModeOverlay),
			)
		}
		buildID, publishErr := s.buildPublisher.PublishBuild(ctx, tenantID, "import_execute", options...)
		if publishErr != nil && !errors.Is(publishErr, build.ErrBuildQueueDisabled) {
			msg := "触发导入构建失败: " + publishErr.Error()
			_ = s.db.WithContext(ctx).Model(&ImportJob{}).Where("id = ?", job.ID).Updates(map[string]interface{}{
				"status":        "failed",
				"error_message": msg,
				"finished_at":   time.Now(),
			}).Error
			return nil, errors.New(msg)
		}
		execSummary["build"] = map[string]interface{}{
			"stage":            "build_queued",
			"status":           "queued",
			"build_job_id":     buildID,
			"reason":           "import_execute",
			"build_input_mode": build.BuildInputModeOverlay,
			"full_rebuild":     true,
		}
		if workspaceRevisionID != nil && *workspaceRevisionID > 0 {
			execSummary["build"].(map[string]interface{})["workspace_revision_id"] = *workspaceRevisionID
			if err := s.markWorkspaceImportBuildQueued(ctx, *workspaceRevisionID); err != nil {
				return nil, err
			}
		}
	}
	sb, _ := json.Marshal(execSummary)
	summaryStr := string(sb)
	if err := s.db.WithContext(ctx).Model(&ImportJob{}).Where("id = ?", job.ID).Updates(map[string]interface{}{
		"status":                finalStatus,
		"finished_at":           time.Now(),
		"summary_json":          summaryStr,
		"error_message":         nil,
		"import_mode":           importMode,
		"target_mode":           targetMode,
		"preflight_report_json": reportStr,
	}).Error; err != nil {
		return nil, err
	}

	return s.GetJob(ctx, tenantID, id)
}

func (s *Service) RetryBuild(ctx context.Context, tenantID uint64, id uint64) (*ImportJob, error) {
	job, err := s.GetJob(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if job.WorkspaceRevisionID == nil || *job.WorkspaceRevisionID == 0 {
		return nil, errors.New("当前导入任务没有可重试的 workspace revision")
	}
	importMode := resolveImportMode(firstNonEmptyString(job.ImportMode, ""))
	if importMode == ImportModeContentOnly {
		return nil, errors.New("content_only 导入不需要重试 workspace build")
	}

	parsed, err := s.loadAndParse(ctx, job)
	if err != nil {
		return nil, err
	}
	targetMode := resolveTargetMode(firstNonEmptyString(job.TargetMode, ""), importMode)
	report := buildPreflightReport(parsed, importMode, targetMode, s.builderHugoCfg)
	if !reportBool(report, "build_ready_in_current_builder") {
		return nil, fmt.Errorf("当前 builder 仍无法解析外部依赖: %s", strings.Join(reportStringSlice(report, "hard_build_blockers"), ", "))
	}
	reportBytes, _ := json.Marshal(report)
	reportStr := string(reportBytes)

	if err := s.syncWorkspaceImportMetadata(ctx, *job.WorkspaceRevisionID, job.ArtifactID, reportStr, workspace.WorkspaceStatusActive); err != nil {
		return nil, err
	}
	if s.buildPublisher == nil {
		return nil, errors.New("build publisher unavailable")
	}
	buildID, publishErr := s.buildPublisher.PublishBuild(
		ctx,
		tenantID,
		"import_execute",
		build.WithWorkspaceRevision(*job.WorkspaceRevisionID),
		build.WithBuildInputMode(build.BuildInputModeOverlay),
		build.WithFullRebuild(),
	)
	if publishErr != nil && !errors.Is(publishErr, build.ErrBuildQueueDisabled) {
		return nil, fmt.Errorf("触发导入构建失败: %w", publishErr)
	}
	if err := s.markWorkspaceImportBuildQueued(ctx, *job.WorkspaceRevisionID); err != nil {
		return nil, err
	}

	summary := map[string]interface{}{}
	if job.SummaryJSON != nil && strings.TrimSpace(*job.SummaryJSON) != "" {
		_ = json.Unmarshal([]byte(*job.SummaryJSON), &summary)
	}
	summary["build"] = map[string]interface{}{
		"stage":                 "build_queued",
		"status":                "queued",
		"build_job_id":          buildID,
		"reason":                "import_execute",
		"build_input_mode":      build.BuildInputModeOverlay,
		"full_rebuild":          true,
		"workspace_revision_id": *job.WorkspaceRevisionID,
		"retry_requested":       true,
	}
	sb, _ := json.Marshal(summary)
	summaryStr := string(sb)
	if err := s.db.WithContext(ctx).Model(&ImportJob{}).Where("id = ?", job.ID).Updates(map[string]interface{}{
		"summary_json":          summaryStr,
		"preflight_report_json": reportStr,
		"error_message":         nil,
		"finished_at":           time.Now(),
	}).Error; err != nil {
		return nil, err
	}
	return s.GetJob(ctx, tenantID, id)
}

func (s *Service) Cancel(ctx context.Context, tenantID, id uint64) (*ImportJob, error) {
	job, err := s.GetJob(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	switch job.Status {
	case "draft", "ready", "running", "preflight_running":
	default:
		return nil, errors.New("当前状态不允许取消")
	}
	now := time.Now()
	if err := s.db.WithContext(ctx).Model(&ImportJob{}).Where("id = ?", job.ID).Updates(map[string]interface{}{
		"status":      "canceled",
		"finished_at": now,
	}).Error; err != nil {
		return nil, err
	}
	return s.GetJob(ctx, tenantID, id)
}

func (s *Service) Rollback(ctx context.Context, tenantID, id uint64, req *RollbackRequest) (*ImportJob, error) {
	job, err := s.GetJob(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if job.Status != "completed" && job.Status != "failed" && job.Status != "canceled" {
		return nil, errors.New("当前状态不允许回滚")
	}

	mode := "best_effort"
	if req != nil && strings.TrimSpace(req.Mode) != "" {
		mode = strings.TrimSpace(req.Mode)
	}
	importMode := resolveImportMode(firstNonEmptyString(job.ImportMode, ""))
	summary := map[string]interface{}{}
	if job.SummaryJSON != nil && strings.TrimSpace(*job.SummaryJSON) != "" {
		_ = json.Unmarshal([]byte(*job.SummaryJSON), &summary)
	}

	var rollbackBuildID uint64
	var rollbackRevisionID uint64
	if job.WorkspaceRevisionID != nil && *job.WorkspaceRevisionID > 0 {
		if s.workspaceSvc == nil {
			if mode == "strict" && importMode != ImportModeContentOnly {
				return nil, errors.New("workspace service unavailable")
			}
		} else {
			currentRevision, loadErr := s.workspaceSvc.MustLoadRevision(ctx, *job.WorkspaceRevisionID)
			if loadErr != nil {
				return nil, loadErr
			}
			if currentRevision == nil {
				if mode == "strict" && importMode != ImportModeContentOnly {
					return nil, fmt.Errorf("workspace revision %d not found", *job.WorkspaceRevisionID)
				}
			} else if currentRevision.ParentRevisionID == nil || *currentRevision.ParentRevisionID == 0 {
				if mode == "strict" && importMode != ImportModeContentOnly {
					return nil, fmt.Errorf("workspace revision %d has no parent revision to roll back to", currentRevision.ID)
				}
			} else {
				rollbackRevisionID = *currentRevision.ParentRevisionID
				if err := s.workspaceSvc.RollbackToRevision(ctx, &rollbackRevisionID); err != nil {
					return nil, err
				}
				if s.buildPublisher == nil {
					if mode == "strict" {
						return nil, errors.New("build publisher unavailable")
					}
				} else {
					rollbackBuildID, err = s.buildPublisher.PublishBuild(
						ctx,
						tenantID,
						"import_rollback",
						build.WithWorkspaceRevision(rollbackRevisionID),
						build.WithBuildInputMode(build.BuildInputModeOverlay),
						build.WithFullRebuild(),
					)
					if err != nil && !errors.Is(err, build.ErrBuildQueueDisabled) {
						return nil, fmt.Errorf("触发导入回滚构建失败: %w", err)
					}
					if err := s.markWorkspaceImportBuildQueued(ctx, rollbackRevisionID); err != nil {
						return nil, err
					}
				}
			}
		}
	}

	if rollbackBuildID == 0 && s.buildPublisher != nil && importMode == ImportModeContentOnly {
		rollbackBuildID, err = s.buildPublisher.PublishBuild(ctx, tenantID, "import_rollback", build.WithFullRebuild())
		if err != nil && mode == "strict" {
			return nil, fmt.Errorf("触发导入回滚构建失败: %w", err)
		}
	}

	if rollbackBuildID > 0 {
		buildSummary := map[string]interface{}{
			"stage":        "build_queued",
			"status":       "queued",
			"build_job_id": rollbackBuildID,
			"reason":       "import_rollback",
			"full_rebuild": true,
		}
		if rollbackRevisionID > 0 {
			buildSummary["workspace_revision_id"] = rollbackRevisionID
			buildSummary["build_input_mode"] = build.BuildInputModeOverlay
		}
		summary["build"] = buildSummary
	}
	rollbackSummary := map[string]interface{}{
		"mode":   mode,
		"status": "rolled_back",
	}
	if req != nil && strings.TrimSpace(req.Reason) != "" {
		rollbackSummary["reason"] = strings.TrimSpace(req.Reason)
	}
	if rollbackRevisionID > 0 {
		rollbackSummary["target_workspace_revision_id"] = rollbackRevisionID
	}
	summary["rollback"] = rollbackSummary
	sb, _ := json.Marshal(summary)
	summaryStr := string(sb)

	now := time.Now()
	if err := s.db.WithContext(ctx).Model(&ImportJob{}).Where("id = ?", job.ID).Updates(map[string]interface{}{
		"status":       "rolled_back",
		"finished_at":  now,
		"summary_json": summaryStr,
	}).Error; err != nil {
		return nil, err
	}
	return s.GetJob(ctx, tenantID, id)
}

func (s *Service) GetReport(ctx context.Context, tenantID, id uint64) (map[string]interface{}, error) {
	job, err := s.GetJob(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}

	var warnCount int64
	if err := s.db.WithContext(ctx).Model(&ImportWarning{}).Where("job_id = ?", job.ID).Count(&warnCount).Error; err != nil {
		return nil, err
	}

	var mappingCount int64
	if err := s.db.WithContext(ctx).Model(&ImportMapping{}).Where("job_id = ?", job.ID).Count(&mappingCount).Error; err != nil {
		return nil, err
	}

	var warnings []ImportWarning
	if err := s.db.WithContext(ctx).Where("job_id = ?", job.ID).Order("id DESC").Limit(100).Find(&warnings).Error; err != nil {
		return nil, err
	}

	var mappings []ImportMapping
	if err := s.db.WithContext(ctx).Where("job_id = ?", job.ID).Order("id ASC").Limit(300).Find(&mappings).Error; err != nil {
		return nil, err
	}

	data := map[string]interface{}{
		"job":            job,
		"warnings_count": warnCount,
		"warnings":       warnings,
		"mappings_count": mappingCount,
		"mappings":       mappings,
		"summary_json":   job.SummaryJSON,
		"error_message":  job.ErrorMessage,
	}
	return data, nil
}

func (s *Service) loadAndParse(ctx context.Context, job *ImportJob) (*parsedImportData, error) {
	if job.SourceMode != "upload_file" {
		return nil, errors.New("当前仅支持 upload_file 导入模式")
	}
	if job.ArtifactID == nil {
		return nil, errors.New("缺少 artifact_id")
	}
	var artifact ImportArtifact
	tx := s.db.WithContext(ctx).Where("id = ?", *job.ArtifactID).Limit(1).Find(&artifact)
	if tx.Error != nil {
		return nil, tx.Error
	}
	if tx.RowsAffected == 0 {
		return nil, errors.New("导入源文件不存在")
	}
	sourceType := job.SourceType
	if strings.TrimSpace(sourceType) == "" || sourceType == "unknown" {
		sourceType = artifact.DetectedType
	}
	return parseImportArtifact(sourceType, artifact.StoragePath)
}

func (s *Service) replaceWarnings(ctx context.Context, jobID uint64, warnings []string) error {
	if err := s.db.WithContext(ctx).Where("job_id = ?", jobID).Delete(&ImportWarning{}).Error; err != nil {
		return err
	}
	for _, w := range warnings {
		msg := strings.TrimSpace(w)
		if msg == "" {
			continue
		}
		item := ImportWarning{
			JobID:    jobID,
			Severity: "warning",
			Code:     "preflight_warning",
			Message:  msg,
		}
		if err := s.db.WithContext(ctx).Create(&item).Error; err != nil {
			return err
		}
	}
	return nil
}

func stringPtrOrNil(v string) *string {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	return &v
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func firstNonEmptyString(v *string, fallback string) string {
	if v == nil {
		return fallback
	}
	if strings.TrimSpace(*v) == "" {
		return fallback
	}
	return strings.TrimSpace(*v)
}

func resolveImportMode(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case ImportModeFullSite:
		return ImportModeFullSite
	case ImportModeHybrid:
		return ImportModeHybrid
	default:
		return ImportModeContentOnly
	}
}

func resolveTargetMode(v, importMode string) string {
	v = strings.TrimSpace(strings.ToLower(v))
	if v != "" {
		return v
	}
	switch importMode {
	case ImportModeFullSite:
		return "site_locked_workspace"
	case ImportModeHybrid:
		return "compatible_workspace"
	default:
		return "managed_editable"
	}
}

type dependencySupportProfile struct {
	GoProxyConfigured              bool
	NPMRegistryConfigured          bool
	CanResolveHugoModules          bool
	CanResolveFrontendDependencies bool
	BuildReadyInCurrentBuilder     bool
	HardBuildBlockers              []string
}

func buildPreflightReport(parsed *parsedImportData, importMode, targetMode string, builderCfg *build.HugoConfig) map[string]interface{} {
	roots := map[string]int{}
	for k, v := range parsed.WorkspaceRoots {
		roots[k] = v
	}
	detectedFullWorkspace := roots["content"] > 0 &&
		(roots["config"] > 0 || roots["root"] > 0) &&
		(roots["layouts"] > 0 || roots["themes"] > 0)
	missing := make([]string, 0, 8)
	for _, root := range []string{"content", "config", "layouts", "assets", "data", "i18n", "static", "archetypes"} {
		if roots[root] == 0 {
			missing = append(missing, root)
		}
	}
	sort.Strings(missing)
	deps := assessDependencySupport(parsed, builderCfg)
	return map[string]interface{}{
		"import_mode":                       importMode,
		"target_mode":                       targetMode,
		"is_hugo_workspace":                 parsed.SourceType == "hugo",
		"detected_full_workspace":           detectedFullWorkspace,
		"workspace_roots":                   roots,
		"missing_workspace_roots":           missing,
		"workspace_files_total":             len(parsed.WorkspaceFiles),
		"requires_hugo_modules":             parsed.UsesModules || parsed.HasGoMod,
		"has_vendored_hugo_modules":         parsed.HasVendorModules,
		"requires_hugo_module_download":     requiresHugoModuleDownload(parsed),
		"requires_module_mounts":            parsed.UsesMounts,
		"requires_custom_outputs":           parsed.UsesOutputs,
		"requires_npm":                      parsed.HasPackageJSON,
		"requires_postcss":                  parsed.HasPostCSS,
		"requires_tailwind":                 parsed.HasTailwind,
		"has_vendored_node_modules":         parsed.HasNodeModules,
		"requires_frontend_install":         requiresFrontendInstall(parsed),
		"frontend_lockfiles":                frontendLockfiles(parsed),
		"frontend_package_manager":          frontendPackageManager(parsed),
		"go_proxy_configured":               deps.GoProxyConfigured,
		"npm_registry_configured":           deps.NPMRegistryConfigured,
		"builder_can_resolve_hugo_modules":  deps.CanResolveHugoModules,
		"builder_can_resolve_frontend_deps": deps.CanResolveFrontendDependencies,
		"build_ready_in_current_builder":    deps.BuildReadyInCurrentBuilder,
		"hard_build_blockers":               deps.HardBuildBlockers,
		"unsupported_workspace_features":    deps.HardBuildBlockers,
		"managed_editable":                  importMode == ImportModeContentOnly,
		"site_locked_workspace":             importMode == ImportModeFullSite,
		"compatible_workspace":              importMode == ImportModeHybrid,
		"recommended_import_mode":           recommendImportMode(parsed),
		"preserve_content_in_base":          importMode == ImportModeFullSite,
	}
}

func assessDependencySupport(parsed *parsedImportData, builderCfg *build.HugoConfig) dependencySupportProfile {
	profile := dependencySupportProfile{
		CanResolveHugoModules:          !requiresHugoModuleDownload(parsed),
		CanResolveFrontendDependencies: !requiresFrontendInstall(parsed),
	}
	if builderCfg != nil {
		profile.GoProxyConfigured = strings.TrimSpace(builderCfg.GoProxy) != ""
		profile.NPMRegistryConfigured = strings.TrimSpace(builderCfg.NPMRegistry) != ""
	}
	if !profile.CanResolveHugoModules && profile.GoProxyConfigured {
		profile.CanResolveHugoModules = true
	}
	if !profile.CanResolveFrontendDependencies && profile.NPMRegistryConfigured {
		profile.CanResolveFrontendDependencies = true
	}
	if !profile.CanResolveHugoModules {
		profile.HardBuildBlockers = append(profile.HardBuildBlockers, "external_hugo_modules")
	}
	if !profile.CanResolveFrontendDependencies {
		profile.HardBuildBlockers = append(profile.HardBuildBlockers, "external_frontend_dependencies")
	}
	profile.BuildReadyInCurrentBuilder = len(profile.HardBuildBlockers) == 0
	return profile
}

func recommendImportMode(parsed *parsedImportData) string {
	if parsed.SourceType != "hugo" {
		return ImportModeContentOnly
	}
	if parsed.UsesMounts || parsed.UsesOutputs {
		return ImportModeFullSite
	}
	if parsed.HasPackageJSON || parsed.HasPostCSS || parsed.HasTailwind || parsed.UsesModules || parsed.WorkspaceRoots["layouts"] > 0 || parsed.WorkspaceRoots["assets"] > 0 || parsed.WorkspaceRoots["themes"] > 0 {
		return ImportModeHybrid
	}
	if parsed.WorkspaceRoots["config"] > 0 || parsed.WorkspaceRoots["i18n"] > 0 || parsed.WorkspaceRoots["data"] > 0 || parsed.WorkspaceRoots["static"] > 0 {
		return ImportModeHybrid
	}
	return ImportModeContentOnly
}

func requiresHugoModuleDownload(parsed *parsedImportData) bool {
	if parsed.HasVendorModules {
		return false
	}
	return parsed.UsesModules || parsed.HasGoMod
}

func requiresFrontendInstall(parsed *parsedImportData) bool {
	if parsed.HasNodeModules {
		return false
	}
	return parsed.HasPackageJSON || parsed.HasPostCSS || parsed.HasTailwind
}

func frontendLockfiles(parsed *parsedImportData) []string {
	lockfiles := make([]string, 0, 3)
	if parsed.HasPackageLock {
		lockfiles = append(lockfiles, "package-lock.json")
	}
	if parsed.HasPnpmLock {
		lockfiles = append(lockfiles, "pnpm-lock.yaml")
	}
	if parsed.HasYarnLock {
		lockfiles = append(lockfiles, "yarn.lock")
	}
	sort.Strings(lockfiles)
	return lockfiles
}

func frontendPackageManager(parsed *parsedImportData) string {
	switch {
	case parsed.HasPnpmLock:
		return "pnpm"
	case parsed.HasYarnLock:
		return "yarn"
	case parsed.HasPackageLock || parsed.HasPackageJSON:
		return "npm"
	default:
		return ""
	}
}

func (s *Service) persistWorkspaceBase(tenantSlug string, revisionID uint64, importMode string, parsed *parsedImportData) (map[string]int, error) {
	if s.tenantFS == nil {
		return nil, errors.New("tenant filesystem not configured")
	}
	baseRoot := filepath.Join(s.tenantFS.WorkspaceSourceDir(tenantSlug, revisionID), "base")
	if _, err := s.tenantFS.EnsureWorkspaceRevisionDirs(tenantSlug, revisionID); err != nil {
		return nil, err
	}
	keepContent := importMode == ImportModeFullSite
	rootsToReset := []string{"config", "layouts", "assets", "data", "i18n", "static", "archetypes", "themes", "node_modules", "_vendor"}
	if keepContent {
		rootsToReset = append(rootsToReset, "content")
	}
	for _, root := range rootsToReset {
		if err := os.RemoveAll(filepath.Join(baseRoot, root)); err != nil {
			return nil, err
		}
	}
	for _, fileName := range []string{"config.toml", "config.yaml", "config.yml", "config.json", "go.mod", "go.sum", "package.json", "package-lock.json", "pnpm-lock.yaml", "yarn.lock", "postcss.config.js", "postcss.config.cjs", "postcss.config.mjs", "tailwind.config.js", "tailwind.config.cjs", "tailwind.config.mjs"} {
		_ = os.Remove(filepath.Join(baseRoot, fileName))
	}
	written := map[string]int{}
	for _, item := range parsed.WorkspaceFiles {
		if item.Path == "" || isUnsafeArchivePath(item.Path) {
			continue
		}
		root := workspaceRootName(item.Path)
		if root == "content" && !keepContent {
			continue
		}
		dst := filepath.Join(baseRoot, filepath.FromSlash(item.Path))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(dst, item.Body, 0o644); err != nil {
			return nil, err
		}
		written[root]++
	}
	written["workspace_files_total"] = len(parsed.WorkspaceFiles)
	return written, nil
}

func nullableString(v string) *string {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	return &v
}

func isMissingWorkspaceImportTableErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "tenant_site_workspaces") &&
		(strings.Contains(msg, "no such table") || strings.Contains(msg, "doesn't exist"))
}

func (s *Service) syncWorkspaceImportMetadata(ctx context.Context, revisionID uint64, artifactID *uint64, reportJSON string, workspaceStatus string) error {
	if s.db == nil || revisionID == 0 {
		return nil
	}
	type revisionRef struct {
		WorkspaceID uint64 `gorm:"column:workspace_id"`
	}
	var ref revisionRef
	if err := s.db.WithContext(ctx).
		Raw(`SELECT workspace_id FROM tenant_workspace_revisions WHERE id = ? LIMIT 1`, revisionID).
		Scan(&ref).Error; err != nil {
		return err
	}
	if ref.WorkspaceID == 0 {
		return nil
	}
	updates := map[string]interface{}{
		"mode":              workspace.ModeImportedSite,
		"source_type":       workspace.SourceFullSiteZip,
		"workspace_status":  firstNonEmpty(workspaceStatus, workspace.WorkspaceStatusActive),
		"capabilities_json": nullableString(reportJSON),
	}
	if artifactID != nil && *artifactID > 0 {
		updates["import_artifact_id"] = *artifactID
	}
	return s.db.WithContext(ctx).
		Table("tenant_site_workspaces").
		Where("id = ?", ref.WorkspaceID).
		Updates(updates).Error
}

func (s *Service) markWorkspaceImportBuildQueued(ctx context.Context, revisionID uint64) error {
	if s.db == nil || revisionID == 0 {
		return nil
	}
	err := s.db.WithContext(ctx).Exec(`
		UPDATE tenant_site_workspaces
		SET workspace_status = ?
		WHERE id = (
			SELECT workspace_id
			FROM tenant_workspace_revisions
			WHERE id = ?
			LIMIT 1
		)
	`, workspace.WorkspaceStatusMigrating, revisionID).Error
	if isMissingWorkspaceImportTableErr(err) {
		return nil
	}
	return err
}

func (s *Service) importOneEntry(ctx context.Context, tx *gorm.DB, job *ImportJob, tenantID uint64, slugStrategy string, entry importEntry, sectionNames map[string]string, workspaceRevisionID *uint64) (action string, targetID *uint64, targetSlug *string, err error) {
	slug := normalizeSlug(entry.Slug)
	if slug == "" {
		slug = normalizeSlug(utilsFallbackSlug(entry.Title, entry.SourcePath))
	}
	if slug == "" {
		return "skipped", nil, nil, nil
	}

	existing, err := s.findContentBySlug(ctx, tx, tenantID, slug)
	if err != nil {
		return "", nil, nil, err
	}

	// If the existing record was soft-deleted, treat it as an overwrite
	// regardless of strategy — the user deleted it and is re-importing.
	if existing != nil && existing.DeletedAt.Valid {
		slugStrategy = "overwrite"
	}

	if existing != nil && slugStrategy == "skip" {
		return "skipped", nil, nil, nil
	}

	if existing != nil && slugStrategy == "suffix" {
		unique, genErr := s.generateUniqueSlug(ctx, tx, tenantID, slug)
		if genErr != nil {
			return "", nil, nil, genErr
		}
		slug = unique
		existing = nil
	}

	if existing != nil && slugStrategy == "overwrite" {
		nextVersion := existing.Version + 1
		body := entry.Body
		if strings.TrimSpace(body) == "" {
			body = "# " + entry.Title + "\n"
		}
		blockPath := block.GenerateMarkdownFilePath(existing.UUID, nextVersion)
		contentHash, writeErr := s.writeMarkdown(blockPath, body)
		if writeErr != nil {
			return "", nil, nil, writeErr
		}

		updates := map[string]interface{}{
			"title":           pickFirstNonEmpty(entry.Title, existing.Title),
			"type":            pickFirstNonEmpty(entry.Type, existing.Type),
			"status":          normalizeContentStatus(entry.Status),
			"language":        normalizeLanguage(entry.Language),
			"version":         nextVersion,
			"block_file_path": blockPath,
			"content_hash":    contentHash,
			"published_at":    entry.PublishedAt,
			"updated_at":      time.Now(),
			"source_path":     nullableString(entry.SourcePath),
			"logical_path":    nullableString(entry.LogicalPath),
			"bundle_kind":     nullableString(entry.BundleKind),
			"section_path":    nullableString(entry.SectionPath),
			"source_format":   nullableString(entry.SourceFormat),
		}
		if entry.SourceFrontMatter != "" {
			updates["source_front_matter"] = entry.SourceFrontMatter
		}
		if entry.MetaJSON != "" {
			updates["meta_json"] = entry.MetaJSON
		}
		// Preserve imported metadata fields when non-empty.
		if entry.Layout != "" {
			updates["layout"] = entry.Layout
		}
		if entry.Excerpt != "" {
			updates["excerpt"] = entry.Excerpt
		}
		if entry.CoverImageURL != "" {
			updates["cover_image_url"] = entry.CoverImageURL
		}
		if updates["language"] == "" {
			updates["language"] = "zh"
		}
		if workspaceRevisionID != nil && *workspaceRevisionID > 0 {
			updates["workspace_revision_id"] = *workspaceRevisionID
		}
		// Use Unscoped so the UPDATE also clears deleted_at for soft-deleted records,
		// effectively restoring them. Without Unscoped, GORM skips soft-deleted rows.
		updates["deleted_at"] = nil
		if err := tx.Unscoped().Model(&contentRow{}).Where("id = ?", existing.ID).Updates(updates).Error; err != nil {
			return "", nil, nil, err
		}
		if err := s.syncEntryTaxonomies(ctx, tx, tenantID, existing.ID, entry, sectionNames); err != nil {
			return "", nil, nil, err
		}
		tid := existing.ID
		ts := existing.Slug
		return "updated", &tid, &ts, nil
	}

	body := entry.Body
	if strings.TrimSpace(body) == "" {
		body = "# " + entry.Title + "\n"
	}
	contentUUID := uuid.New().String()
	blockPath := block.GenerateMarkdownFilePath(contentUUID, 1)
	contentHash, writeErr := s.writeMarkdown(blockPath, body)
	if writeErr != nil {
		return "", nil, nil, writeErr
	}

	lang := normalizeLanguage(entry.Language)
	if lang == "" {
		lang = "zh"
	}
	status := normalizeContentStatus(entry.Status)
	title := pickFirstNonEmpty(entry.Title, slug)
	typ := pickFirstNonEmpty(entry.Type, "post")

	row := &contentRow{
		UUID:                contentUUID,
		TenantID:            tenantID,
		Title:               title,
		Slug:                slug,
		AuthorID:            job.CreatedBy,
		Type:                typ,
		Status:              status,
		RenderMode:          "static",
		Visibility:          "public",
		Language:            lang,
		Layout:              entry.Layout,
		Excerpt:             entry.Excerpt,
		CoverImageURL:       entry.CoverImageURL,
		MetaJSON:            nullableString(entry.MetaJSON),
		SourcePath:          nullableString(entry.SourcePath),
		LogicalPath:         nullableString(entry.LogicalPath),
		BundleKind:          nullableString(entry.BundleKind),
		SectionPath:         nullableString(entry.SectionPath),
		SourceFrontMatter:   nullableString(entry.SourceFrontMatter),
		SourceFormat:        nullableString(entry.SourceFormat),
		Version:             1,
		BlockFilePath:       &blockPath,
		ContentHash:         &contentHash,
		PublishedAt:         entry.PublishedAt,
		WorkspaceRevisionID: workspaceRevisionID,
	}
	if status != "published" {
		row.PublishedAt = nil
	}
	if err := tx.Create(row).Error; err != nil {
		return "", nil, nil, err
	}
	if err := s.syncEntryTaxonomies(ctx, tx, tenantID, row.ID, entry, sectionNames); err != nil {
		return "", nil, nil, err
	}

	tid := row.ID
	ts := row.Slug
	return "created", &tid, &ts, nil
}

func (s *Service) syncEntryTaxonomies(ctx context.Context, tx *gorm.DB, tenantID uint64, contentID uint64, entry importEntry, sectionNames map[string]string) error {
	if err := tx.WithContext(ctx).Exec("DELETE FROM content_categories WHERE content_id = ?", contentID).Error; err != nil {
		return err
	}
	if err := tx.WithContext(ctx).Exec("DELETE FROM content_tags WHERE content_id = ?", contentID).Error; err != nil {
		return err
	}

	if len(entry.Categories) > 0 {
		for _, catName := range entry.Categories {
			catSlug := normalizeSlug(catName)
			if catSlug == "" {
				continue
			}
			// Resolve the display name: sectionNames lookup has the best
			// name derived from config menus or _index.md title.
			displayName := catName
			if better, ok := sectionNames[catSlug]; ok && better != "" {
				displayName = better
			}
			catID, findErr := s.findOrCreateCategory(ctx, tx, tenantID, displayName, catSlug)
			if findErr != nil {
				continue // non-fatal: skip this category
			}
			if err := insertIgnoreRelation(ctx, tx, "content_categories", "content_id", contentID, "category_id", uint64(catID)); err != nil {
				return err
			}
		}
	}

	if len(entry.FrontMatterTags) > 0 {
		for _, tagName := range entry.FrontMatterTags {
			tagSlug := normalizeSlug(tagName)
			if tagSlug == "" {
				continue
			}
			tagID, findErr := s.findOrCreateTag(ctx, tx, tenantID, tagName, tagSlug)
			if findErr != nil {
				continue // non-fatal
			}
			if err := insertIgnoreRelation(ctx, tx, "content_tags", "content_id", contentID, "tag_id", uint64(tagID)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) syncEntryMetaJSON(ctx context.Context, tx *gorm.DB, contentID uint64, entry importEntry) (bool, error) {
	if strings.TrimSpace(entry.MetaJSON) == "" {
		return false, nil
	}
	if err := tx.WithContext(ctx).Model(&contentRow{}).Where("id = ?", contentID).Update("meta_json", entry.MetaJSON).Error; err != nil {
		return false, err
	}
	return true, nil
}

func insertIgnoreRelation(ctx context.Context, tx *gorm.DB, table, leftColumn string, leftValue uint64, rightColumn string, rightValue uint64) error {
	switch tx.Dialector.Name() {
	case "mysql":
		return tx.WithContext(ctx).Exec(
			fmt.Sprintf("INSERT IGNORE INTO %s (%s, %s) VALUES (?, ?)", table, leftColumn, rightColumn),
			leftValue,
			rightValue,
		).Error
	case "sqlite":
		return tx.WithContext(ctx).Exec(
			fmt.Sprintf("INSERT OR IGNORE INTO %s (%s, %s) VALUES (?, ?)", table, leftColumn, rightColumn),
			leftValue,
			rightValue,
		).Error
	default:
		return tx.WithContext(ctx).Table(table).Create(map[string]interface{}{
			leftColumn:  leftValue,
			rightColumn: rightValue,
		}).Error
	}
}

func (s *Service) findContentBySlug(ctx context.Context, tx *gorm.DB, tenantID uint64, slug string) (*contentRow, error) {
	var row contentRow
	// Unscoped to include soft-deleted records — the DB unique index
	// uk_tenant_slug covers ALL rows regardless of deleted_at, so we must
	// detect soft-deleted slugs to avoid duplicate-entry errors on re-import.
	q := tx.WithContext(ctx).Unscoped().Where("tenant_id = ? AND slug = ?", tenantID, slug).Limit(1).Find(&row)
	if q.Error != nil {
		return nil, q.Error
	}
	if q.RowsAffected == 0 {
		return nil, nil
	}
	return &row, nil
}

func (s *Service) generateUniqueSlug(ctx context.Context, tx *gorm.DB, tenantID uint64, base string) (string, error) {
	base = normalizeSlug(base)
	if base == "" {
		base = "imported"
	}
	slug := base
	for i := 2; i <= 9999; i++ {
		// findContentBySlug is Unscoped (includes soft-deleted), which is
		// correct here — the DB unique index covers all rows.
		found, err := s.findContentBySlug(ctx, tx, tenantID, slug)
		if err != nil {
			return "", err
		}
		if found == nil {
			return slug, nil
		}
		slug = fmt.Sprintf("%s-%d", base, i)
	}
	return "", errors.New("无法生成唯一 slug")
}

func (s *Service) writeMarkdown(blockPath string, body string) (string, error) {
	if err := block.WriteMarkdownFile(s.contentDir, blockPath, body); err != nil {
		return "", err
	}
	h := sha256.Sum256([]byte(body))
	return hex.EncodeToString(h[:]), nil
}

// findOrCreateCategory looks up a category by tenant+slug, creating it if it
// does not exist. Returns the category ID.
func (s *Service) findOrCreateCategory(ctx context.Context, tx *gorm.DB, tenantID uint64, name, slug string) (uint, error) {
	var id uint
	err := tx.WithContext(ctx).
		Raw("SELECT id FROM categories WHERE tenant_id = ? AND slug = ? LIMIT 1", tenantID, slug).
		Scan(&id).Error
	if err != nil {
		return 0, err
	}
	if id > 0 {
		return id, nil
	}
	// Create new category.
	result := tx.WithContext(ctx).Exec(
		"INSERT INTO categories (tenant_id, name, slug, sort_order, created_at) VALUES (?, ?, ?, 0, CURRENT_TIMESTAMP)",
		tenantID, name, slug,
	)
	if result.Error != nil {
		return 0, result.Error
	}
	// Re-read the ID (RowsAffected-based approach is fragile across drivers).
	err = tx.WithContext(ctx).
		Raw("SELECT id FROM categories WHERE tenant_id = ? AND slug = ? LIMIT 1", tenantID, slug).
		Scan(&id).Error
	return id, err
}

// findOrCreateTag looks up a tag by tenant+slug, creating it if it does not
// exist. Returns the tag ID.
func (s *Service) findOrCreateTag(ctx context.Context, tx *gorm.DB, tenantID uint64, name, slug string) (uint, error) {
	var id uint
	err := tx.WithContext(ctx).
		Raw("SELECT id FROM tags WHERE tenant_id = ? AND slug = ? LIMIT 1", tenantID, slug).
		Scan(&id).Error
	if err != nil {
		return 0, err
	}
	if id > 0 {
		return id, nil
	}
	result := tx.WithContext(ctx).Exec(
		"INSERT INTO tags (tenant_id, name, slug, created_at) VALUES (?, ?, ?, CURRENT_TIMESTAMP)",
		tenantID, name, slug,
	)
	if result.Error != nil {
		return 0, result.Error
	}
	err = tx.WithContext(ctx).
		Raw("SELECT id FROM tags WHERE tenant_id = ? AND slug = ? LIMIT 1", tenantID, slug).
		Scan(&id).Error
	return id, err
}

// buildSectionNameLookup builds a map from section slug to display name.
// Resolution priority:
//  1. Config menu item whose URL matches /<section>/ → use menu name
//  2. _index.md front matter title → section metadata
//  3. Fallback: slug itself (not stored here — caller uses slug if map miss)
func buildSectionNameLookup(
	sectionMetas map[string]sectionMeta,
	menus MenuConfigJSON,
	navigation []tenant.NavigationItem,
) map[string]string {
	names := map[string]string{}

	// Layer 2: _index.md titles (lower priority, set first so menus override).
	for slug, meta := range sectionMetas {
		if meta.Title != "" {
			names[slug] = meta.Title
		}
	}

	// Layer 1: menu items whose URL matches a section (highest priority).
	// Check multi-lang menus first.
	for _, perLang := range menus {
		for _, items := range perLang {
			for _, item := range items {
				url := strings.Trim(toString(item["url"]), "/")
				name := toString(item["name"])
				if name == "" {
					name = toString(item["title"])
				}
				if url != "" && name != "" {
					// URL like "posts" or "/posts/" → slug "posts"
					slug := normalizeSlug(url)
					if slug != "" {
						names[slug] = name
					}
				}
			}
		}
	}

	// Also check legacy Navigation items.
	for _, nav := range navigation {
		url := strings.Trim(nav.URL, "/")
		if url != "" && nav.Label != "" {
			slug := normalizeSlug(url)
			if slug != "" {
				// Only set if not already set by multi-lang menus.
				if _, exists := names[slug]; !exists {
					names[slug] = nav.Label
				}
			}
		}
	}

	return names
}

func (s *Service) upsertMapping(ctx context.Context, tx *gorm.DB, jobID uint64, entry importEntry, targetTable string, targetID *uint64, targetSlug *string, action string, message string) error {
	sourceIDVal := strings.TrimSpace(entry.SourceID)
	if sourceIDVal == "" {
		sourceIDVal = strings.TrimSpace(entry.SourcePath)
	}
	if sourceIDVal == "" {
		sourceIDVal = strings.TrimSpace(entry.SourceSlug)
	}
	if sourceIDVal == "" {
		sourceIDVal = entry.Slug
	}

	srcID := sourceIDVal
	srcSlug := strings.TrimSpace(entry.SourceSlug)
	if srcSlug == "" {
		srcSlug = entry.Slug
	}
	srcPath := strings.TrimSpace(entry.SourcePath)

	item := ImportMapping{
		JobID:       jobID,
		EntityType:  pickFirstNonEmpty(entry.Type, "post"),
		SourceID:    &srcID,
		SourceSlug:  &srcSlug,
		TargetTable: targetTable,
		TargetID:    targetID,
		TargetSlug:  targetSlug,
		Action:      action,
	}
	if srcPath != "" {
		item.SourcePath = &srcPath
	}
	if strings.TrimSpace(message) != "" {
		msg := strings.TrimSpace(message)
		item.Message = &msg
	}

	return tx.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: "job_id"},
			{Name: "entity_type"},
			{Name: "source_id"},
			{Name: "source_slug"},
		},
		DoUpdates: clause.AssignmentColumns([]string{"target_table", "target_id", "target_slug", "action", "message"}),
	}).Create(&item).Error
}

// applyNavigation persists navigation into tenants.settings.navigation.
//
// Priority:
//
//  1. multiLang non-empty  → write the new {menu:{lang:[items]}} format
//     directly. Multi-language imports go through this path.
//
//  2. legacy non-empty     → wrap into {main:{<primary_lang>:[items]}}
//     so downstream readers (build.BuildAllMenus) see the new shape
//     regardless of source.
//
//  3. neither              → no-op.
//
// `mode` ("replace" / "append" / "skip") still applies but operates on the
// upgraded structure: replace overwrites the entire navigation map; append
// merges per-(menu,lang) lists with deduplication.
func (s *Service) applyNavigation(
	ctx context.Context, tx *gorm.DB, tenantID uint64, mode string,
	legacy []tenant.NavigationItem, multiLang MenuConfigJSON,
) (int, error) {

	if len(legacy) == 0 && len(multiLang) == 0 {
		return 0, nil
	}

	var site tenant.Tenant
	q := tx.WithContext(ctx).Where("id = ?", tenantID).Limit(1).Find(&site)
	if q.Error != nil {
		return 0, q.Error
	}
	if q.RowsAffected == 0 {
		return 0, gorm.ErrRecordNotFound
	}
	primaryLang := strings.ToLower(strings.TrimSpace(site.Language))
	if primaryLang == "" {
		primaryLang = "zh"
	}
	if dash := strings.IndexByte(primaryLang, '-'); dash > 0 {
		primaryLang = primaryLang[:dash]
	}

	// Compose the desired navigation map.
	desired := MenuConfigJSON{}
	if len(multiLang) > 0 {
		// Deep copy
		for menuName, perLang := range multiLang {
			if _, ok := desired[menuName]; !ok {
				desired[menuName] = map[string][]map[string]interface{}{}
			}
			for lang, items := range perLang {
				desired[menuName][lang] = items
			}
		}
	}
	if len(legacy) > 0 {
		legacyItems := make([]map[string]interface{}, 0, len(legacy))
		for i, it := range legacy {
			legacyItems = append(legacyItems, map[string]interface{}{
				"name":   it.Label,
				"url":    it.URL,
				"weight": (i + 1) * 10,
			})
		}
		// Only fill main.<primaryLang> if the multi-lang source didn't
		// already supply it (multi-lang takes priority).
		if _, ok := desired["main"]; !ok {
			desired["main"] = map[string][]map[string]interface{}{}
		}
		if _, ok := desired["main"][primaryLang]; !ok {
			desired["main"][primaryLang] = legacyItems
		}
	}

	if mode == "append" {
		existing := parseExistingMenuConfig(site.Settings)
		desired = mergeMenuConfigs(existing, desired)
	}

	settingsMap := map[string]interface{}{}
	if site.Settings != nil && strings.TrimSpace(*site.Settings) != "" {
		_ = json.Unmarshal([]byte(*site.Settings), &settingsMap)
	}
	settingsMap["navigation"] = desired
	raw, _ := json.Marshal(settingsMap)
	settingsStr := string(raw)
	if err := tx.WithContext(ctx).Model(&tenant.Tenant{}).Where("id = ?", tenantID).Update("settings", settingsStr).Error; err != nil {
		return 0, err
	}

	// Total item count across all (menu,lang) for the summary.
	total := 0
	for _, perLang := range desired {
		for _, items := range perLang {
			total += len(items)
		}
	}
	return total, nil
}

// parseExistingMenuConfig reads tenants.settings.navigation in the new
// MenuConfig format, transparently upgrading the legacy single-array form.
func parseExistingMenuConfig(raw *string) MenuConfigJSON {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return MenuConfigJSON{}
	}
	settings := map[string]json.RawMessage{}
	if err := json.Unmarshal([]byte(*raw), &settings); err != nil {
		return MenuConfigJSON{}
	}
	navRaw, ok := settings["navigation"]
	if !ok || len(navRaw) == 0 {
		return MenuConfigJSON{}
	}
	// Detect legacy [items] form.
	for _, b := range navRaw {
		if b == ' ' || b == '\t' || b == '\n' || b == '\r' {
			continue
		}
		if b == '[' {
			var legacy []map[string]interface{}
			if json.Unmarshal(navRaw, &legacy) != nil {
				return MenuConfigJSON{}
			}
			items := make([]map[string]interface{}, 0, len(legacy))
			for _, m := range legacy {
				name := pickFirstNonEmpty(toString(m["name"]), toString(m["label"]), toString(m["title"]))
				url := normalizeNavURL(toString(m["url"]))
				if name == "" || url == "" {
					continue
				}
				items = append(items, map[string]interface{}{"name": name, "url": url})
			}
			return MenuConfigJSON{"main": map[string][]map[string]interface{}{"zh": items}}
		}
		break
	}
	var cfg MenuConfigJSON
	if json.Unmarshal(navRaw, &cfg) != nil {
		return MenuConfigJSON{}
	}
	if cfg == nil {
		return MenuConfigJSON{}
	}
	return cfg
}

// mergeMenuConfigs combines two MenuConfigs. For each (menu,lang), `b`'s
// items are appended to `a`'s with dedup by lowercased name+url.
func mergeMenuConfigs(a, b MenuConfigJSON) MenuConfigJSON {
	out := MenuConfigJSON{}
	for k, v := range a {
		out[k] = map[string][]map[string]interface{}{}
		for lang, items := range v {
			cp := make([]map[string]interface{}, len(items))
			copy(cp, items)
			out[k][lang] = cp
		}
	}
	for menuName, perLang := range b {
		if _, ok := out[menuName]; !ok {
			out[menuName] = map[string][]map[string]interface{}{}
		}
		for lang, incoming := range perLang {
			merged := append([]map[string]interface{}{}, out[menuName][lang]...)
			seen := map[string]struct{}{}
			for _, m := range merged {
				k := strings.ToLower(toString(m["name"])) + "|" + strings.ToLower(toString(m["url"]))
				seen[k] = struct{}{}
			}
			for _, m := range incoming {
				k := strings.ToLower(toString(m["name"])) + "|" + strings.ToLower(toString(m["url"]))
				if _, ok := seen[k]; ok {
					continue
				}
				seen[k] = struct{}{}
				merged = append(merged, m)
			}
			out[menuName][lang] = merged
		}
	}
	return out
}

// applyStaticFiles writes imported static/ files into the tenant's
// persistent static directory. The build pipeline will pull from there
// on each build.
func (s *Service) applyStaticFiles(tenantID uint64, files []importStaticFile) (int, error) {
	if s.tenantFS == nil {
		return 0, fmt.Errorf("tenant filesystem manager not configured")
	}
	var t tenant.Tenant
	if err := s.db.Where("id = ?", tenantID).First(&t).Error; err != nil {
		return 0, err
	}
	staticRoot := filepath.Join(s.tenantFS.GetDataRoot(), t.Slug, "static")
	if err := os.MkdirAll(staticRoot, 0o755); err != nil {
		return 0, err
	}
	written := 0
	for _, f := range files {
		// Defence in depth: even though the parser rejected unsafe paths,
		// re-clean here.
		clean := filepath.Clean(f.Path)
		if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
			continue
		}
		dst := filepath.Join(staticRoot, clean)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return written, err
		}
		if err := os.WriteFile(dst, f.Body, 0o644); err != nil {
			return written, err
		}
		written++
	}
	return written, nil
}

// applyThemeFromImport sets the tenant's theme name + theme params if a
// matching platform theme exists. Skips silently when the theme is unknown
// to the platform — it's not safe to install a third-party theme this way.
func (s *Service) applyThemeFromImport(
	ctx context.Context, tx *gorm.DB, tenantID uint64,
	themeName string, params map[string]any,
) (bool, error) {

	updates := map[string]interface{}{}
	if themeName != "" && s.tenantFS != nil {
		// Only accept the theme name if a platform theme by that name exists.
		platformDir := s.tenantFS.PlatformThemeDir(themeName)
		if info, err := os.Stat(platformDir); err == nil && info.IsDir() {
			updates["theme_name"] = themeName
		}
	}
	if len(params) > 0 {
		raw, _ := json.Marshal(params)
		updates["theme_params"] = string(raw)
	}
	if len(updates) == 0 {
		return false, nil
	}
	if err := tx.WithContext(ctx).
		Table("tenant_theme_config").
		Where("tenant_id = ?", tenantID).
		Updates(updates).Error; err != nil {
		return false, err
	}
	return true, nil
}

func parseNavigationFromSettings(raw *string) []tenant.NavigationItem {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil
	}
	obj := map[string]interface{}{}
	if err := json.Unmarshal([]byte(*raw), &obj); err != nil {
		return nil
	}
	list, _ := obj["navigation"].([]interface{})
	out := make([]tenant.NavigationItem, 0, len(list))
	for _, it := range list {
		m := asMap(it)
		label := toString(m["label"])
		url := normalizeNavURL(toString(m["url"]))
		if label == "" || url == "" {
			continue
		}
		out = append(out, tenant.NavigationItem{Label: label, URL: url})
	}
	return out
}

func dedupeNavigation(items []tenant.NavigationItem) []tenant.NavigationItem {
	seen := map[string]struct{}{}
	out := make([]tenant.NavigationItem, 0, len(items))
	for _, item := range items {
		label := strings.TrimSpace(item.Label)
		url := normalizeNavURL(item.URL)
		if label == "" || url == "" {
			continue
		}
		key := strings.ToLower(label) + "|" + strings.ToLower(url)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, tenant.NavigationItem{Label: label, URL: url})
	}
	return out
}

func resolveStringOption(reqValue string, opts map[string]interface{}, key string, fallback string) string {
	if strings.TrimSpace(reqValue) != "" {
		return strings.TrimSpace(reqValue)
	}
	if opts != nil {
		if v, ok := opts[key]; ok {
			s := strings.TrimSpace(fmt.Sprintf("%v", v))
			if s != "" {
				return s
			}
		}
	}
	return strings.TrimSpace(fallback)
}

func resolveLanguageMap(reqMap map[string]string, opts map[string]interface{}) map[string]string {
	out := map[string]string{}
	for k, v := range reqMap {
		nk := normalizeLanguage(k)
		nv := normalizeLanguage(v)
		if nk != "" && nv != "" {
			out[nk] = nv
		}
	}
	if len(out) > 0 {
		return out
	}
	raw, ok := opts["language_map"]
	if !ok {
		return out
	}
	switch v := raw.(type) {
	case map[string]string:
		for k, vv := range v {
			nk := normalizeLanguage(k)
			nv := normalizeLanguage(vv)
			if nk != "" && nv != "" {
				out[nk] = nv
			}
		}
	case map[string]interface{}:
		for k, vv := range v {
			nk := normalizeLanguage(k)
			nv := normalizeLanguage(fmt.Sprintf("%v", vv))
			if nk != "" && nv != "" {
				out[nk] = nv
			}
		}
	}
	return out
}

func resolveEntryLanguage(sourceLanguage, strategy, defaultLanguage string, languageMap map[string]string) string {
	src := normalizeLanguage(sourceLanguage)
	switch strings.ToLower(strings.TrimSpace(strategy)) {
	case "default":
		return defaultLanguage
	case "map":
		if mapped, ok := languageMap[src]; ok && mapped != "" {
			return mapped
		}
		return defaultLanguage
	default: // keep_source
		if src != "" {
			return src
		}
		return defaultLanguage
	}
}

func normalizeContentStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "published", "publish":
		return "published"
	default:
		return "draft"
	}
}

func keysOfStringIntMap(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

func reportBool(m map[string]interface{}, key string) bool {
	if m == nil {
		return false
	}
	v, ok := m[key].(bool)
	return ok && v
}

func reportStringSlice(m map[string]interface{}, key string) []string {
	if m == nil {
		return nil
	}
	raw, ok := m[key].([]interface{})
	if ok {
		out := make([]string, 0, len(raw))
		for _, item := range raw {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	}
	if direct, ok := m[key].([]string); ok {
		return append([]string(nil), direct...)
	}
	return nil
}

func utilsFallbackSlug(values ...string) string {
	for _, v := range values {
		s := strings.TrimSpace(v)
		if s == "" {
			continue
		}
		if n, err := strconv.Atoi(s); err == nil {
			return fmt.Sprintf("imported-%d", n)
		}
		slug := normalizeSlug(s)
		if slug != "" {
			return slug
		}
	}
	return "imported-" + uuid.New().String()[:8]
}

type contentRow struct {
	ID                  uint64         `gorm:"primaryKey;autoIncrement"`
	UUID                string         `gorm:"type:varchar(36)"`
	TenantID            uint64         `gorm:"column:tenant_id"`
	Title               string         `gorm:"type:varchar(512)"`
	Slug                string         `gorm:"type:varchar(255)"`
	AuthorID            uint64         `gorm:"column:author_id"`
	Type                string         `gorm:"type:varchar(20)"`
	Status              string         `gorm:"type:varchar(20)"`
	RenderMode          string         `gorm:"column:render_mode"`
	Visibility          string         `gorm:"column:visibility"`
	Language            string         `gorm:"type:varchar(16)"`
	Layout              string         `gorm:"column:layout"`
	Excerpt             string         `gorm:"column:excerpt"`
	CoverImageURL       string         `gorm:"column:cover_image_url"`
	MetaJSON            *string        `gorm:"column:meta_json"`
	SourcePath          *string        `gorm:"column:source_path"`
	LogicalPath         *string        `gorm:"column:logical_path"`
	BundleKind          *string        `gorm:"column:bundle_kind"`
	SectionPath         *string        `gorm:"column:section_path"`
	SourceFrontMatter   *string        `gorm:"column:source_front_matter"`
	SourceFormat        *string        `gorm:"column:source_format"`
	Version             uint           `gorm:"column:version"`
	BlockFilePath       *string        `gorm:"column:block_file_path"`
	ContentHash         *string        `gorm:"column:content_hash"`
	PublishedAt         *time.Time     `gorm:"column:published_at"`
	WorkspaceRevisionID *uint64        `gorm:"column:workspace_revision_id"`
	DeletedAt           gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (contentRow) TableName() string { return "contents" }

func detectSourceType(filename string, preferred string) string {
	p := strings.ToLower(strings.TrimSpace(preferred))
	if p == "hugo" || p == "ghost" || p == "wordpress" {
		return p
	}
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".xml":
		return "wordpress"
	case ".json":
		return "ghost"
	case ".zip":
		return "hugo"
	default:
		return "unknown"
	}
}
