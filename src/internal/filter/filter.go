package filter

import (
	"database/sql"
	"html/template"
	"net/http"
	"strings"

	"src/internal/errors"
	"src/internal/ui"
	"src/pkg/models"
)

//--------------------------------------------------------------------------------------|

var postsTmpl = template.Must(template.ParseFiles(
	"internal/ui/templates/base.html",
	"internal/ui/templates/posts.html",
))

//--------------------------------------------------------------------------------------|

func GetPostsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			errors.HandleHTTPError(w, http.StatusMethodNotAllowed, "Метод не разрешён")
			return
		}

		query := `SELECT p.id, p.user_id, p.title, p.body, p.created_at, u.username
                  FROM posts p JOIN users u ON p.user_id = u.id`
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
			query += ` LEFT JOIN likes l ON p.id = l.target_id AND l.target_type = 'post'`
			conditions = append(conditions, `l.value = 1`)
		}

		if len(conditions) > 0 {
			query += ` WHERE ` + strings.Join(conditions, " AND ")
		}

		query += ` ORDER BY p.created_at DESC LIMIT 20`

		rows, err := db.QueryContext(r.Context(), query, args...)
		if err != nil {
			errors.HandleHTTPError(w, http.StatusInternalServerError, "Не удалось загрузить посты")
			return
		}
		defer rows.Close()

		var posts []models.PostWithUser
		for rows.Next() {
			var p models.PostWithUser
			if err := rows.Scan(&p.ID, &p.UserID, &p.Title, &p.Body, &p.CreatedAt, &p.Username); err != nil {
				errors.HandleHTTPError(w, http.StatusInternalServerError, "Ошибка при чтении постов")
				return
			}
			posts = append(posts, p)
		}
		if err := rows.Err(); err != nil {
			errors.HandleHTTPError(w, http.StatusInternalServerError, "Ошибка при загрузке постов")
			return
		}

		ui.RenderTemplate(w, "posts.html", map[string]interface{}{
			"Posts": posts,
		})
	}
}
