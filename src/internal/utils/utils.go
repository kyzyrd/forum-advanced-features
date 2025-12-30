package utils

import (
	"bufio"
	"context"
	"net/http"
	"os"
	"src/internal/models"
	"src/internal/sessions"
	"strconv"
	"strings"
)

//--------------------------------------------------------------------------------------|

// AuthByID is an interface to avoid circular dependency with auth package.
type AuthByID interface {
	GetByID(ctx context.Context, id int) (*models.User, error)
}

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

func GetIntValue(s string) int {
	v, _ := strconv.Atoi(s)
	return v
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

func IsLoggedIn(ctx context.Context, r *http.Request, sm *sessions.SessionManager) bool {
	return GetUserID(ctx, r, sm) > 0
}

//--------------------------------------------------------------------------------------|

// GetUserIDAndRole returns both the user ID and their role from the session.
func GetUserIDAndRole(ctx context.Context, r *http.Request, sm *sessions.SessionManager, authRepo AuthByID) (int, string) {
	userID := GetUserID(ctx, r, sm)
	if userID == 0 {
		return 0, models.RoleUser
	}

	user, err := authRepo.GetByID(ctx, userID)
	if err != nil || user == nil {
		return userID, models.RoleUser
	}

	return userID, user.Role
}

//--------------------------------------------------------------------------------------|

// ParseInt is a helper to parse integers from strings safely, returning 0 on error.
func ParseInt(s string) int {
	v, _ := strconv.Atoi(s)
	return v
}
