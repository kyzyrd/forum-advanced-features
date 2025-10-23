package utils

import (
	"context"
	"log"
	"net/http"
	"os"
	"src/internal/sessions"
	"strconv"
	"strings"
)

//--------------------------------------------------------------------------------------|

func GetClientIP(r *http.Request) string {
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		parts := strings.Split(forwarded, ",")
		return strings.TrimSpace(parts[0])
	}

	host := r.RemoteAddr
	if colon := strings.LastIndex(host, ":"); colon != -1 {
		host = host[:colon]
	}
	return host
}

//--------------------------------------------------------------------------------------|

func Getenv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

//--------------------------------------------------------------------------------------|

func GetIntEnv(key string, defaultVal int) int {
	if val := os.Getenv(key); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			return i
		}
	}
	return defaultVal
}

//--------------------------------------------------------------------------------------|

func GetUserID(ctx context.Context, r *http.Request, sm *sessions.SessionManager) int {
	cookie, err := r.Cookie("session_id")
	if err != nil {
		return 0
	}

	session, err := sm.GetSession(ctx, cookie.Value)
	if err != nil {
		return 0
	}
	return session.UserID
}

//--------------------------------------------------------------------------------------|

func LogHandler(r *http.Request) {
	log.Printf("[handler] %s %s triggered", r.Method, r.URL.Path)
}
