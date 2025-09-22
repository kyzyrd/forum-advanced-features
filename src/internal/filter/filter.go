package filter

import (
	"database/sql"
	"net/http"
	"strings"

	"src/internal/errors"
	"src/internal/ui"
	"src/pkg/models"
)

// --------------------------------------------------------------------------------------|

func GetPostsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			errors.HandleHTTPError(w, http.StatusMethodNotAllowed, "Метод не разрешён")
			return
		}

		query := `
			SELECT p.id, p.user_id, p.title, p.body, p.created_at, u.username,
			       COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 END), 0) AS likes,
			       COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 END), 0) AS dislikes
			FROM posts p
			JOIN users u ON p.user_id = u.id
			LEFT JOIN likes l ON p.id = l.target_id AND l.target_type = 'post'
		`
		var args []interface{}
		var conditions []string

		if categoryID := r.URL.Query().Get("category_id"); categoryID != "" {
			query += ` JOIN post_categories pc ON p.id = pc.post_id`
			conditions = append(conditions, `pc.category_id = ?`)
			args = append(args, categoryID)
		}
		if startDate := r.URL.Query().Get("start_date"); startDate != "" {
			conditions = append(conditions, `p.created_at >= ?`)
			args = append(args, startDate)
		}
		if endDate := r.URL.Query().Get("end_date"); endDate != "" {
			conditions = append(conditions, `p.created_at <= ?`)
			args = append(args, endDate)
		}
		if likes := r.URL.Query().Get("likes"); likes == "positive" {
			conditions = append(conditions, `l.value = 1`)
		}

		if len(conditions) > 0 {
			query += ` WHERE ` + strings.Join(conditions, " AND ")
		}

		query += ` GROUP BY p.id ORDER BY p.created_at DESC LIMIT 20`

		rows, err := db.QueryContext(r.Context(), query, args...)
		if err != nil {
			errors.HandleHTTPError(w, http.StatusInternalServerError, "Не удалось загрузить посты")
			return
		}
		defer rows.Close()

		var posts []models.PostWithDetails
		for rows.Next() {
			var p models.PostWithDetails
			if err := rows.Scan(&p.ID, &p.UserID, &p.Title, &p.Body, &p.CreatedAt,
				&p.Username, &p.Likes, &p.Dislikes); err != nil {
				errors.HandleHTTPError(w, http.StatusInternalServerError, "Ошибка при чтении постов")
				return
			}

			catRows, err := db.QueryContext(r.Context(), `
				SELECT c.id, c.name
				FROM categories c
				JOIN post_categories pc ON pc.category_id = c.id
				WHERE pc.post_id = ?`, p.ID)
			if err == nil {
				for catRows.Next() {
					var c models.Category
					if err := catRows.Scan(&c.ID, &c.Name); err == nil {
						p.Categories = append(p.Categories, c)
					}
				}
				catRows.Close()
			}

			posts = append(posts, p)
		}
		if err := rows.Err(); err != nil {
			errors.HandleHTTPError(w, http.StatusInternalServerError, "Ошибка при загрузке постов")
			return
		}

		ui.RenderTemplate(w, "posts.html", map[string]any{
			"Posts": posts,
		})
	}
}
