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

type SessionService interface {
	CreateSession(ctx context.Context, userID int, ip, userAgent string) (*models.Session, error)
	GetSession(ctx context.Context, id string) (*models.Session, error)
	DeleteSession(ctx context.Context, id string) error
}

//--------------------------------------------------------------------------------------|
// RegisterHndlr handles user registration.
//--------------------------------------------------------------------------------------|

func RegisterHndlr(repo Repository, csrfStore *security.CSRFStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ts, err := web.NewTemplateStore(os.Getenv("TEMPLATE_DIR"))
		if err != nil {
			log.Fatalf("Failed to initialize TemplateStore: %v", err)
		}

		switch r.Method {
		//--------------------- GET — Show form ---------------------//
		case http.MethodGet:
			token, err := csrfStore.GenerateCSRF()
			if err != nil {
				log.Printf("Failed to generate CSRF token: %v", err)
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
				return
			}
			ts.RndrTmplt(w, "register.html", map[string]any{"CSRFToken": token})
			return
		//--------------------- POST — Handle submission ---------------------//
		case http.MethodPost:
			if err := r.ParseForm(); err != nil {
				log.Printf("Failed to parse form: %v", err)
				token, err := csrfStore.GenerateCSRF()
				if err != nil {
					log.Printf("Failed to generate CSRF token: %v", err)
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}
				ts.RndrTmplt(w, "register.html", map[string]any{
					"Error":     "Invalid form data",
					"CSRFToken": token,
				})
				return
			}

			// Validate CSRF token
			token := r.FormValue("csrf_token")
			if token == "" {
				token, err := csrfStore.GenerateCSRF()
				if err != nil {
					log.Printf("Failed to generate CSRF token: %v", err)
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}
				ts.RndrTmplt(w, "register.html", map[string]any{
					"Error":     "CSRF token missing",
					"CSRFToken": token,
				})
				return
			}
			if !csrfStore.ValidateCSRF(token) {
				token, err := csrfStore.GenerateCSRF()
				if err != nil {
					log.Printf("Failed to generate CSRF token: %v", err)
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}
				ts.RndrTmplt(w, "register.html", map[string]any{
					"Error":     "Invalid or expired CSRF token",
					"CSRFToken": token,
				})
				return
			}

			email := ts.Sanitize(r.FormValue("email"))
			username := ts.Sanitize(r.FormValue("username"))
			password := r.FormValue("password")

			if email == "" || username == "" || password == "" {
				token, err := csrfStore.GenerateCSRF()
				if err != nil {
					log.Printf("Failed to generate CSRF token: %v", err)
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}
				ts.RndrTmplt(w, "register.html", map[string]any{
					"Error":     "Email, username, and password required",
					"CSRFToken": token,
				})
				return
			}

			ctx := r.Context()
			_, err := repo.Register(ctx, email, username, password)
			if err != nil {
				log.Printf("Registration failed for email %s: %v", email, err)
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
				token, err := csrfStore.GenerateCSRF()
				if err != nil {
					log.Printf("Failed to generate CSRF token: %v", err)
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}
				ts.RndrTmplt(w, "register.html", map[string]any{
					"Error":     errorMsg,
					"CSRFToken": token,
				})
				return
			}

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
		ts, err := web.NewTemplateStore(os.Getenv("TEMPLATE_DIR"))
		if err != nil {
			log.Fatalf("Failed to initialize TemplateStore: %v", err)
		}
		switch r.Method {
		case http.MethodGet:
			token, err := csrfStore.GenerateCSRF()
			if err != nil {
				log.Printf("Failed to generate CSRF token: %v", err)
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
				return
			}
			ts.RndrTmplt(w, "login.html", map[string]any{"CSRFToken": token})
			return
		case http.MethodPost:
			if err := r.ParseForm(); err != nil {
				log.Printf("Failed to parse form: %v", err)
				token, err := csrfStore.GenerateCSRF()
				if err != nil {
					log.Printf("Failed to generate CSRF token: %v", err)
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}
				ts.RndrTmplt(w, "login.html", map[string]any{
					"Error":     "Invalid form data",
					"CSRFToken": token,
				})
				return
			}

			// Validate CSRF token
			token := r.FormValue("csrf_token")
			if token == "" {
				token, err := csrfStore.GenerateCSRF()
				if err != nil {
					log.Printf("Failed to generate CSRF token: %v", err)
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}
				ts.RndrTmplt(w, "login.html", map[string]any{
					"Error":     "CSRF token missing",
					"CSRFToken": token,
				})
				return
			}
			if !csrfStore.ValidateCSRF(token) {
				token, err := csrfStore.GenerateCSRF()
				if err != nil {
					log.Printf("Failed to generate CSRF token: %v", err)
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}
				ts.RndrTmplt(w, "login.html", map[string]any{
					"Error":     "Invalid or expired CSRF token",
					"CSRFToken": token,
				})
				return
			}

			email := ts.Sanitize(r.FormValue("email"))
			password := r.FormValue("password")

			if email == "" || password == "" {
				token, err := csrfStore.GenerateCSRF()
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
				token, err := csrfStore.GenerateCSRF()
				if err != nil {
					log.Printf("Failed to generate CSRF token: %v", err)
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}
				ts.RndrTmplt(w, "login.html", map[string]any{
					"Error":     errorMsg,
					"CSRFToken": token,
				})
				return
			}

			session, err := sessions.CreateSession(ctx, user.ID, middleware.ClientIP(r), r.UserAgent())
			if err != nil {
				log.Printf("Session creation failed for user %d: %v", user.ID, err)
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
				return
			}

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
// LogoutHndlr handles user logout.
//--------------------------------------------------------------------------------------|

func LogoutHndlr(sessions SessionService) http.HandlerFunc {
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
// RqrAuthMddlwre is middleware that requires authentication for protected routes.
//--------------------------------------------------------------------------------------|

type ctxKeyUserID struct{}

func RqrAuthMddlwre(db *sql.DB, next http.Handler, sessions SessionService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && (strings.HasPrefix(r.URL.Path, "/posts") || r.URL.Path == "/categories") {
			ctx := context.WithValue(r.Context(), ctxKeyUserID{}, 0)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		cookie, err := r.Cookie("session_id")
		if err != nil || cookie.Value == "" {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		session, err := sessions.GetSession(r.Context(), cookie.Value)
		if err != nil || session.ExpiresAt.Before(time.Now()) {
			if err != nil {
				log.Printf("Failed to get session %s: %v", cookie.Value, err)
			} else {
				log.Printf("Session %s expired for user %d", cookie.Value, session.UserID)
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
			ctx := context.WithValue(r.Context(), ctxKeyUserID{}, session.UserID)
			next.ServeHTTP(w, r.WithContext(ctx))
		}
	}
}
