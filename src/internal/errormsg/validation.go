package errormsg

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
)

//--------------------------------------------------------------------------------------|
// HTTPError represents an HTTP error with a status code and message.
//--------------------------------------------------------------------------------------|

type HTTPError struct {
	Code    int
	Message string
}

func (e HTTPError) Error() string {
	return e.Message
}

//--------------------------------------------------------------------------------------|
// Predefined errors for common validation issues.
//--------------------------------------------------------------------------------------|

var (
	ErrDuplicateEmail    = errors.New("email already exists")
	ErrDuplicateUsername = errors.New("username already exists")
	ErrInvalidLogin      = errors.New("invalid email or password")
	ErrInvalidEmail      = errors.New("invalid email format")
	ErrInvalidUsername   = errors.New("invalid username format")
	ErrInvalidPassword   = errors.New("invalid password format")
)

//--------------------------------------------------------------------------------------|
// Constants and Types
//--------------------------------------------------------------------------------------|

const (
	MinUsrnmLen  = 3
	MaxUsrnmLen  = 16
	MinPsswrdLen = 8
)

//--------------------------------------------------------------------------------------|
// Validation functions
//--------------------------------------------------------------------------------------|

var (
	emailRegex = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
	usrnmRegex = regexp.MustCompile(`^[a-zA-Z0-9]+$`)
)

// ValidateEmail checks email format.
func ValidateEmail(email string) error {
	email = strings.TrimSpace(email)
	if email == "" {
		return HTTPError{Code: http.StatusBadRequest, Message: "email is required"}
	}
	if len([]rune(email)) > 254 {
		return HTTPError{Code: http.StatusBadRequest, Message: "email too long (max 254 chars)"}
	}
	if !emailRegex.MatchString(email) {
		return HTTPError{Code: http.StatusBadRequest, Message: "invalid email format"}
	}
	return nil
}

// ValidateUsername checks username length and format.
func ValidateUsername(usrnm string) error {
	usrnm = strings.TrimSpace(usrnm)
	if usrnm == "" {
		return HTTPError{Code: http.StatusBadRequest, Message: "username is required"}
	}
	if len([]rune(usrnm)) < MinUsrnmLen || len([]rune(usrnm)) > MaxUsrnmLen {
		return HTTPError{Code: http.StatusBadRequest, Message: "username must be 3-16 characters"}
	}
	if !usrnmRegex.MatchString(usrnm) {
		return HTTPError{Code: http.StatusBadRequest, Message: "username must be alphanumeric"}
	}
	return nil
}

// ValidatePassword checks password length.
func ValidatePassword(psswrd string) error {
	psswrd = strings.TrimSpace(psswrd)
	if psswrd == "" {
		return HTTPError{Code: http.StatusBadRequest, Message: "password is required"}
	}
	if len([]rune(psswrd)) < MinPsswrdLen {
		return HTTPError{Code: http.StatusBadRequest, Message: "password must be 8+ characters"}
	}
	return nil
}

// RespondError writes error to response.
func RespondError(w http.ResponseWriter, err error) {
	if e, ok := err.(HTTPError); ok {
		http.Error(w, e.Message, e.Code)
		return
	}
	http.Error(w, "server error", http.StatusInternalServerError)
}
