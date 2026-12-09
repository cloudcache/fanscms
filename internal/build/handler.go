package build

import (
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Handler provides HTTP endpoints for build history and notifications.
type Handler struct {
	db        *gorm.DB
	publisher *BuildPublisher
	outputDir string
}

// NewHandler creates a new build Handler.
func NewHandler(db *gorm.DB, publisher *BuildPublisher, outputDir string) *Handler {
	return &Handler{db: db, publisher: publisher, outputDir: outputDir}
}

// RegisterRoutes registers build-related routes.
func (h *Handler) RegisterRoutes(creatorGroup *gin.RouterGroup, adminGroup ...*gin.RouterGroup) {
	creatorGroup.GET("/builds", h.ListBuilds)
	creatorGroup.GET("/builds/:id", h.GetBuild)
	creatorGroup.POST("/builds/:id/rollback", h.RollbackBuild)
	creatorGroup.GET("/notifications", h.ListNotifications)
	creatorGroup.GET("/notifications/unread-count", h.UnreadCount)
	creatorGroup.PUT("/notifications/:id/read", h.MarkRead)

	if len(adminGroup) > 0 && adminGroup[0] != nil {
		// Shared adminGroup enforces auth only; these platform build-ops require admin+.
		ag := adminGroup[0].Group("")
		ag.Use(middleware.RequireRole("admin"))
		ag.GET("/builds", h.AdminListBuilds)
		ag.POST("/builds/trigger", h.AdminTriggerBuild)
		ag.POST("/builds/cache-purge", h.AdminPurgeCache)
		ag.POST("/builds/fix-stuck", h.AdminFixStuckJobs)
	}
}

// ListBuilds handles GET /creator/builds
func (h *Handler) ListBuilds(c *gin.Context) {
	tenantID := h.getTenantID(c)
	if tenantID == 0 {
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	perPage, _ := strconv.Atoi(c.DefaultQuery("per_page", "20"))
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}

	var total int64
	h.db.Model(&BuildJob{}).Where("tenant_id = ?", tenantID).Count(&total)

	var jobs []BuildJob
	h.db.Where("tenant_id = ?", tenantID).
		Order("created_at DESC").
		Offset((page - 1) * perPage).
		Limit(perPage).
		Find(&jobs)

	response.SuccessWithMeta(c, jobs, &response.Meta{
		Page:    page,
		PerPage: perPage,
		Total:   total,
	})
}

// GetBuild handles GET /creator/builds/:id
func (h *Handler) GetBuild(c *gin.Context) {
	tenantID := h.getTenantID(c)
	if tenantID == 0 {
		return
	}

	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	var job BuildJob
	if err := h.db.Where("id = ? AND tenant_id = ?", id, tenantID).First(&job).Error; err != nil {
		response.NotFound(c, "构建记录不存在")
		return
	}

	response.Success(c, job)
}

// RollbackBuild handles POST /creator/builds/:id/rollback
func (h *Handler) RollbackBuild(c *gin.Context) {
	tenantID := h.getTenantID(c)
	if tenantID == 0 {
		return
	}

	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)

	// Find the target build (must be success)
	var targetJob BuildJob
	if err := h.db.Where("id = ? AND tenant_id = ? AND status = ?", id, tenantID, StatusSuccess).First(&targetJob).Error; err != nil {
		response.NotFound(c, "目标构建不存在或未成功")
		return
	}

	if targetJob.OutputCommit == nil || *targetJob.OutputCommit == "" {
		response.BadRequest(c, "目标构建没有可回退的 commit")
		return
	}

	// Enqueue rollback build
	jobID, err := h.publisher.PublishBuild(c.Request.Context(), tenantID, "rollback",
		WithCommitHash(*targetJob.OutputCommit),
		WithFullRebuild(),
	)
	if err != nil {
		response.InternalError(c, "回退失败: "+err.Error())
		return
	}

	response.Success(c, gin.H{
		"build_job_id":      jobID,
		"rollback_to_build": id,
		"commit_hash":       *targetJob.OutputCommit,
	})
}

// ListNotifications handles GET /creator/notifications
func (h *Handler) ListNotifications(c *gin.Context) {
	tenantID := h.getTenantID(c)
	if tenantID == 0 {
		return
	}

	unreadOnly := c.Query("unread") == "true"
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	perPage, _ := strconv.Atoi(c.DefaultQuery("per_page", "20"))
	if page < 1 {
		page = 1
	}

	query := h.db.Where("tenant_id = ?", tenantID)
	if unreadOnly {
		query = query.Where("is_read = ?", false)
	}

	var total int64
	query.Model(&BuildNotification{}).Count(&total)

	var notifications []BuildNotification
	query.Order("created_at DESC").
		Offset((page - 1) * perPage).
		Limit(perPage).
		Find(&notifications)

	response.SuccessWithMeta(c, notifications, &response.Meta{
		Page:    page,
		PerPage: perPage,
		Total:   total,
	})
}

// UnreadCount handles GET /creator/notifications/unread-count
func (h *Handler) UnreadCount(c *gin.Context) {
	tenantID := h.getTenantID(c)
	if tenantID == 0 {
		return
	}

	var count int64
	h.db.Model(&BuildNotification{}).
		Where("tenant_id = ? AND is_read = ?", tenantID, false).
		Count(&count)

	response.Success(c, gin.H{"count": count})
}

// MarkRead handles PUT /creator/notifications/:id/read
func (h *Handler) MarkRead(c *gin.Context) {
	tenantID := h.getTenantID(c)
	if tenantID == 0 {
		return
	}

	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	result := h.db.Model(&BuildNotification{}).
		Where("id = ? AND tenant_id = ?", id, tenantID).
		Update("is_read", true)

	if result.RowsAffected == 0 {
		response.NotFound(c, "通知不存在")
		return
	}
	response.Success(c, gin.H{"status": "ok"})
}

// AdminListBuilds handles GET /admin/builds?page=1&per_page=20&tenant_id=1&status=queued
func (h *Handler) AdminListBuilds(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	perPage, _ := strconv.Atoi(c.DefaultQuery("per_page", "20"))
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}

	status := c.Query("status")
	tenantID, _ := strconv.ParseUint(c.Query("tenant_id"), 10, 64)

	query := h.db.Model(&BuildJob{})
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if tenantID > 0 {
		query = query.Where("tenant_id = ?", tenantID)
	}

	var total int64
	query.Count(&total)

	var jobs []BuildJob
	if err := query.
		Order("id DESC").
		Offset((page - 1) * perPage).
		Limit(perPage).
		Find(&jobs).Error; err != nil {
		response.InternalError(c, "获取构建记录失败")
		return
	}

	response.SuccessWithMeta(c, jobs, &response.Meta{
		Page:    page,
		PerPage: perPage,
		Total:   total,
	})
}

// AdminTriggerBuild handles POST /admin/builds/trigger
func (h *Handler) AdminTriggerBuild(c *gin.Context) {
	if h.publisher == nil {
		response.InternalError(c, "构建发布器未初始化")
		return
	}

	var req struct {
		TenantID            uint64   `json:"tenant_id" binding:"required,min=1"`
		FullRebuild         bool     `json:"full_rebuild"`
		ContentIDs          []uint64 `json:"content_ids"`
		Reason              string   `json:"reason"`
		WorkspaceRevisionID uint64   `json:"workspace_revision_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	// Ensure tenant exists.
	var exists int64
	if err := h.db.Table("tenants").Where("id = ? AND deleted_at IS NULL", req.TenantID).Count(&exists).Error; err != nil {
		response.InternalError(c, "校验站点失败")
		return
	}
	if exists == 0 {
		response.NotFound(c, "站点不存在")
		return
	}

	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		if req.WorkspaceRevisionID > 0 {
			reason = "workspace_publish"
		} else if req.FullRebuild {
			reason = "full_rebuild"
		} else {
			reason = "manual_sync"
		}
	}

	opts := make([]BuildOption, 0, 3)
	if req.WorkspaceRevisionID > 0 {
		opts = append(opts,
			WithWorkspaceRevision(req.WorkspaceRevisionID),
			WithBuildInputMode(BuildInputModeOverlay),
			WithFullRebuild(),
		)
	} else if req.FullRebuild {
		opts = append(opts, WithFullRebuild())
	} else {
		contentIDs := req.ContentIDs
		if len(contentIDs) == 0 {
			autoIDs, err := h.detectChangedContentIDs(req.TenantID)
			if err != nil {
				response.InternalError(c, "探测增量内容失败: "+err.Error())
				return
			}
			contentIDs = autoIDs
		}
		if len(contentIDs) == 0 {
			response.Success(c, gin.H{
				"status":  "no_changes",
				"message": "没有检测到可增量构建的内容变更",
			})
			return
		}
		opts = append(opts, WithContentIDs(contentIDs))
	}

	jobID, err := h.publisher.PublishBuild(c.Request.Context(), req.TenantID, reason, opts...)
	if err != nil {
		response.InternalError(c, "触发构建失败: "+err.Error())
		return
	}

	response.Success(c, gin.H{
		"status":                "build_queued",
		"build_job_id":          jobID,
		"workspace_revision_id": req.WorkspaceRevisionID,
	})
}

// AdminPurgeCache handles POST /admin/builds/cache-purge.
// This performs real cache cleanup: git remote cache and stale output artifacts.
func (h *Handler) AdminPurgeCache(c *gin.Context) {
	var req struct {
		Keys     []string `json:"keys"`
		PurgeAll bool     `json:"purge_all"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	wants := func(key string) bool {
		if req.PurgeAll {
			return true
		}
		for _, k := range req.Keys {
			if k == key {
				return true
			}
		}
		return false
	}

	purged := make([]string, 0, 3)

	// 1) Purge git remote cache used by pkg/gitrepo/remote.go
	if wants("git") {
		gitCacheDir := filepath.Join(os.TempDir(), "cms-git-cache")
		if err := os.RemoveAll(gitCacheDir); err != nil {
			response.InternalError(c, "清理 git 缓存失败: "+err.Error())
			return
		}
		purged = append(purged, "git")
	}

	// 2) Purge stale staging/old output directories.
	if wants("build_staging") {
		if err := h.purgeStagingOutputDirs(); err != nil {
			response.InternalError(c, "清理构建暂存目录失败: "+err.Error())
			return
		}
		purged = append(purged, "build_staging")
	}

	response.Success(c, gin.H{
		"status": "purged",
		"keys":   purged,
	})
}

// AdminFixStuckJobs handles POST /admin/builds/fix-stuck
// Cancels build jobs that have been stuck in "queued" or "running" state for too long.
// Accepts optional tenant_id and stale_minutes (default: 10) query params.
func (h *Handler) AdminFixStuckJobs(c *gin.Context) {
	tenantID, _ := strconv.ParseUint(c.Query("tenant_id"), 10, 64)
	staleMinutes, _ := strconv.Atoi(c.DefaultQuery("stale_minutes", "10"))
	if staleMinutes < 1 {
		staleMinutes = 10
	}

	cutoff := time.Now().Add(-time.Duration(staleMinutes) * time.Minute)

	query := h.db.Model(&BuildJob{}).
		Where("status IN ? AND created_at < ?", []string{StatusQueued, StatusRunning}, cutoff)
	if tenantID > 0 {
		query = query.Where("tenant_id = ?", tenantID)
	}

	var affected int64
	res := query.Count(&affected)
	if res.Error != nil {
		response.InternalError(c, "查询卡住任务失败: "+res.Error.Error())
		return
	}

	if affected == 0 {
		response.Success(c, gin.H{"status": "ok", "cancelled": 0, "message": "没有发现卡住的构建任务"})
		return
	}

	// Re-apply the same WHERE conditions for the update
	updateQuery := h.db.Model(&BuildJob{}).
		Where("status IN ? AND created_at < ?", []string{StatusQueued, StatusRunning}, cutoff)
	if tenantID > 0 {
		updateQuery = updateQuery.Where("tenant_id = ?", tenantID)
	}
	if err := updateQuery.Update("status", StatusCancelled).Error; err != nil {
		response.InternalError(c, "取消卡住任务失败: "+err.Error())
		return
	}

	log.Printf("[build] admin fix-stuck: cancelled %d stale jobs (stale_minutes=%d tenant_id=%d)",
		affected, staleMinutes, tenantID)
	response.Success(c, gin.H{
		"status":    "ok",
		"cancelled": affected,
		"message":   "已取消卡住的构建任务，可重新触发构建",
	})
}

func (h *Handler) detectChangedContentIDs(tenantID uint64) ([]uint64, error) {
	var last BuildJob
	err := h.db.
		Where("tenant_id = ? AND status = ? AND finished_at IS NOT NULL", tenantID, StatusSuccess).
		Order("finished_at DESC").
		First(&last).Error

	var since time.Time
	if err == nil && last.FinishedAt != nil {
		since = *last.FinishedAt
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	query := h.db.Table("contents").
		// Only published content is eligible for incremental SSG rendering.
		// Draft / scheduled / archived content is excluded — including them would
		// cause the builder to waste cycles trying to render pages that must not
		// appear in the static output.
		Where("tenant_id = ? AND status = ? AND deleted_at IS NULL", tenantID, "published")

	// If we have a successful build baseline, use it for incremental scan.
	if !since.IsZero() {
		query = query.Where("updated_at > ?", since)
	}

	var ids []uint64
	if err := query.Order("updated_at DESC").Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

func (h *Handler) purgeStagingOutputDirs() error {
	base := strings.TrimSpace(h.outputDir)
	if base == "" {
		return nil
	}
	base = filepath.Clean(base)

	entries, err := os.ReadDir(base)
	if err != nil {
		// Output dir might not exist yet; treat as no-op.
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".staging") && !strings.HasSuffix(name, ".old") {
			continue
		}
		// Never delete an in-flight swap directory: atomicSwap uses these names and
		// does not take the purge lock. Only reclaim dirs idle for over an hour.
		if info, statErr := entry.Info(); statErr == nil && time.Since(info.ModTime()) < time.Hour {
			continue
		}
		if err := os.RemoveAll(filepath.Join(base, name)); err != nil {
			return err
		}
	}

	return nil
}

// getTenantID extracts the creator's tenant ID from the JWT context.
func (h *Handler) getTenantID(c *gin.Context) uint64 {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return 0
	}

	var tenantID uint64
	err := h.db.Table("tenants").
		Select("id").
		Where("creator_id = ? AND deleted_at IS NULL", userID).
		Scan(&tenantID).Error
	if err != nil || tenantID == 0 {
		c.JSON(http.StatusForbidden, gin.H{"code": 40301, "message": "无创作者租户"})
		return 0
	}
	return tenantID
}
