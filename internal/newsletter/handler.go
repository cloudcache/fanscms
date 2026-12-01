package newsletter

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"cms/internal/tenant"
	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Handler exposes creator newsletter/segmentation endpoints.
type Handler struct {
	svc *Service
	db  *gorm.DB
}

func NewHandler(svc *Service, db *gorm.DB) *Handler { return &Handler{svc: svc, db: db} }

func (h *Handler) RegisterRoutes(creator, public *gin.RouterGroup) {
	creator.GET("/member-labels", h.ListLabels)
	creator.POST("/member-labels", h.CreateLabel)
	creator.DELETE("/member-labels/:id", h.DeleteLabel)

	creator.GET("/member-directory", h.ListMembers)
	creator.GET("/member-directory/export", h.ExportMembers)
	creator.POST("/member-directory/import", middleware.LimitUploadBody(), h.ImportMembers)
	creator.PUT("/member-directory/:user_id/labels", h.SetMemberLabels)
	creator.GET("/member-segments", h.ListSegments)
	creator.POST("/member-segments", h.CreateSegment)
	creator.DELETE("/member-segments/:id", h.DeleteSegment)

	creator.GET("/newsletters", h.ListCampaigns)
	creator.POST("/newsletters", h.CreateCampaign)
	creator.POST("/newsletters/:id/send", h.SendCampaign)

	if public != nil {
		public.GET("/newsletters/unsubscribe", h.Unsubscribe)
	}
}

func (h *Handler) tenantID(c *gin.Context) uint64 {
	if tid, ok := tenant.GetTenantID(c); ok && tid > 0 {
		return tid
	}
	uid, _ := middleware.GetUserID(c)
	if uid == 0 || h.db == nil {
		return 0
	}
	var tid uint64
	h.db.Raw("SELECT id FROM tenants WHERE creator_id = ? AND deleted_at IS NULL LIMIT 1", uid).Scan(&tid)
	return tid
}

func (h *Handler) ListLabels(c *gin.Context) {
	tid := h.tenantID(c)
	if tid == 0 {
		response.Forbidden(c, "请先开通站点")
		return
	}
	labels, err := h.svc.ListLabels(tid)
	if err != nil {
		response.InternalError(c, "加载标签失败")
		return
	}
	if labels == nil {
		labels = []MemberLabel{}
	}
	response.Success(c, labels)
}

func (h *Handler) CreateLabel(c *gin.Context) {
	tid := h.tenantID(c)
	if tid == 0 {
		response.Forbidden(c, "请先开通站点")
		return
	}
	var req struct {
		Name  string  `json:"name" binding:"required,max=128"`
		Color *string `json:"color"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数无效")
		return
	}
	label, err := h.svc.CreateLabel(tid, req.Name, req.Color)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, label)
}

func (h *Handler) DeleteLabel(c *gin.Context) {
	tid := h.tenantID(c)
	if tid == 0 {
		response.Forbidden(c, "请先开通站点")
		return
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	if id == 0 {
		response.BadRequest(c, "无效的标签")
		return
	}
	if err := h.svc.DeleteLabel(tid, id); err != nil {
		response.InternalError(c, "删除标签失败")
		return
	}
	response.Success(c, nil)
}

func (h *Handler) ListMembers(c *gin.Context) {
	tid := h.tenantID(c)
	if tid == 0 {
		response.Forbidden(c, "请先开通站点")
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	perPage, _ := strconv.Atoi(c.DefaultQuery("per_page", "20"))
	labelID, _ := strconv.ParseUint(c.Query("label_id"), 10, 64)
	rows, total, err := h.svc.ListMembers(tid, c.Query("search"), labelID, page, perPage)
	if err != nil {
		response.InternalError(c, "加载会员失败")
		return
	}
	if rows == nil {
		rows = []MemberRow{}
	}
	response.Success(c, gin.H{"items": rows, "total": total, "page": page, "per_page": perPage})
}

func (h *Handler) ExportMembers(c *gin.Context) {
	tid := h.tenantID(c)
	if tid == 0 {
		response.Forbidden(c, "请先开通站点")
		return
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", `attachment; filename="members.csv"`)
	if err := h.svc.ExportMembersCSV(tid, c.Writer); err != nil {
		response.InternalError(c, "导出失败: "+err.Error())
		return
	}
}

func (h *Handler) ImportMembers(c *gin.Context) {
	tid := h.tenantID(c)
	if tid == 0 {
		response.Forbidden(c, "请先开通站点")
		return
	}
	file, _, err := c.Request.FormFile("file")
	if err != nil {
		response.BadRequest(c, "请选择 CSV 文件")
		return
	}
	defer file.Close()
	summary, err := h.svc.ImportMembersCSV(tid, file)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, summary)
}

func (h *Handler) SetMemberLabels(c *gin.Context) {
	tid := h.tenantID(c)
	if tid == 0 {
		response.Forbidden(c, "请先开通站点")
		return
	}
	userID, _ := strconv.ParseUint(c.Param("user_id"), 10, 64)
	var req struct {
		LabelIDs []uint64 `json:"label_ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数无效")
		return
	}
	if err := h.svc.SetMemberLabels(tid, userID, req.LabelIDs); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, nil)
}

func (h *Handler) ListSegments(c *gin.Context) {
	tid := h.tenantID(c)
	if tid == 0 {
		response.Forbidden(c, "请先开通站点")
		return
	}
	items, err := h.svc.ListSegments(tid)
	if err != nil {
		response.InternalError(c, "加载分群失败")
		return
	}
	response.Success(c, items)
}

func (h *Handler) CreateSegment(c *gin.Context) {
	tid := h.tenantID(c)
	if tid == 0 {
		response.Forbidden(c, "请先开通站点")
		return
	}
	var req struct {
		Name  string          `json:"name" binding:"required,max=128"`
		Rules json.RawMessage `json:"rules"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数无效")
		return
	}
	seg, err := h.svc.CreateSegment(tid, req.Name, req.Rules)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, seg)
}

func (h *Handler) DeleteSegment(c *gin.Context) {
	tid := h.tenantID(c)
	if tid == 0 {
		response.Forbidden(c, "请先开通站点")
		return
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	if err := h.svc.DeleteSegment(tid, id); err != nil {
		response.InternalError(c, "删除分群失败")
		return
	}
	response.Success(c, nil)
}

func (h *Handler) ListCampaigns(c *gin.Context) {
	tid := h.tenantID(c)
	if tid == 0 {
		response.Forbidden(c, "请先开通站点")
		return
	}
	items, err := h.svc.ListCampaigns(tid)
	if err != nil {
		response.InternalError(c, "加载邮件任务失败")
		return
	}
	if items == nil {
		items = []NewsletterCampaign{}
	}
	response.Success(c, items)
}

func (h *Handler) CreateCampaign(c *gin.Context) {
	tid := h.tenantID(c)
	if tid == 0 {
		response.Forbidden(c, "请先开通站点")
		return
	}
	uid, _ := middleware.GetUserID(c)
	var req struct {
		Subject      string  `json:"subject" binding:"required,max=255"`
		BodyHTML     string  `json:"body_html" binding:"required"`
		AudienceType string  `json:"audience_type"`
		LabelID      *uint64 `json:"label_id"`
		SegmentID    *uint64 `json:"segment_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数无效")
		return
	}
	camp, err := h.svc.CreateCampaign(tid, uid, req.Subject, req.BodyHTML, req.AudienceType, req.LabelID, req.SegmentID)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, camp)
}

func (h *Handler) SendCampaign(c *gin.Context) {
	tid := h.tenantID(c)
	if tid == 0 {
		response.Forbidden(c, "请先开通站点")
		return
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	camp, err := h.svc.QueueCampaign(tid, id)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	// Kick the sender immediately; the scheduler will retry queued work too.
	go func() { _, _ = h.svc.SendQueued(context.Background()) }()
	response.Success(c, camp)
}

func (h *Handler) Unsubscribe(c *gin.Context) {
	token := strings.TrimSpace(c.Query("token"))
	if token == "" {
		c.String(http.StatusBadRequest, "无效的退订链接")
		return
	}
	if err := h.svc.Unsubscribe(token); err != nil {
		c.String(http.StatusBadRequest, "无效或过期的退订链接")
		return
	}
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.String(http.StatusOK, `<html><body style="font-family:sans-serif;padding:40px">已退订，今后将不再收到该站点的群发邮件。</body></html>`)
}
