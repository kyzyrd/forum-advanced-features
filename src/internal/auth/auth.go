package auth

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"src/internal/errormsg"
	"src/internal/middleware"
	"src/internal/models"
	"src/internal/security"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|
// Interfaces and Types
//--------------------------------------------------------------------------------------|

// Repository defines methods for user authentication and registration.
type SessionService interface {
	CreateSession(ctx context.Context, userID int, ip, userAgent string) (*models.Session, error)
	GetSession(ctx context.Context, id string) (*models.Session, error)
	DeleteSession(ctx context.Context, id string) error
}

//--------------------------------------------------------------------------------------|
// Handlers and Middleware
//--------------------------------------------------------------------------------------|

//--------------------------------------------------------------------------------------|
// RegisterHandler handles user registration.
//--------------------------------------------------------------------------------------|

func RegisterHandler(repo Repository, csrfStore *security.CSRFStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			token, err := csrfStore.GenerateCSRF()
			if err != nil {
				log.Printf("Failed to generate CSRF token: %v", err)
				web.RenderTemplate(w, "register.html", map[string]any{"Error": "Failed to generate CSRF token"})
				return
			}
			web.RenderTemplate(w, "register.html", map[string]any{"CSRFToken": token})
			return
		case http.MethodPost:
			if err := r.ParseForm(); err != nil {
				web.RenderTemplate(w, "register.html", map[string]any{"Error": "Invalid form data"})
				return
			}

			// Validate CSRF token
			token := r.FormValue("csrf_token")
			if token == "" {
				web.RenderTemplate(w, "register.html", map[string]any{"Error": "CSRF token missing"})
				return
			}
			if !csrfStore.ValidateCSRF(token) {
				web.RenderTemplate(w, "register.html", map[string]any{"Error": "Invalid or expired CSRF token"})
				return
			}

			// Sanitize and validate inputs
			email := web.Sanitize(r.FormValue("email"))
			username := web.Sanitize(r.FormValue("username"))
			password := r.FormValue("password")

			if email == "" || username == "" || password == "" {
				web.RenderTemplate(w, "register.html", map[string]any{"Error": "Email, username, and password required"})
				return
			}

			// Register user
			ctx := r.Context()
			_, err := repo.Register(ctx, email, username, password)
			if err != nil {
				var errorMsg string
				switch {
				case errors.Is(err, errormsg.ErrDuplicateEmail):
					errorMsg = "Email already used"
				case errors.Is(err, errormsg.ErrDuplicateUsername):
					errorMsg = "Username already taken"
				default:
					log.Printf("Registration failed for email %s: %v", email, err)
					errorMsg = "Registration failed"
				}
				web.RenderTemplate(w, "register.html", map[string]any{"Error": errorMsg})
				return
			}

			// Redirect to login page after successful registration
			http.Redirect(w, r, "/login", http.StatusSeeOther)
		default:
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"})
		}
	}
}

//--------------------------------------------------------------------------------------|
// LoginHandler handles user login.
//--------------------------------------------------------------------------------------|

func LoginHandler(repo Repository, sessions SessionService, csrfStore *security.CSRFStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			token, err := csrfStore.GenerateCSRF()
			if err != nil {
				log.Printf("Failed to generate CSRF token: %v", err)
				web.RenderTemplate(w, "login.html", map[string]any{"Error": "Failed to generate CSRF token"})
				return
			}
			web.RenderTemplate(w, "login.html", map[string]any{"CSRFToken": token})
			return
		case http.MethodPost:
			if err := r.ParseForm(); err != nil {
				web.RenderTemplate(w, "login.html", map[string]any{"Error": "Invalid form data"})
				return
			}

			// Validate CSRF token
			token := r.FormValue("csrf_token")
			if token == "" {
				web.RenderTemplate(w, "login.html", map[string]any{"Error": "CSRF token missing"})
				return
			}
			if !csrfStore.ValidateCSRF(token) {
				web.RenderTemplate(w, "login.html", map[string]any{"Error": "Invalid or expired CSRF token"})
				return
			}

			// Sanitize and validate inputs
			email := web.Sanitize(r.FormValue("email"))
			password := r.FormValue("password")

			// Validate inputs
			if email == "" || password == "" {
				web.RenderTemplate(w, "login.html", map[string]any{"Error": "Email and password required"})
				return
			}

			// Authenticate user
			ctx := r.Context()
			user, err := repo.Login(ctx, email, password)
			if err != nil {
				var errorMsg string
				if errors.Is(err, errormsg.ErrInvalidLogin) {
					errorMsg = "Invalid email or password"
				} else {
					log.Printf("Login failed for email %s: %v", email, err)
					errorMsg = "Login failed"
				}
				web.RenderTemplate(w, "login.html", map[string]any{"Error": errorMsg})
				return
			}

			// Create session
			session, err := sessions.CreateSession(ctx, user.ID, middleware.ClientIP(r), r.UserAgent())
			if err != nil {
				log.Printf("Session creation failed for user %d: %v", user.ID, err)
				web.RenderTemplate(w, "login.html", map[string]any{"Error": "Session creation failed"})
				return
			}

			// Set session cookie
			http.SetCookie(w, &http.Cookie{
				Name:     "session_id",
				Value:    session.ID,
				Path:     "/",
				HttpOnly: true,
				Secure:   r.TLS != nil,
				SameSite: http.SameSiteStrictMode,
				Expires:  session.ExpiresAt,
			})

			// Redirect to posts page after successful login
			http.Redirect(w, r, "/posts", http.StatusSeeOther)
		default:
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"})
		}
	}
}

//--------------------------------------------------------------------------------------|
// LogoutHandler handles user logout.
//--------------------------------------------------------------------------------------|

func LogoutHandler(sessions SessionService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("session_id")
		if err == nil && cookie.Value != "" {
			if err := sessions.DeleteSession(r.Context(), cookie.Value); err != nil {
				log.Printf("Failed to delete session %s: %v", cookie.Value, err)
			}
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
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|
// RequireAuthMiddleware ensures user is authenticated.
//--------------------------------------------------------------------------------------|

func RequireAuthMiddleware(next http.Handler, sessions SessionService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("session_id")
		if err != nil || cookie.Value == "" {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		// Validate session
		session, err := sessions.GetSession(r.Context(), cookie.Value)
		if err != nil || session.ExpiresAt.Before(time.Now()) {
			if err != nil {
				log.Printf("Failed to get session %s: %v", cookie.Value, err)
			}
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
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		// Add user ID to context
		ctx := context.WithValue(r.Context(), "user_id", session.UserID)
		next.ServeHTTP(w, r.WithContext(ctx))
	}
}
