package utils

import (
	"net/http"
	"os"
	"strconv"
	"strings"
)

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

func Getenv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

func GetIntEnv(key string, defaultVal int) int {
	if val := os.Getenv(key); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			return i
		}
	}
	return defaultVal
}
