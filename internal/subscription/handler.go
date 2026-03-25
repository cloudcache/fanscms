package subscription

import (
	"errors"
	"net/http"
	"strconv"

	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
)

// Handler holds HTTP handlers for subscription endpoints.
type Handler struct {
	svc *Service
}

// NewHandler creates a new subscription Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// RegisterRoutes registers subscription-related routes.
func (h *Handler) RegisterRoutes(public, authed, admin *gin.RouterGroup) {
	// Public
	public.GET("/subscription-products", h.ListProducts)

	// Authenticated (member+)
	authed.POST("/orders", h.CreateOrder)
	authed.GET("/orders/:order_no", h.GetOrder)
	authed.GET("/subscriptions/me", h.GetMySubscriptions)
	authed.GET("/subscriptions/me/access", h.GetMyAccess)

	// Admin
	admin.GET("/subscription-products", h.ListAllProducts)
	admin.POST("/subscription-products", h.CreateProduct)
	admin.PUT("/subscription-products/:id", h.UpdateProduct)
	admin.PUT("/subscription-products/:id/status", h.UpdateProductStatus)
	admin.GET("/orders", h.ListOrders)
}

// RegisterWebhookRoutes registers webhook routes that do not require authentication.
func (h *Handler) RegisterWebhookRoutes(rg *gin.RouterGroup) {
	rg.POST("/webhooks/payment", h.PaymentWebhook)
}

// ListAllProducts handles GET /admin/subscription-products (admin, all products).
func (h *Handler) ListAllProducts(c *gin.Context) {
	products, err := h.svc.ListAllProducts(c.Request.Context())
	if err != nil {
		response.InternalError(c, "获取产品列表失败")
		return
	}
	response.Success(c, products)
}

// ListProducts handles GET /subscription-products (public, active only).
func (h *Handler) ListProducts(c *gin.Context) {
	products, err := h.svc.ListActiveProducts(c.Request.Context())
	if err != nil {
		response.InternalError(c, "获取产品列表失败")
		return
	}
	response.Success(c, products)
}

// CreateProduct handles POST /admin/subscription-products [admin+].
func (h *Handler) CreateProduct(c *gin.Context) {
	var req CreateProductRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}

	product, err := h.svc.CreateProduct(c.Request.Context(), &req)
	if err != nil {
		response.InternalError(c, "创建产品失败")
		return
	}

	c.JSON(http.StatusCreated, response.Response{
		Code:    0,
		Message: "success",
		Data:    product,
	})
}

// UpdateProduct handles PUT /admin/subscription-products/:id [admin+].
func (h *Handler) UpdateProduct(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		response.BadRequest(c, "无效的产品ID")
		return
	}

	var req UpdateProductRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}

	product, err := h.svc.UpdateProduct(c.Request.Context(), uint(id), &req)
	if err != nil {
		if errors.Is(err, ErrProductNotFound) {
			response.NotFound(c, "产品不存在")
			return
		}
		response.InternalError(c, "更新产品失败")
		return
	}

	response.Success(c, product)
}

// UpdateProductStatus handles PUT /admin/subscription-products/:id/status [admin+].
func (h *Handler) UpdateProductStatus(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		response.BadRequest(c, "无效的产品ID")
		return
	}

	var req UpdateProductStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}

	if err := h.svc.UpdateProductStatus(c.Request.Context(), uint(id), req.Status); err != nil {
		if errors.Is(err, ErrProductNotFound) {
			response.NotFound(c, "产品不存在")
			return
		}
		response.InternalError(c, "更新产品状态失败")
		return
	}

	response.Success(c, nil)
}

// CreateOrder handles POST /orders [member+].
func (h *Handler) CreateOrder(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	var req CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}

	order, err := h.svc.CreateOrder(c.Request.Context(), userID, &req)
	if err != nil {
		switch {
		case errors.Is(err, ErrProductNotFound):
			response.NotFound(c, "产品不存在或已下架")
		case errors.Is(err, ErrDuplicatePending):
			response.Conflict(c, "已存在待支付订单")
		default:
			response.InternalError(c, "创建订单失败")
		}
		return
	}

	c.JSON(http.StatusCreated, response.Response{
		Code:    0,
		Message: "success",
		Data:    order,
	})
}

// GetOrder handles GET /orders/:order_no [member(own)|admin].
func (h *Handler) GetOrder(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	orderNo := c.Param("order_no")
	isAdmin := middleware.HasMinRole(middleware.GetRole(c), "admin")

	order, err := h.svc.GetOrderByOrderNo(c.Request.Context(), orderNo, userID, isAdmin)
	if err != nil {
		if errors.Is(err, ErrOrderNotFound) {
			response.NotFound(c, "订单不存在")
			return
		}
		response.InternalError(c, "查询订单失败")
		return
	}

	response.Success(c, order)
}

// ListOrders handles GET /admin/orders [admin+].
func (h *Handler) ListOrders(c *gin.Context) {
	var params OrderListParams
	if err := c.ShouldBindQuery(&params); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}

	orders, total, err := h.svc.ListOrders(c.Request.Context(), params)
	if err != nil {
		response.InternalError(c, "查询订单列表失败")
		return
	}

	response.SuccessWithMeta(c, orders, &response.Meta{
		Page:    params.Page,
		PerPage: params.PerPage,
		Total:   total,
	})
}

// PaymentWebhook handles POST /webhooks/payment (no auth, signature verification).
func (h *Handler) PaymentWebhook(c *gin.Context) {
	var payload PaymentWebhookPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		response.BadRequest(c, "无效的回调数据")
		return
	}

	err := h.svc.ProcessPayment(c.Request.Context(), &payload)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidSignature):
			response.Unauthorized(c, "签名验证失败")
		case errors.Is(err, ErrOrderNotFound):
			response.NotFound(c, "订单不存在")
		case errors.Is(err, ErrOrderAlreadyHandled):
			// Idempotent: return success for already-processed orders
			response.Success(c, nil)
		case errors.Is(err, ErrInvalidTransition):
			response.BadRequest(c, "无效的订单状态变更")
		default:
			response.InternalError(c, "处理支付回调失败")
		}
		return
	}

	response.Success(c, nil)
}

// GetMyAccess handles GET /subscriptions/me/access [member+].
func (h *Handler) GetMyAccess(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	info, err := h.svc.GetUserAccessInfo(c.Request.Context(), userID)
	if err != nil {
		response.InternalError(c, "查询访问信息失败")
		return
	}

	response.Success(c, info)
}

// GetMySubscriptions handles GET /subscriptions/me [member+].
func (h *Handler) GetMySubscriptions(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	subs, err := h.svc.GetUserSubscriptions(c.Request.Context(), userID)
	if err != nil {
		response.InternalError(c, "查询订阅失败")
		return
	}

	response.Success(c, subs)
}
