// Package utils provides utility functions for environment variable loading,
// user session handling, and common parsing operations.
package utils

import (
	"bufio"
	"context"
	"net/http"
	"os"
	"strconv"
	"strings"

	"forum/internal/models"
	"forum/internal/sessions"
)

//--------------------------------------------------------------------------------------|

func LoadEnv(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}

		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])

		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}

		os.Setenv(key, val)
	}

	return scanner.Err()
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
	if identity, ok := ctx.Value(models.UserKey).(*models.UserIdentity); ok {
		return identity.ID
	}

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

func IsLoggedIn(ctx context.Context, r *http.Request, sm *sessions.SessionManager) bool {
	return GetUserID(ctx, r, sm) > 0
}

//--------------------------------------------------------------------------------------|

func ParseInt(s string) int {
	v, _ := strconv.Atoi(s)
	return v
}

//--------------------------------------------------------------------------------------|
