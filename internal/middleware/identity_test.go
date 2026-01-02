package middleware

import (
	"context"
	"forum/internal/models"
	"forum/internal/sessions"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"database/sql"

	_ "github.com/mattn/go-sqlite3"
)

//--------------------------------------------------------------------------------------|

type mockUserLoader struct{}

//--------------------------------------------------------------------------------------|

func (m *mockUserLoader) GetByID(ctx context.Context, id int) (*models.User, error) {
	if id == 1 {
		return &models.User{ID: 1, Role: models.RoleAdmin}, nil
	}
	return nil, nil
}

//--------------------------------------------------------------------------------------|

func TestGetIdentity(t *testing.T) {
	t.Run("Identity present in context", func(t *testing.T) {
		expected := &models.UserIdentity{ID: 1, Role: models.RoleAdmin}
		ctx := context.WithValue(context.Background(), models.UserKey, expected)

		got := models.GetIdentity(ctx)
		if got.ID != expected.ID || got.Role != expected.Role {
			t.Errorf("GetIdentity() = %v, want %v", got, expected)
		}
	})

	t.Run("Identity missing from context", func(t *testing.T) {
		got := models.GetIdentity(context.Background())
		if got.ID != 0 || got.Role != models.RoleUser {
			t.Errorf("GetIdentity() = %v, want ID 0, Role user", got)
		}
	})
}

//--------------------------------------------------------------------------------------|

func TestIdentityMiddleware(t *testing.T) {
	db, _ := sql.Open("sqlite3", ":memory:")
	defer db.Close()
	db.Exec(`CREATE TABLE sessions (id TEXT PRIMARY KEY, user_id INTEGER, created_at DATETIME, expires_at DATETIME)`)
	sm := sessions.NewSessionManager(db, time.Hour)

	loader := &mockUserLoader{}
	mw := Identity(sm, loader)

	t.Run("Authenticated User", func(t *testing.T) {
		session, _ := sm.CreateSession(context.Background(), 1)
		req := httptest.NewRequest("GET", "/", nil)
		req.AddCookie(&http.Cookie{Name: "session_id", Value: session.ID})
		w := httptest.NewRecorder()

		var capturedIdentity *models.UserIdentity
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			capturedIdentity = models.GetIdentity(r.Context())
		})

		mw(next).ServeHTTP(w, req)

		if capturedIdentity == nil || capturedIdentity.ID != 1 || capturedIdentity.Role != models.RoleAdmin {
			t.Errorf("Captured identity = %v, want ID 1, Role admin", capturedIdentity)
		}
	})

	t.Run("Guest User", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/", nil)
		w := httptest.NewRecorder()

		var capturedIdentity *models.UserIdentity
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			capturedIdentity = models.GetIdentity(r.Context())
		})

		mw(next).ServeHTTP(w, req)

		if capturedIdentity == nil || capturedIdentity.ID != 0 || capturedIdentity.Role != models.RoleUser {
			t.Errorf("Captured identity = %v, want ID 0, Role user", capturedIdentity)
		}
	})
}
