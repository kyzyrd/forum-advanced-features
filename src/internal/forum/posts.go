package forum

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	"src/internal/auth"
	"src/internal/ui"
	"src/pkg/models"
)

//--------------------------------------------------------------------------------------|

func CreatePostHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		// Authenticate user from session cookie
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

		// Parse request
		var input struct {
			Title string `json:"title"`
			Body  string `json:"body"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, "invalid input", http.StatusBadRequest)
			return
		}

		// Sanitize body
		cleanBody := ui.Sanitize(input.Body)

		// Insert into DB
		res, err := db.ExecContext(r.Context(),
			`INSERT INTO posts (user_id, title, body, created_at) VALUES (?, ?, ?, ?)`,
			session.UserID, input.Title, cleanBody, time.Now(),
		)
		if err != nil {
			http.Error(w, "failed to insert post", http.StatusInternalServerError)
			return
		}

		id, _ := res.LastInsertId()
		post := models.Post{
			ID:        int(id),
			UserID:    session.UserID,
			Title:     input.Title,
			Body:      cleanBody,
			CreatedAt: time.Now(),
		}

		// Respond JSON
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(post)
	}
}
