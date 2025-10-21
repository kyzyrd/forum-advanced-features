package auth

import (
	"database/sql"
	"log"
	"net/http"
	"src/internal/errmsg"
	"src/internal/sessions"
	"src/internal/users"
	"src/internal/utils"
	"src/internal/web"
	"time"
)

//--------------------------------------------------------------------------------------|

func RegisterHandler(db *sql.DB, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		utils.LogHandler(r) //////////////////////////////DEBUG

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

		if err := errmsg.ValidateEmail(email); err != nil {
			ts.RenderTemplate(w, "register.html", map[string]any{"Error": err.Error()})
			return
		}
		if err := errmsg.ValidateUsername(username); err != nil {
			ts.RenderTemplate(w, "register.html", map[string]any{"Error": err.Error()})
			return
		}
		if err := errmsg.ValidatePassword(password); err != nil {
			ts.RenderTemplate(w, "register.html", map[string]any{"Error": err.Error()})
			return
		}

		repo := users.NewDBRepo(db, r.Context())
		if _, err := repo.Register(r.Context(), email, username, password); err != nil {
			ts.RenderTemplate(w, "register.html", map[string]any{"Error": "Registration failed"})
			return
		}

		user, err := repo.Login(r.Context(), email, password)
		if err != nil {
			ts.RenderTemplate(w, "register.html", map[string]any{"Error": "Auto-login failed"})
			return
		}

		session, err := sm.CreateSession(r.Context(), user.ID, utils.GetClientIP(r), r.UserAgent())
		if err != nil {
			http.Error(w, "Session creation failed", http.StatusInternalServerError)
			return
		}

		http.SetCookie(w, &http.Cookie{
			Name:     "session_id",
			Value:    session.ID,
			Path:     "/",
			HttpOnly: true,
			Secure:   utils.Getenv("FORCE_HTTPS", "false") == "true",
			SameSite: http.SameSiteStrictMode,
			Expires:  session.ExpiresAt,
		})
		http.Redirect(w, r, "/posts", http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

func LoginHandler(db *sql.DB, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		utils.LogHandler(r) //////////////////////////////DEBUG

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

		repo := users.NewDBRepo(db, r.Context())
		user, err := repo.Login(r.Context(), email, password)
		if err != nil {
			ts.RenderTemplate(w, "login.html", map[string]any{"Error": "Invalid credentials"})
			return
		}

		session, err := sm.CreateSession(r.Context(), user.ID, utils.GetClientIP(r), r.UserAgent())
		if err != nil {
			http.Error(w, "Session creation failed", http.StatusInternalServerError)
			return
		}

		http.SetCookie(w, &http.Cookie{
			Name:     "session_id",
			Value:    session.ID,
			Path:     "/",
			HttpOnly: true,
			Secure:   utils.Getenv("FORCE_HTTPS", "false") == "true",
			SameSite: http.SameSiteStrictMode,
			Expires:  session.ExpiresAt,
		})
		http.Redirect(w, r, "/posts", http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

func LogoutHandler(db *sql.DB, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		utils.LogHandler(r) //////////////////////////////DEBUG

		cookie, err := r.Cookie("session_id")
		if err != nil {
			http.Redirect(w, r, "/posts", http.StatusSeeOther)
			return
		}

		if err := sm.DeleteSession(r.Context(), cookie.Value); err != nil {
			log.Printf("Failed to delete session: %v", err)
		}

		http.SetCookie(w, &http.Cookie{
			Name:     "session_id",
			Value:    "",
			Path:     "/",
			Expires:  time.Unix(0, 0),
			MaxAge:   -1,
			HttpOnly: true,
			Secure:   utils.Getenv("FORCE_HTTPS", "false") == "true",
			SameSite: http.SameSiteStrictMode,
		})
		http.Redirect(w, r, "/posts", http.StatusSeeOther)
	}
}
