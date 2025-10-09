package middleware

import (
	"crypto/rand"
	"encoding/base64"
	"html/template"
	"log"
	"net"
	"net/http"
	"strings"
	"time"
)

//--------------------------------------------------------------------------------------|
// HTTPError represents an HTTP error with a status code and message.
//--------------------------------------------------------------------------------------|

type HTTPError struct {
	Code    int
	Message string
}

//--------------------------------------------------------------------------------------|
// PageHandler is a function type that handles HTTP requests and returns the name of
// the template to render, the data to pass to the template, and an error if any occurred.
//--------------------------------------------------------------------------------------|

type PageHandler func(w http.ResponseWriter, r *http.Request) (string, any, error)

//--------------------------------------------------------------------------------------|
// Error implements the error interface for HTTPError.
//--------------------------------------------------------------------------------------|

func (e HTTPError) Error() string { return e.Message }

//--------------------------------------------------------------------------------------|
// WithHTML is middleware that wraps a PageHandler to handle HTML responses,
// including error handling and logging.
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
			_ = tmpl.ExecuteTemplate(w, "base", struct {
				Error string
			}{Error: err.Error()})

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
// ClientIP extracts the client's IP address from the request, considering possible proxies.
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
// generateRequestID creates a unique request ID for logging.
//--------------------------------------------------------------------------------------|

func generateRequestID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return base64.StdEncoding.EncodeToString(b)
}
