package auth

import (
	"errors"
	"log"
	"net/http"
	"time"

	"src/internal/errmsg"
	"src/internal/sessions"
	"src/internal/utils"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|

func RegisterHandler(repo *DBRepo, ts *web.TemplateStore, sm *sessions.SessionManager, forceHTTPS bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if utils.IsLoggedIn(r.Context(), r, sm) {
			http.Redirect(w, r, "/posts", http.StatusSeeOther)
			return
		}

		if r.Method == http.MethodGet {
			ts.RenderTemplate(w, "register.html", nil)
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
			ts.RenderTemplate(w, "register.html", map[string]any{
				"Error":    errorMsg,
				"Email":    email,
				"Username": username,
			})
		}

		if err := errmsg.ValidateEmail(email); err != nil {
			renderForm(err.Error())
			return
		}
		if err := errmsg.ValidateUsername(username); err != nil {
			renderForm(err.Error())
			return
		}
		if err := errmsg.ValidatePassword(password); err != nil {
			renderForm(err.Error())
			return
		}

		_, err := repo.Register(r.Context(), email, username, password)

		if err != nil {
			errMsg := "Registration failed due to a server error"

			if errors.Is(err, errmsg.ErrUserAlreadyExists) {
				errMsg = "Email or username is already taken"
			} else {
				log.Printf("Registration error: %v", err)
			}

			renderForm(errMsg)
			return
		}

		user, err := repo.Login(r.Context(), email, password)
		if err != nil {
			log.Printf("Auto-login failed after registration for %s: %v", email, err)
			renderForm("Registration successful, but auto-login failed. Please try logging in manually.")
			return
		}

		handleSuccessfulLogin(w, r, ts, sm, user.ID, user.Role, forceHTTPS)
	}
}

//--------------------------------------------------------------------------------------|

func LoginHandler(repo *DBRepo, ts *web.TemplateStore, sm *sessions.SessionManager, forceHTTPS bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if utils.IsLoggedIn(r.Context(), r, sm) {
			http.Redirect(w, r, "/posts", http.StatusSeeOther)
			return
		}

		if r.Method == http.MethodGet {
			ts.RenderTemplate(w, "login.html", nil)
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
			ts.RenderTemplate(w, "login.html", map[string]any{
				"Error": errorMsg,
				"Email": email,
			})
		}

		if err := errmsg.ValidateEmail(email); err != nil {
			renderForm(err.Error())
			return
		}

		user, err := repo.Login(r.Context(), email, password)

		if err != nil {
			if !errors.Is(err, errmsg.ErrInvalidCredentials) {
				log.Printf("Login lookup/db error for email '%s': %v", email, err)
			}
			renderForm("Invalid credentials")
			return
		}

		handleSuccessfulLogin(w, r, ts, sm, user.ID, user.Role, forceHTTPS)
	}
}

//--------------------------------------------------------------------------------------|

func LogoutHandler(sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		cookie, err := r.Cookie("session_id")
		if err == nil {
			if err := sm.DeleteSession(r.Context(), cookie.Value); err != nil {
				log.Printf("Failed to delete session: %v", err)
			}
		}

		clearAuthCookie(w)
		http.Redirect(w, r, "/posts", http.StatusSeeOther)
	}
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

func RequireAuth(sm *sessions.SessionManager, handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := utils.GetUserID(r.Context(), r, sm)
		if userID == 0 {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		handler(w, r)
	}
}

//--------------------------------------------------------------------------------------|

func handleSuccessfulLogin(w http.ResponseWriter, r *http.Request, ts *web.TemplateStore, sm *sessions.SessionManager, userID int, role string, forceHTTPS bool) {
	session, err := sm.CreateSession(r.Context(), userID)
	if err != nil {
		web.InternalServerError(w, r, ts, err, userID, role)
		return
	}

	SetAuthCookie(w, session.ID, session.ExpiresAt, forceHTTPS)
	http.Redirect(w, r, "/posts", http.StatusSeeOther)
}
