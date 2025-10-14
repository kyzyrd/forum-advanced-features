package auth

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"src/internal/errormsg"
	"src/internal/middleware"
	"src/internal/models"
	"src/internal/security"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|
// SessionService defines methods for session management.
//--------------------------------------------------------------------------------------|

// ctxKeyUserID is a context key for the user ID
type ctxKeyUserID struct{}

type SessionService interface {
	CreateSession(ctx context.Context, userID int, ip, userAgent string) (*models.Session, error) // Creates a new session
	GetSession(ctx context.Context, id string) (*models.Session, error)                           // Retrieves a session
	DeleteSession(ctx context.Context, id string) error                                           // Retrieves a session
}

//--------------------------------------------------------------------------------------|
// RegisterHndlr handles user registration.
//--------------------------------------------------------------------------------------|

func RegisterHndlr(repo Repository, csrfStore *security.CSRFStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tmplDir := os.Getenv("TEMPLATE_DIR")
		if tmplDir == "" {
			tmplDir = "internal/web/templates"
		}
		ts, _ := web.NewTemplateStore(tmplDir)

		// Handle different HTTP methods
		switch r.Method {
		// --------------------- GET — Display form ---------------------//
		case http.MethodGet:

			// Generate CSRF token
			token, err := csrfStore.GenerateCSRF(w, r)
			if err != nil {
				log.Printf("Failed to generate CSRF token: %v", err)
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
				return
			}

			// Render login form
			ts.RndrTmplt(w, "register.html", map[string]any{"CSRFToken": token})
			return
		// --------------------- POST — Process form ---------------------//
		case http.MethodPost:
			if err := r.ParseForm(); err != nil {
				log.Printf("Failed to parse form: %v", err)

				// Generate CSRF token
				token, err := csrfStore.GenerateCSRF(w, r)
				if err != nil {
					log.Printf("Failed to generate CSRF token: %v", err)
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}

				// Render login form
				ts.RndrTmplt(w, "register.html", map[string]any{
					"Error":     "Invalid form data",
					"CSRFToken": token,
				})
				return
			}

			// Check CSRF token
			token := r.FormValue("csrf_token")
			if token == "" {
				token, err := csrfStore.GenerateCSRF(w, r)
				if err != nil {
					log.Printf("Failed to generate CSRF token: %v", err)
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}

				// Render login form
				ts.RndrTmplt(w, "register.html", map[string]any{
					"Error":     "CSRF token missing",
					"CSRFToken": token,
				})
				return
			}
			if !csrfStore.ValidateCSRF(r, token) {

				// Generate CSRF token
				token, err := csrfStore.GenerateCSRF(w, r)
				if err != nil {
					log.Printf("Failed to generate CSRF token: %v", err)
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}

				// Render login form
				ts.RndrTmplt(w, "register.html", map[string]any{
					"Error":     "Invalid or expired CSRF token",
					"CSRFToken": token,
				})
				return
			}

			// Get form values
			email := ts.Sanitize(r.FormValue("email"))
			username := ts.Sanitize(r.FormValue("username"))
			password := r.FormValue("password")

			// Trim whitespace
			email = strings.TrimSpace(email)
			username = strings.TrimSpace(username)
			password = strings.TrimSpace(password)

			// Validate form values
			if email == "" || username == "" || password == "" {
				// Generate CSRF token
				token, err := csrfStore.GenerateCSRF(w, r)
				if err != nil {
					log.Printf("Failed to generate CSRF token: %v", err)
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}

				// Render login form
				ts.RndrTmplt(w, "register.html", map[string]any{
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
				// Get error message
				var errorMsg string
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

				// Generate CSRF token
				token, err := csrfStore.GenerateCSRF(w, r)
				if err != nil {
					log.Printf("Failed to generate CSRF token: %v", err)
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}

				// Render error message
				ts.RndrTmplt(w, "register.html", map[string]any{
					"Error":     errorMsg,
					"CSRFToken": token,
				})
				return
			}

			// User registered successfully
			log.Printf("User registered successfully: email %s", email)
			http.Redirect(w, r, "/login", http.StatusSeeOther)
		default:
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"})
		}
	}
}

//--------------------------------------------------------------------------------------|
// LoginHndlr handles user login.
//--------------------------------------------------------------------------------------|

func LoginHndlr(repo Repository, sessions SessionService, csrfStore *security.CSRFStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tmplDir := os.Getenv("TEMPLATE_DIR")
		if tmplDir == "" {
			tmplDir = "internal/web/templates"
		}
		ts, _ := web.NewTemplateStore(tmplDir)

		switch r.Method {
		// --------------------- GET — Display login form ---------------------//
		case http.MethodGet:

			// Generate CSRF token
			token, err := csrfStore.GenerateCSRF(w, r)
			if err != nil {
				log.Printf("Failed to generate CSRF token: %v", err)
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
				return
			}

			// Render login form
			ts.RndrTmplt(w, "login.html", map[string]any{"CSRFToken": token})
			return

		// --------------------- POST — Process form ---------------------//
		case http.MethodPost:
			if err := r.ParseForm(); err != nil {
				log.Printf("Failed to parse form: %v", err)

				// Generate CSRF token
				token, err := csrfStore.GenerateCSRF(w, r)
				if err != nil {
					log.Printf("Failed to generate CSRF token: %v", err)
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}
				// Render login form with error message
				ts.RndrTmplt(w, "login.html", map[string]any{
					"Error":     "Invalid form data",
					"CSRFToken": token,
				})
				return
			}

			// Validate CSRF token
			token := r.FormValue("csrf_token")
			if token == "" {
				token, err := csrfStore.GenerateCSRF(w, r)
				if err != nil {
					log.Printf("Failed to generate CSRF token: %v", err)
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}

				// Render login form with error message
				ts.RndrTmplt(w, "login.html", map[string]any{
					"Error":     "CSRF token missing",
					"CSRFToken": token,
				})
				return
			}

			// Validate CSRF token
			if !csrfStore.ValidateCSRF(r, token) {
				token, err := csrfStore.GenerateCSRF(w, r)
				if err != nil {
					log.Printf("Failed to generate CSRF token: %v", err)
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}

				// Render login form with error message
				ts.RndrTmplt(w, "login.html", map[string]any{
					"Error":     "Invalid or expired CSRF token",
					"CSRFToken": token,
				})
				return
			}

			// Validate email and password
			email := ts.Sanitize(r.FormValue("email"))
			password := r.FormValue("password")

			// Remove leading and trailing spaces
			email = strings.TrimSpace(email)
			password = strings.TrimSpace(password)

			// Check if email and password are empty
			if email == "" || password == "" {
				token, err := csrfStore.GenerateCSRF(w, r)
				if err != nil {
					log.Printf("Failed to generate CSRF token: %v", err)
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}
				ts.RndrTmplt(w, "login.html", map[string]any{
					"Error":     "Email and password required",
					"CSRFToken": token,
				})
				return
			}

			// Check if email and password are valid
			ctx := r.Context()
			user, err := repo.Login(ctx, email, password)
			if err != nil {
				log.Printf("Login failed for email %s: %v", email, err)

				// Generate error message
				var errorMsg string
				if errors.Is(err, errormsg.ErrInvalidLogin) {
					errorMsg = "Invalid email or password"
				} else {
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}

				// Generate CSRF token
				token, err := csrfStore.GenerateCSRF(w, r)
				if err != nil {
					log.Printf("Failed to generate CSRF token: %v", err)
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}

				// Render login page
				ts.RndrTmplt(w, "login.html", map[string]any{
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

			// Redirect to dashboard
			log.Printf("User logged in successfully: ID %d, email %s", user.ID, email)
			http.Redirect(w, r, "/posts", http.StatusSeeOther)
		default:
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"})
		}
	}
}

//--------------------------------------------------------------------------------------|
// LogoutHndlr handles user logout.
//--------------------------------------------------------------------------------------|

func LogoutHndlr(sessions SessionService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Delete session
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
// RqrAuthMddlwre is middleware that requires authentication for protected routes.
//--------------------------------------------------------------------------------------|

func RqrAuthMddlwre(db *sql.DB, next http.Handler, sessions SessionService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Skip auth for GET /posts and /categories
		if r.Method == http.MethodGet && (strings.HasPrefix(r.URL.Path, "/posts") || r.URL.Path == "/categories") {
			ctx := context.WithValue(r.Context(), ctxKeyUserID{}, 0)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}

		// Check session cookie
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
			} else {
				log.Printf("Session %s expired for user %d", cookie.Value, session.UserID)
			}

			// Clear cookie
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

		// Check if user is blocked
		var blocked bool
		err = db.QueryRowContext(r.Context(), `SELECT blocked FROM users WHERE id = ?`, session.UserID).Scan(&blocked)
		if err == sql.ErrNoRows {
			log.Printf("User ID %d not found in database", session.UserID)
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if err != nil {
			log.Printf("Failed to check blocked status for user %d: %v", session.UserID, err)
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if blocked {
			log.Printf("Blocked user %d attempted access", session.UserID)
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		// Set user ID in context
		ctx := context.WithValue(r.Context(), ctxKeyUserID{}, session.UserID)
		next.ServeHTTP(w, r.WithContext(ctx))
	}
}

//--------------------------------------------------------------------------------------|
// AdminMiddleware ensures the user is authenticated and has an "admin" role before
// calling the next PageHandler. Returns HTTPError if unauthorized or forbidden.
//--------------------------------------------------------------------------------------|

func AdminMiddleware(db *sql.DB, next http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Check if the user is authenticated
		userID, ok := r.Context().Value(ctxKeyUserID{}).(int)
		if !ok || userID == 0 {
			errormsg.RespondError(w, errormsg.HTTPError{
				Code:    http.StatusUnauthorized,
				Message: "Unauthorized",
			})
			return
		}

		// Check if the user is an admin
		var isAdmin bool
		err := db.QueryRowContext(r.Context(),
			`SELECT is_admin FROM users WHERE id = ?`, userID).Scan(&isAdmin)
		if err != nil || !isAdmin {
			errormsg.RespondError(w, errormsg.HTTPError{
				Code:    http.StatusForbidden,
				Message: "Admin access required",
			})
			return
		}

		// User is authenticated and has an admin role
		next.ServeHTTP(w, r)
	}
}
