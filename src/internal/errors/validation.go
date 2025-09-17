package errors

import (
	"net/http"
	"regexp"
)

//--------------------------------------------------------------------------------------|

type HTTPError struct {
	Code    int
	Message string
}

//--------------------------------------------------------------------------------------|

func ValidateEmail(email string) error {
	re := regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`)
	if !re.MatchString(email) {
		return HTTPError{Code: http.StatusBadRequest, Message: "invalid email format"}
	}
	return nil
}

//--------------------------------------------------------------------------------------|

func ValidateUsername(username string) error {
	if len(username) < 3 || len(username) > 10 {
		return HTTPError{Code: http.StatusBadRequest, Message: "username must be 3-10 characters"}
	}
	return nil
}

//--------------------------------------------------------------------------------------|

func ValidatePassword(password string) error {
	if len(password) < 8 {
		return HTTPError{Code: http.StatusBadRequest, Message: "password must be at least 8 characters"}
	}
	return nil
}

//--------------------------------------------------------------------------------------|

func (e HTTPError) Error() string {
	return e.Message
}
