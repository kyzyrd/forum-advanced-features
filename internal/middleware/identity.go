package middleware

import (
	"context"
	"forum/internal/models"
	"forum/internal/sessions"
	"forum/internal/utils"
	"net/http"
)

//--------------------------------------------------------------------------------------|

type UserLoader interface {
	GetByID(ctx context.Context, id int) (*models.User, error)
}

//--------------------------------------------------------------------------------------|
// Identity middleware fetches the user ID and role once per request and stores it in
// the context.
//--------------------------------------------------------------------------------------|

func Identity(sm *sessions.SessionManager, userLoader UserLoader) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID := utils.GetUserID(r.Context(), r, sm)
			role := models.RoleUser

			if userID != 0 {
				user, err := userLoader.GetByID(r.Context(), userID)
				if err == nil && user != nil {
					role = user.Role
				} else {
					// Fallback: If user not found in DB but session exists,
					// treat as non-existent user (should probably clear session but stay simple)
					userID = 0
				}
			}

			identity := &models.UserIdentity{
				ID:   userID,
				Role: role,
			}

			ctx := context.WithValue(r.Context(), models.UserKey, identity)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
