package middleware

import (
	"database/sql"
	"net/http"
	"src/internal/auth"
	"src/internal/errormsg"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|
// Types and Constants
//--------------------------------------------------------------------------------------|

type HTTPError struct {
	Code    int
	Message string
}

type AuthMiddleware struct{}

func NewAuthMiddleware() *AuthMiddleware {
	return &AuthMiddleware{}
}

//--------------------------------------------------------------------------------------|
// PageHandler defines a function type for handling HTTP requests and returning
// template name, data, and error.
//--------------------------------------------------------------------------------------|

type PageHandler func(http.ResponseWriter, *http.Request) (string, any, error)

//--------------------------------------------------------------------------------------|
// Error implements the error interface for HTTPError.
//--------------------------------------------------------------------------------------|

func (e HTTPError) Error() string { return e.Message }

//--------------------------------------------------------------------------------------|
// WithHTML is a middleware that wraps a PageHandler to provide HTML rendering with
// logging and error handling.
//--------------------------------------------------------------------------------------|

func WithHTML(ts *web.TemplateStore, h PageHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Call the PageHandler
		tmplName, data, err := h(w, r)
		if err != nil {
			if httpErr, ok := err.(errormsg.HTTPError); ok {
				errormsg.RespondError(w, httpErr)
				return
			}
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Internal server error"})
			return
		}

		// Check if the template name is empty
		if tmplName == "" {
			http.Redirect(w, r, "/posts", http.StatusSeeOther)
			return
		}

		// Render the template
		if err := ts.RndrTmplt(w, tmplName, data); err != nil {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusInternalServerError, Message: err.Error()})
		}
	}
}

//--------------------------------------------------------------------------------------|
// AdminMiddleware ensures the user is authenticated and has an "admin" role before
// calling the next PageHandler. Returns HTTPError if unauthorized or forbidden.
//--------------------------------------------------------------------------------------|

func AdminMiddleware(db *sql.DB, next http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := r.Context().Value(auth.CtxKeyUserID{}).(int)
		if !ok || userID == 0 {
			errormsg.RespondError(w, errormsg.HTTPError{
				Code:    http.StatusUnauthorized,
				Message: "Unauthorized",
			})
			return
		}

		var isAdmin bool
		err := db.QueryRowContext(r.Context(),
			`SELECT is_admin FROM users WHERE id = ?`, userID).Scan(&isAdmin)
		if err != nil || !isAdmin {
			errormsg.RespondError(w, errormsg.HTTPError{
				Code:    http.StatusForbidden,
				Message: "Admin access required",
			})
			return
		}

		next.ServeHTTP(w, r)
	}
}

//--------------------------------------------------------------------------------------|
// ClientIP extracts the client's IP address from the HTTP request, considering proxies.
//--------------------------------------------------------------------------------------|

func ClientIP(r *http.Request) string {

	// Check if the request is coming from a proxy
	if ip := r.Header.Get("X-Forwarded-For"); ip != "" {
		return ip
	}
	return r.RemoteAddr
}
