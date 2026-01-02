package auth

import (
	"context"
	"encoding/json"
	"forum/internal/models"
	"forum/internal/web"
	"net/http"
	"net/http/httptest"
	"testing"
)

//--------------------------------------------------------------------------------------|

func TestHandler_OAuthLoginRedirects(t *testing.T) {
	mockRepo := &MockRepository{}
	h, _, cleanup := setupTestHandler(t, mockRepo)
	defer cleanup()

	h.OAuthCfg = OAuthConfig{
		GoogleClientID:    "g-id",
		GoogleRedirectURI: "http://localhost/callback",
		GithubClientID:    "gh-id",
	}

	t.Run("Google Login Redirect", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/auth/google", nil)
		w := httptest.NewRecorder()
		err := h.GoogleLogin(w, req)
		if err != nil {
			t.Fatalf("GoogleLogin error: %v", err)
		}
		if w.Code != http.StatusTemporaryRedirect {
			t.Errorf("GoogleLogin status = %v, want %v", w.Code, http.StatusTemporaryRedirect)
		}
	})

	t.Run("Github Login Redirect", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/auth/github", nil)
		w := httptest.NewRecorder()
		err := h.GithubLogin(w, req)
		if err != nil {
			t.Fatalf("GithubLogin error: %v", err)
		}
		if w.Code != http.StatusTemporaryRedirect {
			t.Errorf("GithubLogin status = %v, want %v", w.Code, http.StatusTemporaryRedirect)
		}
	})
}

//--------------------------------------------------------------------------------------|

func TestHandler_handleOAuthLogin(t *testing.T) {
	t.Run("Existing User by OAuth ID", func(t *testing.T) {
		mockRepo := &MockRepository{
			GetByOAuthIDFunc: func(ctx context.Context, provider, oauthID string) (*models.User, error) {
				return &models.User{ID: 1, Role: models.RoleUser}, nil
			},
		}

		h, _, cleanup := setupTestHandler(t, mockRepo)
		defer cleanup()

		req := httptest.NewRequest("GET", "/", nil)
		w := httptest.NewRecorder()

		oUser := OAuthUser{Sub: "111692874957311578444", Email: "test@example.com"}
		err := h.handleOAuthLogin(w, req, "google", oUser)
		if err != nil {
			t.Fatalf("handleOAuthLogin error: %v", err)
		}

		if w.Code != http.StatusSeeOther {
			t.Errorf("handleOAuthLogin status = %v, want %v", w.Code, http.StatusSeeOther)
		}
	})

	t.Run("New User creation", func(t *testing.T) {
		mockRepo := &MockRepository{
			GetByOAuthIDFunc: func(ctx context.Context, provider, oauthID string) (*models.User, error) {
				return nil, nil
			},
			GetByEmailFunc: func(ctx context.Context, email string) (*models.User, error) {
				return nil, nil
			},
			CreateOAuthUserFunc: func(ctx context.Context, username, email, provider, oauthID string) (*models.User, error) {
				return &models.User{ID: 2, Role: models.RoleUser}, nil
			},
		}

		h, _, cleanup := setupTestHandler(t, mockRepo)
		defer cleanup()

		req := httptest.NewRequest("GET", "/", nil)
		w := httptest.NewRecorder()

		oUser := OAuthUser{ID: json.Number("123"), Email: "new@example.com", Name: "New User"}
		err := h.handleOAuthLogin(w, req, "github", oUser)
		if err != nil {
			t.Fatalf("handleOAuthLogin error: %v", err)
		}

		if w.Code != http.StatusSeeOther {
			t.Errorf("handleOAuthLogin status = %v, want %v", w.Code, http.StatusSeeOther)
		}
	})
}

//--------------------------------------------------------------------------------------|

func TestHandler_OAuthCallbacks_NoCode(t *testing.T) {
	h, _, cleanup := setupTestHandler(t, nil)
	defer cleanup()

	t.Run("Google Callback No Code", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/auth/google/callback", nil)
		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(h.Templates, h.GoogleCallback)
		wrapped(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("GoogleCallback status = %v, want %v", w.Code, http.StatusBadRequest)
		}
	})

	t.Run("Github Callback No Code", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/auth/github/callback", nil)
		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(h.Templates, h.GithubCallback)
		wrapped(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("GithubCallback status = %v, want %v", w.Code, http.StatusBadRequest)
		}
	})
}
