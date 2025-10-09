package middleware

import (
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
// PageHandler is a function type that handles HTTP requests and returns the name of the template to render,
// the data to pass to the template, and an error if any occurred.
//--------------------------------------------------------------------------------------|

type PageHandler func(w http.ResponseWriter, r *http.Request) (string, any, error)

//--------------------------------------------------------------------------------------|
// Error implements the error interface for HTTPError.
//--------------------------------------------------------------------------------------|

func (e HTTPError) Error() string { return e.Message }

//--------------------------------------------------------------------------------------|
// WithHTML is middleware that wraps a PageHandler to handle HTML responses, including error handling and logging.
//--------------------------------------------------------------------------------------|

func WithHTML(tmpl *template.Template, h PageHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Log the start time for request processing
		start := time.Now()
		// Call the wrapped handler
		name, data, err := h(w, r)
		// Default status code is 200 OK
		status := http.StatusOK

		// Handle errors and render the template
		if err != nil {
			if he, ok := err.(HTTPError); ok {
				status = he.Code
			} else {
				status = http.StatusInternalServerError
			}
			// Render the error template
			w.WriteHeader(status)
			_ = tmpl.ExecuteTemplate(w, "base", struct {
				Error string
			}{Error: err.Error()})

			// Log the error
			log.Printf("[%s] %s -> %d (%v) error: %v",
				r.Method, r.URL.Path, status, time.Since(start), err,
			)
			return
		}

		// Render the specified template with data
		if name != "" {
			_ = tmpl.ExecuteTemplate(w, name, data)
		}

		// Log the successful request
		log.Printf("[%s] %s -> %d (%v)",
			r.Method, r.URL.Path, status, time.Since(start),
		)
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

	// Fallback to RemoteAddr if no proxy
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	// If there's an error, return the whole RemoteAddr
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
