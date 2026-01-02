package middleware

import (
	"context"
	"forum/internal/models"
	"net/http"
	"net/http/httptest"
	"testing"
)

//--------------------------------------------------------------------------------------|

func TestRequireRole(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	tests := []struct {
		name         string
		allowedRoles []string
		userRole     string
		userID       int
		wantStatus   int
	}{
		{"Admin accessing Admin only", []string{models.RoleAdmin}, models.RoleAdmin, 1, http.StatusOK},
		{"User accessing Admin only", []string{models.RoleAdmin}, models.RoleUser, 1, http.StatusForbidden},
		{"Guest accessing Admin only", []string{models.RoleAdmin}, models.RoleUser, 0, http.StatusSeeOther},
		{"Moderator accessing Moderator/Admin", []string{models.RoleModerator, models.RoleAdmin}, models.RoleModerator, 1, http.StatusOK},
		{"Admin accessing Moderator/Admin", []string{models.RoleModerator, models.RoleAdmin}, models.RoleAdmin, 1, http.StatusOK},
		{"User accessing Moderator/Admin", []string{models.RoleModerator, models.RoleAdmin}, models.RoleUser, 1, http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			identity := &models.UserIdentity{ID: tt.userID, Role: tt.userRole}
			ctx := context.WithValue(context.Background(), models.UserKey, identity)
			r := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx)
			w := httptest.NewRecorder()

			RequireRole(tt.allowedRoles...)(handler).ServeHTTP(w, r)

			if w.Code != tt.wantStatus {
				t.Errorf("RequireRole() status = %d, want %d", w.Code, tt.wantStatus)
			}
		})
	}
}

//--------------------------------------------------------------------------------------|

func TestRequireModerator(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	identity := &models.UserIdentity{ID: 1, Role: models.RoleModerator}
	ctx := context.WithValue(context.Background(), models.UserKey, identity)
	r := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx)
	w := httptest.NewRecorder()

	RequireModerator()(handler).ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Errorf("RequireModerator() status = %d, want %d", w.Code, http.StatusOK)
	}
}

//--------------------------------------------------------------------------------------|

func TestRequireAdmin(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	identity := &models.UserIdentity{ID: 1, Role: models.RoleAdmin}
	ctx := context.WithValue(context.Background(), models.UserKey, identity)
	r := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx)
	w := httptest.NewRecorder()

	RequireAdmin()(handler).ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Errorf("RequireAdmin() status = %d, want %d", w.Code, http.StatusOK)
	}
}
