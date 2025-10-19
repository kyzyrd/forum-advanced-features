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
			// Render the register page
			return "register.html", nil, nil

		case http.MethodPost:
			// Get the email, username, and password from the form values and sanitize
			email := ts.Sanitize(r.FormValue("email"))
			username := ts.Sanitize(r.FormValue("username"))
			password := ts.Sanitize(r.FormValue("password"))

			// Validate the email, username, and password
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

			// Register the user with the provided email, username, and password
			if _, err := repo.Register(
				r.Context(),
				email,
				username,
				password,
			); err != nil {
				return "register.html", map[string]any{"Error": "Registration failed"}, nil
			}

			// Redirect the user to the login page
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return "", nil, nil

		// If the request method is not GET or POST, return an error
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
		// If the request method is GET, render the login page
		case http.MethodGet:
			return "login.html", map[string]any{}, nil

		// If the request method is POST, authenticate the user
		case http.MethodPost:
			// Get the email and password from the form and sanitize
			email := ts.Sanitize(r.FormValue("email"))
			password := ts.Sanitize(r.FormValue("password"))

			// Check if the user exists in the database and if the password is correct and not blocked
			user, err := repo.Login(r.Context(), email, password)
			if err != nil {
				return "login.html", map[string]any{"Error": errormsg.ErrUnauthorized.Message}, nil
			}
			if user.Blocked {
				return "login.html", map[string]any{"Error": errormsg.ErrForbidden.Message}, nil
			}

			// Check if the user has exceeded the rate limit
			if !rl.Allow(r.RemoteAddr) {
				return "login.html", map[string]any{"Error": errormsg.ErrRateLimitExceeded.Message}, nil
			}

			// Set the session cookie
			setSessionCookie(w, &models.Session{})

			// Set the user ID and admin status in the context
			ctx := context.WithValue(r.Context(), utils.CtxKeyUserID{}, user.ID)
			ctx = context.WithValue(ctx, utils.CtxKeyIsAdmin{}, user.Role == "admin")

			// Redirect the user to the posts page
			http.Redirect(w, r, "/posts", http.StatusSeeOther)
			return "", nil, nil

		// If the request method is not GET or POST, return an error
		default:
			return "", nil, errormsg.ErrMethodNotAllowed
		}
	}
}

//--------------------------------------------------------------------------------------|
// LogoutHandler handles user logout
//--------------------------------------------------------------------------------------|

func LogoutHandler(sessions sessions.SessionService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Delete the session and clear the session cookie
		if cookie, err := r.Cookie("session_id"); err == nil && cookie.Value != "" {
			sessions.DeleteSession(r.Context(), cookie.Value)
			ClearSessionCookie(w, r)
		}

		// Redirect the user to the login page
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
			// Get the session ID from the cookie
			cookie, err := r.Cookie("session_id")
			if err != nil || cookie.Value == "" {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return "", nil, nil
			}

			// Get the session from the database
			session, err := sessions.GetSession(r.Context(), cookie.Value)
			if err != nil || session.ExpiresAt.Before(time.Now()) {
				ClearSessionCookie(w, r)
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return "", nil, nil
			}

			// Check if the user is blocked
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

			// Refresh session expiry
			newExpiry := time.Now().Add(24 * time.Hour)
			err = sessions.UpdateSessionExpiry(r.Context(), session.ID, newExpiry)
			if err == nil {
				setSessionCookie(w, &models.Session{ID: session.ID, UserID: session.UserID, ExpiresAt: newExpiry})
			}

			// Set the user ID and admin status in the context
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

			// Pass the request to the next handler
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
			// Get the user ID from the context
			userID, ok := r.Context().Value(utils.CtxKeyUserID{}).(int)
			if !ok || userID == 0 {
				return "", nil, errormsg.ErrUnauthorized
			}

			// Check if the user is an admin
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

			// If the user is not an admin, return an error
			if role != "admin" {
				return "", nil, errormsg.ErrForbidden
			}

			// If the user is an admin, continue to the next middleware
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
// clearSessionCookie clears the session cookie
//--------------------------------------------------------------------------------------|

func ClearSessionCookie(w http.ResponseWriter, r *http.Request) {
	// Clear the session cookie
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

//--------------------------------------------------------------------------------------|
// PageHandlerToHTTP converts a PageHandler to an HTTP handler
//--------------------------------------------------------------------------------------|

func PageHandlerToHTTP(h middleware.PageHandler, ts *web.TemplateStore) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		// Call the PageHandler to get the template name and data
		tmplName, data, err := h(w, r)
		if err != nil {
			if httpErr, ok := err.(errormsg.HTTPError); ok {
				errormsg.RespondError(w, httpErr, r)
				return
			}
			errormsg.RespondError(w, errormsg.ErrInternalServerError, r)
			return
		}

		// Render the template if there is one
		if tmplName != "" {
			err := ts.RenderTemplate(w, tmplName, data)
			if err != nil {
				if httpErr, ok := err.(errormsg.HTTPError); ok {
					errormsg.RespondError(w, httpErr, r)
				} else {
					errormsg.RespondError(w, errormsg.ErrInternalServerError, r)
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
		// Call the HTTP handler
		h(w, r)
		// Return an empty template name and data
		return "", nil, nil
	}
}
