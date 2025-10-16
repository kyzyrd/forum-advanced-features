package auth

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"time"

	"src/internal/errormsg"
	"src/internal/middleware"
	"src/internal/sessions"
	"src/internal/users"
	"src/internal/utils"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|

type CtxKeyUserID struct{}

//--------------------------------------------------------------------------------------|

func RegisterHndlr(repo users.Repository, ts *web.TemplateStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Println(">>> /register handler triggered")

		switch r.Method {
		case http.MethodGet:
			return "register.html", map[string]any{}, nil
		case http.MethodPost:
			email := r.FormValue("email")
			username := r.FormValue("username")
			password := r.FormValue("password")

			if email == "" || username == "" || password == "" {
				return "register.html", map[string]any{"Error": errormsg.ErrInvalidEmail.Error()}, nil
			}

			ctx := r.Context()
			_, err := repo.Register(ctx, email, username, password)
			if err != nil {
				log.Printf("Registration failed for email %s: %v", email, err)
				return "register.html", map[string]any{"Error": err.Error()}, nil
			}

			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return "", nil, nil
		default:
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}
		}
	}
}

//--------------------------------------------------------------------------------------|

func LoginHandler(repo users.Repository, ts *web.TemplateStore, sessions sessions.SessionService) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Println(">>> /login handler triggered")

		switch r.Method {
		case http.MethodGet:
			return "login.html", map[string]any{}, nil
		case http.MethodPost:
			email := r.FormValue("email")
			password := r.FormValue("password")

			if email == "" || password == "" {
				return "login.html", map[string]any{"Error": errormsg.ErrInvalidLogin.Error()}, nil
			}

			user, err := repo.Login(r.Context(), email, password)
			if err != nil {
				log.Printf("Login failed for email %s: %v", email, err)
				return "login.html", map[string]any{"Error": err.Error()}, nil
			}

			if user.Blocked {
				return "login.html", map[string]any{"Error": "Account is blocked"}, nil
			}

			session, err := sessions.CreateSession(r.Context(), user.ID, utils.ClientIP(r), r.UserAgent())
			if err != nil {
				log.Printf("Failed to create session for user %d: %v", user.ID, err)
				return "login.html", map[string]any{"Error": "Failed to create session"}, nil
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
			return "", nil, nil
		default:
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}
		}
	}
}

//--------------------------------------------------------------------------------------|

func LogoutHandler(sessions sessions.SessionService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		log.Println(">>> /logout handler triggered")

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

func PageHandlerToHTTP(h middleware.PageHandler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tmplName, _, err := h(w, r)
		if err != nil {
			if httpErr, ok := err.(errormsg.HTTPError); ok {
				errormsg.RespondError(w, httpErr)
				return
			}
			errormsg.RespondError(w, errormsg.HTTPError{
				Code:    http.StatusInternalServerError,
				Message: "Internal server error",
			})
			return
		}

		if tmplName != "" {
			log.Printf("[warning] PageHandler returned template for redirect-only handler: %s", tmplName)
			http.Redirect(w, r, "/posts", http.StatusSeeOther)
		}
	})
}

//--------------------------------------------------------------------------------------|

func HTTPToPageHandler(h http.HandlerFunc) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		h(w, r)
		return "", nil, nil
	}
}

//--------------------------------------------------------------------------------------|

func RequirAuthMiddleware(db *sql.DB, sessions sessions.SessionService) func(middleware.PageHandler) middleware.PageHandler {
	return func(next middleware.PageHandler) middleware.PageHandler {
		return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
			cookie, err := r.Cookie("session_id")
			if err != nil || cookie.Value == "" {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return "", nil, nil
			}

			session, err := sessions.GetSession(r.Context(), cookie.Value)
			if err != nil || session.ExpiresAt.Before(time.Now()) {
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
				return "", nil, nil
			}

			ctx := context.WithValue(r.Context(), CtxKeyUserID{}, session.UserID)
			return next(w, r.WithContext(ctx))
		}
	}
}

//--------------------------------------------------------------------------------------|

func AdminMiddleware(db *sql.DB) func(middleware.PageHandler) middleware.PageHandler {
	return func(next middleware.PageHandler) middleware.PageHandler {
		return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
			userID, ok := r.Context().Value(CtxKeyUserID{}).(int)
			if !ok || userID == 0 {
				return "", nil, errormsg.ErrUnauthorized
			}

			var role string
			err := db.QueryRowContext(r.Context(), `SELECT role FROM users WHERE id = ?`, userID).Scan(&role)
			if err != nil || role != "admin" {
				return "", nil, errormsg.ErrForbidden
			}

			return next(w, r)
		}
	}
}
