package auth

import (
	"html/template"
	"log"
	"net"
	"net/http"
	"strings"
	"time"
)

//--------------------------------------------------------------------------------------|

type HTTPError struct {
	Code    int
	Message string
}

type PageHandler func(w http.ResponseWriter, r *http.Request) (string, any, error)

//--------------------------------------------------------------------------------------|

func (e HTTPError) Error() string { return e.Message }

//--------------------------------------------------------------------------------------|

func WithHTML(tmpl *template.Template, h PageHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Log the request method, path, status code, and duration
		start := time.Now()

		name, data, err := h(w, r)
		status := http.StatusOK

		// Handle errors and render the template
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
func ClientIP(r *http.Request) string {
	// Check X-Forwarded-For header for the original client IP
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	// Fallback to RemoteAddr if no proxy
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
