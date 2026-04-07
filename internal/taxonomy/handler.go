package taxonomy

import (
	"net/http"
	"strconv"

	"cms/pkg/response"

	"github.com/gin-gonic/gin"
)

// TaxonomyHandler holds HTTP handlers for taxonomy endpoints.
type TaxonomyHandler struct {
	svc *TaxonomyService
}

// NewTaxonomyHandler creates a new TaxonomyHandler.
func NewTaxonomyHandler(svc *TaxonomyService) *TaxonomyHandler {
	return &TaxonomyHandler{svc: svc}
}

// RegisterPublicRoutes registers public taxonomy routes.
func (h *TaxonomyHandler) RegisterPublicRoutes(rg *gin.RouterGroup) {
	rg.GET("/categories", h.ListCategories)
	rg.GET("/tags", h.ListTags)
}

// RegisterAdminRoutes registers admin taxonomy routes.
// Assumes auth and role middleware are already applied to the group.
func (h *TaxonomyHandler) RegisterAdminRoutes(rg *gin.RouterGroup) {
	rg.POST("/categories", h.CreateCategory)
	rg.PUT("/categories/:id", h.UpdateCategory)
	rg.DELETE("/categories/:id", h.DeleteCategory)
	rg.POST("/tags", h.CreateTag)
	rg.PUT("/tags/:id", h.UpdateTag)
	rg.DELETE("/tags/:id", h.DeleteTag)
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
	tree, err := h.svc.ListCategoryTree()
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

	cat, err := h.svc.CreateCategory(&req)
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

	cat, err := h.svc.UpdateCategory(uint(id), &req)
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

	if err := h.svc.DeleteCategory(uint(id)); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	response.Success(c, nil)
}

// ListTags handles GET /tags.
func (h *TaxonomyHandler) ListTags(c *gin.Context) {
	tags, err := h.svc.ListTags()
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

	tag, err := h.svc.UpdateTag(uint(id), &req)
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

	tag, err := h.svc.CreateTag(&req)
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

	if err := h.svc.DeleteTag(uint(id)); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	response.Success(c, nil)
}
