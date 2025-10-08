package comments

import (
	"database/sql"
	"fmt"
	"net/http"
	"time"

	"src/internal/auth"
	"src/internal/errors"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|

// CreateCommentHandler handles the creation of a new comment on a post.
func CreateCommentHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Only allow POST method for comment creation
		if r.Method != http.MethodPost {
			errors.HandleHTTPError(w, http.StatusMethodNotAllowed, "Метод не разрешён")
			return
		}

		// Ensure user is authenticated
		cookie, err := r.Cookie("session_id")
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		// Validate session
		sessionRepo := auth.NewSessionRepo(db)
		session, err := sessionRepo.GetSession(r.Context(), cookie.Value)
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		// Parse form data
		if err := r.ParseForm(); err != nil {
			errors.HandleHTTPError(w, http.StatusBadRequest, "Некорректные данные формы")
			return
		}

		// Validate reqwebred fields
		postID := r.FormValue("post_id")
		content := web.Sanitize(r.FormValue("content"))
		if postID == "" || content == "" {
			errors.HandleHTTPError(w, http.StatusBadRequest, "Требуются post_id и текст комментария")
			return
		}

		// Insert new comment into the database
		_, err = db.ExecContext(r.Context(),
			`INSERT INTO comments (user_id, post_id, content, created_at) VALUES (?, ?, ?, ?)`,
			session.UserID, postID, content, time.Now(),
		)
		// Handle potential database errors
		if err != nil {
			errors.HandleHTTPError(w, http.StatusInternalServerError, "Не удалось сохранить комментарий")
			return
		}

		// Redirect back to the post page after successful comment creation
		http.Redirect(w, r, fmt.Sprintf("/posts/%s", postID), http.StatusSeeOther)
	}
}
