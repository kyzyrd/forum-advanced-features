package utils

import (
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

//--------------------------------------------------------------------------------------|
// Constants and variables
//--------------------------------------------------------------------------------------|

type CtxKeyUserID struct{}
type CtxKeyIsAdmin struct{}

//--------------------------------------------------------------------------------------|
// GetClientIP returns the client IP address from the request header or the remote address
// if the header is not present or empty and the remote address is not empty or invalid
// it is returned as is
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
// Getenv returns the value of the environment variable key if it is set,
// otherwise it returns the default value
//--------------------------------------------------------------------------------------|

func Getenv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

//--------------------------------------------------------------------------------------|
// GetIntEnv returns the value of the environment variable key if it is set,
// otherwise it returns the default value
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
// GetDurationEnv returns the value of the environment variable key if it is set,
// otherwise it returns the default value
//--------------------------------------------------------------------------------------|

func GetDurationEnv(key string, defaultVal time.Duration) time.Duration {
	if val := os.Getenv(key); val != "" {
		if d, err := time.ParseDuration(val); err == nil {
			return d
		}
	}
	return defaultVal
}

//--------------------------------------------------------------------------------------|
// NormalizePath returns the path without trailing slash
//--------------------------------------------------------------------------------------|

func NormalizePath(path string) string {
	if path == "" {
		return "/"
	}
	if len(path) > 1 && path[len(path)-1] == '/' {
		return path[:len(path)-1]
	}
	return path
}
