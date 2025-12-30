package middleware

import (
	"log"
	"net/http"
	"src/internal/auth"
	"src/internal/models"
	"src/internal/sessions"
	"src/internal/utils"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|

// RequireRole is a generic middleware that restricts access to users with specific roles.
func RequireRole(authRepo *auth.DBRepo, sm *sessions.SessionManager, ts *web.TemplateStore, allowedRoles ...string) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			userID := utils.GetUserID(r.Context(), r, sm)
			if userID == 0 {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}

			user, err := authRepo.GetByID(r.Context(), userID)
			if err != nil {
				web.InternalServerError(w, r, ts, err, userID, models.RoleUser)
				return
			}

			isAllowed := false
			for _, role := range allowedRoles {
				if user.Role == role {
					isAllowed = true
					break
				}
			}

			if !isAllowed {
				log.Printf("[security] user %d (role %s) attempted to access restricted resource", userID, user.Role)
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}

			next(w, r)
		}
	}
}

//--------------------------------------------------------------------------------------|

// RequireModerator restricts access to moderators and administrators.
func RequireModerator(authRepo *auth.DBRepo, sm *sessions.SessionManager, ts *web.TemplateStore) func(http.HandlerFunc) http.HandlerFunc {
	return RequireRole(authRepo, sm, ts, models.RoleModerator, models.RoleAdmin)
}

//--------------------------------------------------------------------------------------|

// RequireAdmin restricts access to administrators only.
func RequireAdmin(authRepo *auth.DBRepo, sm *sessions.SessionManager, ts *web.TemplateStore) func(http.HandlerFunc) http.HandlerFunc {
	return RequireRole(authRepo, sm, ts, models.RoleAdmin)
}
