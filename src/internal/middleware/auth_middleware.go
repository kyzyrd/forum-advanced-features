package middleware

import (
	"net/http"
)

//--------------------------------------------------------------------------------------|

// RequireLogin ensures the user is authenticated before accessing the handler.
// If the user is not logged in, they are redirected to the login page.
func RequireLogin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		identity := GetIdentity(r.Context())
		if identity.ID == 0 {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next(w, r)
	}
}
