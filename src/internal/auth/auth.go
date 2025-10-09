package auth

import (
	"context"
	"errors"
	"net/http"
	"time"

	"src/internal/errormsg"
	"src/internal/models"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|
// SessionService defines session lifecycle operations.
//--------------------------------------------------------------------------------------|

type SessionService interface {
	CreateSession(ctx context.Context, userID int, ip, userAgent string) (*models.Session, error)
	GetSession(ctx context.Context, id string) (*models.Session, error)
	DeleteSession(ctx context.Context, id string) error
}

//--------------------------------------------------------------------------------------|
// RegisterHandler handles user registration.
//--------------------------------------------------------------------------------------|

func RegisterHandler(repo Repository) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Handle GET and POST methods
		switch r.Method {
		case http.MethodGet:
			web.RenderTemplate(w, "register.html", nil)
			return

		case http.MethodPost:
			email := web.Sanitize(r.FormValue("email"))
			username := web.Sanitize(r.FormValue("username"))
			password := web.Sanitize(r.FormValue("password"))

			// Input validation
			if err := errormsg.ValidateEmail(email); err != nil {
				web.RenderTemplate(w, "register.html", map[string]any{"Error": err.Error()})
				return
			}
			if err := errormsg.ValidateUsername(username); err != nil {
				web.RenderTemplate(w, "register.html", map[string]any{"Error": err.Error()})
				return
			}
			if err := errormsg.ValidatePassword(password); err != nil {
				web.RenderTemplate(w, "register.html", map[string]any{"Error": err.Error()})
				return
			}

			// Register user
			ctx := r.Context()
			_, err := repo.Register(ctx, email, username, password)
			if err != nil {
				switch {
				case errors.Is(err, errormsg.ErrDuplicateEmail):
					web.RenderTemplate(w, "register.html", map[string]any{"Error": "Email already used"})
				case errors.Is(err, errormsg.ErrDuplicateUsername):
					web.RenderTemplate(w, "register.html", map[string]any{"Error": "Username already taken"})
				default:
					web.RenderTemplate(w, "register.html", map[string]any{"Error": "Server error"})
				}
				return
			}

			// Redirect to login
			http.Redirect(w, r, "/login", http.StatusSeeOther)

		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

//--------------------------------------------------------------------------------------|
// LoginHandler handles user login.
//--------------------------------------------------------------------------------------|

func LoginHandler(repo Repository, sessions SessionService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Handle GET and POST methods
		switch r.Method {
		case http.MethodGet:
			web.RenderTemplate(w, "login.html", nil)
			return

		case http.MethodPost:
			email := r.FormValue("email")
			password := r.FormValue("password")

			ctx := r.Context()
			user, err := repo.Login(ctx, email, password)
			if err != nil {
				web.RenderTemplate(w, "login.html", map[string]any{"Error": "Invalid email or password"})
				return
			}

			// Create session
			session, err := sessions.CreateSession(ctx, user.ID, r.RemoteAddr, r.UserAgent())
			if err != nil {
				web.RenderTemplate(w, "login.html", map[string]any{"Error": "Session creation failed"})
				return
			}

			// Set session cookie
			http.SetCookie(w, &http.Cookie{
				Name:     "session_id",
				Value:    session.ID,
				Path:     "/",
				HttpOnly: true,
				Secure:   true,
				SameSite: http.SameSiteLaxMode,
				Expires:  session.ExpiresAt,
			})

			// Redirect to posts page
			http.Redirect(w, r, "/posts", http.StatusSeeOther)

		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

//--------------------------------------------------------------------------------------|
// LogoutHandler handles user logout.
//--------------------------------------------------------------------------------------|

func LogoutHandler(sessions SessionService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Invalidate session
		cookie, err := r.Cookie("session_id")

		// Delete session and clear cookie
		if err == nil && cookie.Value != "" {
			_ = sessions.DeleteSession(r.Context(), cookie.Value)
			http.SetCookie(w, &http.Cookie{
				Name:     "session_id",
				Value:    "",
				Path:     "/",
				Expires:  time.Unix(0, 0),
				MaxAge:   -1,
				HttpOnly: true,
				Secure:   true,
				SameSite: http.SameSiteStrictMode,
			})
		}
		// Redirect to login
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|
// RequireAuthMiddleware ensures user is authenticated.
//--------------------------------------------------------------------------------------|

func RequireAuthMiddleware(next http.Handler, sessions SessionService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Check session cookie
		cookie, err := r.Cookie("session_id")
		if err != nil || cookie.Value == "" {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		// Validate session
		session, err := sessions.GetSession(r.Context(), cookie.Value)
		if err != nil || session.ExpiresAt.Before(time.Now()) {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		// Add user ID to context
		ctx := context.WithValue(r.Context(), "user_id", session.UserID)
		next.ServeHTTP(w, r.WithContext(ctx))
	}
}
