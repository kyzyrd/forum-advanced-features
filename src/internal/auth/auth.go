package auth

import (
	"net/http"
	"src/internal/errors"
	"src/internal/web"
	"time"
)

//--------------------------------------------------------------------------------------|

func RegisterHandler(repo Repository) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Handle GET and POST methods
		switch r.Method {
		case http.MethodGet:
			web.RenderTemplate(w, "register.html", nil)
			return
		case http.MethodPost:
			email := r.FormValue("email")
			username := r.FormValue("username")
			password := r.FormValue("password")

			// Validate input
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

			// Register the user
			ctx := r.Context()
			_, err := repo.Register(ctx, email, username, password)
			if err != nil {
				switch err {
				case ErrDuplicateEmail:
					web.RenderTemplate(w, "register.html", map[string]any{"Error": "Такой email уже используется"})
				case ErrDuplicateUsername:
					web.RenderTemplate(w, "register.html", map[string]any{"Error": "Такое имя уже используется"})
				default:
					web.RenderTemplate(w, "register.html", map[string]any{"Error": "Ошибка сервера"})
				}
				return
			}
			// Redirect to login page after successful registration
			http.Redirect(w, r, "/login", http.StatusSeeOther)

		// Handle unsupported methods
		default:
			http.Error(w, "Метод не разрешён", http.StatusMethodNotAllowed)
		}
	}
}

//--------------------------------------------------------------------------------------|

func LoginHandler(repo Repository, sessions *SessionRepo) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Handle GET and POST methods
		if r.Method == http.MethodGet {
			web.RenderTemplate(w, "login.html", nil)
			return
		}
		if r.Method != http.MethodPost {
			errors.HandleHTTPError(w, http.StatusMethodNotAllowed, "Метод не разрешён")
			return
		}

		// Process login form submission
		email := r.FormValue("email")
		password := r.FormValue("password")

		ctx := r.Context()
		user, err := repo.Login(ctx, email, password)
		if err != nil {
			errors.HandleHTTPError(w, http.StatusUnauthorized, "Неверный email или пароль")
			return
		}

		// Create a new session for the user
		session, err := sessions.CreateSession(ctx, user.ID, r.RemoteAddr, r.UserAgent())
		if err != nil {
			errors.HandleHTTPError(w, http.StatusInternalServerError, "Не удалось создать сессию")
			return
		}

		// Set session cookie
		cookie := http.Cookie{
			Name:     "session_id",
			Value:    session.ID,
			Path:     "/",
			HttpOnly: true,
		}
		http.SetCookie(w, &cookie)

		// Redirect to the posts page after successful login
		http.Redirect(w, r, "/posts", http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

func LogoutHandler(sessionRepo *SessionRepo) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Retrieve session cookie
		cookie, err := r.Cookie("session_id")
		if err == nil {
			_ = sessionRepo.DeleteSession(r.Context(), cookie.Value)
			// Clear the session cookie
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
		// Redirect to login page after logout
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

func RequireAuthMiddleware(next http.Handler, sessionRepo *SessionRepo) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Check for session cookie
		cookie, err := r.Cookie("session_id")
		if err != nil || cookie.Value == "" {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		// Validate session
		session, err := sessionRepo.GetSession(r.Context(), cookie.Value)
		if err != nil || session.ExpiresAt.Before(time.Now()) {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		// Proceed to the next handler if authenticated
		next.ServeHTTP(w, r)
	}
}
