package auth

import (
	"encoding/json"
	"log"
	"net"
	"net/http"
	"strings"
	"time"
)

//--------------------------------------------------------------------------------------|

type AppHandler func(w http.ResponseWriter, r *http.Request) error

type HTTPError struct {
	Code    int
	Message string
}

//--------------------------------------------------------------------------------------|

func (e HTTPError) Error() string { return e.Message }

//--------------------------------------------------------------------------------------|

func WithJSON(h AppHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		if err := h(w, r); err != nil {
			code := http.StatusInternalServerError
			msg := "internal server error"

			if he, ok := err.(HTTPError); ok {
				code = he.Code
				msg = he.Message
			}

			WriteJSON(w, code, map[string]string{"error": msg})

			log.Printf("[%s] %s %s -> %d (%v) error: %v",
				r.Method,
				r.URL.Path,
				ClientIP(r),
				code,
				time.Since(start),
				err,
			)
			return
		}

		log.Printf("[%s] %s %s -> %d (%v)",
			r.Method,
			r.URL.Path,
			ClientIP(r),
			http.StatusOK,
			time.Since(start),
		)
	}
}

//--------------------------------------------------------------------------------------|

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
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
