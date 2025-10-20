package errormsg

import (
	"log"
	"net/http"
	"strings"
)

//--------------------------------------------------------------------------------------|
// HTTPError helpers
//--------------------------------------------------------------------------------------|

func RespondError(w http.ResponseWriter, err HTTPError, r *http.Request) {
	log.Printf("[error] %s %s: %d %s", r.Method, r.URL.Path, err.Code, err.Message)
	http.Error(w, err.Message, err.Code)
}

func WrapError(err error, code int, message string) HTTPError {
	sanitized := strings.ReplaceAll(err.Error(), "\n", " ")
	return HTTPError{
		Code:    code,
		Message: message + ": " + sanitized,
	}
}

func AsHTTPError(err error, defaultCode int) HTTPError {
	if err == nil {
		return HTTPError{}
	}
	if httpErr, ok := err.(HTTPError); ok {
		return httpErr
	}
	return HTTPError{
		Code:    defaultCode,
		Message: err.Error(),
	}
}

//--------------------------------------------------------------------------------------|
// Errors and constants for HTTP responses
//--------------------------------------------------------------------------------------|

var (
	// HTTP Status 400 (Bad Request)
	ErrInvalidCategoryIDs = HTTPError{
		Code:    http.StatusBadRequest,
		Message: "Invalid category IDs",
	}
	ErrInvalidCategoryName = HTTPError{
		Code:    http.StatusBadRequest,
		Message: "Category name must be 1-50 characters",
	}
	ErrInvalidComment = HTTPError{
		Code:    http.StatusBadRequest,
		Message: "Comment must be 1-1250 characters",
	}
	ErrInvalidCommentID = HTTPError{
		Code:    http.StatusBadRequest,
		Message: "Invalid comment ID",
	}
	ErrInvalidEmail = HTTPError{
		Code:    http.StatusBadRequest,
		Message: "Invalid email",
	}
	ErrInvalidFormData = HTTPError{
		Code:    http.StatusBadRequest,
		Message: "Invalid form data",
	}
	ErrInvalidPassword = HTTPError{
		Code:    http.StatusBadRequest,
		Message: "Invalid password",
	}
	ErrInvalidPostBody = HTTPError{
		Code:    http.StatusBadRequest,
		Message: "Post body must be 1-3000 characters",
	}
	ErrInvalidPostID = HTTPError{
		Code:    http.StatusBadRequest,
		Message: "Invalid post ID",
	}
	ErrInvalidPostTitle = HTTPError{
		Code:    http.StatusBadRequest,
		Message: "Post title must be 1-200 characters",
	}
	ErrInvalidTargetType = HTTPError{
		Code:    http.StatusBadRequest,
		Message: "Invalid target type: must be post or comment",
	}
	ErrInvalidUsername = HTTPError{
		Code:    http.StatusBadRequest,
		Message: "Invalid username",
	}
	ErrParentCommentNotFound = HTTPError{
		Code:    http.StatusBadRequest,
		Message: "Parent comment not found or mismatched post",
	}
	ErrPostNotFound = HTTPError{
		Code:    http.StatusBadRequest,
		Message: "Post not found",
	}
	ErrUnsupportedContentType = HTTPError{
		Code:    http.StatusBadRequest,
		Message: "Unsupported content type",
	}

	// HTTP Status 401 (Unauthorized)
	ErrUnauthorized = HTTPError{
		Code:    http.StatusUnauthorized,
		Message: "Please log in to access this resource",
	}

	// HTTP Status 403 (Forbidden)
	ErrCannotLikeOwnPostOrComment = HTTPError{
		Code:    http.StatusForbidden,
		Message: "Cannot like own post or comment",
	}
	ErrForbidden = HTTPError{
		Code:    http.StatusForbidden,
		Message: "Access denied: admin access required or user is blocked",
	}

	// HTTP Status 404 (Notfound)
	ErrPageNotFound = HTTPError{
		Code:    http.StatusNotFound,
		Message: "Page not found",
	}

	// HTTP Status 405 (Method Not Allowed)
	ErrMethodNotAllowed = HTTPError{
		Code:    http.StatusMethodNotAllowed,
		Message: "Method not allowed",
	}

	// HTTP Status 409 (Conflict)
	ErrDuplicateCategory = HTTPError{
		Code:    http.StatusConflict,
		Message: "Category already exists",
	}
	ErrDuplicateEmail = HTTPError{
		Code:    http.StatusConflict,
		Message: "Email already used",
	}
	ErrDuplicateUsername = HTTPError{
		Code:    http.StatusConflict,
		Message: "Username already taken",
	}

	// HTTP Status 429 (Too Many Requests)
	ErrRateLimitExceeded = HTTPError{
		Code:    http.StatusTooManyRequests,
		Message: "Rate limit exceeded. Please try again later",
	}

	// HTTP Status 500 (Internal Server Error)
	ErrInternalServerError = HTTPError{
		Code:    http.StatusInternalServerError,
		Message: "Internal server error",
	}
)
