package errormsg

import (
	"net/http"
	"regexp"
	"strings"
)

//--------------------------------------------------------------------------------------|

const (
	MinUsernameLen = 3
	MaxUsernameLen = 16
	MaxEmailLen    = 254
	MinPasswordLen = 8
)

//--------------------------------------------------------------------------------------|

var (
	ErrDuplicateEmail    = HTTPError{Code: http.StatusConflict, Message: "Email already used"}
	ErrDuplicateUsername = HTTPError{Code: http.StatusConflict, Message: "Username already taken"}
	ErrInvalidEmail      = HTTPError{Code: http.StatusBadRequest, Message: "Invalid email format"}
	ErrInvalidUsername   = HTTPError{Code: http.StatusBadRequest, Message: "Invalid username format"}
	ErrInvalidPassword   = HTTPError{Code: http.StatusBadRequest, Message: "Invalid password format"}
	ErrInvalidLogin      = HTTPError{Code: http.StatusUnauthorized, Message: "Invalid email or password"}
	ErrRateLimitExceeded = HTTPError{Code: http.StatusTooManyRequests, Message: "Rate limit exceeded. Please try again later."}
	ErrUnauthorized      = HTTPError{Code: http.StatusUnauthorized, Message: "Unauthorized"}
	ErrForbidden         = HTTPError{Code: http.StatusForbidden, Message: "Admin access required"}
)

var (
	emailRegex    = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
	usernameRegex = regexp.MustCompile(`^[a-zA-Z0-9]+$`)
)

//--------------------------------------------------------------------------------------|

type HTTPError struct {
	Code    int
	Message string
}

//--------------------------------------------------------------------------------------|

func (e HTTPError) Error() string {
	return e.Message
}

func RespondError(w http.ResponseWriter, err HTTPError) {
	http.Error(w, err.Message, err.Code)
}

func WrapError(err error, code int, message string) error {
	return HTTPError{
		Code:    code,
		Message: message + ": " + err.Error(),
	}
}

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
			Message: "invalid email format",
		}
	}
	return nil
}

//--------------------------------------------------------------------------------------|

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
	return nil
}
