package auth

import (
	"net/http"
	"regexp"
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
}

// NewAuthHandler creates a new AuthHandler.
func NewAuthHandler(svc *AuthService) *AuthHandler {
	return &AuthHandler{svc: svc}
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

	c.JSON(http.StatusCreated, response.Response{
		Code:    0,
		Message: "success",
		Data: gin.H{
			"user_id":  user.UUID,
			"username": user.Username,
			"email":    user.Email,
		},
	})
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
	_ = h.svc.RequestPasswordReset(c.Request.Context(), req.Email, resetBaseURL(c))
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

// resetBaseURL builds the frontend reset-password page URL from the request, so the
// emailed link points back at the same origin the user came from.
func resetBaseURL(c *gin.Context) string {
	scheme := "https"
	if p := c.GetHeader("X-Forwarded-Proto"); p != "" {
		scheme = p
	}
	host := c.GetHeader("X-Forwarded-Host")
	if host == "" {
		host = c.Request.Host
	}
	return scheme + "://" + host + "/reset-password"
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
