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
		start := time.Now()

		name, data, err := h(w, r)
		status := http.StatusOK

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

		if name != "" {
			_ = tmpl.ExecuteTemplate(w, name, data)
		}
		log.Printf("[%s] %s -> %d (%v)",
			r.Method, r.URL.Path, status, time.Since(start),
		)
	}
}

//--------------------------------------------------------------------------------------|

func ClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
