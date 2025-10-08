package errors

import (
	"net/http"
	"regexp"
)

//--------------------------------------------------------------------------------------|

// HTTPError represents an error with an associated HTTP status code.
type HTTPError struct {
	Code    int
	Message string
}

//--------------------------------------------------------------------------------------|

// ValidateEmail checks if the provided email is in a valid format.
func ValidateEmail(email string) error {
	// Simple regex for email validation
	re := regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`)
	if !re.MatchString(email) {
		return HTTPError{Code: http.StatusBadRequest, Message: "invalid email format"}
	}
	return nil
}

//--------------------------------------------------------------------------------------|

// ValidateUsername checks if the username meets length reqwebrements.
func ValidateUsername(username string) error {
	if len(username) < 3 || len(username) > 10 {
		return HTTPError{Code: http.StatusBadRequest, Message: "username must be 3-10 characters"}
	}
	return nil
}

//--------------------------------------------------------------------------------------|

// ValidatePassword checks if the password meets length reqwebrements.
func ValidatePassword(password string) error {
	if len(password) < 8 {
		return HTTPError{Code: http.StatusBadRequest, Message: "password must be at least 8 characters"}
	}
	return nil
}

//--------------------------------------------------------------------------------------|

// Error implements the error interface for HTTPError.
func (e HTTPError) Error() string {
	return e.Message
}
