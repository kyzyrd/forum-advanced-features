package errors

import (
	"net/http"

	"src/internal/auth"
)

// CSRFError writes a CSRF error response.
func CSRFError(w http.ResponseWriter) {
	auth.WriteJSON(w, http.StatusForbidden, map[string]string{"error": "invalid CSRF token"})
}
