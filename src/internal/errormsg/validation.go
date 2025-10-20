package errormsg

import (
	"regexp"
	"strings"
)

//--------------------------------------------------------------------------------------|
// Constants
//--------------------------------------------------------------------------------------|

const (
	minUsernameLen = 3
	maxUsernameLen = 16
	maxEmailLen    = 254
	minPasswordLen = 8
	maxPasswordLen = 16
)

//--------------------------------------------------------------------------------------|
// HTTPError struct
//--------------------------------------------------------------------------------------|

type HTTPError struct {
	Code    int
	Message string
}

func (e HTTPError) Error() string {
	return e.Message
}

//--------------------------------------------------------------------------------------|
// Regex for validating email and username
//--------------------------------------------------------------------------------------|

var (
	emailRegex    = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
	usernameRegex = regexp.MustCompile(`^[a-zA-Z0-9]+$`)
)

//--------------------------------------------------------------------------------------|
// ValidateEmail checks if the email is valid
//--------------------------------------------------------------------------------------|

func ValidateEmail(email string) error {
	email = strings.TrimSpace(email)
	if email == "" ||
		len([]rune(email)) > maxEmailLen ||
		!emailRegex.MatchString(email) {
		return ErrInvalidEmail
	}
	parts := strings.Split(email, "@")
	if len(parts) != 2 || len(parts[1]) < 3 ||
		strings.Contains(parts[1], "..") {
		return ErrInvalidEmail
	}
	return nil
}

//--------------------------------------------------------------------------------------|
// ValidateUsername checks if the username is valid
//--------------------------------------------------------------------------------------|

func ValidateUsername(username string) error {
	username = strings.TrimSpace(username)
	if username == "" ||
		len([]rune(username)) < minUsernameLen ||
		len([]rune(username)) > maxUsernameLen ||
		!usernameRegex.MatchString(username) {
		return ErrInvalidUsername
	}
	return nil
}

//--------------------------------------------------------------------------------------|
// ValidatePassword checks if the password is valid
//--------------------------------------------------------------------------------------|

func ValidatePassword(password string) error {
	password = strings.TrimSpace(password)
	if password == "" ||
		len([]rune(password)) < minPasswordLen ||
		len([]rune(password)) > maxPasswordLen {
		return ErrInvalidPassword
	}
	if !regexp.MustCompile(`[A-Z]`).MatchString(password) ||
		!regexp.MustCompile(`[a-z]`).MatchString(password) ||
		!regexp.MustCompile(`[0-9]`).MatchString(password) ||
		!regexp.MustCompile(`[!@#$%^&*]`).MatchString(password) {
		return ErrInvalidPassword
	}
	return nil
}

//--------------------------------------------------------------------------------------|
// ValidatePostTitle checks if the post title is valid
//--------------------------------------------------------------------------------------|

func ValidatePostTitle(title string) error {
	title = strings.TrimSpace(title)
	if len([]rune(title)) == 0 ||
		len([]rune(title)) > 200 {
		return ErrInvalidPostTitle
	}
	return nil
}

//--------------------------------------------------------------------------------------|
// ValidatePostBody checks if the post body is valid
//--------------------------------------------------------------------------------------|

func ValidatePostBody(body string) error {
	body = strings.TrimSpace(body)
	if len([]rune(body)) == 0 ||
		len([]rune(body)) > 3000 {
		return ErrInvalidPostBody
	}
	return nil
}

//--------------------------------------------------------------------------------------|
// ValidateCategoryName checks if the category name is valid
//--------------------------------------------------------------------------------------|

func ValidateCategoryName(name string) error {
	name = strings.TrimSpace(name)
	if len([]rune(name)) == 0 ||
		len([]rune(name)) > 50 {
		return ErrInvalidCategoryName
	}
	return nil
}

//--------------------------------------------------------------------------------------|
// ValidateComment checks if the comment is valid
//--------------------------------------------------------------------------------------|

func ValidateComment(comment string) error {
	comment = strings.TrimSpace(comment)
	if len([]rune(comment)) == 0 ||
		len([]rune(comment)) > 1250 {
		return ErrInvalidComment
	}
	return nil
}
