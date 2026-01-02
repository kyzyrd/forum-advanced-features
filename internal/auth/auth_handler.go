// Package auth provides authentication and authorization functionality
// including user registration, login, logout, session management,
// and OAuth integration with Google and GitHub providers.
package auth

import (
	"errors"
	"log"
	"net/http"
	"time"

	"forum/internal/sessions"
	"forum/internal/validator"
	"forum/internal/web"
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
// Separate handlers for GET and POST are wrapped in decorators.
//--------------------------------------------------------------------------------------|

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) error {
	return h.handleRegister(w, r)
}

//--------------------------------------------------------------------------------------|
// handleRegister handles the registration process.
//--------------------------------------------------------------------------------------|

func (h *Handler) handleRegister(w http.ResponseWriter, r *http.Request) error {
	switch r.Method {
	case http.MethodGet:
		return h.Templates.RenderTemplate(w, web.TemplateRegister, web.LayoutData{
			Data: map[string]any{},
		})
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			return web.StatusError{Code: http.StatusBadRequest, Err: errors.New("Invalid form data")}
		}

		email := r.FormValue("email")
		username := r.FormValue("username")
		password := r.FormValue("password")

		if err := validator.ValidateEmail(email); err != nil {
			h.renderRegisterForm(w, email, username, err.Error())
			return nil
		}
		if err := validator.ValidateUsername(username); err != nil {
			h.renderRegisterForm(w, email, username, err.Error())
			return nil
		}
		if err := validator.ValidatePassword(password); err != nil {
			h.renderRegisterForm(w, email, username, err.Error())
			return nil
		}

		_, err := h.Repo.Register(r.Context(), email, username, password)
		if err != nil {
			errMsg := "Registration failed due to a server error"
			if errors.Is(err, validator.ErrUserAlreadyExists) {
				errMsg = "Email or username is already taken"
			} else {
				log.Printf("Registration error: %v", err)
				return err
			}

			h.renderRegisterForm(w, email, username, errMsg)
			return nil
		}

		user, err := h.Repo.Login(r.Context(), email, password)
		if err != nil {
			log.Printf("Auto-login failed after registration for %s: %v", email, err)
			h.renderRegisterForm(w, email, username, "Registration successful, but auto-login failed. Please try logging in manually.")
			return nil
		}

		return h.handleSuccessfulLogin(w, r, user.ID, user.Role)
	default:
		return web.StatusError{Code: http.StatusMethodNotAllowed, Err: errors.New("Method not allowed")}
	}
}

//--------------------------------------------------------------------------------------|
// Login handles user login.
//--------------------------------------------------------------------------------------|

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) error {
	return h.handleLogin(w, r)
}

func (h *Handler) handleLogin(w http.ResponseWriter, r *http.Request) error {
	switch r.Method {
	case http.MethodGet:
		return h.Templates.RenderTemplate(w, web.TemplateLogin, web.LayoutData{
			Data: map[string]any{},
		})
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			return web.StatusError{Code: http.StatusBadRequest, Err: errors.New("Invalid form data")}
		}

		email := r.FormValue("email")
		password := r.FormValue("password")

		if err := validator.ValidateEmail(email); err != nil {
			h.renderLoginForm(w, email, err.Error())
			return nil
		}

		user, err := h.Repo.Login(r.Context(), email, password)
		if err != nil {
			if !errors.Is(err, validator.ErrInvalidCredentials) {
				log.Printf("Login lookup/db error for email '%s': %v", email, err)
				return err
			}
			h.renderLoginForm(w, email, "Invalid credentials")
			return nil
		}

		return h.handleSuccessfulLogin(w, r, user.ID, user.Role)
	default:
		return web.StatusError{Code: http.StatusMethodNotAllowed, Err: errors.New("Method not allowed")}
	}
}

//--------------------------------------------------------------------------------------|
// Logout handles user logout.
//--------------------------------------------------------------------------------------|

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) error {
	cookie, err := r.Cookie(web.CookieSessionID)
	if err == nil {
		if err := h.Sessions.DeleteSession(r.Context(), cookie.Value); err != nil {
			log.Printf("Failed to delete session: %v", err)
		}
	}

	clearAuthCookie(w)
	http.Redirect(w, r, web.RoutePosts, http.StatusSeeOther)
	return nil
}

//--------------------------------------------------------------------------------------|

func SetAuthCookie(w http.ResponseWriter, sessionID string, expiresAt time.Time, forceHTTPS bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     web.CookieSessionID,
		Value:    sessionID,
		Path:     "/",
		HttpOnly: true,
		Secure:   forceHTTPS,
		SameSite: http.SameSiteLaxMode,
		Expires:  expiresAt,
	})
}

//--------------------------------------------------------------------------------------|

func clearAuthCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     web.CookieSessionID,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
	})
}

//--------------------------------------------------------------------------------------|

func (h *Handler) handleSuccessfulLogin(w http.ResponseWriter, r *http.Request, userID int, role string) error {
	session, err := h.Sessions.CreateSession(r.Context(), userID)
	if err != nil {
		return err
	}

	SetAuthCookie(w, session.ID, session.ExpiresAt, h.ForceHTTPS)
	http.Redirect(w, r, web.RoutePosts, http.StatusSeeOther)
	return nil
}

//--------------------------------------------------------------------------------------|

func (h *Handler) renderLoginForm(w http.ResponseWriter, email, errorMsg string) {
	_ = h.Templates.RenderTemplate(w, web.TemplateLogin, web.LayoutData{
		Data: map[string]any{
			"Error": errorMsg,
			"Email": email,
		},
	})
}

//--------------------------------------------------------------------------------------|

func (h *Handler) renderRegisterForm(w http.ResponseWriter, email, username, errorMsg string) {
	_ = h.Templates.RenderTemplate(w, web.TemplateRegister, web.LayoutData{
		Data: map[string]any{
			"Error":    errorMsg,
			"Email":    email,
			"Username": username,
		},
	})
}
