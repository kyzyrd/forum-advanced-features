package auth

import (
	"errors"
	"log"
	"net/http"
	"time"

	"src/internal/middleware"
	"src/internal/models"
	"src/internal/sessions"
	"src/internal/utils"
	"src/internal/validator"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|

type Handler struct {
	Repo       Repository
	Templates  *web.TemplateStore
	Sessions   *sessions.SessionManager
	ForceHTTPS bool
	OAuthCfg   OAuthConfig
}

//--------------------------------------------------------------------------------------|

// Register handles user registration.
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	if utils.IsLoggedIn(r.Context(), r, h.Sessions) {
		http.Redirect(w, r, "/posts", http.StatusSeeOther)
		return
	}

	if r.Method == http.MethodGet {
		h.Templates.RenderTemplate(w, "register.html", web.LayoutData{
			Data: map[string]any{},
		})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	email := r.FormValue("email")
	username := r.FormValue("username")
	password := r.FormValue("password")

	renderForm := func(errorMsg string) {
		h.Templates.RenderTemplate(w, "register.html", web.LayoutData{
			Data: map[string]any{
				"Error":    errorMsg,
				"Email":    email,
				"Username": username,
			},
		})
	}

	if err := validator.ValidateEmail(email); err != nil {
		renderForm(err.Error())
		return
	}
	if err := validator.ValidateUsername(username); err != nil {
		renderForm(err.Error())
		return
	}
	if err := validator.ValidatePassword(password); err != nil {
		renderForm(err.Error())
		return
	}

	_, err := h.Repo.Register(r.Context(), email, username, password)

	if err != nil {
		errMsg := "Registration failed due to a server error"

		if errors.Is(err, validator.ErrUserAlreadyExists) {
			errMsg = "Email or username is already taken"
		} else {
			log.Printf("Registration error: %v", err)
		}

		renderForm(errMsg)
		return
	}

	user, err := h.Repo.Login(r.Context(), email, password)
	if err != nil {
		log.Printf("Auto-login failed after registration for %s: %v", email, err)
		renderForm("Registration successful, but auto-login failed. Please try logging in manually.")
		return
	}

	h.handleSuccessfulLogin(w, r, user.ID, user.Role)
}

//--------------------------------------------------------------------------------------|

// Login handles user login.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	if utils.IsLoggedIn(r.Context(), r, h.Sessions) {
		http.Redirect(w, r, "/posts", http.StatusSeeOther)
		return
	}

	if r.Method == http.MethodGet {
		h.Templates.RenderTemplate(w, "login.html", web.LayoutData{
			Data: map[string]any{},
		})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	email := r.FormValue("email")
	password := r.FormValue("password")

	renderForm := func(errorMsg string) {
		h.Templates.RenderTemplate(w, "login.html", web.LayoutData{
			Data: map[string]any{
				"Error": errorMsg,
				"Email": email,
			},
		})
	}

	if err := validator.ValidateEmail(email); err != nil {
		renderForm(err.Error())
		return
	}

	user, err := h.Repo.Login(r.Context(), email, password)

	if err != nil {
		if !errors.Is(err, validator.ErrInvalidCredentials) {
			log.Printf("Login lookup/db error for email '%s': %v", email, err)
		}
		renderForm("Invalid credentials")
		return
	}

	h.handleSuccessfulLogin(w, r, user.ID, user.Role)
}

//--------------------------------------------------------------------------------------|

// Logout handles user logout.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	cookie, err := r.Cookie("session_id")
	if err == nil {
		if err := h.Sessions.DeleteSession(r.Context(), cookie.Value); err != nil {
			log.Printf("Failed to delete session: %v", err)
		}
	}

	clearAuthCookie(w)
	http.Redirect(w, r, "/posts", http.StatusSeeOther)
}

//--------------------------------------------------------------------------------------|

func SetAuthCookie(w http.ResponseWriter, sessionID string, expiresAt time.Time, forceHTTPS bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     "session_id",
		Value:    sessionID,
		Path:     "/",
		HttpOnly: true,
		Secure:   forceHTTPS,
		SameSite: http.SameSiteLaxMode,
		Expires:  expiresAt,
	})
}

func clearAuthCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     "session_id",
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
	})
}

//--------------------------------------------------------------------------------------|

func RequireAuth(handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		identity := middleware.GetIdentity(r.Context())
		if identity.ID == 0 {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		handler(w, r)
	}
}

//--------------------------------------------------------------------------------------|

func (h *Handler) handleSuccessfulLogin(w http.ResponseWriter, r *http.Request, userID int, role string) {
	session, err := h.Sessions.CreateSession(r.Context(), userID)
	if err != nil {
		web.InternalServerError(w, r, h.Templates, err, &models.UserIdentity{ID: userID, Role: role})
		return
	}

	SetAuthCookie(w, session.ID, session.ExpiresAt, h.ForceHTTPS)
	http.Redirect(w, r, "/posts", http.StatusSeeOther)
}
