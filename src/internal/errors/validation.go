package errors

import (
	"net/http"
	"regexp"
)

// --------------------------------------------------------------------------------------|
// HTTPError represents an error with an associated HTTP status code.
// --------------------------------------------------------------------------------------|
type HTTPError struct {
	Code    int
	Message string
}

func (e HTTPError) Error() string {
	return e.Message
}

// --------------------------------------------------------------------------------------|
// Validation constants
// --------------------------------------------------------------------------------------|
const (
	MinUsernameLen = 3
	MaxUsernameLen = 16
	MinPasswordLen = 8
)

var emailRegex = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)

// --------------------------------------------------------------------------------------|
// ValidateEmail checks if the provided email is in a valid format.
// --------------------------------------------------------------------------------------|
func ValidateEmail(email string) error {
	if email == "" {
		return HTTPError{Code: http.StatusBadRequest, Message: "email is required"}
	}
	if !emailRegex.MatchString(email) {
		return HTTPError{Code: http.StatusBadRequest, Message: "invalid email format"}
	}
	return nil
}

// --------------------------------------------------------------------------------------|
// ValidateUsername checks if the username meets length requirements.
// --------------------------------------------------------------------------------------|
func ValidateUsername(username string) error {
	if username == "" {
		return HTTPError{Code: http.StatusBadRequest, Message: "username is required"}
	}
	if len(username) < MinUsernameLen || len(username) > MaxUsernameLen {
		return HTTPError{
			Code:    http.StatusBadRequest,
			Message: "username must be between 3 and 16 characters",
		}
	}
	return nil
}

// --------------------------------------------------------------------------------------|
// ValidatePassword checks if the password meets length requirements.
// --------------------------------------------------------------------------------------|
func ValidatePassword(password string) error {
	if password == "" {
		return HTTPError{Code: http.StatusBadRequest, Message: "password is required"}
	}
	if len(password) < MinPasswordLen {
		return HTTPError{
			Code:    http.StatusBadRequest,
			Message: "password must be at least 8 characters long",
		}
	}
	return nil
}

// --------------------------------------------------------------------------------------|
// HandleHTTPError writes an HTTPError (or generic error) to the response writer.
// --------------------------------------------------------------------------------------|
func HandleHTTPError(w http.ResponseWriter, code int, msg string) {
	http.Error(w, msg, code)
}

func RespondError(w http.ResponseWriter, err error) {
	if e, ok := err.(HTTPError); ok {
		http.Error(w, e.Message, e.Code)
		return
	}
	http.Error(w, "internal server error", http.StatusInternalServerError)
}
