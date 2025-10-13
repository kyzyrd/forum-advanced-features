package middleware

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"src/internal/errormsg"
	"strings"
	"time"
)

//--------------------------------------------------------------------------------------|
// Types and Constants
//--------------------------------------------------------------------------------------|

type HTTPError struct {
	Code    int
	Message string
}

//--------------------------------------------------------------------------------------|
// PageHandler defines a function type for handling HTTP requests and returning
// template name, data, and error.
//--------------------------------------------------------------------------------------|

type PageHandler func(w http.ResponseWriter, r *http.Request) (string, any, error)

//--------------------------------------------------------------------------------------|
// Error implements the error interface for HTTPError.
//--------------------------------------------------------------------------------------|

func (e HTTPError) Error() string { return e.Message }

//--------------------------------------------------------------------------------------|
// WithHTML is a middleware that wraps a PageHandler to provide HTML rendering with
// logging and error handling.
//--------------------------------------------------------------------------------------|

func WithHTML(tmpl *template.Template, h PageHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Start the request timer
		start := time.Now()
		requestID := generateRequestID()

		// Log the incoming request
		name, data, err := h(w, r)
		status := http.StatusOK

		// Handle errors from the handler
		if err != nil {
			if he, ok := err.(HTTPError); ok {
				status = he.Code
			} else {
				status = http.StatusInternalServerError
			}
			w.WriteHeader(status)
			fmt.Fprint(w, "Error: "+err.Error())

			log.Printf("[RequestID: %s] [%s] %s -> %d (%v) error: %v",
				requestID, r.Method, r.URL.Path, status, time.Since(start), err)
			return
		}

		// Render the template if a name is provided
		if name != "" {
			_ = tmpl.ExecuteTemplate(w, name, data)
		}

		// Log the completed request
		log.Printf("[RequestID: %s] [%s] %s -> %d (%v)",
			requestID, r.Method, r.URL.Path, status, time.Since(start))
	}
}

//--------------------------------------------------------------------------------------|
// ClientIP extracts the client's IP address from the HTTP request, considering proxies.
//--------------------------------------------------------------------------------------|

func ClientIP(r *http.Request) string {
	// Check X-Forwarded-For header for the original client IP
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}

	// Fallback to RemoteAddr
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

//--------------------------------------------------------------------------------------|
// generateRequestID creates a unique request ID for tracking purposes.
//--------------------------------------------------------------------------------------|

func generateRequestID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return base64.StdEncoding.EncodeToString(b)
}

//--------------------------------------------------------------------------------------|
// AdminMiddleware ensures the user is authenticated and has an "admin" role before
// calling the next PageHandler. Returns HTTPError if unauthorized or forbidden.
//--------------------------------------------------------------------------------------|

func AdminMiddleware(db *sql.DB, next PageHandler) PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		userID, ok := r.Context().Value("user_id").(int)
		if !ok || userID == 0 {
			return "", nil, errormsg.HTTPError{Code: http.StatusUnauthorized, Message: "Not authenticated"}
		}
		var role string
		err := db.QueryRowContext(r.Context(), `SELECT role FROM users WHERE id = ?`, userID).Scan(&role)
		if err != nil {
			log.Printf("Failed to check role for user %d: %v", userID, err)
			return "", nil, errormsg.HTTPError{Code: http.StatusForbidden, Message: "Admin access required"}
		}
		return next(w, r)
	}
}
