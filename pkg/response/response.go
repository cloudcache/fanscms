package response

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type Response struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
	Meta    *Meta       `json:"meta,omitempty"`
	Errors  []FieldErr  `json:"errors,omitempty"`
}

type Meta struct {
	Page    int   `json:"page"`
	PerPage int   `json:"per_page"`
	Total   int64 `json:"total"`
}

type FieldErr struct {
	Field  string `json:"field"`
	Reason string `json:"reason"`
}

func Success(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, Response{
		Code:    0,
		Message: "success",
		Data:    data,
	})
}

func SuccessWithMeta(c *gin.Context, data interface{}, meta *Meta) {
	c.JSON(http.StatusOK, Response{
		Code:    0,
		Message: "success",
		Data:    data,
		Meta:    meta,
	})
}

func Error(c *gin.Context, httpCode int, bizCode int, message string) {
	c.JSON(httpCode, Response{
		Code:    bizCode,
		Message: message,
	})
}

func ErrorWithFields(c *gin.Context, httpCode int, bizCode int, message string, errs []FieldErr) {
	c.JSON(httpCode, Response{
		Code:    bizCode,
		Message: message,
		Errors:  errs,
	})
}

func BadRequest(c *gin.Context, message string) {
	Error(c, http.StatusBadRequest, 40001, message)
}

func Unauthorized(c *gin.Context, message string) {
	Error(c, http.StatusUnauthorized, 40101, message)
}

func Forbidden(c *gin.Context, message string) {
	Error(c, http.StatusForbidden, 40301, message)
}

func NotFound(c *gin.Context, message string) {
	Error(c, http.StatusNotFound, 40401, message)
}

func Conflict(c *gin.Context, message string) {
	Error(c, http.StatusConflict, 40901, message)
}

func UnprocessableEntity(c *gin.Context, bizCode int, message string) {
	Error(c, http.StatusUnprocessableEntity, bizCode, message)
}

func TooManyRequests(c *gin.Context) {
	Error(c, http.StatusTooManyRequests, 42901, "请求过于频繁，请稍后再试")
}

func InternalError(c *gin.Context, message string) {
	Error(c, http.StatusInternalServerError, 50001, message)
}
