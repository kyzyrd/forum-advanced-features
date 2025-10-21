package utils

import (
	"database/sql"
	"log"
	"net/http"
	"os"
	"src/internal/sessions"
	"strconv"
	"strings"
)

//--------------------------------------------------------------------------------------|

func GetClientIP(r *http.Request) string {
	host := r.RemoteAddr
	if colon := strings.LastIndex(host, ":"); colon != -1 {
		host = host[:colon]
	}
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		parts := strings.Split(forwarded, ",")
		host = strings.TrimSpace(parts[0])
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

func GetUserID(db *sql.DB, r *http.Request) int {
	cookie, err := r.Cookie("session_id")
	if err != nil {
		return 0
	}
	session, err := sessions.NewSessionManager(db, 0).GetSession(r.Context(), cookie.Value)
	if err != nil {
		return 0
	}
	return session.UserID
}

//--------------------------------------------------------------------------------------|

func LogHandler(r *http.Request) {
	log.Printf("[handler] %s %s triggered", r.Method, r.URL.Path)
}
