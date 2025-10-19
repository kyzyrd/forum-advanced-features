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
	MinUsernameLen = 3
	MaxUsernameLen = 16
	MaxEmailLen    = 254
	MinPasswordLen = 8
)

//--------------------------------------------------------------------------------------|
// Errors and constants for HTTP responses
//--------------------------------------------------------------------------------------|

var (
	ErrDuplicateEmail = HTTPError{
		Code:    http.StatusConflict,
		Message: "email already used",
	}
	ErrDuplicateUsername = HTTPError{
		Code:    http.StatusConflict,
		Message: "username already taken",
	}
	ErrInvalidEmail = HTTPError{
		Code:    http.StatusBadRequest,
		Message: "invalid email format",
	}
	ErrInvalidUsername = HTTPError{
		Code:    http.StatusBadRequest,
		Message: "invalid username format",
	}
	ErrInvalidPassword = HTTPError{
		Code:    http.StatusBadRequest,
		Message: "invalid password format",
	}
	ErrInvalidLogin = HTTPError{
		Code:    http.StatusUnauthorized,
		Message: "invalid email or password",
	}
	ErrRateLimitExceeded = HTTPError{
		Code:    http.StatusTooManyRequests,
		Message: "rate limit exceeded. Please try again later.",
	}
	ErrUnauthorized = HTTPError{
		Code:    http.StatusUnauthorized,
		Message: "unauthorized",
	}
	ErrForbidden = HTTPError{
		Code:    http.StatusForbidden,
		Message: "admin access required",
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
// HTTPError type for error responses from handlers and middleware
//--------------------------------------------------------------------------------------|

type HTTPError struct {
	Code    int
	Message string
}

func (e HTTPError) Error() string {
	return e.Message
}

//--------------------------------------------------------------------------------------|
// Helper functions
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
// ValidateEmail checks if the email is valid and not already in use
//--------------------------------------------------------------------------------------|

func ValidateEmail(email string) error {
	email = strings.TrimSpace(email)
	if email == "" {
		return HTTPError{
			Code:    http.StatusBadRequest,
			Message: "email is required",
		}
	}
	if len([]rune(email)) > MaxEmailLen {
		return HTTPError{
			Code:    http.StatusBadRequest,
			Message: "email too long (max 254 chars)",
		}
	}
	if !emailRegex.MatchString(email) {
		return HTTPError{
			Code:    http.StatusBadRequest,
			Message: "invalid email format"}
	}
	parts := strings.Split(email, "@")
	if len(parts) != 2 || len(parts[1]) < 3 || strings.Contains(parts[1], "..") {
		return HTTPError{
			Code:    http.StatusBadRequest,
			Message: "invalid email domain",
		}
	}
	return nil
}

//--------------------------------------------------------------------------------------|
// ValidateUsername checks if the username is valid and not already in use
// --------------------------------------------------------------------------------------|

func ValidateUsername(username string) error {
	username = strings.TrimSpace(username)
	if username == "" {
		return HTTPError{
			Code:    http.StatusBadRequest,
			Message: "username is required",
		}
	}
	if len([]rune(username)) < MinUsernameLen || len([]rune(username)) > MaxUsernameLen {
		return HTTPError{
			Code:    http.StatusBadRequest,
			Message: "username must be 3-16 characters",
		}
	}
	if !usernameRegex.MatchString(username) {
		return HTTPError{
			Code:    http.StatusBadRequest,
			Message: "username must be alphanumeric",
		}
	}
	return nil
}

//--------------------------------------------------------------------------------------|
// ValidatePassword checks if the password is valid
// --------------------------------------------------------------------------------------|

func ValidatePassword(password string) error {
	password = strings.TrimSpace(password)
	if password == "" {
		return HTTPError{
			Code:    http.StatusBadRequest,
			Message: "password is required",
		}
	}
	if len([]rune(password)) < MinPasswordLen {
		return HTTPError{
			Code:    http.StatusBadRequest,
			Message: "password must be 8+ characters",
		}
	}
	if !regexp.MustCompile(`[A-Z]`).MatchString(password) ||
		!regexp.MustCompile(`[a-z]`).MatchString(password) ||
		!regexp.MustCompile(`[0-9]`).MatchString(password) ||
		!regexp.MustCompile(`[!@#$%^&*]`).MatchString(password) {
		return HTTPError{
			Code:    http.StatusBadRequest,
			Message: "password must include uppercase, lowercase, number, and special character",
		}
	}
	return nil
}

func ValidatePostTitle(title string) error {
	title = strings.TrimSpace(title)
	if len([]rune(title)) == 0 || len([]rune(title)) > 200 {
		return HTTPError{
			Code:    http.StatusBadRequest,
			Message: "title must be 1-200 characters",
		}
	}
	return nil
}

func ValidatePostBody(body string) error {
	body = strings.TrimSpace(body)
	if len([]rune(body)) == 0 || len([]rune(body)) > 3000 {
		return HTTPError{
			Code:    http.StatusBadRequest,
			Message: "body must be 1-3000 characters",
		}
	}
	return nil
}

func ValidateCategoryName(name string) error {
	name = strings.TrimSpace(name)
	if len([]rune(name)) == 0 || len([]rune(name)) > 50 {
		return HTTPError{
			Code:    http.StatusBadRequest,
			Message: "category name must be 1-50 characters",
		}
	}
	return nil
}

func ValidateComment(comment string) error {
	comment = strings.TrimSpace(comment)
	if len([]rune(comment)) == 0 || len([]rune(comment)) > 1000 {
		return HTTPError{
			Code:    http.StatusBadRequest,
			Message: "comment must be 1-1250 characters",
		}
	}
	return nil
}
