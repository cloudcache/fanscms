package errors

import "fmt"

// Business error codes
const (
	CodeSuccess = 0

	// 400xx - Bad Request
	CodeInvalidParams = 40001

	// 401xx - Unauthorized
	CodeTokenMissing = 40101
	CodeTokenExpired = 40102
	CodeTokenInvalid = 40103

	// 403xx - Forbidden
	CodeForbidden = 40301

	// 404xx - Not Found
	CodeContentNotFound = 40401
	CodeMediaNotFound   = 40402
	CodeUserNotFound    = 40403

	// 409xx - Conflict
	CodeSlugExists = 40901

	// 422xx - Unprocessable Entity
	CodeInvalidStatusTransition = 42201
	CodeSubscriptionRequired    = 42202
	CodeBlockAccessDenied       = 42203

	// 429xx - Rate Limit
	CodeRateLimited = 42901

	// 500xx - Internal Error
	CodeInternalError = 50001
	CodeStorageError  = 50002
	CodeDatabaseError = 50003
)

// BizError represents a business logic error.
type BizError struct {
	Code    int
	Message string
}

func (e *BizError) Error() string {
	return fmt.Sprintf("[%d] %s", e.Code, e.Message)
}

func New(code int, message string) *BizError {
	return &BizError{Code: code, Message: message}
}

func Is(err error, code int) bool {
	if e, ok := err.(*BizError); ok {
		return e.Code == code
	}
	return false
}
