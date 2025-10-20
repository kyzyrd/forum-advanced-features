package auth

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"time"

	"src/internal/errormsg"
	"src/internal/middleware"
	"src/internal/models"
	"src/internal/security"
	"src/internal/sessions"
	"src/internal/users"
	"src/internal/utils"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|
// RegisterHandler handles user registration
//--------------------------------------------------------------------------------------|

func RegisterHandler(
	repo users.Repository,
	ts *web.TemplateStore,
) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Printf("[handler] %s %s triggered", r.Method, r.URL.Path)

		switch r.Method {
		case http.MethodGet:
			return "register.html", nil, nil

		case http.MethodPost:
			email := r.FormValue("email")
			username := r.FormValue("username")
			password := r.FormValue("password")

			if err := errormsg.ValidateEmail(email); err != nil {
				return "register.html", map[string]any{
					"Error": err.Error(),
				}, nil
			}
			if err := errormsg.ValidateUsername(username); err != nil {
				return "register.html", map[string]any{
					"Error": err.Error(),
				}, nil
			}
			if err := errormsg.ValidatePassword(password); err != nil {
				return "register.html", map[string]any{
					"Error": err.Error(),
				}, nil
			}

			if _, err := repo.Register(
				r.Context(),
				email,
				username,
				password,
			); err != nil {
				return "register.html", map[string]any{"Error": "Registration failed"}, nil
			}

			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return "", nil, nil

		default:
			return "", nil, errormsg.ErrMethodNotAllowed
		}
	}
}

//--------------------------------------------------------------------------------------|
// LoginHandler handles user login and authentication
//--------------------------------------------------------------------------------------|

func LoginHandler(
	repo users.Repository,
	ts *web.TemplateStore,
	rl *security.RateLimiter,
) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Printf("[handler] %s %s triggered", r.Method, r.URL.Path)

		switch r.Method {
		case http.MethodGet:
			return "login.html", map[string]any{}, nil

		case http.MethodPost:
			email := r.FormValue("email")
			password := r.FormValue("password")

			user, err := repo.Login(r.Context(), email, password)
			if err != nil {
				return "login.html", map[string]any{"Error": errormsg.ErrUnauthorized.Message}, nil
			}
			if user.Blocked {
				return "login.html", map[string]any{"Error": errormsg.ErrForbidden.Message}, nil
			}

			if !rl.Allow(r.RemoteAddr) {
				return "login.html", map[string]any{"Error": errormsg.ErrRateLimitExceeded.Message}, nil
			}

			setSessionCookie(w, &models.Session{})

			ctx := context.WithValue(r.Context(), utils.CtxKeyUserID{}, user.ID)
			ctx = context.WithValue(ctx, utils.CtxKeyIsAdmin{}, user.Role == "admin")

			http.Redirect(w, r, "/posts", http.StatusSeeOther)
			return "", nil, nil

		default:
			return "", nil, errormsg.ErrMethodNotAllowed
		}
	}
}

//--------------------------------------------------------------------------------------|
// LogoutHandler handles user logout
//--------------------------------------------------------------------------------------|

func LogoutHandler(sm sessions.SessionService) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Printf("[handler] %s %s triggered", r.Method, r.URL.Path)

		if r.Method != http.MethodPost {
			return "", nil, errormsg.ErrMethodNotAllowed
		}

		cookie, err := r.Cookie("session_id")
		if err != nil {
			ClearSessionCookie(w, r)
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return "", nil, nil
		}

		if err := sm.DeleteSession(r.Context(), cookie.Value); err != nil {
			log.Printf("Failed to delete session: %v", err)
			return "", nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"Failed to delete session",
			)
		}

		ClearSessionCookie(w, r)

		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return "", nil, nil
	}
}

//--------------------------------------------------------------------------------------|
// RequireAuthMiddleware checks if the user is authenticated
//--------------------------------------------------------------------------------------|

func RequireAuthMiddleware(
	db *sql.DB,
	sessions sessions.SessionService,
) func(middleware.PageHandler) middleware.PageHandler {
	return func(next middleware.PageHandler) middleware.PageHandler {
		return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
			cookie, err := r.Cookie("session_id")
			if err != nil || cookie.Value == "" {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return "", nil, nil
			}

			session, err := sessions.GetSession(r.Context(), cookie.Value)
			if err != nil || session.ExpiresAt.Before(time.Now()) {
				ClearSessionCookie(w, r)
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return "", nil, nil
			}

			var blocked bool
			err = db.QueryRowContext(
				r.Context(),
				`SELECT blocked FROM users WHERE id = ?`,
				session.UserID,
			).Scan(&blocked)
			if err != nil || blocked {
				ClearSessionCookie(w, r)
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return "", nil, nil
			}

			newExpiry := time.Now().Add(24 * time.Hour)
			err = sessions.UpdateSessionExpiry(r.Context(), session.ID, newExpiry)
			if err == nil {
				setSessionCookie(w, &models.Session{ID: session.ID, UserID: session.UserID, ExpiresAt: newExpiry})
			}

			ctx := context.WithValue(r.Context(), utils.CtxKeyUserID{}, session.UserID)
			var role string
			err = db.QueryRowContext(
				r.Context(),
				`SELECT role FROM users WHERE id = ?`,
				session.UserID,
			).Scan(&role)
			if err != nil {
				ClearSessionCookie(w, r)
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return "", nil, nil
			}
			ctx = context.WithValue(ctx, utils.CtxKeyIsAdmin{}, role == "admin")

			return next(w, r.WithContext(ctx))
		}
	}
}

//--------------------------------------------------------------------------------------|
// AdminMiddleware checks if the user is an admin
//--------------------------------------------------------------------------------------|

func AdminMiddleware(db *sql.DB) func(middleware.PageHandler) middleware.PageHandler {
	return func(next middleware.PageHandler) middleware.PageHandler {
		return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
			userID, ok := r.Context().Value(utils.CtxKeyUserID{}).(int)
			if !ok || userID == 0 {
				return "", nil, errormsg.ErrUnauthorized
			}

			var role string
			if err := db.QueryRowContext(
				r.Context(),
				`SELECT role 
				FROM users 
				WHERE id = ?`,
				userID,
			).Scan(&role); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return "", nil, errormsg.ErrForbidden
				}
				return "", nil, errormsg.WrapError(
					err,
					http.StatusInternalServerError,
					"failed to check admin role",
				)
			}

			if role != "admin" {
				return "", nil, errormsg.ErrForbidden
			}

			return next(w, r)
		}
	}
}

//--------------------------------------------------------------------------------------|
// setSessionCookie sets the session cookie with the given session ID and expiration date
//--------------------------------------------------------------------------------------|

func setSessionCookie(w http.ResponseWriter, session *models.Session) {
	secure := utils.Getenv("FORCE_HTTPS", "false") == "true"
	http.SetCookie(w, &http.Cookie{
		Name:     "session_id",
		Value:    session.ID,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
		Expires:  session.ExpiresAt,
		MaxAge:   int(time.Until(session.ExpiresAt).Seconds()),
	})
}

//--------------------------------------------------------------------------------------|
// ClearSessionCookie clears the session cookie
//--------------------------------------------------------------------------------------|

func ClearSessionCookie(w http.ResponseWriter, r *http.Request) {
	secure := utils.Getenv("FORCE_HTTPS", "false") == "true"
	http.SetCookie(w, &http.Cookie{
		Name:     "session_id",
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	})
}
