package creator

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"cms/internal/block"
	"cms/internal/build"
	"cms/internal/content"
	"cms/internal/workspace"
	"cms/pkg/mdrender"
	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// CreatorHandler holds HTTP handlers for creator-related endpoints.
type CreatorHandler struct {
	service        *CreatorService
	contentSvc     *content.ContentService
	mdSvc          *block.MarkdownService
	db             *gorm.DB
	buildPublisher *build.BuildPublisher
	workspaceSvc   *workspace.Service
}

// NewCreatorHandler creates a new CreatorHandler.
func NewCreatorHandler(service *CreatorService, contentSvc *content.ContentService, mdSvc *block.MarkdownService, db *gorm.DB, buildPublisher *build.BuildPublisher, workspaceSvc *workspace.Service) *CreatorHandler {
	return &CreatorHandler{
		service:        service,
		contentSvc:     contentSvc,
		mdSvc:          mdSvc,
		db:             db,
		buildPublisher: buildPublisher,
		workspaceSvc:   workspaceSvc,
	}
}

// csvc returns the content service bound to the request context, so the
// tenant-isolation GORM plugin auto-scopes queries to the creator's tenant
// (the creator group resolves and attaches that tenant). This is a backstop
// alongside the explicit *ForTenant methods these handlers already use.
func (h *CreatorHandler) csvc(c *gin.Context) *content.ContentService {
	return h.contentSvc.WithContext(c.Request.Context())
}

// RegisterRoutes registers all creator routes on the given router groups.
func (h *CreatorHandler) RegisterRoutes(
	authed *gin.RouterGroup, // authenticated users (member+)
	creatorGroup *gin.RouterGroup, // creator+ role
	admin *gin.RouterGroup, // admin role
) {
	// --- authed group (any logged-in user) ---
	authed.POST("/creator/apply", h.Apply)
	authed.GET("/creator/apply/status", h.GetApplicationStatus)
	authed.POST("/creator/invite/redeem", h.RedeemInvitation)
	authed.POST("/users/:id/follow", h.Follow)
	authed.DELETE("/users/:id/follow", h.Unfollow)
	authed.GET("/users/:id/follow/status", h.GetFollowStatus)
	authed.GET("/users/:id/followers", h.GetFollowers)
	authed.GET("/users/:id/following", h.GetFollowing)

	// --- creator group (creator, editor, admin, super_admin) ---
	creatorGroup.GET("/build-jobs/latest", h.GetLatestBuildJob)
	creatorGroup.GET("/build-jobs/:id/log", h.GetBuildJobLog)

	creatorGroup.GET("/contents", h.ListMyContents)
	creatorGroup.POST("/contents", h.CreateContent)
	creatorGroup.POST("/contents/compose", h.ComposeContent)
	creatorGroup.GET("/contents/:id", h.GetMyContent)
	creatorGroup.GET("/contents/:id/visual-editor", h.GetMyVisualEditorProfile)
	creatorGroup.PUT("/contents/:id/visual-editor/components/:component", h.UpdateMyVisualEditorComponent)
	creatorGroup.PUT("/contents/:id", h.UpdateMyContent)
	creatorGroup.PUT("/contents/:id/status", h.UpdateMyContentStatus)
	creatorGroup.DELETE("/contents/:id", h.DeleteMyContent)
	creatorGroup.GET("/contents/:id/versions", h.ListMyContentVersions)
	creatorGroup.POST("/contents/:id/rollback", h.RollbackMyContent)
	creatorGroup.GET("/contents/:id/preview", h.PreviewMyContent)
	creatorGroup.GET("/contents/:id/markdown", h.GetMyMarkdown)
	creatorGroup.PUT("/contents/:id/markdown", h.SaveMyMarkdown)
	creatorGroup.POST("/contents/:id/markdown/upload-image", middleware.LimitUploadBody(), h.UploadImage)
	// Instant goldmark preview of the live editor buffer (same engine as the Go SSG).
	creatorGroup.POST("/preview-markdown", h.PreviewMarkdown)
	creatorGroup.PUT("/contents/batch/status", h.BatchUpdateMyContentStatus)
	creatorGroup.POST("/contents/batch/delete", h.BatchDeleteMyContent)
	creatorGroup.GET("/stats", h.GetMyStats)
	creatorGroup.GET("/dashboard", h.GetCreatorDashboard)

	// --- admin group (admin+ only; shared adminGroup enforces auth only) ---
	admin.GET("/creator-applications", middleware.RequireRole("admin"), h.ListApplications)
	admin.PUT("/creator-applications/:id", middleware.RequireRole("admin"), h.ReviewApplication)
	admin.POST("/creator-invitations", middleware.RequireRole("admin"), h.CreateInvitation)
	admin.GET("/creator-invitations", middleware.RequireRole("admin"), h.ListInvitations)
}

// ---------------------------------------------------------------------------
// Application endpoints
// ---------------------------------------------------------------------------

// Apply handles POST /creator/apply.
func (h *CreatorHandler) Apply(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	var req struct {
		ApplicationText string   `json:"application_text" binding:"required"`
		PortfolioURLs   []string `json:"portfolio_urls"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	if err := h.service.Apply(c.Request.Context(), userID, req.ApplicationText, req.PortfolioURLs); err != nil {
		response.UnprocessableEntity(c, 42210, err.Error())
		return
	}

	c.JSON(http.StatusCreated, gin.H{"code": 0, "message": "申请已提交"})
}

// GetApplicationStatus handles GET /creator/apply/status.
func (h *CreatorHandler) GetApplicationStatus(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	app, err := h.service.GetApplicationStatus(c.Request.Context(), userID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "暂无申请记录")
			return
		}
		response.InternalError(c, "查询失败")
		return
	}
	response.Success(c, app)
}

// RedeemInvitation handles POST /creator/invite/redeem.
func (h *CreatorHandler) RedeemInvitation(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	var req struct {
		Code string `json:"code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效")
		return
	}

	if err := h.service.RedeemInvitation(c.Request.Context(), userID, req.Code); err != nil {
		response.UnprocessableEntity(c, 42211, err.Error())
		return
	}

	response.Success(c, gin.H{"message": "邀请码兑换成功，您已成为创作者"})
}

// ---------------------------------------------------------------------------
// Follow endpoints
// ---------------------------------------------------------------------------

// Follow handles POST /users/:id/follow.
func (h *CreatorHandler) Follow(c *gin.Context) {
	followerID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	followingID, err := h.resolveUserID(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的用户ID")
		return
	}

	if err := h.service.Follow(c.Request.Context(), followerID, followingID); err != nil {
		response.UnprocessableEntity(c, 42212, err.Error())
		return
	}

	// Check promotion in background after follow.
	go func() {
		_ = h.service.CheckPromotion(c.Request.Context(), followingID)
	}()

	response.Success(c, gin.H{"message": "关注成功"})
}

// Unfollow handles DELETE /users/:id/follow.
func (h *CreatorHandler) Unfollow(c *gin.Context) {
	followerID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	followingID, err := h.resolveUserID(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的用户ID")
		return
	}

	if err := h.service.Unfollow(c.Request.Context(), followerID, followingID); err != nil {
		response.UnprocessableEntity(c, 42213, err.Error())
		return
	}

	response.Success(c, gin.H{"message": "已取消关注"})
}

// GetFollowStatus handles GET /users/:id/follow/status.
func (h *CreatorHandler) GetFollowStatus(c *gin.Context) {
	currentUserID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "请先登录")
		return
	}

	targetUserID, err := h.resolveUserID(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的用户ID")
		return
	}

	following, err := h.service.IsFollowing(c.Request.Context(), currentUserID, targetUserID)
	if err != nil {
		response.InternalError(c, "查询关注状态失败")
		return
	}

	response.Success(c, gin.H{"following": following})
}

// GetFollowers handles GET /users/:id/followers.
func (h *CreatorHandler) GetFollowers(c *gin.Context) {
	userID, err := h.resolveUserID(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的用户ID")
		return
	}

	page, perPage := parsePagination(c)
	users, total, err := h.service.GetFollowers(c.Request.Context(), userID, page, perPage)
	if err != nil {
		response.InternalError(c, "获取粉丝列表失败")
		return
	}

	response.SuccessWithMeta(c, users, &response.Meta{
		Page:    page,
		PerPage: perPage,
		Total:   total,
	})
}

// GetFollowing handles GET /users/:id/following.
func (h *CreatorHandler) GetFollowing(c *gin.Context) {
	userID, err := h.resolveUserID(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的用户ID")
		return
	}

	page, perPage := parsePagination(c)
	users, total, err := h.service.GetFollowing(c.Request.Context(), userID, page, perPage)
	if err != nil {
		response.InternalError(c, "获取关注列表失败")
		return
	}

	response.SuccessWithMeta(c, users, &response.Meta{
		Page:    page,
		PerPage: perPage,
		Total:   total,
	})
}

// ---------------------------------------------------------------------------
// Creator content endpoints
// ---------------------------------------------------------------------------

// PreviewMarkdown renders the editor's current Markdown buffer to HTML using the SAME
// goldmark config as the Go SSG engine (pkg/mdrender). Platform-authored media
// shortcodes are expanded so the instant preview matches published media output.
// Theme-only shortcodes / render hooks are still left for Hugo builds.
func (h *CreatorHandler) PreviewMarkdown(c *gin.Context) {
	var req struct {
		Markdown string `json:"markdown"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效")
		return
	}
	html, err := mdrender.ToHTMLWithPlatformShortcodes(req.Markdown)
	if err != nil {
		response.InternalError(c, "渲染失败")
		return
	}
	response.Success(c, gin.H{"html": html})
}

// ListMyContents handles GET /creator/contents.
func (h *CreatorHandler) ListMyContents(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	var params content.ContentListParams
	if err := c.ShouldBindQuery(&params); err != nil {
		response.BadRequest(c, "无效的查询参数")
		return
	}
	params.AuthorID = userID
	params.TenantID = h.getCreatorTenantID(c, userID)

	svc := h.csvc(c)
	contents, total, err := svc.List(params)
	if err != nil {
		response.InternalError(c, "获取内容列表失败")
		return
	}
	// Enrich with per-content interaction counts for the stats view (J6).
	svc.AttachInteractionCounts(contents)

	response.SuccessWithMeta(c, contents, &response.Meta{
		Page:    params.Page,
		PerPage: params.PerPage,
		Total:   total,
	})
}

// CreateContent handles POST /creator/contents.
func (h *CreatorHandler) CreateContent(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	var req content.CreateContentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	// Resolve creator's tenant_id
	tenantID := h.getCreatorTenantID(c, userID)
	if !h.ensureWorkspaceEditable(c, tenantID) {
		return
	}

	ct, err := h.csvc(c).Create(req, userID, tenantID)
	if err != nil {
		response.InternalError(c, "创建内容失败: "+err.Error())
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"code":    0,
		"message": "success",
		"data":    ct,
	})
}

// ComposeContent handles lightweight post/photo/video publishing.
func (h *CreatorHandler) ComposeContent(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	tenantID := h.getCreatorTenantID(c, userID)
	if !h.ensureWorkspaceEditable(c, tenantID) {
		return
	}
	if h.mdSvc == nil {
		response.InternalError(c, "Markdown 服务未启用")
		return
	}

	var req content.ComposeContentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	ct, markdown, err := h.csvc(c).Compose(c.Request.Context(), req, userID, tenantID)
	if err != nil {
		response.UnprocessableEntity(c, 42207, err.Error())
		return
	}
	if err := h.mdSvc.SaveMarkdown(c.Request.Context(), ct.ID, userID, markdown, false); err != nil {
		if errors.Is(err, block.ErrVersionConflict) {
			response.Conflict(c, "内容已在其他会话被修改，请刷新后重试")
			return
		}
		response.InternalError(c, "保存内容失败: "+err.Error())
		return
	}
	rev, err := h.bindContentWorkspaceRevision(c, ct, userID)
	if err != nil {
		response.InternalError(c, "关联 workspace revision 失败: "+err.Error())
		return
	}
	if rev != nil && h.workspaceSvc != nil {
		if syncErr := h.workspaceSvc.SyncOverlayContent(c.Request.Context(), rev.ID, ct.ID, markdown); syncErr != nil {
			response.InternalError(c, "回写 workspace overlay 失败: "+syncErr.Error())
			return
		}
	}

	message := "success"
	if req.Status == "published" {
		if err := h.csvc(c).UpdateStatus(ct, content.UpdateStatusRequest{Status: "published"}, false); err != nil {
			if err == content.ErrModerationRequired {
				message = "内容已提交审核，等待管理员审批"
			} else {
				response.UnprocessableEntity(c, 42201, err.Error())
				return
			}
		}
		if ct.Status == "published" && h.buildPublisher != nil {
			var revisionID *uint64
			if rev != nil {
				revisionID = &rev.ID
			}
			h.publishWorkspaceBuild(c, ct.TenantID, "compose_publish", revisionID, build.WithFullRebuild())
		}
	}

	profile := content.BuildVisualEditorContentProfile(ct, markdown)
	c.JSON(http.StatusCreated, response.Response{
		Code:    0,
		Message: message,
		Data: gin.H{
			"content":           ct,
			"edit_url":          "/creator/contents/" + ct.UUID + "/edit",
			"public_route_path": profile.RoutePath,
		},
	})
}

// GetMyContent handles GET /creator/contents/:id.
func (h *CreatorHandler) GetMyContent(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	tenantID := h.getCreatorTenantID(c, userID)
	uuid := c.Param("id")
	ct, err := h.csvc(c).GetByUUIDForTenant(uuid, tenantID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "内容不存在")
			return
		}
		response.InternalError(c, "获取内容失败")
		return
	}

	if !h.canAccessContent(c, ct, userID) {
		return
	}
	h.csvc(c).AttachTaxonomy(ct)

	response.Success(c, ct)
}

// GetMyVisualEditorProfile handles GET /creator/contents/:id/visual-editor.
func (h *CreatorHandler) GetMyVisualEditorProfile(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	tenantID := h.getCreatorTenantID(c, userID)
	uuid := c.Param("id")
	ct, err := h.csvc(c).GetByUUIDForTenant(uuid, tenantID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "内容不存在")
			return
		}
		response.InternalError(c, "获取内容失败")
		return
	}
	if !h.canAccessContent(c, ct, userID) {
		return
	}
	markdown := ""
	if h.mdSvc != nil {
		if md, mdErr := h.mdSvc.GetMarkdown(c.Request.Context(), ct.ID); mdErr == nil {
			markdown = md
		}
	}
	response.Success(c, content.BuildVisualEditorContentProfile(ct, markdown))
}

// UpdateMyVisualEditorComponent handles PUT /creator/contents/:id/visual-editor/components/:component.
func (h *CreatorHandler) UpdateMyVisualEditorComponent(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	tenantID := h.getCreatorTenantID(c, userID)
	uuid := c.Param("id")
	componentID := c.Param("component")
	ct, err := h.csvc(c).GetByUUIDForTenant(uuid, tenantID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "内容不存在")
			return
		}
		response.InternalError(c, "获取内容失败")
		return
	}
	if !h.canAccessContent(c, ct, userID) {
		return
	}
	if !h.ensureWorkspaceEditable(c, ct.TenantID) {
		return
	}

	var req content.VisualEditorComponentPatchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	if componentID == "article_blocks" {
		h.updateMyVisualEditorMarkdownComponent(c, ct, userID, req)
		return
	}
	h.updateMyVisualEditorFrontMatterComponent(c, ct, userID, componentID, req)
}

// UpdateMyContent handles PUT /creator/contents/:id.
func (h *CreatorHandler) UpdateMyContent(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	tenantID := h.getCreatorTenantID(c, userID)
	uuid := c.Param("id")
	ct, err := h.csvc(c).GetByUUIDForTenant(uuid, tenantID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "内容不存在")
			return
		}
		response.InternalError(c, "获取内容失败")
		return
	}

	if !h.canAccessContent(c, ct, userID) {
		return
	}
	if !h.ensureWorkspaceEditable(c, ct.TenantID) {
		return
	}

	var req content.UpdateContentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	if err := h.csvc(c).Update(ct, req, userID); err != nil {
		response.InternalError(c, "更新内容失败: "+err.Error())
		return
	}
	rev, err := h.bindContentWorkspaceRevision(c, ct, userID)
	if err != nil {
		response.InternalError(c, "关联 workspace revision 失败: "+err.Error())
		return
	}
	if rev != nil && h.workspaceSvc != nil && h.mdSvc != nil {
		if markdown, mdErr := h.mdSvc.GetMarkdown(c.Request.Context(), ct.ID); mdErr == nil {
			if syncErr := h.workspaceSvc.SyncOverlayContent(c.Request.Context(), rev.ID, ct.ID, markdown); syncErr != nil {
				response.InternalError(c, "回写 workspace overlay 失败: "+syncErr.Error())
				return
			}
		}
	}

	// Rebuild if the content is already published — meta changes (title, slug,
	// visibility, etc.) must be reflected in the static output.
	if ct.Status == "published" && h.buildPublisher != nil {
		var revisionID *uint64
		if rev != nil {
			revisionID = &rev.ID
		}
		h.publishWorkspaceBuild(c, ct.TenantID, "content_update", revisionID, build.WithFullRebuild())
	}

	response.Success(c, ct)
}

// UpdateMyContentStatus handles PUT /creator/contents/:id/status.
func (h *CreatorHandler) UpdateMyContentStatus(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	tenantID := h.getCreatorTenantID(c, userID)
	uuid := c.Param("id")
	ct, err := h.csvc(c).GetByUUIDForTenant(uuid, tenantID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "内容不存在")
			return
		}
		response.InternalError(c, "获取内容失败")
		return
	}

	if !h.canAccessContent(c, ct, userID) {
		return
	}
	if !h.ensureWorkspaceEditable(c, ct.TenantID) {
		return
	}

	var req content.UpdateStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	// Capture old status BEFORE the update so we can detect "unpublish" transitions.
	oldStatus := ct.Status

	if err := h.csvc(c).UpdateStatus(ct, req, false); err != nil {
		if err == content.ErrModerationRequired {
			// Content was redirected to review — save succeeded, inform creator
			c.JSON(http.StatusOK, response.Response{
				Code:    0,
				Message: "内容已提交审核，等待管理员审批",
				Data:    ct,
			})
			return
		}
		if errors.Is(err, content.ErrVersionConflict) {
			response.Conflict(c, "内容已在其他会话被修改，请刷新后重试")
			return
		}
		if errors.Is(err, content.ErrPublishRequiresApproval) {
			response.Forbidden(c, "审核中/已隐藏/已归档的内容需管理员批准后才能发布")
			return
		}
		response.UnprocessableEntity(c, 42201, err.Error())
		return
	}

	// Trigger SSG rebuild whenever published state changes.
	wasPublished := oldStatus == "published"
	isPublished := ct.Status == "published"
	if (wasPublished || isPublished) && h.buildPublisher != nil {
		rev, err := h.bindContentWorkspaceRevision(c, ct, userID)
		if err != nil {
			response.InternalError(c, "关联 workspace revision 失败: "+err.Error())
			return
		}
		if rev != nil && h.workspaceSvc != nil && h.mdSvc != nil {
			if markdown, mdErr := h.mdSvc.GetMarkdown(c.Request.Context(), ct.ID); mdErr == nil {
				if syncErr := h.workspaceSvc.SyncOverlayContent(c.Request.Context(), rev.ID, ct.ID, markdown); syncErr != nil {
					response.InternalError(c, "回写 workspace overlay 失败: "+syncErr.Error())
					return
				}
			}
		}
		var revisionID *uint64
		if rev != nil {
			revisionID = &rev.ID
		}
		if wasPublished && !isPublished {
			h.publishWorkspaceBuild(c, ct.TenantID, "unpublish", revisionID, build.WithFullRebuild())
		} else {
			h.publishWorkspaceBuild(c, ct.TenantID, "publish", revisionID, build.WithFullRebuild())
		}
	}

	// Tell the client whether the rebuild actually enqueued, so a failed enqueue is
	// not reported as a successful publish (report 12 §P1).
	response.Success(c, gin.H{"content": ct, "build_queued": buildQueued(c)})
}

// DeleteMyContent handles DELETE /creator/contents/:id.
func (h *CreatorHandler) DeleteMyContent(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	tenantID := h.getCreatorTenantID(c, userID)
	uuid := c.Param("id")
	ct, err := h.csvc(c).GetByUUIDForTenant(uuid, tenantID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "内容不存在")
			return
		}
		response.InternalError(c, "获取内容失败")
		return
	}

	if !h.canAccessContent(c, ct, userID) {
		return
	}
	if !h.ensureWorkspaceEditable(c, ct.TenantID) {
		return
	}

	rev, err := h.bindContentWorkspaceRevision(c, ct, userID)
	if err != nil {
		response.InternalError(c, "关联 workspace revision 失败: "+err.Error())
		return
	}
	if rev != nil && h.workspaceSvc != nil {
		if delErr := h.workspaceSvc.DeleteOverlayContent(c.Request.Context(), rev.ID, ct.ID); delErr != nil {
			response.InternalError(c, "清理 workspace overlay 失败: "+delErr.Error())
			return
		}
	}
	if err := h.csvc(c).Delete(ct.ID); err != nil {
		response.InternalError(c, "删除内容失败")
		return
	}

	// Deleting content that may have live output requires a full rebuild.
	if ct.TenantID > 0 && h.buildPublisher != nil {
		var revisionID *uint64
		if rev != nil {
			revisionID = &rev.ID
		}
		h.publishWorkspaceBuild(c, ct.TenantID, "content_delete", revisionID, build.WithFullRebuild())
	}

	response.Success(c, nil)
}

// ListMyContentVersions handles GET /creator/contents/:id/versions.
func (h *CreatorHandler) ListMyContentVersions(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	tenantID := h.getCreatorTenantID(c, userID)
	uuid := c.Param("id")
	ct, err := h.csvc(c).GetByUUIDForTenant(uuid, tenantID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "内容不存在")
			return
		}
		response.InternalError(c, "获取内容失败")
		return
	}

	if !h.canAccessContent(c, ct, userID) {
		return
	}

	versions, err := h.csvc(c).ListVersions(ct.ID)
	if err != nil {
		response.InternalError(c, "获取版本列表失败")
		return
	}

	response.Success(c, versions)
}

// RollbackMyContent handles POST /creator/contents/:id/rollback.
func (h *CreatorHandler) RollbackMyContent(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	tenantID := h.getCreatorTenantID(c, userID)
	uuid := c.Param("id")
	ct, err := h.csvc(c).GetByUUIDForTenant(uuid, tenantID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "内容不存在")
			return
		}
		response.InternalError(c, "获取内容失败")
		return
	}

	if !h.canAccessContent(c, ct, userID) {
		return
	}

	var req content.RollbackRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	if err := h.csvc(c).RollbackVersion(ct, req.Version, userID); err != nil {
		if errors.Is(err, content.ErrVersionConflict) {
			response.Conflict(c, "内容已被其他会话修改，请刷新后重试")
			return
		}
		response.UnprocessableEntity(c, 42202, err.Error())
		return
	}

	// Rebuild if published so the rolled-back content goes live immediately.
	if ct.Status == "published" && h.buildPublisher != nil {
		rev, err := h.bindContentWorkspaceRevision(c, ct, userID)
		if err != nil {
			response.InternalError(c, "关联 workspace revision 失败: "+err.Error())
			return
		}
		if rev != nil && h.workspaceSvc != nil && h.mdSvc != nil {
			if markdown, mdErr := h.mdSvc.GetMarkdown(c.Request.Context(), ct.ID); mdErr == nil {
				if syncErr := h.workspaceSvc.SyncOverlayContent(c.Request.Context(), rev.ID, ct.ID, markdown); syncErr != nil {
					response.InternalError(c, "回写 workspace overlay 失败: "+syncErr.Error())
					return
				}
			}
		}
		var revisionID *uint64
		if rev != nil {
			revisionID = &rev.ID
		}
		h.publishWorkspaceBuild(c, ct.TenantID, "content_rollback", revisionID, build.WithFullRebuild())
	}

	response.Success(c, ct)
}

// PreviewMyContent handles GET /creator/contents/:id/preview.
func (h *CreatorHandler) PreviewMyContent(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	tenantID := h.getCreatorTenantID(c, userID)
	if !h.ensureWorkspaceEditable(c, tenantID) {
		return
	}
	uuid := c.Param("id")
	ct, err := h.csvc(c).GetByUUIDForTenant(uuid, tenantID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "内容不存在")
			return
		}
		response.InternalError(c, "获取内容失败")
		return
	}

	if !h.canAccessContent(c, ct, userID) {
		return
	}
	if !h.ensureWorkspaceEditable(c, ct.TenantID) {
		return
	}

	markdown := ""
	if h.mdSvc != nil {
		if md, mdErr := h.mdSvc.GetMarkdown(c.Request.Context(), ct.ID); mdErr == nil {
			markdown = md
		}
	}

	resp := gin.H{
		"content":  ct,
		"markdown": markdown,
	}

	if h.workspaceSvc != nil && h.buildPublisher != nil {
		draftWorkspace, draftRevision, draftErr := h.workspaceSvc.CreateDraftRevisionForTenant(
			c.Request.Context(),
			ct.TenantID,
			workspace.RevisionSourceEditor,
			&userID,
		)
		if draftErr != nil {
			response.InternalError(c, "创建预览 revision 失败: "+draftErr.Error())
			return
		}
		if draftWorkspace != nil && draftRevision != nil {
			jobID, buildErr := h.buildPublisher.PublishBuild(
				c.Request.Context(),
				ct.TenantID,
				"preview",
				build.WithWorkspaceRevision(draftRevision.ID),
				build.WithBuildInputMode(build.BuildInputModeOverlay),
				build.WithFullRebuild(),
			)
			if buildErr != nil {
				response.InternalError(c, "触发预览构建失败: "+buildErr.Error())
				return
			}
			resp["workspace_id"] = draftWorkspace.ID
			resp["workspace_revision_id"] = draftRevision.ID
			resp["build_job_id"] = jobID
			resp["preview_status_url"] = "/api/v1/creator/workspace/revisions/" + strconv.FormatUint(draftRevision.ID, 10)
			resp["preview_url"] = "/api/v1/creator/workspace/revisions/" + strconv.FormatUint(draftRevision.ID, 10) + "/preview/"
		}
	}

	response.Success(c, resp)
}

// GetMyMarkdown handles GET /creator/contents/:id/markdown.
func (h *CreatorHandler) GetMyMarkdown(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	contentID, ct, err := h.resolveContentID(c)
	if err != nil {
		return
	}

	if !h.canAccessContent(c, ct, userID) {
		return
	}

	md, err := h.mdSvc.GetMarkdown(c.Request.Context(), contentID)
	if err != nil {
		response.InternalError(c, "获取Markdown失败")
		return
	}

	response.Success(c, gin.H{"content": md})
}

// SaveMyMarkdown handles PUT /creator/contents/:id/markdown.
func (h *CreatorHandler) SaveMyMarkdown(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	contentID, ct, err := h.resolveContentID(c)
	if err != nil {
		return
	}

	if !h.canAccessContent(c, ct, userID) {
		return
	}

	var req block.SaveMarkdownRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}

	if err := h.mdSvc.SaveMarkdown(c.Request.Context(), contentID, userID, req.Content, req.AutoSave); err != nil {
		if errors.Is(err, block.ErrVersionConflict) {
			response.Conflict(c, "内容已在其他会话被修改，请刷新后重试")
			return
		}
		response.InternalError(c, "保存Markdown失败")
		return
	}
	// Autosave only persists the body; it must not create/move a workspace revision
	// (doing so detaches a published article from the active revision and breaks
	// later full rebuilds). Explicit saves bind a revision and publish.
	if !req.AutoSave {
		rev, err := h.bindContentWorkspaceRevision(c, ct, userID)
		if err != nil {
			response.InternalError(c, "关联 workspace revision 失败: "+err.Error())
			return
		}
		if rev != nil && h.workspaceSvc != nil {
			if syncErr := h.workspaceSvc.SyncOverlayContent(c.Request.Context(), rev.ID, ct.ID, req.Content); syncErr != nil {
				response.InternalError(c, "回写 workspace overlay 失败: "+syncErr.Error())
				return
			}
		}
		if ct.Status == "published" && h.buildPublisher != nil {
			var revisionID *uint64
			if rev != nil {
				revisionID = &rev.ID
			}
			h.publishWorkspaceBuild(c, ct.TenantID, "markdown_save", revisionID, build.WithFullRebuild())
		}
	}

	response.Success(c, nil)
}

func (h *CreatorHandler) bindContentWorkspaceRevision(c *gin.Context, ct *content.Content, editorID uint64) (*workspace.WorkspaceRevision, error) {
	if h.workspaceSvc == nil || ct == nil || ct.TenantID == 0 {
		return nil, nil
	}
	ws, rev, err := h.workspaceSvc.CreateDraftRevisionForTenant(
		c.Request.Context(),
		ct.TenantID,
		workspace.RevisionSourceEditor,
		&editorID,
	)
	if err != nil {
		return nil, err
	}
	if ws == nil || rev == nil {
		return nil, nil
	}
	if err := h.db.Model(&content.Content{}).Where("id = ?", ct.ID).Update("workspace_revision_id", rev.ID).Error; err != nil {
		return nil, err
	}
	ct.WorkspaceRevisionID = &rev.ID
	return rev, nil
}

func (h *CreatorHandler) respondVisualEditorProfile(c *gin.Context, ct *content.Content) {
	markdown := ""
	if h.mdSvc != nil {
		if md, err := h.mdSvc.GetMarkdown(c.Request.Context(), ct.ID); err == nil {
			markdown = md
		}
	}
	response.Success(c, content.BuildVisualEditorContentProfile(ct, markdown))
}

func (h *CreatorHandler) updateMyVisualEditorFrontMatterComponent(c *gin.Context, ct *content.Content, userID uint64, componentID string, patch content.VisualEditorComponentPatchRequest) {
	updateReq, err := content.BuildVisualEditorUpdateRequest(ct, componentID, patch.Fields)
	if err != nil {
		response.BadRequest(c, "组件更新参数无效: "+err.Error())
		return
	}
	if err := h.csvc(c).Update(ct, updateReq, userID); err != nil {
		response.InternalError(c, "保存组件失败: "+err.Error())
		return
	}
	rev, err := h.bindContentWorkspaceRevision(c, ct, userID)
	if err != nil {
		response.InternalError(c, "关联 workspace revision 失败: "+err.Error())
		return
	}
	if rev != nil && h.workspaceSvc != nil && h.mdSvc != nil {
		if markdown, mdErr := h.mdSvc.GetMarkdown(c.Request.Context(), ct.ID); mdErr == nil {
			if syncErr := h.workspaceSvc.SyncOverlayContent(c.Request.Context(), rev.ID, ct.ID, markdown); syncErr != nil {
				response.InternalError(c, "回写 workspace overlay 失败: "+syncErr.Error())
				return
			}
		}
	}
	if ct.Status == "published" {
		var revisionID *uint64
		if rev != nil {
			revisionID = &rev.ID
		}
		h.publishWorkspaceBuild(c, ct.TenantID, "visual_editor_component_save", revisionID, build.WithFullRebuild())
	}
	h.respondVisualEditorProfile(c, ct)
}

func (h *CreatorHandler) updateMyVisualEditorMarkdownComponent(c *gin.Context, ct *content.Content, userID uint64, patch content.VisualEditorComponentPatchRequest) {
	if h.mdSvc == nil {
		response.InternalError(c, "Markdown 服务未启用")
		return
	}
	markdown := ""
	if current, mdErr := h.mdSvc.GetMarkdown(c.Request.Context(), ct.ID); mdErr == nil {
		markdown = current
	}
	if nextMarkdown, handled, opErr := content.ApplyVisualEditorBlockOperation("article_blocks", markdown, patch.Fields); opErr != nil {
		response.BadRequest(c, "组件更新参数无效: "+opErr.Error())
		return
	} else if handled {
		markdown = nextMarkdown
	} else {
		nextMarkdown, _, err := content.ExtractVisualEditorMarkdown("article_blocks", patch.Fields)
		if err != nil {
			response.BadRequest(c, "组件更新参数无效: "+err.Error())
			return
		}
		markdown = nextMarkdown
	}
	if err := h.mdSvc.SaveMarkdown(c.Request.Context(), ct.ID, userID, markdown, patch.AutoSave); err != nil {
		if errors.Is(err, block.ErrVersionConflict) {
			response.Conflict(c, "内容已在其他会话被修改，请刷新后重试")
			return
		}
		response.InternalError(c, "保存组件失败")
		return
	}
	if !patch.AutoSave {
		rev, err := h.bindContentWorkspaceRevision(c, ct, userID)
		if err != nil {
			response.InternalError(c, "关联 workspace revision 失败: "+err.Error())
			return
		}
		if rev != nil && h.workspaceSvc != nil {
			if syncErr := h.workspaceSvc.SyncOverlayContent(c.Request.Context(), rev.ID, ct.ID, markdown); syncErr != nil {
				response.InternalError(c, "回写 workspace overlay 失败: "+syncErr.Error())
				return
			}
		}
		if ct.Status == "published" {
			var revisionID *uint64
			if rev != nil {
				revisionID = &rev.ID
			}
			h.publishWorkspaceBuild(c, ct.TenantID, "visual_editor_markdown_save", revisionID, build.WithFullRebuild())
		}
	}
	h.respondVisualEditorProfile(c, ct)
}

func (h *CreatorHandler) bindTenantWorkspaceRevision(c *gin.Context, tenantID, editorID uint64) (*workspace.WorkspaceRevision, error) {
	if h.workspaceSvc == nil || tenantID == 0 {
		return nil, nil
	}
	_, rev, err := h.workspaceSvc.CreateDraftRevisionForTenant(
		c.Request.Context(),
		tenantID,
		workspace.RevisionSourceEditor,
		&editorID,
	)
	if err != nil {
		return nil, err
	}
	return rev, nil
}

func (h *CreatorHandler) publishWorkspaceBuild(c *gin.Context, tenantID uint64, reason string, revisionID *uint64, opts ...build.BuildOption) {
	if h.buildPublisher == nil || tenantID == 0 {
		return
	}
	if revisionID != nil && *revisionID > 0 {
		opts = append(opts,
			build.WithWorkspaceRevision(*revisionID),
			build.WithBuildInputMode(build.BuildInputModeOverlay),
			build.WithFullRebuild(),
		)
	}
	if _, err := h.buildPublisher.PublishBuild(c.Request.Context(), tenantID, reason, opts...); err != nil {
		// A failed enqueue means the live site silently stays stale. Log it AND flag
		// the request so the handler can tell the client the build was not queued
		// (report 12 §P1), instead of reporting a false "published".
		log.Printf("[creator] build enqueue failed: tenant=%d reason=%s err=%v", tenantID, reason, err)
		c.Set("build_enqueue_failed", true)
	}
}

// buildQueued reports whether the build for this request enqueued successfully.
// Handlers include it in their response so a stale-site divergence is never silent.
func buildQueued(c *gin.Context) bool {
	failed, _ := c.Get("build_enqueue_failed")
	b, _ := failed.(bool)
	return !b
}

func (h *CreatorHandler) ensureWorkspaceEditable(c *gin.Context, tenantID uint64) bool {
	if h.workspaceSvc == nil || tenantID == 0 {
		return true
	}
	profile, err := h.workspaceSvc.LoadWorkspaceCapabilityProfile(c.Request.Context(), tenantID)
	if err != nil {
		response.InternalError(c, "读取 workspace 能力失败")
		return false
	}
	if profile != nil && !profile.AllowsPlatformContentEditing() {
		response.Forbidden(c, "当前导入站点为 site-locked workspace，仅允许预览、构建和发布")
		return false
	}
	return true
}

// UploadImage handles POST /creator/contents/:id/markdown/upload-image.
func (h *CreatorHandler) UploadImage(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	contentID, ct, err := h.resolveContentID(c)
	if err != nil {
		return
	}

	if !h.canAccessContent(c, ct, userID) {
		return
	}
	if !h.ensureWorkspaceEditable(c, ct.TenantID) {
		return
	}

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.BadRequest(c, "文件不能为空")
		return
	}
	defer file.Close()

	url, err := h.mdSvc.UploadImage(c.Request.Context(), contentID, file, header)
	if err != nil {
		response.InternalError(c, "上传图片失败: "+err.Error())
		return
	}

	c.JSON(http.StatusCreated, response.Response{
		Code:    0,
		Message: "success",
		Data:    gin.H{"url": url},
	})
}

// ---------------------------------------------------------------------------
// Creator stats/dashboard
// ---------------------------------------------------------------------------

// GetMyStats handles GET /creator/stats.
func (h *CreatorHandler) GetMyStats(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	stats, err := h.service.GetUserStats(c.Request.Context(), userID)
	if err != nil {
		response.InternalError(c, "获取统计信息失败")
		return
	}

	response.Success(c, stats)
}

// GetCreatorDashboard handles GET /creator/dashboard.
func (h *CreatorHandler) GetCreatorDashboard(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	stats, err := h.service.GetUserStats(c.Request.Context(), userID)
	if err != nil {
		response.InternalError(c, "获取统计信息失败")
		return
	}

	// Get recent contents count.
	recentParams := content.ContentListParams{
		Page:     1,
		PerPage:  5,
		AuthorID: userID,
	}
	recentContents, totalContents, err := h.csvc(c).List(recentParams)
	if err != nil {
		response.InternalError(c, "获取内容列表失败")
		return
	}

	response.Success(c, gin.H{
		"stats":           stats,
		"recent_contents": recentContents,
		"total_contents":  totalContents,
	})
}

// ---------------------------------------------------------------------------
// Admin endpoints
// ---------------------------------------------------------------------------

// ListApplications handles GET /admin/creator-applications.
func (h *CreatorHandler) ListApplications(c *gin.Context) {
	status := c.Query("status")
	page, perPage := parsePagination(c)

	apps, total, err := h.service.ListApplications(c.Request.Context(), status, page, perPage)
	if err != nil {
		response.InternalError(c, "获取申请列表失败")
		return
	}

	response.SuccessWithMeta(c, apps, &response.Meta{
		Page:    page,
		PerPage: perPage,
		Total:   total,
	})
}

// ReviewApplication handles PUT /admin/creator-applications/:id.
func (h *CreatorHandler) ReviewApplication(c *gin.Context) {
	appID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的申请ID")
		return
	}

	reviewerID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	var req struct {
		Approved bool   `json:"approved"`
		Note     string `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效")
		return
	}

	if err := h.service.ReviewApplication(c.Request.Context(), appID, reviewerID, req.Approved, req.Note); err != nil {
		response.UnprocessableEntity(c, 42214, err.Error())
		return
	}

	response.Success(c, gin.H{"message": "审核完成"})
}

// CreateInvitation handles POST /admin/creator-invitations.
func (h *CreatorHandler) CreateInvitation(c *gin.Context) {
	createdBy, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	var req struct {
		MaxUses   int    `json:"max_uses"`
		ExpiresAt string `json:"expires_at"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效")
		return
	}

	var expiresAt *time.Time
	if req.ExpiresAt != "" {
		t, err := time.Parse(time.RFC3339, req.ExpiresAt)
		if err != nil {
			response.BadRequest(c, "过期时间格式无效")
			return
		}
		expiresAt = &t
	}

	inv, err := h.service.CreateInvitation(c.Request.Context(), createdBy, req.MaxUses, expiresAt)
	if err != nil {
		response.InternalError(c, "创建邀请码失败")
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"code":    0,
		"message": "success",
		"data":    inv,
	})
}

// ListInvitations handles GET /admin/creator-invitations.
func (h *CreatorHandler) ListInvitations(c *gin.Context) {
	page, perPage := parsePagination(c)

	invs, total, err := h.service.ListInvitations(c.Request.Context(), page, perPage)
	if err != nil {
		response.InternalError(c, "获取邀请码列表失败")
		return
	}

	response.SuccessWithMeta(c, invs, &response.Meta{
		Page:    page,
		PerPage: perPage,
		Total:   total,
	})
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// canAccessContent checks ownership for non-editor roles.
// Returns false and writes a response if access is denied.
// canAccessContent enforces the per-tenant write split (report 11 §B):
//   - owner / admin / editor (member or platform) → any content in the tenant;
//   - author → only own content.
//
// Tenant isolation is already guaranteed upstream (GetByUUIDForTenant), so this
// only decides the owner-vs-author authority within the resolved tenant.
func (h *CreatorHandler) canAccessContent(c *gin.Context, ct *content.Content, userID uint64) bool {
	switch middleware.GetMemberRole(c) {
	case "owner", "admin", "editor":
		return true
	case "author":
		if ct.AuthorID != userID {
			response.Forbidden(c, "只能操作自己的内容")
			return false
		}
		return true
	}
	// Legacy path (no membership context): fall back to platform role.
	if middleware.HasMinRole(middleware.GetRole(c), "editor") {
		return true
	}
	if ct.AuthorID != userID {
		response.Forbidden(c, "只能操作自己的内容")
		return false
	}
	return true
}

// resolveContentID parses the :id param as UUID, fetches the content, and returns
// the numeric ID and content. Writes an error response on failure.
func (h *CreatorHandler) resolveContentID(c *gin.Context) (uint64, *content.Content, error) {
	uuid := c.Param("id")
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return 0, nil, fmt.Errorf("unauthorized")
	}
	tenantID := h.getCreatorTenantID(c, userID)
	ct, err := h.csvc(c).GetByUUIDForTenant(uuid, tenantID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "内容不存在")
		} else {
			response.InternalError(c, "获取内容失败")
		}
		return 0, nil, err
	}
	return ct.ID, ct, nil
}

// resolveUserID parses a user ID string (numeric) to uint64.
func (h *CreatorHandler) resolveUserID(idStr string) (uint64, error) {
	// Try numeric ID first
	if id, err := strconv.ParseUint(idStr, 10, 64); err == nil {
		return id, nil
	}
	// Fall back to UUID lookup
	var userID uint64
	err := h.db.Table("users").Where("uuid = ?", idStr).Pluck("id", &userID).Error
	if err != nil || userID == 0 {
		return 0, fmt.Errorf("user not found")
	}
	return userID, nil
}

// parsePagination extracts page and per_page from query params with defaults.
func parsePagination(c *gin.Context) (int, int) {
	page := 1
	perPage := 20
	if v := c.Query("page"); v != "" {
		if p, err := strconv.Atoi(v); err == nil && p > 0 {
			page = p
		}
	}
	if v := c.Query("per_page"); v != "" {
		if p, err := strconv.Atoi(v); err == nil && p > 0 && p <= 100 {
			perPage = p
		}
	}
	return page, perPage
}

// BatchUpdateMyContentStatus handles PUT /creator/contents/batch/status.
// Creators can only batch-update their own content within their tenant.
func (h *CreatorHandler) BatchUpdateMyContentStatus(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	tenantID := h.getCreatorTenantID(c, userID)

	var req struct {
		IDs    []string `json:"ids" binding:"required,min=1"`
		Status string   `json:"status" binding:"required,oneof=draft published hidden"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}
	if len(req.IDs) > 100 {
		response.BadRequest(c, "单次最多处理 100 条内容")
		return
	}

	type failedItem struct {
		ID    string `json:"id"`
		Error string `json:"error"`
	}
	var failed []failedItem
	success := 0
	var publishedIDs []uint64

	for _, id := range req.IDs {
		ct, err := h.csvc(c).GetByUUIDForTenant(id, tenantID)
		if err != nil {
			failed = append(failed, failedItem{ID: id, Error: "内容不存在或无权限"})
			continue
		}
		if !h.canAccessContent(c, ct, userID) {
			failed = append(failed, failedItem{ID: id, Error: "无权限"})
			continue
		}
		if err := h.csvc(c).UpdateStatus(ct, content.UpdateStatusRequest{Status: req.Status}, false); err != nil {
			failed = append(failed, failedItem{ID: id, Error: err.Error()})
			continue
		}
		rev, err := h.bindContentWorkspaceRevision(c, ct, userID)
		if err != nil {
			failed = append(failed, failedItem{ID: id, Error: "关联 workspace revision 失败"})
			continue
		}
		if rev != nil && h.workspaceSvc != nil && h.mdSvc != nil {
			if markdown, mdErr := h.mdSvc.GetMarkdown(c.Request.Context(), ct.ID); mdErr == nil {
				if syncErr := h.workspaceSvc.SyncOverlayContent(c.Request.Context(), rev.ID, ct.ID, markdown); syncErr != nil {
					failed = append(failed, failedItem{ID: id, Error: "回写 workspace overlay 失败"})
					continue
				}
			}
		}
		success++
		if req.Status == "published" {
			publishedIDs = append(publishedIDs, ct.ID)
		}
	}

	if h.buildPublisher != nil && len(publishedIDs) > 0 {
		rev, err := h.bindTenantWorkspaceRevision(c, tenantID, userID)
		if err != nil {
			response.InternalError(c, "关联 workspace revision 失败: "+err.Error())
			return
		}
		var revisionID *uint64
		if rev != nil {
			revisionID = &rev.ID
		}
		h.publishWorkspaceBuild(c, tenantID, "batch_publish", revisionID, build.WithFullRebuild())
	}
	// Full rebuild when moving content OUT of published state (draft/hidden/archived/scheduled)
	// so that stale single-page files are removed from the static output via atomic swap.
	if h.buildPublisher != nil && req.Status != "published" && success > 0 {
		rev, err := h.bindTenantWorkspaceRevision(c, tenantID, userID)
		if err != nil {
			response.InternalError(c, "关联 workspace revision 失败: "+err.Error())
			return
		}
		var revisionID *uint64
		if rev != nil {
			revisionID = &rev.ID
		}
		h.publishWorkspaceBuild(c, tenantID, "batch_unpublish", revisionID, build.WithFullRebuild())
	}

	response.Success(c, gin.H{"total": len(req.IDs), "success": success, "failed": failed})
}

// BatchDeleteMyContent handles POST /creator/contents/batch/delete.
func (h *CreatorHandler) BatchDeleteMyContent(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	tenantID := h.getCreatorTenantID(c, userID)

	var req struct {
		IDs []string `json:"ids" binding:"required,min=1"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效: "+err.Error())
		return
	}
	if len(req.IDs) > 100 {
		response.BadRequest(c, "单次最多处理 100 条内容")
		return
	}

	type failedItem struct {
		ID    string `json:"id"`
		Error string `json:"error"`
	}
	var failed []failedItem
	success := 0
	hadPublished := false

	for _, id := range req.IDs {
		ct, err := h.csvc(c).GetByUUIDForTenant(id, tenantID)
		if err != nil {
			failed = append(failed, failedItem{ID: id, Error: "内容不存在或无权限"})
			continue
		}
		if !h.canAccessContent(c, ct, userID) {
			failed = append(failed, failedItem{ID: id, Error: "无权限"})
			continue
		}
		if ct.Status == "published" {
			hadPublished = true
		}
		rev, err := h.bindContentWorkspaceRevision(c, ct, userID)
		if err != nil {
			failed = append(failed, failedItem{ID: id, Error: "关联 workspace revision 失败"})
			continue
		}
		if rev != nil && h.workspaceSvc != nil {
			if delErr := h.workspaceSvc.DeleteOverlayContent(c.Request.Context(), rev.ID, ct.ID); delErr != nil {
				failed = append(failed, failedItem{ID: id, Error: "清理 workspace overlay 失败"})
				continue
			}
		}
		if err := h.csvc(c).Delete(ct.ID); err != nil {
			failed = append(failed, failedItem{ID: id, Error: "删除失败"})
			continue
		}
		success++
	}

	if h.buildPublisher != nil && hadPublished && success > 0 {
		rev, err := h.bindTenantWorkspaceRevision(c, tenantID, userID)
		if err != nil {
			response.InternalError(c, "关联 workspace revision 失败: "+err.Error())
			return
		}
		var revisionID *uint64
		if rev != nil {
			revisionID = &rev.ID
		}
		h.publishWorkspaceBuild(c, tenantID, "batch_delete", revisionID, build.WithFullRebuild())
	}

	response.Success(c, gin.H{"total": len(req.IDs), "success": success, "failed": failed})
}

// ---------------------------------------------------------------------------
// Build job endpoints
// ---------------------------------------------------------------------------

// buildJobSummary is the creator-facing view of a build job.
// It merges build_jobs fields with the latest build_notifications row for the
// same job so the frontend gets everything it needs in one response.
type buildJobSummary struct {
	ID         uint64       `json:"id"`
	Status     string       `json:"status"`
	Reason     string       `json:"reason"`
	PagesBuilt uint         `json:"pages_built"`
	DurationMs *uint        `json:"duration_ms,omitempty"`
	StartedAt  *interface{} `json:"-"` // unused; kept for symmetry
	FinishedAt *interface{} `json:"-"`
	CreatedAt  interface{}  `json:"created_at"`

	// Notification fields — nil when build succeeded or hasn't finished yet.
	NotifTitle  *string                 `json:"notif_title,omitempty"`
	NotifDetail *string                 `json:"notif_detail,omitempty"`
	ErrorDetail *build.BuildErrorDetail `json:"error_detail,omitempty"`
}

// GetLatestBuildJob handles GET /creator/build-jobs/latest.
// Returns the most recent build job for this creator's tenant, together with
// any structured error detail from the failure notification.
func (h *CreatorHandler) GetLatestBuildJob(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	tenantID := h.getCreatorTenantID(c, userID)

	// Fetch the latest build job for this tenant.
	var job build.BuildJob
	if err := h.db.
		Where("tenant_id = ?", tenantID).
		Order("id DESC").
		First(&job).Error; err != nil {
		// No builds yet — return an empty indicator, not an error.
		response.Success(c, nil)
		return
	}

	summary := buildJobSummaryFromJob(job)

	// Attach the failure notification (error_detail) when available.
	if job.Status == build.StatusFailed {
		var notif build.BuildNotification
		if err := h.db.
			Where("build_id = ? AND type = 'failure'", job.ID).
			Order("id DESC").
			First(&notif).Error; err == nil {
			summary.NotifTitle = &notif.Title
			summary.NotifDetail = notif.Detail
			if notif.ErrorDetail != nil {
				// Populate the frontend edit URL from the theme name so the
				// creator can click straight to the right file.
				detail := *notif.ErrorDetail
				if detail.File != "" && detail.Category == build.ErrorCategoryTheme {
					detail.EditURL = buildTemplateEditURL(tenantID, detail.File, detail.Line, h.db)
				}
				summary.ErrorDetail = &detail
			}
		}
	}

	response.Success(c, summary)
}

// GetBuildJobLog handles GET /creator/build-jobs/:id/log.
// Returns the raw build log lines (build_jobs.error_log) for a specific job.
// Validates that the job belongs to the requesting creator's tenant.
func (h *CreatorHandler) GetBuildJobLog(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	tenantID := h.getCreatorTenantID(c, userID)

	jobID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "无效的构建 ID")
		return
	}

	var job build.BuildJob
	if err := h.db.
		Select("id", "tenant_id", "status", "error_log").
		Where("id = ? AND tenant_id = ?", jobID, tenantID).
		First(&job).Error; err != nil {
		response.NotFound(c, "构建记录不存在")
		return
	}

	// Parse error_log into individual lines (stored as newline-separated text).
	var lines []string
	if job.ErrorLog != nil && *job.ErrorLog != "" {
		for _, l := range strings.Split(*job.ErrorLog, "\n") {
			if l != "" {
				lines = append(lines, l)
			}
		}
	}

	response.Success(c, gin.H{
		"build_id": job.ID,
		"status":   job.Status,
		"lines":    lines,
	})
}

// buildJobSummaryFromJob converts a BuildJob into a buildJobSummary.
func buildJobSummaryFromJob(job build.BuildJob) buildJobSummary {
	return buildJobSummary{
		ID:         job.ID,
		Status:     job.Status,
		Reason:     job.Reason,
		PagesBuilt: job.PagesBuilt,
		DurationMs: job.DurationMs,
		CreatedAt:  job.CreatedAt,
	}
}

// buildTemplateEditURL returns the frontend URL to open a specific template
// file in the editor.  Looks up the tenant's active theme name from the DB.
// Returns "" when the theme cannot be resolved.
func buildTemplateEditURL(tenantID uint64, file string, line int, db *gorm.DB) string {
	var themeName string
	db.Table("tenant_theme_config").
		Where("tenant_id = ?", tenantID).
		Pluck("theme_name", &themeName)
	if themeName == "" {
		return ""
	}
	url := fmt.Sprintf("/creator/themes/%s/editor?file=%s", themeName, file)
	if line > 0 {
		url += fmt.Sprintf("&line=%d", line)
	}
	return url
}

// getCreatorTenantID resolves the ACTIVE tenant_id for the current request.
// The creator-group middleware (collab.CreatorAccess) resolves the effective
// tenant — the owned site, or a collaborated site via X-Tenant-ID — into context,
// so collaborators operate on the right site (report 11 §B). Falls back to the
// owned tenant for any legacy path that bypassed the middleware.
func (h *CreatorHandler) getCreatorTenantID(c *gin.Context, userID uint64) uint64 {
	if v, ok := c.Get("tenant_id"); ok {
		if tid, ok2 := v.(uint64); ok2 && tid > 0 {
			return tid
		}
	}
	var tenantID uint64
	h.db.Table("tenants").
		Where("creator_id = ? AND deleted_at IS NULL", userID).
		Pluck("id", &tenantID)
	// No fallback to the platform tenant: members without a site must explicitly
	// become creators before using creator endpoints.
	return tenantID
}
