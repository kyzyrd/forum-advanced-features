package middleware

import (
	"context"
	"forum/internal/models"
	"net/http"
	"net/http/httptest"
	"testing"
)

//--------------------------------------------------------------------------------------|

func TestRequireLogin(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	t.Run("Not logged in", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		w := httptest.NewRecorder()

		RequireLogin(handler).ServeHTTP(w, r)

		if w.Code != http.StatusSeeOther {
			t.Errorf("RequireLogin() status = %d, want %d", w.Code, http.StatusSeeOther)
		}
		if loc := w.Header().Get("Location"); loc != "/login" {
			t.Errorf("RequireLogin() Location = %s, want /login", loc)
		}
	})

	t.Run("Logged in", func(t *testing.T) {
		identity := &models.UserIdentity{ID: 1, Role: models.RoleUser}
		ctx := context.WithValue(context.Background(), models.UserKey, identity)
		r := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx)
		w := httptest.NewRecorder()

		RequireLogin(handler).ServeHTTP(w, r)

		if w.Code != http.StatusOK {
			t.Errorf("RequireLogin() status = %d, want %d", w.Code, http.StatusOK)
		}
	})
}
