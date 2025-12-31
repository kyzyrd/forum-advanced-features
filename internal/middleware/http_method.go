package middleware

import (
	"net/http"
)

//--------------------------------------------------------------------------------------|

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

func RequirePOST(next http.HandlerFunc) http.HandlerFunc {
	return RequireMethod(http.MethodPost)(next)
}

//--------------------------------------------------------------------------------------|

func RequireGET(next http.HandlerFunc) http.HandlerFunc {
	return RequireMethod(http.MethodGet)(next)
}
