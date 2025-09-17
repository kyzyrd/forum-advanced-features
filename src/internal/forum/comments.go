package forum

import (
	"database/sql"
	"fmt"
	"net/http"
	"time"

	"src/internal/auth"
	"src/internal/errors"
	"src/internal/ui"
)

//--------------------------------------------------------------------------------------|

func CreateCommentHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			errors.HandleHTTPError(w, http.StatusMethodNotAllowed, "Метод не разрешён")
			return
		}

		// проверяем авторизацию
		cookie, err := r.Cookie("session_id")
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		sessionRepo := auth.NewSessionRepo(db)
		session, err := sessionRepo.GetSession(r.Context(), cookie.Value)
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		if err := r.ParseForm(); err != nil {
			errors.HandleHTTPError(w, http.StatusBadRequest, "Некорректные данные формы")
			return
		}

		postID := r.FormValue("post_id")
		content := ui.Sanitize(r.FormValue("content"))
		if postID == "" || content == "" {
			errors.HandleHTTPError(w, http.StatusBadRequest, "Требуются post_id и текст комментария")
			return
		}

		_, err = db.ExecContext(r.Context(),
			`INSERT INTO comments (user_id, post_id, content, created_at) VALUES (?, ?, ?, ?)`,
			session.UserID, postID, content, time.Now(),
		)
		if err != nil {
			errors.HandleHTTPError(w, http.StatusInternalServerError, "Не удалось сохранить комментарий")
			return
		}

		// редиректим обратно к посту
		http.Redirect(w, r, fmt.Sprintf("/posts/%s", postID), http.StatusSeeOther)
	}
}
