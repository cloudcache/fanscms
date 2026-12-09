package subscription

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"cms/internal/payment"
	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
)

// Handler holds HTTP handlers for subscription endpoints.
type Handler struct {
	svc      *Service
	registry *payment.Registry
}

// NewHandler creates a new subscription Handler.
func NewHandler(svc *Service, registry *payment.Registry) *Handler {
	return &Handler{svc: svc, registry: registry}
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

	// Admin (admin+ only)
	admin.GET("/subscription-products", middleware.RequireRole("admin"), h.ListAllProducts)
	admin.POST("/subscription-products", middleware.RequireRole("admin"), h.CreateProduct)
	admin.PUT("/subscription-products/:id", middleware.RequireRole("admin"), h.UpdateProduct)
	admin.PUT("/subscription-products/:id/status", middleware.RequireRole("admin"), h.UpdateProductStatus)
	admin.GET("/orders", middleware.RequireAdminCapability("admin.action.finance.read"), h.ListOrders)
	// Refund a paid order: calls the original gateway, then revokes the entitlement
	// and reverses creator earnings. Gated by the finance write capability.
	admin.POST("/orders/:order_no/refund", middleware.RequireAdminCapability("admin.action.withdrawal.review"), h.AdminRefundOrder)
}

// RegisterWebhookRoutes registers webhook routes that do not require authentication.
func (h *Handler) RegisterWebhookRoutes(rg *gin.RouterGroup) {
	rg.POST("/webhooks/payment", h.PaymentWebhook)
	rg.POST("/webhooks/payment/tenant/:tenant_id", h.TenantPaymentWebhook)
	rg.POST("/webhooks/x402", h.X402PaymentVerify)
}

// X402PaymentVerify handles POST /webhooks/x402
// Called by the frontend after a wallet payment is completed.
// Payload: {"order_no": "...", "tx_hash": "0x...", "chain": "base", "payer_address": "0x..."}
func (h *Handler) X402PaymentVerify(c *gin.Context) {
	body, err := c.GetRawData()
	if err != nil {
		response.BadRequest(c, "读取请求体失败")
		return
	}

	var proof struct {
		OrderNo      string `json:"order_no"`
		TxHash       string `json:"tx_hash"`
		Chain        string `json:"chain"`
		PayerAddress string `json:"payer_address"`
	}
	if err := json.Unmarshal(body, &proof); err != nil {
		response.BadRequest(c, "请求参数无效")
		return
	}

	if proof.OrderNo == "" || proof.TxHash == "" {
		response.BadRequest(c, "缺少 order_no 或 tx_hash")
		return
	}

	if h.registry == nil {
		response.BadRequest(c, "支付网关未配置")
		return
	}

	order, err := h.svc.FindOrderByOrderNo(c.Request.Context(), proof.OrderNo)
	if err != nil {
		if errors.Is(err, ErrOrderNotFound) {
			response.NotFound(c, "订单不存在")
			return
		}
		response.InternalError(c, "订单查询失败")
		return
	}

	var gw payment.Gateway
	if order.TenantID != nil && *order.TenantID > 0 {
		gw, err = h.registry.GetCreatorGateway(*order.TenantID, "x402")
	} else {
		gw, err = h.registry.GetPlatformGateway("x402")
	}
	if err != nil {
		response.BadRequest(c, "支付网关未配置")
		return
	}

	event, err := gw.VerifyWebhook(body, "")
	if err != nil {
		response.Unauthorized(c, "支付验证失败: "+err.Error())
		return
	}

	payload := &PaymentWebhookPayload{
		OrderNo:     proof.OrderNo,
		TradeNo:     proof.TxHash,
		Status:      event.Status,
		AmountMinor: event.AmountMinor,
		Currency:    event.Currency,
	}
	if event.PaidAt != nil {
		payload.PaidAt = event.PaidAt.Format(time.RFC3339)
	} else {
		payload.PaidAt = time.Now().Format(time.RFC3339)
	}

	err = h.svc.ProcessVerifiedPayment(c.Request.Context(), payload)
	if err != nil {
		if errors.Is(err, ErrOrderAlreadyHandled) {
			response.Success(c, nil)
			return
		}
		if errors.Is(err, ErrOrderNotFound) {
			response.NotFound(c, "订单不存在")
			return
		}
		if errors.Is(err, ErrAmountMismatch) {
			response.BadRequest(c, "支付金额与订单不符")
			return
		}
		response.InternalError(c, "支付处理失败: "+err.Error())
		return
	}

	response.Success(c, map[string]string{
		"message": "支付确认成功",
		"tx_hash": proof.TxHash,
	})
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

	order, checkout, err := h.svc.CreateOrder(c.Request.Context(), userID, &req)
	if err != nil {
		switch {
		case errors.Is(err, ErrProductNotFound):
			response.NotFound(c, "产品不存在或已下架")
		case errors.Is(err, ErrDuplicatePending):
			response.Conflict(c, "已存在待支付订单")
		case errors.Is(err, ErrGatewayNotConfigured):
			response.BadRequest(c, "支付网关未配置")
		default:
			response.InternalError(c, "创建订单失败: "+err.Error())
		}
		return
	}

	c.JSON(http.StatusCreated, response.Response{
		Code:    0,
		Message: "success",
		Data: gin.H{
			"order":    order,
			"checkout": checkout,
		},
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

// webhookProvider extracts the provider name from the query or header.
func webhookProvider(c *gin.Context) string {
	p := c.Query("provider")
	if p == "" {
		p = c.GetHeader("X-Payment-Provider")
	}
	return p
}

// PaymentWebhook handles POST /webhooks/payment — for sales the PLATFORM processed
// (gateway_scope=platform). Verified with the platform gateway secret.
// AdminRefundOrder handles POST /admin/orders/:order_no/refund.
func (h *Handler) AdminRefundOrder(c *gin.Context) {
	orderNo := c.Param("order_no")
	if err := h.svc.RefundOrder(c.Request.Context(), orderNo); err != nil {
		switch {
		case errors.Is(err, ErrOrderNotFound):
			response.NotFound(c, "订单不存在")
		case errors.Is(err, ErrInvalidTransition):
			response.BadRequest(c, "只有已支付订单可以退款")
		case errors.Is(err, ErrGatewayNotConfigured):
			response.BadRequest(c, "支付网关未配置")
		default:
			response.InternalError(c, "退款失败: "+err.Error())
		}
		return
	}
	response.Success(c, gin.H{"order_no": orderNo, "status": "refunded"})
}

func (h *Handler) PaymentWebhook(c *gin.Context) {
	body, err := c.GetRawData()
	if err != nil {
		response.BadRequest(c, "读取回调数据失败")
		return
	}
	provider := webhookProvider(c)
	if provider == "" {
		response.BadRequest(c, "缺少支付提供方")
		return
	}
	if h.registry == nil {
		response.BadRequest(c, "支付网关未配置")
		return
	}
	gw, err := h.registry.GetPlatformGateway(provider)
	if err != nil {
		response.BadRequest(c, "支付网关未配置")
		return
	}
	h.processGatewayWebhook(c, gw, provider, body, 0)
}

// TenantPaymentWebhook handles POST /webhooks/payment/tenant/:tenant_id — for sales a
// creator processed through their OWN gateway (gateway_scope=creator). It verifies the
// callback with that creator's gateway secret. The creator configures this exact URL in
// their provider dashboard. (P-1: per-creator webhook routing.)
func (h *Handler) TenantPaymentWebhook(c *gin.Context) {
	body, err := c.GetRawData()
	if err != nil {
		response.BadRequest(c, "读取回调数据失败")
		return
	}
	provider := webhookProvider(c)
	if provider == "" {
		response.BadRequest(c, "缺少支付提供方")
		return
	}
	tenantID, _ := strconv.ParseUint(c.Param("tenant_id"), 10, 64)
	if tenantID == 0 {
		response.BadRequest(c, "无效的租户")
		return
	}
	if h.registry == nil {
		response.BadRequest(c, "支付网关未配置")
		return
	}
	gw, err := h.registry.GetCreatorGateway(tenantID, provider)
	if err != nil || gw == nil {
		response.BadRequest(c, "创作者支付网关未配置")
		return
	}
	h.processGatewayWebhook(c, gw, provider, body, tenantID)
}

// processGatewayWebhook verifies the signature with the given gateway and processes the
// event. Shared by the platform and per-tenant webhook endpoints.
func (h *Handler) processGatewayWebhook(c *gin.Context, gw payment.Gateway, provider string, body []byte, tenantID uint64) {
	var event *payment.WebhookEvent
	var err error
	switch g := gw.(type) {
	case *payment.PayPalGateway:
		event, err = g.VerifyWebhookRequest(c.Request, body)
	default:
		signature := c.GetHeader(signatureHeader(provider))
		event, err = gw.VerifyWebhook(body, signature)
	}
	if err != nil {
		response.Unauthorized(c, "签名验证失败: "+err.Error())
		return
	}
	// A creator webhook secret must only mutate that tenant's own creator-scope
	// orders/subscriptions. Skip informational-only events (e.g. PayPal approval,
	// which carries no order binding yet) — they do not grant entitlement here.
	actionable := event.Status != "" || strings.HasPrefix(event.Type, "invoice.") ||
		strings.HasPrefix(event.Type, "customer.subscription.") ||
		(event.Type == "checkout.session.completed" && event.Mode == "subscription")
	if actionable {
		if err := h.svc.AuthorizeGatewayWebhook(c.Request.Context(), provider, event, tenantID); err != nil {
			response.BadRequest(c, "事件与站点订单不匹配")
			return
		}
	}
	// Recurring subscription lifecycle (Stripe Subscription + invoices).
	if strings.HasPrefix(event.Type, "invoice.") || strings.HasPrefix(event.Type, "customer.subscription.") {
		if err := h.svc.HandleGatewaySubscriptionEvent(c.Request.Context(), provider, event); err != nil {
			if errors.Is(err, ErrOrderNotFound) {
				response.Success(c, nil)
				return
			}
			response.InternalError(c, "处理订阅回调失败")
			return
		}
		response.Success(c, nil)
		return
	}
	if event.Type == "checkout.session.completed" && event.Mode == "subscription" {
		if err := h.svc.RegisterGatewaySubscription(c.Request.Context(), provider, event.OrderNo, event.SubscriptionID, event.CustomerID); err != nil {
			// Unknown order is non-fatal for subscription checkout acknowledgements.
			if !errors.Is(err, ErrOrderNotFound) {
				response.InternalError(c, "登记订阅失败")
				return
			}
		}
		response.Success(c, nil)
		return
	}

	// Informational events (e.g. PayPal CHECKOUT.ORDER.APPROVED, which only triggers
	// capture) carry no actionable status — acknowledge and stop.
	if event.Status == "" {
		response.Success(c, nil)
		return
	}
	// Refund / chargeback: reverse entitlement. Prefer the order_no carried in
	// metadata (works for all new orders); fall back to the provider trade no.
	if event.Status == "refunded" {
		var refundErr error
		switch {
		case event.OrderNo != "":
			refundErr = h.svc.ApplyRefund(c.Request.Context(), event.OrderNo)
		case event.TradeNo != "":
			refundErr = h.svc.ApplyRefundByTradeNo(c.Request.Context(), event.TradeNo)
		default:
			response.Success(c, nil)
			return
		}
		if refundErr != nil && !errors.Is(refundErr, ErrOrderNotFound) {
			response.InternalError(c, "处理退款回调失败")
			return
		}
		response.Success(c, nil)
		return
	}
	if event.OrderNo == "" {
		response.BadRequest(c, "回调缺少订单号")
		return
	}

	payload := &PaymentWebhookPayload{
		OrderNo:     event.OrderNo,
		TradeNo:     event.TradeNo,
		Status:      event.Status,
		AmountMinor: event.AmountMinor,
		Currency:    event.Currency,
		Provider:    provider,
		CustomerID:  event.CustomerID,
	}
	if event.PaidAt != nil {
		payload.PaidAt = event.PaidAt.Format(time.RFC3339)
	}

	if err := h.svc.ProcessVerifiedPayment(c.Request.Context(), payload); err != nil {
		switch {
		case errors.Is(err, ErrOrderNotFound):
			response.NotFound(c, "订单不存在")
		case errors.Is(err, ErrOrderAlreadyHandled):
			response.Success(c, nil)
		case errors.Is(err, ErrInvalidTransition):
			response.BadRequest(c, "无效的订单状态变更")
		case errors.Is(err, ErrAmountMismatch):
			response.BadRequest(c, "支付金额与订单不符")
		default:
			response.InternalError(c, "处理支付回调失败")
		}
		return
	}

	response.Success(c, nil)
}

func signatureHeader(provider string) string {
	switch provider {
	case "stripe":
		return "Stripe-Signature"
	default:
		return "X-Signature"
	}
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
