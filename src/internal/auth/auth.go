package auth

import (
	"context"
	"net/http"
	"src/internal/errors"
	"src/internal/web"
	"time"
)

//--------------------------------------------------------------------------------------|
// Interfaces
//--------------------------------------------------------------------------------------|

// SessionService defines session lifecycle operations (DB or hybrid cache).
type SessionService interface {
	CreateSession(ctx context.Context, userID int64, ip, userAgent string) (Session, error)
	GetSession(ctx context.Context, id string) (Session, error)
	DeleteSession(ctx context.Context, id string) error
}

//--------------------------------------------------------------------------------------|
// Handlers
//--------------------------------------------------------------------------------------|

func RegisterHandler(repo Repository) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			web.RenderTemplate(w, "register.html", nil)
			return

		case http.MethodPost:
			email := r.FormValue("email")
			username := r.FormValue("username")
			password := r.FormValue("password")

			// Validation
			if err := errors.ValidateEmail(email); err != nil {
				web.RenderTemplate(w, "register.html", map[string]any{"Error": err.Error()})
				return
			}
			if err := errors.ValidateUsername(username); err != nil {
				web.RenderTemplate(w, "register.html", map[string]any{"Error": err.Error()})
				return
			}
			if err := errors.ValidatePassword(password); err != nil {
				web.RenderTemplate(w, "register.html", map[string]any{"Error": err.Error()})
				return
			}

			ctx := r.Context()
			_, err := repo.Register(ctx, email, username, password)
			if err != nil {
				switch {
				case errors.Is(err, ErrDuplicateEmail):
					web.RenderTemplate(w, "register.html", map[string]any{"Error": "Email уже используется"})
				case errors.Is(err, ErrDuplicateUsername):
					web.RenderTemplate(w, "register.html", map[string]any{"Error": "Имя пользователя уже занято"})
				default:
					web.RenderTemplate(w, "register.html", map[string]any{"Error": "Ошибка сервера"})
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

func LoginHandler(repo Repository, sessions SessionService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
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
				web.RenderTemplate(w, "login.html", map[string]any{"Error": "Неверный email или пароль"})
				return
			}

			session, err := sessions.CreateSession(ctx, user.ID, r.RemoteAddr, r.UserAgent())
			if err != nil {
				web.RenderTemplate(w, "login.html", map[string]any{"Error": "Ошибка создания сессии"})
				return
			}

			http.SetCookie(w, &http.Cookie{
				Name:     "session_id",
				Value:    session.ID,
				Path:     "/",
				HttpOnly: true,
				Secure:   true,
				SameSite: http.SameSiteLaxMode,
				Expires:  session.ExpiresAt,
			})

			http.Redirect(w, r, "/posts", http.StatusSeeOther)

		default:
			http.Error(w, "Метод не разрешён", http.StatusMethodNotAllowed)
		}
	}
}

//--------------------------------------------------------------------------------------|

func LogoutHandler(sessions SessionService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("session_id")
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
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

func RequireAuthMiddleware(next http.Handler, sessions SessionService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("session_id")
		if err != nil || cookie.Value == "" {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		session, err := sessions.GetSession(r.Context(), cookie.Value)
		if err != nil || session.ExpiresAt.Before(time.Now()) {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		next.ServeHTTP(w, r)
	}
}
