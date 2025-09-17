package forum

import (
	"database/sql"
	"encoding/json"
	"net/http"

	"src/internal/auth"
)

// ToggleLikeHandler handles adding or removing likes/dislikes.
func ToggleLikeHandler(db *sql.DB) http.HandlerFunc {
	return auth.WithJSON(func(w http.ResponseWriter, r *http.Request) error {
		if r.Method != http.MethodPost {
			return auth.HTTPError{Code: http.StatusMethodNotAllowed, Message: "method not allowed"}
		}

		cookie, err := r.Cookie("session_id")
		if err != nil {
			return auth.HTTPError{Code: http.StatusUnauthorized, Message: "unauthorized"}
		}

		sessionRepo := auth.NewSessionRepo(db)
		session, err := sessionRepo.GetSession(r.Context(), cookie.Value)
		if err != nil {
			return auth.HTTPError{Code: http.StatusUnauthorized, Message: "unauthorized"}
		}

		var input struct {
			TargetID   int    `json:"target_id"`
			TargetType string `json:"target_type"`
			Value      int    `json:"value"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			return auth.HTTPError{Code: http.StatusBadRequest, Message: "invalid input"}
		}

		if input.TargetType != "post" && input.TargetType != "comment" {
			return auth.HTTPError{Code: http.StatusBadRequest, Message: "invalid target type"}
		}
		if input.Value != 1 && input.Value != -1 {
			return auth.HTTPError{Code: http.StatusBadRequest, Message: "invalid value"}
		}

		// Check if like exists
		var existingID int
		err = db.QueryRowContext(r.Context(),
			`SELECT id FROM likes WHERE user_id = ? AND target_id = ? AND target_type = ?`,
			session.UserID, input.TargetID, input.TargetType).Scan(&existingID)
		if err == nil {
			// Update existing like
			_, err = db.ExecContext(r.Context(),
				`UPDATE likes SET value = ? WHERE id = ?`, input.Value, existingID)
		} else {
			// Create new like
			_, err = db.ExecContext(r.Context(),
				`INSERT INTO likes (user_id, target_id, target_type, value) VALUES (?, ?, ?, ?)`,
				session.UserID, input.TargetID, input.TargetType, input.Value)
		}
		if err != nil {
			return auth.HTTPError{Code: http.StatusInternalServerError, Message: "failed to toggle like"}
		}

		auth.WriteJSON(w, http.StatusOK, map[string]string{"message": "like toggled"})
		return nil
	})
}
