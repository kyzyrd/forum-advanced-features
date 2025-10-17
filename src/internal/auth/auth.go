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
	"src/internal/security"
	"src/internal/sessions"
	"src/internal/users"
	"src/internal/utils"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|
// Context keys
//--------------------------------------------------------------------------------------|

type ctxKeyUserID struct{}
type ctxKeyIsAdmin struct{}

//--------------------------------------------------------------------------------------|
// RegisterHandler handles user registration
//--------------------------------------------------------------------------------------|

func RegisterHandler(repo users.Repository, ts *web.TemplateStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Println(">>> /register handler triggered")

		switch r.Method {
		case http.MethodGet:
			return "register.html", nil, nil
		case http.MethodPost:
			email := r.FormValue("email")
			username := r.FormValue("username")
			password := r.FormValue("password")

			if err := errormsg.ValidateEmail(email); err != nil {
				return "register.html", map[string]any{"Error": err.Error()}, nil
			}
			if err := errormsg.ValidateUsername(username); err != nil {
				return "register.html", map[string]any{"Error": err.Error()}, nil
			}
			if err := errormsg.ValidatePassword(password); err != nil {
				return "register.html", map[string]any{"Error": err.Error()}, nil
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
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}
		}
	}
}

//--------------------------------------------------------------------------------------|
// LoginHandler handles user login
//--------------------------------------------------------------------------------------|

func LoginHandler(
	repo users.Repository,
	ts *web.TemplateStore,
	rl *security.RateLimiter,
) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		if r.Method != http.MethodPost {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}
		}

		ip := utils.GetClientIP(r)
		if !rl.Allow(ip) {
			return "", nil, errormsg.ErrRateLimitExceeded
		}

		email := r.FormValue("email")
		password := r.FormValue("password")

		user, err := repo.Login(r.Context(), email, password)
		if err != nil {
			return "login.html", map[string]any{"Error": "Invalid credentials"}, nil
		}
		if user.Blocked {
			return "login.html", map[string]any{"Error": "Account is blocked"}, nil
		}

		ctx := context.WithValue(r.Context(), ctxKeyUserID{}, user.ID)
		ctx = context.WithValue(ctx, ctxKeyIsAdmin{}, user.Role == "admin")

		http.Redirect(w, r.WithContext(ctx), "/posts", http.StatusSeeOther)
		return "", nil, nil
	}
}

//--------------------------------------------------------------------------------------|
// LogoutHandler handles user logout
//--------------------------------------------------------------------------------------|

func LogoutHandler(sessions sessions.SessionService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if cookie, err := r.Cookie("session_id"); err == nil && cookie.Value != "" {
			sessions.DeleteSession(r.Context(), cookie.Value)
			clearSessionCookie(w, r)
		}
		http.Redirect(w, r, "/login", http.StatusSeeOther)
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
				clearSessionCookie(w, r)
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return "", nil, nil
			}

			ctx := context.WithValue(r.Context(), ctxKeyUserID{}, session.UserID)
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
			userID, ok := r.Context().Value(ctxKeyUserID{}).(int)
			if !ok || userID == 0 {
				return "", nil, errormsg.ErrUnauthorized
			}

			var role string
			if err := db.QueryRowContext(
				r.Context(),
				`SELECT role FROM users WHERE id = ?`,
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
// clearSessionCookie clears the session cookie
//--------------------------------------------------------------------------------------|

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     "session_id",
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteStrictMode,
	})
}

//--------------------------------------------------------------------------------------|
// PageHandlerToHTTP converts a PageHandler to an HTTP handler
//--------------------------------------------------------------------------------------|

func PageHandlerToHTTP(h middleware.PageHandler, ts *web.TemplateStore) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tmplName, data, err := h(w, r)
		if err != nil {
			if httpErr, ok := err.(errormsg.HTTPError); ok {
				errormsg.RespondError(w, httpErr)
				return
			}
			errormsg.RespondError(w, errormsg.HTTPError{
				Code:    http.StatusInternalServerError,
				Message: "Internal server error",
			})
			return
		}

		if tmplName != "" {
			err := ts.RenderTemplate(w, tmplName, data)
			if err != nil {
				if httpErr, ok := err.(errormsg.HTTPError); ok {
					errormsg.RespondError(w, httpErr)
				} else {
					errormsg.RespondError(w, errormsg.HTTPError{
						Code:    http.StatusInternalServerError,
						Message: "Failed to render template",
					})
				}
				return
			}

		}
	})
}

//--------------------------------------------------------------------------------------|
// HTTPToPageHandler converts an HTTP handler to a PageHandler
//--------------------------------------------------------------------------------------|

func HTTPToPageHandler(h http.HandlerFunc) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		h(w, r)
		return "", nil, nil
	}
}
