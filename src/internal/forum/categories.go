package forum

import (
	"database/sql"
	"encoding/json"
	"net/http"

	"src/internal/auth"
	"src/internal/ui"
	"src/pkg/models"
)

// CreateCategoryHandler handles category creation (admin only, for simplicity).
func CreateCategoryHandler(db *sql.DB) http.HandlerFunc {
	return auth.WithJSON(func(w http.ResponseWriter, r *http.Request) error {
		if r.Method != http.MethodPost {
			return auth.HTTPError{Code: http.StatusMethodNotAllowed, Message: "method not allowed"}
		}

		cookie, err := r.Cookie("session_id")
		if err != nil {
			return auth.HTTPError{Code: http.StatusUnauthorized, Message: "unauthorized"}
		}

		sessionRepo := auth.NewSessionRepo(db)
		_, err = sessionRepo.GetSession(r.Context(), cookie.Value)
		if err != nil {
			return auth.HTTPError{Code: http.StatusUnauthorized, Message: "unauthorized"}
		}

		var input struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			return auth.HTTPError{Code: http.StatusBadRequest, Message: "invalid input"}
		}

		name := ui.Sanitize(input.Name)
		if name == "" {
			return auth.HTTPError{Code: http.StatusBadRequest, Message: "name is required"}
		}

		_, err = db.ExecContext(r.Context(),
			`INSERT INTO categories (name) VALUES (?)`, name)
		if err != nil {
			return auth.HTTPError{Code: http.StatusInternalServerError, Message: "failed to create category"}
		}

		auth.WriteJSON(w, http.StatusCreated, map[string]string{"message": "category created"})
		return nil
	})
}

// GetCategoriesHandler retrieves all categories.
func GetCategoriesHandler(db *sql.DB) http.HandlerFunc {
	return auth.WithJSON(func(w http.ResponseWriter, r *http.Request) error {
		if r.Method != http.MethodGet {
			return auth.HTTPError{Code: http.StatusMethodNotAllowed, Message: "method not allowed"}
		}

		rows, err := db.QueryContext(r.Context(), `SELECT id, name FROM categories`)
		if err != nil {
			return auth.HTTPError{Code: http.StatusInternalServerError, Message: "failed to fetch categories"}
		}
		defer rows.Close()

		var categories []models.Category
		for rows.Next() {
			var c models.Category
			if err := rows.Scan(&c.ID, &c.Name); err != nil {
				return auth.HTTPError{Code: http.StatusInternalServerError, Message: "failed to scan category"}
			}
			categories = append(categories, c)
		}

		auth.WriteJSON(w, http.StatusOK, categories)
		return nil
	})
}
