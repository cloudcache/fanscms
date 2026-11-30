package importer

import (
	"fmt"
	"net/http"
	"strconv"

	"cms/internal/tenant"
	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) RegisterRoutes(creator *gin.RouterGroup, requireCapability func(string) gin.HandlerFunc) {
	if requireCapability == nil {
		creator.POST("/imports/upload", middleware.LimitUploadBody(), h.Upload)
		creator.POST("/imports", h.CreateJob)
		creator.GET("/imports", h.ListJobs)
		creator.GET("/imports/:id", h.GetJob)
		creator.GET("/imports/:id/report", h.GetReport)
		creator.POST("/imports/:id/preflight", h.Preflight)
		creator.POST("/imports/:id/execute", h.Execute)
		creator.POST("/imports/:id/retry-build", h.RetryBuild)
		creator.POST("/imports/:id/cancel", h.Cancel)
		creator.POST("/imports/:id/rollback", h.Rollback)
		return
	}

	creator.POST("/imports/upload", middleware.LimitUploadBody(), requireCapability("action.import.create"), h.Upload)
	creator.POST("/imports", requireCapability("action.import.create"), h.CreateJob)
	creator.GET("/imports", requireCapability("data.import.read.tenant"), h.ListJobs)
	creator.GET("/imports/:id", requireCapability("data.import.read.tenant"), h.GetJob)
	creator.GET("/imports/:id/report", requireCapability("data.import.read.tenant"), h.GetReport)
	creator.POST("/imports/:id/preflight", requireCapability("action.import.preflight"), h.Preflight)
	creator.POST("/imports/:id/execute", requireCapability("action.import.execute"), h.Execute)
	creator.POST("/imports/:id/retry-build", requireCapability("action.import.execute"), h.RetryBuild)
	creator.POST("/imports/:id/cancel", requireCapability("action.import.cancel"), h.Cancel)
	creator.POST("/imports/:id/rollback", requireCapability("action.import.rollback"), h.Rollback)
}

func (h *Handler) Upload(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	tenant, err := h.svc.ResolveTenantByCreator(c.Request.Context(), userID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "尚未开通子站，请先完成创作者认证")
			return
		}
		response.InternalError(c, "获取站点失败")
		return
	}

	file, err := c.FormFile("file")
	if err != nil {
		response.BadRequest(c, "缺少上传文件")
		return
	}

	// Enforce per-plan / global import file size limit.
	maxBytes := h.svc.GetMaxUploadSizeBytes(c.Request.Context(), tenant.ID)
	if maxBytes > 0 && file.Size > maxBytes {
		maxMB := maxBytes / (1024 * 1024)
		fileMB := (file.Size + 1024*1024 - 1) / (1024 * 1024) // ceil
		response.BadRequest(c, fmt.Sprintf(
			"导入文件过大（%d MB），当前计划限制 %d MB。请升级套餐或联系管理员调整配额。",
			fileMB, maxMB,
		))
		return
	}

	sourceType := c.PostForm("source_type")
	artifact, err := h.svc.UploadArtifact(c.Request.Context(), tenant.ID, file, sourceType)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, artifact)
}

func (h *Handler) CreateJob(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	tenant, err := h.svc.ResolveTenantByCreator(c.Request.Context(), userID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "尚未开通子站，请先完成创作者认证")
			return
		}
		response.InternalError(c, "获取站点失败")
		return
	}

	var req CreateJobRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}
	job, err := h.svc.CreateJob(c.Request.Context(), tenant.ID, userID, &req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, job)
}

func (h *Handler) ListJobs(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	tenant, err := h.svc.ResolveTenantByCreator(c.Request.Context(), userID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "尚未开通子站，请先完成创作者认证")
			return
		}
		response.InternalError(c, "获取站点失败")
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

	items, total, err := h.svc.ListJobs(c.Request.Context(), tenant.ID, page, perPage, c.Query("status"), c.Query("source_type"))
	if err != nil {
		response.InternalError(c, "查询导入任务失败")
		return
	}
	c.JSON(http.StatusOK, response.Response{
		Code:    0,
		Message: "success",
		Data:    items,
		Meta:    &response.Meta{Page: page, PerPage: perPage, Total: total},
	})
}

func (h *Handler) GetJob(c *gin.Context) {
	tenant, ok := h.requireTenant(c)
	if !ok {
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的任务 ID")
		return
	}
	job, err := h.svc.GetJob(c.Request.Context(), tenant.ID, id)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "任务不存在")
			return
		}
		response.InternalError(c, "查询任务失败")
		return
	}
	response.Success(c, job)
}

func (h *Handler) Preflight(c *gin.Context) {
	tenant, ok := h.requireTenant(c)
	if !ok {
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的任务 ID")
		return
	}
	var req PreflightRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}
	data, err := h.svc.Preflight(c.Request.Context(), tenant.ID, id, &req)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "任务不存在")
			return
		}
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, data)
}

func (h *Handler) Execute(c *gin.Context) {
	tenant, ok := h.requireTenant(c)
	if !ok {
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的任务 ID")
		return
	}
	var req ExecuteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}
	job, err := h.svc.Execute(c.Request.Context(), tenant.ID, id, &req)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "任务不存在")
			return
		}
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, job)
}

func (h *Handler) Cancel(c *gin.Context) {
	tenant, ok := h.requireTenant(c)
	if !ok {
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的任务 ID")
		return
	}
	job, err := h.svc.Cancel(c.Request.Context(), tenant.ID, id)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "任务不存在")
			return
		}
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, job)
}

func (h *Handler) RetryBuild(c *gin.Context) {
	tenant, ok := h.requireTenant(c)
	if !ok {
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的任务 ID")
		return
	}
	job, err := h.svc.RetryBuild(c.Request.Context(), tenant.ID, id)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "任务不存在")
			return
		}
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, job)
}

func (h *Handler) Rollback(c *gin.Context) {
	tenant, ok := h.requireTenant(c)
	if !ok {
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的任务 ID")
		return
	}
	var req RollbackRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}
	job, err := h.svc.Rollback(c.Request.Context(), tenant.ID, id, &req)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "任务不存在")
			return
		}
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, job)
}

func (h *Handler) GetReport(c *gin.Context) {
	tenant, ok := h.requireTenant(c)
	if !ok {
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的任务 ID")
		return
	}
	report, err := h.svc.GetReport(c.Request.Context(), tenant.ID, id)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "任务不存在")
			return
		}
		response.InternalError(c, "查询报告失败")
		return
	}
	response.Success(c, report)
}

func (h *Handler) requireTenant(c *gin.Context) (*tenant.Tenant, bool) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return nil, false
	}
	t, err := h.svc.ResolveTenantByCreator(c.Request.Context(), userID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "尚未开通子站，请先完成创作者认证")
			return nil, false
		}
		response.InternalError(c, "获取站点失败")
		return nil, false
	}
	return t, true
}
