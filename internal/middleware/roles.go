package middleware

import (
	"log"
	"net/http"
	"forum/internal/models"
)

//--------------------------------------------------------------------------------------|

// RequireRole is a generic middleware that restricts access to users with specific roles.
func RequireRole(allowedRoles ...string) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			identity := GetIdentity(r.Context())

			if identity.ID == 0 {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}

			isAllowed := false
			for _, role := range allowedRoles {
				if identity.Role == role {
					isAllowed = true
					break
				}
			}

			if !isAllowed {
				log.Printf("[security] user %d (role %s) attempted to access restricted resource", identity.ID, identity.Role)
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}

			next(w, r)
		}
	}
}

//--------------------------------------------------------------------------------------|

// RequireModerator restricts access to moderators and administrators.
func RequireModerator() func(http.HandlerFunc) http.HandlerFunc {
	return RequireRole(models.RoleModerator, models.RoleAdmin)
}

//--------------------------------------------------------------------------------------|

// RequireAdmin restricts access to administrators only.
func RequireAdmin() func(http.HandlerFunc) http.HandlerFunc {
	return RequireRole(models.RoleAdmin)
}
