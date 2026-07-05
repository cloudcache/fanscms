package taxonomy

import (
	"net/http"
	"strconv"
	"strings"

	"cms/internal/tenant"
	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
)

// TaxonomyHandler holds HTTP handlers for taxonomy endpoints.
type TaxonomyHandler struct {
	svc       *TaxonomyService
	tenantSvc *tenant.Service
}

// NewTaxonomyHandler creates a new TaxonomyHandler.
func NewTaxonomyHandler(svc *TaxonomyService, tenantSvc *tenant.Service) *TaxonomyHandler {
	return &TaxonomyHandler{svc: svc, tenantSvc: tenantSvc}
}

// csvc returns the taxonomy service bound to the request context, so the
// tenant-isolation plugin scopes category/tag queries to the request's tenant.
func (h *TaxonomyHandler) csvc(c *gin.Context) *TaxonomyService {
	return h.svc.WithContext(c.Request.Context())
}

// RegisterPublicRoutes registers public taxonomy routes.
func (h *TaxonomyHandler) RegisterPublicRoutes(rg *gin.RouterGroup) {
	rg.GET("/categories", h.ListCategories)
	rg.GET("/tags", h.ListTags)
}

// RegisterAdminRoutes registers admin taxonomy routes.
// Assumes auth and role middleware are already applied to the group.
func (h *TaxonomyHandler) RegisterAdminRoutes(rg *gin.RouterGroup) {
	// Shared adminGroup enforces auth only; require editor+ for platform taxonomy management.
	g := rg.Group("")
	g.Use(middleware.RequireRole("editor"))
	g.GET("/categories", h.ListCategoriesAdmin)
	g.POST("/categories", h.CreateCategory)
	g.PUT("/categories/:id", h.UpdateCategory)
	g.DELETE("/categories/:id", h.DeleteCategory)
	g.GET("/tags", h.ListTagsAdmin)
	g.POST("/tags", h.CreateTag)
	g.PUT("/tags/:id", h.UpdateTag)
	g.DELETE("/tags/:id", h.DeleteTag)
}

// RegisterCreatorRoutes registers taxonomy CRUD routes for creators.
// Creators can manage their own categories, tags, and content types.
func (h *TaxonomyHandler) RegisterCreatorRoutes(rg *gin.RouterGroup) {
	rg.GET("/categories", h.ListCategories)
	rg.POST("/categories", h.CreateCategory)
	rg.PUT("/categories/:id", h.UpdateCategory)
	rg.DELETE("/categories/:id", h.DeleteCategory)
	rg.GET("/tags", h.ListTags)
	rg.POST("/tags", h.CreateTag)
	rg.PUT("/tags/:id", h.UpdateTag)
	rg.DELETE("/tags/:id", h.DeleteTag)
}

// ListCategories handles GET /categories.
func (h *TaxonomyHandler) ListCategories(c *gin.Context) {
	tenantID, ok := h.resolveTenantID(c)
	if !ok {
		if isPublicTaxonomyRoute(c) {
			tenantID = 0
		} else {
			response.BadRequest(c, "无法解析租户信息")
			return
		}
	}

	tree, err := h.csvc(c).ListCategoryTree(tenantID)
	if err != nil {
		response.InternalError(c, "获取分类列表失败")
		return
	}
	response.Success(c, tree)
}

// ListCategoriesAdmin handles GET /admin/categories.
func (h *TaxonomyHandler) ListCategoriesAdmin(c *gin.Context) {
	tenantID, err := parseTenantIDQuery(c)
	if err != nil {
		response.BadRequest(c, "无效的租户ID")
		return
	}

	tree, err := h.csvc(c).ListCategoryTree(tenantID)
	if err != nil {
		response.InternalError(c, "获取分类列表失败")
		return
	}
	response.Success(c, tree)
}

// CreateCategory handles POST /admin/categories.
func (h *TaxonomyHandler) CreateCategory(c *gin.Context) {
	var req CreateCategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}

	tenantID, ok := h.resolveTenantIDForWrite(c)
	if !ok {
		response.BadRequest(c, "无法解析租户信息")
		return
	}
	if middleware.HasMinRole(middleware.GetRole(c), "admin") {
		if qid, err := parseTenantIDQuery(c); err == nil && qid > 0 {
			tenantID = qid
		} else if tenantID == 0 {
			tenantID = 1
		}
	}

	cat, err := h.csvc(c).CreateCategory(tenantID, &req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	c.JSON(http.StatusCreated, response.Response{
		Code:    0,
		Message: "success",
		Data:    cat,
	})
}

// UpdateCategory handles PUT /admin/categories/:id.
func (h *TaxonomyHandler) UpdateCategory(c *gin.Context) {
	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		response.BadRequest(c, "无效的分类ID")
		return
	}

	var req UpdateCategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}

	tenantID, ok := h.resolveTenantIDForWrite(c)
	if !ok {
		response.BadRequest(c, "无法解析租户信息")
		return
	}
	cat, err := h.csvc(c).UpdateCategory(tenantID, uint(id), &req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	response.Success(c, cat)
}

// DeleteCategory handles DELETE /admin/categories/:id.
func (h *TaxonomyHandler) DeleteCategory(c *gin.Context) {
	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		response.BadRequest(c, "无效的分类ID")
		return
	}

	tenantID, ok := h.resolveTenantIDForWrite(c)
	if !ok {
		response.BadRequest(c, "无法解析租户信息")
		return
	}
	if err := h.csvc(c).DeleteCategory(tenantID, uint(id)); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	response.Success(c, nil)
}

// ListTags handles GET /tags.
func (h *TaxonomyHandler) ListTags(c *gin.Context) {
	tenantID, ok := h.resolveTenantID(c)
	if !ok {
		if isPublicTaxonomyRoute(c) {
			tenantID = 0
		} else {
			response.BadRequest(c, "无法解析租户信息")
			return
		}
	}
	tags, err := h.csvc(c).ListTags(tenantID)
	if err != nil {
		response.InternalError(c, "获取标签列表失败")
		return
	}
	response.Success(c, tags)
}

func isPublicTaxonomyRoute(c *gin.Context) bool {
	return !strings.Contains(c.FullPath(), "/creator/")
}

// ListTagsAdmin handles GET /admin/tags.
func (h *TaxonomyHandler) ListTagsAdmin(c *gin.Context) {
	tenantID, err := parseTenantIDQuery(c)
	if err != nil {
		response.BadRequest(c, "无效的租户ID")
		return
	}
	tags, err := h.csvc(c).ListTags(tenantID)
	if err != nil {
		response.InternalError(c, "获取标签列表失败")
		return
	}
	response.Success(c, tags)
}

// UpdateTag handles PUT /admin/tags/:id or /creator/tags/:id.
func (h *TaxonomyHandler) UpdateTag(c *gin.Context) {
	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		response.BadRequest(c, "无效的标签ID")
		return
	}

	var req CreateTagRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}

	tenantID, ok := h.resolveTenantIDForWrite(c)
	if !ok {
		response.BadRequest(c, "无法解析租户信息")
		return
	}
	tag, err := h.csvc(c).UpdateTag(tenantID, uint(id), &req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	response.Success(c, tag)
}

// CreateTag handles POST /admin/tags.
func (h *TaxonomyHandler) CreateTag(c *gin.Context) {
	var req CreateTagRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}

	tenantID, ok := h.resolveTenantIDForWrite(c)
	if !ok {
		response.BadRequest(c, "无法解析租户信息")
		return
	}
	if middleware.HasMinRole(middleware.GetRole(c), "admin") {
		if qid, err := parseTenantIDQuery(c); err == nil && qid > 0 {
			tenantID = qid
		} else if tenantID == 0 {
			tenantID = 1
		}
	}

	tag, err := h.csvc(c).CreateTag(tenantID, &req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	c.JSON(http.StatusCreated, response.Response{
		Code:    0,
		Message: "success",
		Data:    tag,
	})
}

// DeleteTag handles DELETE /admin/tags/:id.
func (h *TaxonomyHandler) DeleteTag(c *gin.Context) {
	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		response.BadRequest(c, "无效的标签ID")
		return
	}

	tenantID, ok := h.resolveTenantIDForWrite(c)
	if !ok {
		response.BadRequest(c, "无法解析租户信息")
		return
	}
	if err := h.csvc(c).DeleteTag(tenantID, uint(id)); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	response.Success(c, nil)
}

func (h *TaxonomyHandler) resolveTenantID(c *gin.Context) (uint64, bool) {
	if _, exists := c.Get(tenant.ContextKeyTenantID); exists {
		if tid, ok := tenant.GetTenantID(c); ok {
			return tid, true
		}
	}

	userID, ok := middleware.GetUserID(c)
	if !ok || h.tenantSvc == nil {
		return 0, false
	}

	t, err := h.tenantSvc.GetByCreatorID(c.Request.Context(), userID)
	if err != nil {
		return 0, false
	}
	return t.ID, true
}

func (h *TaxonomyHandler) resolveTenantIDForWrite(c *gin.Context) (uint64, bool) {
	if middleware.HasMinRole(middleware.GetRole(c), "admin") {
		return 0, true
	}
	return h.resolveTenantID(c)
}

func parseTenantIDQuery(c *gin.Context) (uint64, error) {
	if v := c.Query("tenant_id"); v != "" {
		id, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			return 0, err
		}
		return id, nil
	}
	return 0, nil
}
