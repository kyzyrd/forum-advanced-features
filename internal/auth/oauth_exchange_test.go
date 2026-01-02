package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

//--------------------------------------------------------------------------------------|
// Google OAuth Exchange Tests
//--------------------------------------------------------------------------------------|

func TestExchangeGoogleCode_Success(t *testing.T) {
	// Mock token server
	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"access_token": "mock_google_token",
		})
	}))
	defer tokenServer.Close()

	// Mock user info server
	userServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(OAuthUser{
			Sub:   "111692874957311578444",
			Email: "test@google.com",
			Name:  "Google User",
		})
	}))
	defer userServer.Close()

	// Temporarily replace URLs for testing
	oldTokenURL := googleTokenURL
	oldUserURL := googleUserURL
	googleTokenURL = tokenServer.URL
	googleUserURL = userServer.URL
	defer func() {
		googleTokenURL = oldTokenURL
		googleUserURL = oldUserURL
	}()

	user, err := exchangeGoogleCode("test_code", "client_id", "client_secret", "redirect_uri")

	if err != nil {
		t.Fatalf("exchangeGoogleCode error = %v, want nil", err)
	}

	if user.Sub != "111692874957311578444" {
		t.Errorf("user.Sub = %v, want %v", user.Sub, "111692874957311578444")
	}

	if user.Email != "test@google.com" {
		t.Errorf("user.Email = %v, want %v", user.Email, "test@google.com")
	}
}

func TestExchangeGoogleCode_TokenError(t *testing.T) {
	// Mock server that returns error
	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte("invalid request"))
	}))
	defer tokenServer.Close()

	oldTokenURL := googleTokenURL
	googleTokenURL = tokenServer.URL
	defer func() { googleTokenURL = oldTokenURL }()

	_, err := exchangeGoogleCode("bad_code", "client_id", "client_secret", "redirect_uri")

	if err == nil {
		t.Fatal("exchangeGoogleCode error = nil, want error")
	}
}

func TestExchangeGoogleCode_InvalidJSON(t *testing.T) {
	// Mock server that returns invalid JSON
	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("not valid json {{{"))
	}))
	defer tokenServer.Close()

	oldTokenURL := googleTokenURL
	googleTokenURL = tokenServer.URL
	defer func() { googleTokenURL = oldTokenURL }()

	_, err := exchangeGoogleCode("test_code", "client_id", "client_secret", "redirect_uri")

	if err == nil {
		t.Fatal("exchangeGoogleCode error = nil, want JSON decode error")
	}
}

//--------------------------------------------------------------------------------------|
// GitHub OAuth Exchange Tests
//--------------------------------------------------------------------------------------|

func TestExchangeGithubCode_Success(t *testing.T) {
	// Mock token server
	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"access_token": "mock_github_token",
		})
	}))
	defer tokenServer.Close()

	// Mock user info server
	userServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify Authorization header
		auth := r.Header.Get("Authorization")
		if !strings.Contains(auth, "mock_github_token") {
			t.Errorf("Authorization header = %v, want to contain mock_github_token", auth)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(OAuthUser{
			ID:    "789",
			Email: "test@github.com",
			Name:  "GitHub User",
		})
	}))
	defer userServer.Close()

	// Replace URLs for testing
	oldTokenURL := githubTokenURL
	oldUserURL := githubUserURL
	githubTokenURL = tokenServer.URL
	githubUserURL = userServer.URL
	defer func() {
		githubTokenURL = oldTokenURL
		githubUserURL = oldUserURL
	}()

	user, err := exchangeGithubCode("test_code", "gh_client_id", "gh_client_secret")

	if err != nil {
		t.Fatalf("exchangeGithubCode error = %v, want nil", err)
	}

	if user.ID != "789" {
		t.Errorf("user.ID = %v, want %v", user.ID, "789")
	}

	if user.Email != "test@github.com" {
		t.Errorf("user.Email = %v, want %v", user.Email, "test@github.com")
	}
}

func TestExchangeGithubCode_TokenError(t *testing.T) {
	// Mock server that returns error
	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte("unauthorized"))
	}))
	defer tokenServer.Close()

	oldTokenURL := githubTokenURL
	githubTokenURL = tokenServer.URL
	defer func() { githubTokenURL = oldTokenURL }()

	_, err := exchangeGithubCode("bad_code", "client_id", "client_secret")

	if err == nil {
		t.Fatal("exchangeGithubCode error = nil, want error")
	}
}

func TestExchangeGithubCode_InvalidJSON(t *testing.T) {
	// Mock server that returns invalid JSON
	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("{invalid json}"))
	}))
	defer tokenServer.Close()

	oldTokenURL := githubTokenURL
	githubTokenURL = tokenServer.URL
	defer func() { githubTokenURL = oldTokenURL }()

	_, err := exchangeGithubCode("test_code", "client_id", "client_secret")

	if err == nil {
		t.Fatal("exchangeGithubCode error = nil, want JSON decode error")
	}
}

func TestExchangeGithubCode_EmailFetch(t *testing.T) {
	// Mock token server
	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"access_token": "mock_token",
		})
	}))
	defer tokenServer.Close()

	// Mock user server (no email)
	userServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(OAuthUser{
			ID:    "999",
			Email: "", // No email
			Name:  "No Email User",
		})
	}))
	defer userServer.Close()

	// Mock email server
	emailServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]map[string]interface{}{
			{
				"email":   "fetched@github.com",
				"primary": true,
			},
		})
	}))
	defer emailServer.Close()

	oldTokenURL := githubTokenURL
	oldUserURL := githubUserURL
	oldEmailURL := githubEmailURL
	githubTokenURL = tokenServer.URL
	githubUserURL = userServer.URL
	githubEmailURL = emailServer.URL
	defer func() {
		githubTokenURL = oldTokenURL
		githubUserURL = oldUserURL
		githubEmailURL = oldEmailURL
	}()

	user, err := exchangeGithubCode("test_code", "client_id", "client_secret")

	if err != nil {
		t.Fatalf("exchangeGithubCode error = %v, want nil", err)
	}

	if user.Email != "fetched@github.com" {
		t.Errorf("user.Email = %v, want %v", user.Email, "fetched@github.com")
	}
}
