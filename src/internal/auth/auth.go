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
// RegisterHandler handles user registration.
//--------------------------------------------------------------------------------------|

func RegisterHandler(repo Repository, csrfStore *security.CSRFStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Handle GET and POST methods
		switch r.Method {
		case http.MethodGet:
			// Generate CSRF token
			token, err := csrfStore.GenerateCSRF()
			// Check for errors
			if err != nil {
				log.Printf("Failed to generate CSRF token: %v", err)
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
				return
			}
			// Render registration template with CSRF token
			web.RenderTemplate(w, "register.html", map[string]any{"CSRFToken": token})
			return
		case http.MethodPost:
			// Parse form data
			if err := r.ParseForm(); err != nil {
				log.Printf("Failed to parse form: %v", err)
				// Generate new CSRF token
				token, _ := csrfStore.GenerateCSRF()
				// Render registration template with error message and CSRF token
				web.RenderTemplate(w, "register.html", map[string]any{
					"Error":     "Invalid form data",
					"CSRFToken": token,
				})
				return
			}

			// Validate CSRF token
			token := r.FormValue("csrf_token")
			if token == "" {
				// Generate new CSRF token
				token, _ := csrfStore.GenerateCSRF()
				// Render registration template with error message and CSRF token
				web.RenderTemplate(w, "register.html", map[string]any{
					"Error":     "CSRF token missing",
					"CSRFToken": token,
				})
				return
			}
			// Check if CSRF token is valid
			if !csrfStore.ValidateCSRF(token) {
				// Generate new CSRF token
				token, _ := csrfStore.GenerateCSRF()
				// Render registration template with error message and CSRF token
				web.RenderTemplate(w, "register.html", map[string]any{
					"Error":     "Invalid or expired CSRF token",
					"CSRFToken": token,
				})
				return
			}

			// Sanitize and validate inputs
			email := web.Sanitize(r.FormValue("email"))
			username := web.Sanitize(r.FormValue("username"))
			password := r.FormValue("password")

			if email == "" || username == "" || password == "" {
				token, _ := csrfStore.GenerateCSRF()
				web.RenderTemplate(w, "register.html", map[string]any{
					"Error":     "Email, username, and password required",
					"CSRFToken": token,
				})
				return
			}

			// Register user
			ctx := r.Context()
			_, err := repo.Register(ctx, email, username, password)
			if err != nil {
				log.Printf("Registration failed for email %s: %v", email, err)
				var errorMsg string
				// Determine specific error message
				switch {
				case errors.Is(err, errormsg.ErrDuplicateEmail):
					errorMsg = "Email already used"
				case errors.Is(err, errormsg.ErrDuplicateUsername):
					errorMsg = "Username already taken"
				case errors.Is(err, errormsg.ErrInvalidEmail):
					errorMsg = "Invalid email format"
				case errors.Is(err, errormsg.ErrInvalidUsername):
					errorMsg = "Invalid username format"
				case errors.Is(err, errormsg.ErrInvalidPassword):
					errorMsg = "Invalid password format"
				default:
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}
				// Generate new CSRF token
				token, _ := csrfStore.GenerateCSRF()
				// Render registration template with error message and CSRF token
				web.RenderTemplate(w, "register.html", map[string]any{
					"Error":     errorMsg,
					"CSRFToken": token,
				})
				return
			}

			// Redirect to login page after successful registration
			log.Printf("User registered successfully: email %s", email)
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
		// Handle GET and POST methods
		switch r.Method {
		case http.MethodGet:
			// Generate CSRF token
			token, err := csrfStore.GenerateCSRF()
			// Check for errors
			if err != nil {
				log.Printf("Failed to generate CSRF token: %v", err)
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
				return
			}
			// Render login template with CSRF token
			web.RenderTemplate(w, "login.html", map[string]any{"CSRFToken": token})
			return
		case http.MethodPost:
			if err := r.ParseForm(); err != nil {
				log.Printf("Failed to parse form: %v", err)
				// Generate new CSRF token
				token, _ := csrfStore.GenerateCSRF()
				// Render login template with error message and CSRF token
				web.RenderTemplate(w, "login.html", map[string]any{
					"Error":     "Invalid form data",
					"CSRFToken": token,
				})
				return
			}

			// Validate CSRF token
			token := r.FormValue("csrf_token")
			if token == "" {
				// Generate new CSRF token
				token, _ := csrfStore.GenerateCSRF()
				// Render login template with error message and CSRF token
				web.RenderTemplate(w, "login.html", map[string]any{
					"Error":     "CSRF token missing",
					"CSRFToken": token,
				})
				return
			}
			if !csrfStore.ValidateCSRF(token) {
				// Generate new CSRF token
				token, _ := csrfStore.GenerateCSRF()
				// Render login template with error message and CSRF token
				web.RenderTemplate(w, "login.html", map[string]any{
					"Error":     "Invalid or expired CSRF token",
					"CSRFToken": token,
				})
				return
			}

			// Sanitize and validate inputs
			email := web.Sanitize(r.FormValue("email"))
			password := r.FormValue("password")

			if email == "" || password == "" {
				token, _ := csrfStore.GenerateCSRF()
				web.RenderTemplate(w, "login.html", map[string]any{
					"Error":     "Email and password required",
					"CSRFToken": token,
				})
				return
			}

			// Authenticate user
			ctx := r.Context()
			user, err := repo.Login(ctx, email, password)
			if err != nil {
				log.Printf("Login failed for email %s: %v", email, err)
				var errorMsg string
				if errors.Is(err, errormsg.ErrInvalidLogin) {
					errorMsg = "Invalid email or password"
				} else {
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}
				// Generate new CSRF token
				token, _ := csrfStore.GenerateCSRF()
				// Render login template with error message and CSRF token
				web.RenderTemplate(w, "login.html", map[string]any{
					"Error":     errorMsg,
					"CSRFToken": token,
				})
				return
			}

			// Create session
			session, err := sessions.CreateSession(ctx, user.ID, middleware.ClientIP(r), r.UserAgent())
			if err != nil {
				log.Printf("Session creation failed for user %d: %v", user.ID, err)
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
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

			log.Printf("User logged in successfully: ID %d, email %s", user.ID, email)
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
