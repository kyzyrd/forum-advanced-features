package middleware

import (
	"net/http"
)

//--------------------------------------------------------------------------------------|

// RequireMethod is a middleware that restricts access to a specific HTTP method.
func RequireMethod(method string) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Method != method {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			next(w, r)
		}
	}
}

//--------------------------------------------------------------------------------------|

// RequirePOST is a convenience wrapper for POST-only endpoints.
func RequirePOST(next http.HandlerFunc) http.HandlerFunc {
	return RequireMethod(http.MethodPost)(next)
}

//--------------------------------------------------------------------------------------|

// RequireGET is a convenience wrapper for GET-only endpoints.
func RequireGET(next http.HandlerFunc) http.HandlerFunc {
	return RequireMethod(http.MethodGet)(next)
}
