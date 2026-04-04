package build

import (
	"net/http"
	"strconv"

	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Handler provides HTTP endpoints for build history and notifications.
type Handler struct {
	db        *gorm.DB
	publisher *BuildPublisher
}

// NewHandler creates a new build Handler.
func NewHandler(db *gorm.DB, publisher *BuildPublisher) *Handler {
	return &Handler{db: db, publisher: publisher}
}

// RegisterRoutes registers build-related routes.
func (h *Handler) RegisterRoutes(creatorGroup *gin.RouterGroup) {
	creatorGroup.GET("/builds", h.ListBuilds)
	creatorGroup.GET("/builds/:id", h.GetBuild)
	creatorGroup.POST("/builds/:id/rollback", h.RollbackBuild)
	creatorGroup.GET("/notifications", h.ListNotifications)
	creatorGroup.GET("/notifications/unread-count", h.UnreadCount)
	creatorGroup.PUT("/notifications/:id/read", h.MarkRead)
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

	response.Success(c, gin.H{
		"items":    jobs,
		"total":    total,
		"page":     page,
		"per_page": perPage,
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
		"build_job_id":     jobID,
		"rollback_to_build": id,
		"commit_hash":      *targetJob.OutputCommit,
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

	response.Success(c, gin.H{
		"items":    notifications,
		"total":    total,
		"page":     page,
		"per_page": perPage,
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
