package likes

import (
	"database/sql"
	"net/http"

	"src/internal/auth"
	"src/internal/errors"
)

//--------------------------------------------------------------------------------------|

// ToggleLikeHandler handles liking or disliking a post or comment.
func ToggleLikeHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Only allow POST method for toggling likes/dislikes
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
		targetID := r.FormValue("target_id")
		targetType := r.FormValue("target_type")
		value := r.FormValue("value") // "1" или "-1"

		// Validate input
		if targetID == "" || targetType == "" || value == "" {
			errors.HandleHTTPError(w, http.StatusBadRequest, "Требуются target_id, target_type и value")
			return
		}

		// Insert or update like/dislike in the database
		_, err = db.ExecContext(r.Context(),
			`INSERT INTO likes (user_id, target_id, target_type, value)
             VALUES (?, ?, ?, ?)
             ON CONFLICT(user_id, target_id, target_type)
             DO UPDATE SET value = excluded.value`,
			session.UserID, targetID, targetType, value,
		)
		// Handle potential database errors
		if err != nil {
			errors.HandleHTTPError(w, http.StatusInternalServerError, "Не удалось сохранить лайк/дизлайк")
			return
		}

		// Redirect back to the target page after successful like/dislike toggle
		http.Redirect(w, r, "/posts/"+targetID, http.StatusSeeOther)
	}
}
