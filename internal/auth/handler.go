package auth

import (
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"cms/pkg/middleware"
	"cms/pkg/response"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
)

// Request / response DTOs

type RegisterRequest struct {
	Username string `json:"username" binding:"required,min=3,max=64,alphanum_underscore"`
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=8,max=72"`
}

type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

type LogoutRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
}

// alphanumUnderscoreRegex matches strings containing only letters, digits, and underscores.
var alphanumUnderscoreRegex = regexp.MustCompile(`^[a-zA-Z0-9_]+$`)

func init() {
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		_ = v.RegisterValidation("alphanum_underscore", func(fl validator.FieldLevel) bool {
			return alphanumUnderscoreRegex.MatchString(fl.Field().String())
		})
	}
}

// AuthHandler holds HTTP handlers for authentication endpoints.
type AuthHandler struct {
	svc *AuthService
	// frontendBaseURL is the canonical frontend origin (from config/env). When set
	// it is used for emailed links instead of trusting request headers.
	frontendBaseURL string
}

// NewAuthHandler creates a new AuthHandler. The optional frontendBaseURL is the
// canonical frontend origin; when empty, the env/request fallback is used.
func NewAuthHandler(svc *AuthService, frontendBaseURL ...string) *AuthHandler {
	h := &AuthHandler{svc: svc}
	if len(frontendBaseURL) > 0 {
		h.frontendBaseURL = strings.TrimRight(strings.TrimSpace(frontendBaseURL[0]), "/")
	}
	return h
}

// RegisterRoutes registers auth routes on the given router group.
func (h *AuthHandler) RegisterRoutes(rg *gin.RouterGroup, jwtSecret string) {
	auth := rg.Group("/auth")
	{
		// Per-IP throttles to blunt registration spam, credential stuffing/brute force,
		// and refresh-token grinding. Account-level login lockout is enforced separately
		// in the service layer; this adds an IP dimension lockout does not cover.
		auth.POST("/register", middleware.IPRateLimit(5, time.Minute), h.RegisterHandler)
		auth.POST("/login", middleware.IPRateLimit(10, time.Minute), h.LoginHandler)
		auth.POST("/refresh", middleware.IPRateLimit(30, time.Minute), h.RefreshHandler)
		auth.POST("/logout", middleware.Auth(jwtSecret), h.LogoutHandler)
		// Forgot-password (J2): both heavily rate-limited; forgot-password always
		// returns a generic response to avoid account enumeration.
		auth.POST("/forgot-password", middleware.IPRateLimit(5, time.Minute), h.ForgotPasswordHandler)
		auth.POST("/reset-password", middleware.IPRateLimit(5, time.Minute), h.ResetPasswordHandler)
		auth.POST("/verify-email", middleware.IPRateLimit(10, time.Minute), h.VerifyEmailHandler)
		auth.POST("/resend-verification", middleware.IPRateLimit(5, time.Minute), h.ResendVerificationHandler)
		// Passwordless (magic link) login.
		auth.POST("/magic-link", middleware.IPRateLimit(5, time.Minute), h.RequestMagicLinkHandler)
		auth.POST("/magic-link/verify", middleware.IPRateLimit(10, time.Minute), h.VerifyMagicLinkHandler)
	}
}

// RegisterHandler handles POST /auth/register.
func (h *AuthHandler) RegisterHandler(c *gin.Context) {
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}

	user, err := h.svc.Register(c.Request.Context(), &req)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	// Send the verification email (best-effort — a mail outage must not fail signup;
	// the user can resend). Hard gate on mutations is enforced elsewhere. report 12 §P1.
	_ = h.svc.SendVerificationEmail(c.Request.Context(), user.ID, user.Email, h.verifyBaseURL(c))

	c.JSON(http.StatusCreated, response.Response{
		Code:    0,
		Message: "success",
		Data: gin.H{
			"user_id":        user.UUID,
			"username":       user.Username,
			"email":          user.Email,
			"email_verified": false,
		},
	})
}

// VerifyEmailHandler handles POST /auth/verify-email.
func (h *AuthHandler) VerifyEmailHandler(c *gin.Context) {
	var req struct {
		Token string `json:"token" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}
	if err := h.svc.VerifyEmail(c.Request.Context(), req.Token); err != nil {
		response.BadRequest(c, "验证链接无效或已过期")
		return
	}
	response.Success(c, gin.H{"message": "邮箱已验证"})
}

// ResendVerificationHandler handles POST /auth/resend-verification. Always generic.
func (h *AuthHandler) ResendVerificationHandler(c *gin.Context) {
	var req struct {
		Email string `json:"email" binding:"required,email"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}
	_ = h.svc.ResendVerification(c.Request.Context(), req.Email, h.verifyBaseURL(c))
	response.Success(c, gin.H{"message": "若该邮箱存在且未验证，验证邮件已发送"})
}

// RequestMagicLinkHandler handles POST /auth/magic-link. Always generic.
func (h *AuthHandler) RequestMagicLinkHandler(c *gin.Context) {
	var req struct {
		Email string `json:"email" binding:"required,email"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请输入有效的邮箱地址")
		return
	}
	_ = h.svc.RequestMagicLink(c.Request.Context(), req.Email, h.baseURL(c)+"/auth/magic")
	response.Success(c, gin.H{"message": "如果该邮箱已注册，我们已发送登录链接"})
}

// VerifyMagicLinkHandler handles POST /auth/magic-link/verify.
func (h *AuthHandler) VerifyMagicLinkHandler(c *gin.Context) {
	var req struct {
		Token string `json:"token" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败")
		return
	}
	tokenResp, err := h.svc.VerifyMagicLink(c.Request.Context(), req.Token)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	response.Success(c, tokenResp)
}

// BecomeCreatorHandler upgrades the authenticated member to a creator.
func (h *AuthHandler) BecomeCreatorHandler(c *gin.Context) {
	uid, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	tokenResp, err := h.svc.BecomeCreator(c.Request.Context(), uid)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	response.Success(c, tokenResp)
}

// LoginHandler handles POST /auth/login.
func (h *AuthHandler) LoginHandler(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}

	tokenResp, err := h.svc.Login(c.Request.Context(), &req)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	response.Success(c, tokenResp)
}

// RefreshHandler handles POST /auth/refresh.
func (h *AuthHandler) RefreshHandler(c *gin.Context) {
	var req RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}

	tokenResp, err := h.svc.RefreshToken(c.Request.Context(), req.RefreshToken)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	response.Success(c, tokenResp)
}

// LogoutHandler handles POST /auth/logout (requires auth middleware).
func (h *AuthHandler) LogoutHandler(c *gin.Context) {
	var req LogoutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}

	jti, _ := c.Get(middleware.CtxKeyJTI)
	jtiStr, _ := jti.(string)

	if err := h.svc.Logout(c.Request.Context(), req.RefreshToken, jtiStr); err != nil {
		handleServiceError(c, err)
		return
	}

	response.Success(c, nil)
}

// ForgotPasswordHandler handles POST /auth/forgot-password. Always returns a generic
// success so callers cannot tell whether the email is registered.
func (h *AuthHandler) ForgotPasswordHandler(c *gin.Context) {
	var req struct {
		Email string `json:"email" binding:"required,email"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请输入有效的邮箱地址")
		return
	}
	// Best-effort; errors are logged inside the service, never surfaced to the caller.
	_ = h.svc.RequestPasswordReset(c.Request.Context(), req.Email, h.resetBaseURL(c))
	response.Success(c, gin.H{"message": "如果该邮箱已注册，我们已发送密码重置链接"})
}

// ResetPasswordHandler handles POST /auth/reset-password.
func (h *AuthHandler) ResetPasswordHandler(c *gin.Context) {
	var req struct {
		Token    string `json:"token" binding:"required"`
		Password string `json:"password" binding:"required,min=8,max=72"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}
	if err := h.svc.ResetPassword(c.Request.Context(), req.Token, req.Password); err != nil {
		handleServiceError(c, err)
		return
	}
	response.Success(c, gin.H{"message": "密码已重置，请使用新密码登录"})
}

// resetBaseURL builds the frontend reset-password page URL.
func (h *AuthHandler) resetBaseURL(c *gin.Context) string {
	return h.baseURL(c) + "/reset-password"
}

// verifyBaseURL builds the frontend email-verification page URL.
func (h *AuthHandler) verifyBaseURL(c *gin.Context) string {
	return h.baseURL(c) + "/verify-email"
}

// baseURL returns the canonical frontend origin. Priority: configured handler
// value > FRONTEND_BASE_URL env > request Host. X-Forwarded-Host is deliberately
// NOT trusted: it is user-controllable and would let an attacker poison emailed
// magic-link / reset / verify URLs.
func (h *AuthHandler) baseURL(c *gin.Context) string {
	if h != nil && h.frontendBaseURL != "" {
		return h.frontendBaseURL
	}
	if base := strings.TrimRight(strings.TrimSpace(os.Getenv("FRONTEND_BASE_URL")), "/"); base != "" {
		return base
	}
	scheme := "http"
	if c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + c.Request.Host
}

// handleServiceError maps service-layer errors to HTTP responses.
func handleServiceError(c *gin.Context, err error) {
	switch e := err.(type) {
	case *ServiceError:
		switch e.Code {
		case ErrCodeConflict:
			response.Conflict(c, e.Message)
		case ErrCodeUnauthorized:
			response.Unauthorized(c, e.Message)
		case ErrCodeLocked:
			response.Error(c, http.StatusForbidden, 40302, e.Message)
		case ErrCodeNotFound:
			response.NotFound(c, e.Message)
		case ErrCodeInvalidToken:
			response.Unauthorized(c, e.Message)
		default:
			response.InternalError(c, e.Message)
		}
	default:
		response.InternalError(c, "服务器内部错误")
	}
}
