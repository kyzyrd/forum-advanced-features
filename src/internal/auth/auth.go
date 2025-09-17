package auth

import (
	"net/http"
	"src/internal/auth"
	"src/internal/errors"
	"src/internal/ui"
	"time"
)

//--------------------------------------------------------------------------------------|

func RegisterHandler(repo auth.Repository) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			ui.RenderTemplate(w, "register.html", nil)
			return

		case http.MethodPost:
			email := r.FormValue("email")
			username := r.FormValue("username")
			password := r.FormValue("password")

			if err := error.ValidateEmail(email); err != nil {
				ui.RenderTemplate(w, "register.html", map[string]any{"Error": err.Error()})
				return
			}
			if err := error.ValidateUsername(username); err != nil {
				ui.RenderTemplate(w, "register.html", map[string]any{"Error": err.Error()})
				return
			}
			if err := error.ValidatePassword(password); err != nil {
				ui.RenderTemplate(w, "register.html", map[string]any{"Error": err.Error()})
				return
			}

			ctx := r.Context()
			_, err := repo.Register(ctx, email, username, password)
			if err != nil {
				switch err {
				case auth.ErrDuplicateEmail:
					ui.RenderTemplate(w, "register.html", map[string]any{"Error": "Такой email уже используется"})
				case auth.ErrDuplicateUsername:
					ui.RenderTemplate(w, "register.html", map[string]any{"Error": "Такое имя уже используется"})
				default:
					ui.RenderTemplate(w, "register.html", map[string]any{"Error": "Ошибка сервера"})
				}
				return
			}

			http.Redirect(w, r, "/login", http.StatusSeeOther)

		default:
			http.Error(w, "Метод не разрешён", http.StatusMethodNotAllowed)
		}
	}
}

//--------------------------------------------------------------------------------------|

func LoginHandler(repo Repository, sessions *SessionRepo) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			ui.RenderTemplate(w, "login.html", nil)
			return
		}

		if r.Method != http.MethodPost {
			errors.HandleHTTPError(w, http.StatusMethodNotAllowed, "Метод не разрешён")
			return
		}

		email := r.FormValue("email")
		password := r.FormValue("password")

		ctx := r.Context()
		user, err := repo.Login(ctx, email, password)
		if err != nil {
			errors.HandleHTTPError(w, http.StatusUnauthorized, "Неверный email или пароль")
			return
		}

		session, err := sessions.CreateSession(ctx, user.ID, r.RemoteAddr, r.UserAgent())
		if err != nil {
			errors.HandleHTTPError(w, http.StatusInternalServerError, "Не удалось создать сессию")
			return
		}

		cookie := http.Cookie{
			Name:     "session_id",
			Value:    session.ID,
			Path:     "/",
			HttpOnly: true,
		}
		http.SetCookie(w, &cookie)

		http.Redirect(w, r, "/posts", http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

func LogoutHandler(sessionRepo *SessionRepo) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("session_id")
		if err == nil {
			_ = sessionRepo.DeleteSession(r.Context(), cookie.Value)

			http.SetCookie(w, &http.Cookie{
				Name:     "session_id",
				Value:    "",
				Path:     "/",
				Expires:  time.Unix(0, 0),
				MaxAge:   -1,
				HttpOnly: true,
				Secure:   false,
				SameSite: http.SameSiteStrictMode,
			})
		}
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

func RequireAuthMiddleware(next http.Handler, sessionRepo *SessionRepo) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("session_id")
		if err != nil || cookie.Value == "" {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		session, err := sessionRepo.GetSession(r.Context(), cookie.Value)
		if err != nil || session.ExpiresAt.Before(time.Now()) {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		next.ServeHTTP(w, r)
	}
}
