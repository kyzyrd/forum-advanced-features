package forum

import (
	"database/sql"
	"fmt"
	"net/http"
	"time"

	"src/internal/auth"
	"src/internal/ui"
)

//--------------------------------------------------------------------------------------|

func CreatePostHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		cookie, err := r.Cookie("session_id")
		if err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		sessionRepo := auth.NewSessionRepo(db)
		session, err := sessionRepo.GetSession(r.Context(), cookie.Value)
		if err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid form data", http.StatusBadRequest)
			return
		}

		title := ui.Sanitize(r.FormValue("title"))
		body := ui.Sanitize(r.FormValue("body"))

		if title == "" || body == "" {
			http.Error(w, "title and body are required", http.StatusBadRequest)
			return
		}

		now := time.Now()
		res, err := db.ExecContext(r.Context(),
			`INSERT INTO posts (user_id, title, body, created_at) VALUES (?, ?, ?, ?)`,
			session.UserID, title, body, now,
		)
		if err != nil {
			http.Error(w, "failed to insert post", http.StatusInternalServerError)
			return
		}

		id, _ := res.LastInsertId()
		http.Redirect(w, r, fmt.Sprintf("/posts/%d", id), http.StatusSeeOther)
	}
}
