package middleware

import (
	"forum/internal/models"
	"net/http"
)

//--------------------------------------------------------------------------------------|

func RequireLogin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		identity := models.GetIdentity(r.Context())
		if identity.ID == 0 {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	}
}
