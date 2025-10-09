package errormsg

import (
	"errors"
	"net/http"
	"regexp"
)

// --------------------------------------------------------------------------------------|
// Error handling and validation utilities
// --------------------------------------------------------------------------------------|

// HTTPError represents an error with an HTTP status code.
type HTTPError struct {
	Code    int
	Message string
}

func (e HTTPError) Error() string {
	return e.Message
}

//--------------------------------------------------------------------------------------|
// Custom errors
//--------------------------------------------------------------------------------------|

var (
	ErrDuplicateEmail    = errors.New("email already exists")
	ErrDuplicateUsername = errors.New("username already exists")
	ErrInvalidLogin      = errors.New("invalid email or password")
)

//--------------------------------------------------------------------------------------|
// Validation constants
//--------------------------------------------------------------------------------------|

const (
	MinUsernameLen = 3
	MaxUsernameLen = 10
	MinPasswordLen = 8
)

var emailRegex = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)

//--------------------------------------------------------------------------------------|
// Validation functions
//--------------------------------------------------------------------------------------|

// ValidateEmail checks email format.
func ValidateEmail(email string) error {
	if email == "" {
		return HTTPError{Code: http.StatusBadRequest, Message: "email is required"}
	}
	if !emailRegex.MatchString(email) {
		return HTTPError{Code: http.StatusBadRequest, Message: "invalid email format"}
	}
	return nil
}

// ValidateUsername checks username length.
func ValidateUsername(username string) error {
	if username == "" {
		return HTTPError{Code: http.StatusBadRequest, Message: "username is required"}
	}
	if len([]rune(username)) < MinUsernameLen || len([]rune(username)) > MaxUsernameLen {
		return HTTPError{Code: http.StatusBadRequest, Message: "username must be 3-10 characters"}
	}
	return nil
}

// ValidatePassword checks password length.
func ValidatePassword(password string) error {
	if password == "" {
		return HTTPError{Code: http.StatusBadRequest, Message: "password is required"}
	}
	if len([]rune(password)) < MinPasswordLen {
		return HTTPError{Code: http.StatusBadRequest, Message: "password must be 8+ characters"}
	}
	return nil
}

//--------------------------------------------------------------------------------------|
// HTTP error handling
//--------------------------------------------------------------------------------------|

// RespondError writes error to response.
func RespondError(w http.ResponseWriter, err error) {
	if e, ok := err.(HTTPError); ok {
		http.Error(w, e.Message, e.Code)
		return
	}
	http.Error(w, "server error", http.StatusInternalServerError)
}
