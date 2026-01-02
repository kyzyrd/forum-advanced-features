package auth

import (
	"context"
	"database/sql"
	"forum/internal/validator"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"forum/internal/models"
	"forum/internal/sessions"
	"forum/internal/testutil"
	"forum/internal/web"

	_ "github.com/mattn/go-sqlite3"
)

//--------------------------------------------------------------------------------------|

// MockRepository implements Repository interface
type MockRepository struct {
	RegisterFunc        func(ctx context.Context, email, username, password string) (*models.User, error)
	LoginFunc           func(ctx context.Context, email, password string) (*models.User, error)
	GetByOAuthIDFunc    func(ctx context.Context, provider, oauthID string) (*models.User, error)
	GetByEmailFunc      func(ctx context.Context, email string) (*models.User, error)
	GetByIDFunc         func(ctx context.Context, id int) (*models.User, error)
	LinkOAuthFunc       func(ctx context.Context, userID int, provider, oauthID string) error
	CreateOAuthUserFunc func(ctx context.Context, username, email, provider, oauthID string) (*models.User, error)
}

//--------------------------------------------------------------------------------------|

func (m *MockRepository) Register(ctx context.Context, email, username, password string) (*models.User, error) {
	return m.RegisterFunc(ctx, email, username, password)
}

func (m *MockRepository) Login(ctx context.Context, email, password string) (*models.User, error) {
	return m.LoginFunc(ctx, email, password)
}

func (m *MockRepository) GetByOAuthID(ctx context.Context, provider, oauthID string) (*models.User, error) {
	return m.GetByOAuthIDFunc(ctx, provider, oauthID)
}

func (m *MockRepository) GetByEmail(ctx context.Context, email string) (*models.User, error) {
	return m.GetByEmailFunc(ctx, email)
}

func (m *MockRepository) GetByID(ctx context.Context, id int) (*models.User, error) {
	return m.GetByIDFunc(ctx, id)
}

func (m *MockRepository) LinkOAuth(ctx context.Context, userID int, provider, oauthID string) error {
	return m.LinkOAuthFunc(ctx, userID, provider, oauthID)
}

func (m *MockRepository) CreateOAuthUser(ctx context.Context, username, email, provider, oauthID string) (*models.User, error) {
	return m.CreateOAuthUserFunc(ctx, username, email, provider, oauthID)
}

//--------------------------------------------------------------------------------------|

func setupTestHandler(t *testing.T, repo Repository) (*Handler, *sessions.SessionManager, func()) {
	db, err := sql.Open("sqlite3", ":memory:?_foreign_keys=on")
	if err != nil {
		t.Fatalf("Failed to open db: %v", err)
	}
	db.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, email TEXT, username TEXT, password_hash TEXT, role TEXT)`)
	db.Exec(`CREATE TABLE sessions (id TEXT PRIMARY KEY, user_id INTEGER, created_at DATETIME, expires_at DATETIME)`)
	sm := sessions.NewSessionManager(db, time.Hour)

	tempDir, ts := testutil.SetupTemplates(t)

	h := &Handler{
		Repo:      repo,
		Templates: ts,
		Sessions:  sm,
	}

	cleanup := func() {
		db.Close()
		os.RemoveAll(tempDir)
	}

	return h, sm, cleanup
}

//--------------------------------------------------------------------------------------|

func TestHandler_Login(t *testing.T) {
	mockRepo := &MockRepository{
		LoginFunc: func(ctx context.Context, email, password string) (*models.User, error) {
			if email == "test@example.com" && password == "Password123!" {
				return &models.User{ID: 1, Role: models.RoleUser}, nil
			}
			return nil, validator.ErrInvalidCredentials
		},
	}

	h, _, cleanup := setupTestHandler(t, mockRepo)
	defer cleanup()

	t.Run("GET Login Page", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/login", nil)
		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(h.Templates, h.Login)
		wrapped(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("GET /login status = %v, want %v", w.Code, http.StatusOK)
		}
	})

	t.Run("POST Login Success", func(t *testing.T) {
		form := url.Values{}
		form.Add("email", "test@example.com")
		form.Add("password", "Password123!")

		req := httptest.NewRequest("POST", "/login", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()

		wrapped := web.NewAppHandler(h.Templates, h.Login)
		wrapped(w, req)

		if w.Code != http.StatusSeeOther {
			t.Errorf("POST /login status = %v, want %v", w.Code, http.StatusSeeOther)
		}

		if loc := w.Header().Get("Location"); loc != "/posts" {
			t.Errorf("POST /login location = %v, want /posts", loc)
		}
	})

	t.Run("POST Login Failure", func(t *testing.T) {
		form := url.Values{}
		form.Add("email", "wrong@example.com")
		form.Add("password", "wrong")

		req := httptest.NewRequest("POST", "/login", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()

		wrapped := web.NewAppHandler(h.Templates, h.Login)
		wrapped(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("POST /login failure status = %v, want %v", w.Code, http.StatusOK)
		}
	})

	t.Run("GET Login", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/login", nil)
		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(h.Templates, h.Login)
		wrapped(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("GET /login status = %v, want %v", w.Code, http.StatusOK)
		}
	})

	t.Run("POST Login Validation Error", func(t *testing.T) {
		form := url.Values{}
		form.Add("email", "invalid-email")
		form.Add("password", "short")

		req := httptest.NewRequest("POST", "/login", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(h.Templates, h.Login)
		wrapped(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("POST /login validation error status = %v, want %v", w.Code, http.StatusOK)
		}
	})
}

//--------------------------------------------------------------------------------------|

func TestHandler_Register(t *testing.T) {
	mockRepo := &MockRepository{
		RegisterFunc: func(ctx context.Context, email, username, password string) (*models.User, error) {
			if email == "taken@example.com" {
				return nil, validator.ErrUserAlreadyExists
			}
			return &models.User{ID: 2, Username: username, Email: email, Role: models.RoleUser}, nil
		},
		LoginFunc: func(ctx context.Context, email, password string) (*models.User, error) {
			return &models.User{ID: 2, Role: models.RoleUser}, nil
		},
	}

	h, _, cleanup := setupTestHandler(t, mockRepo)
	defer cleanup()

	t.Run("POST Register Success", func(t *testing.T) {
		form := url.Values{}
		form.Add("email", "new@example.com")
		form.Add("username", "newuser")
		form.Add("password", "Password123!")

		req := httptest.NewRequest("POST", "/register", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()

		wrapped := web.NewAppHandler(h.Templates, h.Register)
		wrapped(w, req)

		if w.Code != http.StatusSeeOther {
			t.Errorf("POST /register status = %v, want %v", w.Code, http.StatusSeeOther)
		}
	})

	t.Run("POST Register Duplicate", func(t *testing.T) {
		form := url.Values{}
		form.Add("email", "taken@example.com")
		form.Add("username", "takenuser")
		form.Add("password", "Password123!")

		req := httptest.NewRequest("POST", "/register", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()

		wrapped := web.NewAppHandler(h.Templates, h.Register)
		wrapped(w, req)

		// Should stay on page (200 OK) and show error
		if w.Code != http.StatusOK {
			t.Errorf("POST /register duplicate status = %v, want %v", w.Code, http.StatusOK)
		}
	})

	t.Run("POST Register Validation Error", func(t *testing.T) {
		form := url.Values{}
		form.Add("email", "invalid-email")
		form.Add("username", "u") // too short
		form.Add("password", "p") // too short

		req := httptest.NewRequest("POST", "/register", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()

		wrapped := web.NewAppHandler(h.Templates, h.Register)
		wrapped(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("POST /register validation error status = %v, want %v", w.Code, http.StatusOK)
		}
	})

	t.Run("GET Register", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/register", nil)
		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(h.Templates, h.Register)
		wrapped(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("GET /register status = %v, want %v", w.Code, http.StatusOK)
		}
	})
}

//--------------------------------------------------------------------------------------|

func TestHandler_Logout(t *testing.T) {
	h, sm, cleanup := setupTestHandler(t, nil)
	defer cleanup()

	t.Run("Logout Success", func(t *testing.T) {
		session, _ := sm.CreateSession(context.Background(), 1)

		req := httptest.NewRequest("POST", "/logout", nil)
		req.AddCookie(&http.Cookie{Name: "session_id", Value: session.ID})
		w := httptest.NewRecorder()

		wrapped := web.NewAppHandler(h.Templates, h.Logout)
		wrapped(w, req)

		if w.Code != http.StatusSeeOther {
			t.Errorf("POST /logout status = %v, want %v", w.Code, http.StatusSeeOther)
		}

		// Check if cookie is cleared
		cookies := w.Result().Cookies()
		found := false
		for _, c := range cookies {
			if c.Name == "session_id" && c.MaxAge == -1 {
				found = true
				break
			}
		}
		if !found {
			t.Error("Session cookie not cleared after logout")
		}
	})
}
