package errors

import (
	"net/http"
	"regexp"
)

// ValidateEmail checks if the email format is valid.
func ValidateEmail(email string) error {
	re := regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`)
	if !re.MatchString(email) {
		return HTTPError{Code: http.StatusBadRequest, Message: "invalid email format"}
	}
	return nil
}

// ValidateUsername checks if the username is valid.
func ValidateUsername(username string) error {
	if len(username) < 3 || len(username) > 20 {
		return HTTPError{Code: http.StatusBadRequest, Message: "username must be 3-20 characters"}
	}
	return nil
}

// ValidatePassword checks if the password is valid.
func ValidatePassword(password string) error {
	if len(password) < 6 {
		return HTTPError{Code: http.StatusBadRequest, Message: "password must be at least 6 characters"}
	}
	return nil
}

// HTTPError represents an HTTP error.
type HTTPError struct {
	Code    int
	Message string
}

func (e HTTPError) Error() string {
	return e.Message
}
