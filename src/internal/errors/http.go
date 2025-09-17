package errors

import (
	"net/http"

	"src/internal/auth"
)

// HandleHTTPError writes a standardized HTTP error response.
func HandleHTTPError(w http.ResponseWriter, code int, message string) {
	auth.WriteJSON(w, code, map[string]string{"error": message})
}
