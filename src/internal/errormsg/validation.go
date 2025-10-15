package errormsg

import (
	"net/http"
	"regexp"
	"strings"
)

type HTTPError struct {
	Code    int
	Message string
}

func (e HTTPError) Error() string {
	return e.Message
}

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

const (
	MinUsrnmLen  = 3
	MaxUsrnmLen  = 16
	MinPsswrdLen = 8
)

var (
	emailRegex = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
	usrnmRegex = regexp.MustCompile(`^[a-zA-Z0-9]+$`)
)

func RespondError(w http.ResponseWriter, err HTTPError) {
	http.Error(w, err.Message, err.Code)
}

func WrapError(err error, code int, message string) error {
	return HTTPError{
		Code:    code,
		Message: message + ": " + err.Error(),
	}
}

func ValidateEmail(email string) error {
	email = strings.TrimSpace(email)
	if email == "" {
		return HTTPError{
			Code:    http.StatusBadRequest,
			Message: "email is required",
		}
	}
	if len([]rune(email)) > 254 {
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

func ValidateUsername(usrnm string) error {
	usrnm = strings.TrimSpace(usrnm)
	if usrnm == "" {
		return HTTPError{
			Code:    http.StatusBadRequest,
			Message: "username is required",
		}
	}
	if len([]rune(usrnm)) < MinUsrnmLen || len([]rune(usrnm)) > MaxUsrnmLen {
		return HTTPError{
			Code:    http.StatusBadRequest,
			Message: "username must be 3-16 characters",
		}
	}
	if !usrnmRegex.MatchString(usrnm) {
		return HTTPError{
			Code:    http.StatusBadRequest,
			Message: "username must be alphanumeric",
		}
	}
	return nil
}

func ValidatePassword(psswrd string) error {
	psswrd = strings.TrimSpace(psswrd)
	if psswrd == "" {
		return HTTPError{
			Code:    http.StatusBadRequest,
			Message: "password is required",
		}
	}
	if len([]rune(psswrd)) < MinPsswrdLen {
		return HTTPError{
			Code:    http.StatusBadRequest,
			Message: "password must be 8+ characters",
		}
	}
	return nil
}
