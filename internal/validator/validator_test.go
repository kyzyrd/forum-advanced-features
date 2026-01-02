package validator

import (
	"errors"
	"testing"
)

//--------------------------------------------------------------------------------------|

func TestValidateEmail(t *testing.T) {
	tests := []struct {
		name    string
		email   string
		wantErr error
	}{
		{"Valid email", "test@example.com", nil},
		{"Empty email", "", ErrInvalidEmail},
		{"No @ symbol", "invalidemail", ErrInvalidEmail},
		{"No domain", "test@", ErrInvalidEmail},
		{"Multiple @ symbols", "test@extra@example.com", ErrInvalidEmail},
		{"Too long", string(make([]rune, 255)), ErrInvalidEmail},
		{"Invalid characters", "test!@example.com", ErrInvalidEmail},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateEmail(tt.email)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("ValidateEmail() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

//--------------------------------------------------------------------------------------|

func TestValidateUsername(t *testing.T) {
	tests := []struct {
		name     string
		username string
		wantErr  error
	}{
		{"Valid username", "johndoe", nil},
		{"Valid with hyphen", "john-doe", nil},
		{"Valid with underscore", "john_doe", nil},
		{"Too short", "jo", ErrUsernameLength},
		{"Too long", "thisusernameistoolong", ErrUsernameLength},
		{"Invalid characters", "john doe", ErrUsernameFormat},
		{"Special characters", "john@doe", ErrUsernameFormat},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateUsername(tt.username)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("ValidateUsername() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

//--------------------------------------------------------------------------------------|

func TestValidatePassword(t *testing.T) {
	tests := []struct {
		name     string
		password string
		wantErr  error
	}{
		{"Valid password", "Password123!", nil},
		{"Too short", "Pass1!", ErrPasswordLength},
		{"No lowercase", "PASSWORD123!", ErrPasswordComplexity},
		{"No uppercase", "password123!", ErrPasswordComplexity},
		{"No digit", "Password!", ErrPasswordComplexity},
		{"No symbol", "Password123", ErrPasswordComplexity},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidatePassword(tt.password)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("ValidatePassword() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

//--------------------------------------------------------------------------------------|

func TestValidateOther(t *testing.T) {
	t.Run("ValidateCategoryName", func(t *testing.T) {
		if err := ValidateCategoryName("Valid Category"); err != nil {
			t.Errorf("ValidateCategoryName() error = %v, want nil", err)
		}
		if err := ValidateCategoryName(""); err == nil {
			t.Errorf("ValidateCategoryName() error = nil, want error")
		}
	})

	t.Run("ValidatePostTitle", func(t *testing.T) {
		if err := ValidatePostTitle("Valid Title"); err != nil {
			t.Errorf("ValidatePostTitle() error = %v, want nil", err)
		}
		if err := ValidatePostTitle(""); err == nil {
			t.Errorf("ValidatePostTitle() error = nil, want error")
		}
	})

	t.Run("ValidatePostBody", func(t *testing.T) {
		if err := ValidatePostBody("Valid Body"); err != nil {
			t.Errorf("ValidatePostBody() error = %v, want nil", err)
		}
		if err := ValidatePostBody(""); err == nil {
			t.Errorf("ValidatePostBody() error = nil, want error")
		}
	})

	t.Run("ValidateCommentBody", func(t *testing.T) {
		if err := ValidateCommentBody("Valid Comment"); err != nil {
			t.Errorf("ValidateCommentBody() error = %v, want nil", err)
		}
		if err := ValidateCommentBody(""); err == nil {
			t.Errorf("ValidateCommentBody() error = nil, want error")
		}
	})
}
