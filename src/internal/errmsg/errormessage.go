package errmsg

import (
	"errors"
	"regexp"
)

//--------------------------------------------------------------------------------------|

var (
	ErrInvalidEmail        = errors.New("invalid email format")
	ErrInvalidUsername     = errors.New("username must be 3-16 alphanumeric characters")
	ErrInvalidPassword     = errors.New("password must be at least 8 characters")
	ErrInvalidCredentials  = errors.New("invalid email or password")
	ErrSessionNotFound     = errors.New("session not found")
	ErrPostNotFound        = errors.New("post not found")
	ErrCommentNotFound     = errors.New("comment not found")
	ErrInvalidCategoryName = errors.New("category name must be 1-50 characters")
	ErrInvalidPostTitle    = errors.New("post title must be 1-200 characters")
	ErrInvalidPostBody     = errors.New("post body must be 1-3000 characters")
	ErrInvalidCommentBody  = errors.New("comment body must be 1-1250 characters")
)

//--------------------------------------------------------------------------------------|

func ValidateEmail(email string) error {
	if len(email) > 254 {
		return ErrInvalidEmail
	}
	if !regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9\-]+\.[a-zA-Z]{2,}$`).MatchString(email) {
		return ErrInvalidEmail
	}
	return nil
}

//--------------------------------------------------------------------------------------|

func ValidateUsername(username string) error {
	if len(username) < 3 || len(username) > 16 ||
		!regexp.MustCompile(`^[a-zA-Z0-9]+$`).MatchString(username) {
		return ErrInvalidUsername
	}
	return nil
}

//--------------------------------------------------------------------------------------|

func ValidatePassword(password string) error {
	if len(password) < 8 {
		return ErrInvalidPassword
	}
	return nil
}

//--------------------------------------------------------------------------------------|

func ValidateCategoryName(name string) error {
	if len(name) < 1 || len(name) > 50 {
		return ErrInvalidCategoryName
	}
	return nil
}

//--------------------------------------------------------------------------------------|

func ValidatePostTitle(title string) error {
	if len(title) < 1 || len(title) > 200 {
		return ErrInvalidPostTitle
	}
	return nil
}

//--------------------------------------------------------------------------------------|

func ValidatePostBody(body string) error {
	if len(body) < 1 || len(body) > 3000 {
		return ErrInvalidPostBody
	}
	return nil
}

//--------------------------------------------------------------------------------------|

func ValidateCommentBody(body string) error {
	if len(body) < 1 || len(body) > 1250 {
		return ErrInvalidCommentBody
	}
	return nil
}
