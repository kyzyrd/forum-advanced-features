package errormsg

import (
	"log"
	"net/http"
	"regexp"
	"strings"
)

//--------------------------------------------------------------------------------------|
// Constants
//--------------------------------------------------------------------------------------|

const (
	minUsernameLen = 3
	maxUsernameLen = 16
	maxEmailLen    = 254
	minPasswordLen = 8
	maxPasswordLen = 16
)

//--------------------------------------------------------------------------------------|
// HTTPError struct
//--------------------------------------------------------------------------------------|

type HTTPError struct {
	Code    int
	Message string
}

func (e HTTPError) Error() string {
	return e.Message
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

//--------------------------------------------------------------------------------------|
// Regex for validating email and username
//--------------------------------------------------------------------------------------|

var (
	emailRegex    = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
	usernameRegex = regexp.MustCompile(`^[a-zA-Z0-9]+$`)
)

//--------------------------------------------------------------------------------------|
// HTTPError helpers
//--------------------------------------------------------------------------------------|

// RespondError sends an HTTP error response
func RespondError(w http.ResponseWriter, err HTTPError, r *http.Request) {
	log.Printf("[error] %s %s: %d %s", r.Method, r.URL.Path, err.Code, err.Message)
	http.Error(w, err.Message, err.Code)
}

// WrapError wraps an error in an HTTPError
func WrapError(err error, code int, message string) HTTPError {
	sanitized := strings.ReplaceAll(err.Error(), "\n", " ")
	return HTTPError{
		Code:    code,
		Message: message + ": " + sanitized,
	}
}

// AsHTTPError converts an error to an HTTPError if possible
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
// ValidateEmail checks if the email is valid
//--------------------------------------------------------------------------------------|

func ValidateEmail(email string) error {
	email = strings.TrimSpace(email)
	if email == "" || len([]rune(email)) > maxEmailLen || !emailRegex.MatchString(email) {
		return ErrInvalidEmail
	}
	parts := strings.Split(email, "@")
	if len(parts) != 2 || len(parts[1]) < 3 || strings.Contains(parts[1], "..") {
		return ErrInvalidEmail
	}
	return nil
}

//--------------------------------------------------------------------------------------|
// ValidateUsername checks if the username is valid
//--------------------------------------------------------------------------------------|

func ValidateUsername(username string) error {
	username = strings.TrimSpace(username)
	if username == "" ||
		len([]rune(username)) < minUsernameLen ||
		len([]rune(username)) > maxUsernameLen ||
		!usernameRegex.MatchString(username) {
		return ErrInvalidUsername
	}
	return nil
}

//--------------------------------------------------------------------------------------|
// ValidatePassword checks if the password is valid
//--------------------------------------------------------------------------------------|

func ValidatePassword(password string) error {
	password = strings.TrimSpace(password)
	if password == "" ||
		len([]rune(password)) < minPasswordLen ||
		len([]rune(password)) > maxPasswordLen {
		return ErrInvalidPassword
	}
	if !regexp.MustCompile(`[A-Z]`).MatchString(password) ||
		!regexp.MustCompile(`[a-z]`).MatchString(password) ||
		!regexp.MustCompile(`[0-9]`).MatchString(password) ||
		!regexp.MustCompile(`[!@#$%^&*]`).MatchString(password) {
		return ErrInvalidPassword
	}
	return nil
}

//--------------------------------------------------------------------------------------|
// ValidatePostTitle checks if the post title is valid
//--------------------------------------------------------------------------------------|

func ValidatePostTitle(title string) error {
	title = strings.TrimSpace(title)
	if len([]rune(title)) == 0 || len([]rune(title)) > 200 {
		return ErrInvalidPostTitle
	}
	return nil
}

//--------------------------------------------------------------------------------------|
// ValidatePostBody checks if the post body is valid
//--------------------------------------------------------------------------------------|

func ValidatePostBody(body string) error {
	body = strings.TrimSpace(body)
	if len([]rune(body)) == 0 || len([]rune(body)) > 3000 {
		return ErrInvalidPostBody
	}
	return nil
}

//--------------------------------------------------------------------------------------|
// ValidateCategoryName checks if the category name is valid
//--------------------------------------------------------------------------------------|

func ValidateCategoryName(name string) error {
	name = strings.TrimSpace(name)
	if len([]rune(name)) == 0 || len([]rune(name)) > 50 {
		return ErrInvalidCategoryName
	}
	return nil
}

//--------------------------------------------------------------------------------------|
// ValidateComment checks if the comment is valid
//--------------------------------------------------------------------------------------|

func ValidateComment(comment string) error {
	comment = strings.TrimSpace(comment)
	if len([]rune(comment)) == 0 || len([]rune(comment)) > 1250 {
		return ErrInvalidComment
	}
	return nil
}
