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

func CreateCommentHandler(db *sql.DB) http.HandlerFunc {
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

		postID := r.FormValue("post_id")
		content := ui.Sanitize(r.FormValue("content"))
		if postID == "" || content == "" {
			http.Error(w, "post_id and content are required", http.StatusBadRequest)
			return
		}

		now := time.Now()
		_, err = db.ExecContext(r.Context(),
			`INSERT INTO comments (user_id, post_id, content, created_at) VALUES (?, ?, ?, ?)`,
			session.UserID, postID, content, now,
		)
		if err != nil {
			http.Error(w, "failed to insert comment", http.StatusInternalServerError)
			return
		}

		http.Redirect(w, r, fmt.Sprintf("/posts/%s", postID), http.StatusSeeOther)
	}
}
