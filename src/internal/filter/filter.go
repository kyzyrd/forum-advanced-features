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

// GetPostsHandler returns an HTTP handler that retrieves and displays posts with optional filtering.
func GetPostsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Only allow GET requests
		if r.Method != http.MethodGet {
			errors.HandleHTTPError(w, http.StatusMethodNotAllowed, "Метод не разрешён")
			return
		}

		// Build the base query
		query := `
			SELECT p.id, p.user_id, p.title, p.body, p.created_at, u.username,
			       COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 END), 0) AS likes,
			       COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 END), 0) AS dislikes
			FROM posts p
			JOIN users u ON p.user_id = u.id
			LEFT JOIN likes l ON p.id = l.target_id AND l.target_type = 'post'
		`
		// Initialize slices for query conditions and arguments
		var args []interface{}
		var conditions []string

		// Apply filters based on query parameters
		if categoryID := r.URL.Query().Get("category_id"); categoryID != "" {
			query += ` JOIN post_categories pc ON p.id = pc.post_id`
			conditions = append(conditions, `pc.category_id = ?`)
			args = append(args, categoryID)
		}
		// Date range filtering
		if startDate := r.URL.Query().Get("start_date"); startDate != "" {
			conditions = append(conditions, `p.created_at >= ?`)
			args = append(args, startDate)
		}
		// End date filtering
		if endDate := r.URL.Query().Get("end_date"); endDate != "" {
			conditions = append(conditions, `p.created_at <= ?`)
			args = append(args, endDate)
		}
		// Likes filtering
		if likes := r.URL.Query().Get("likes"); likes == "positive" {
			conditions = append(conditions, `l.value = 1`)
		}
		// Dislikes filtering
		if len(conditions) > 0 {
			query += ` WHERE ` + strings.Join(conditions, " AND ")
		}

		// Finalize the query with grouping, ordering, and limiting
		query += ` GROUP BY p.id ORDER BY p.created_at DESC LIMIT 20`

		// Execute the query
		rows, err := db.QueryContext(r.Context(), query, args...)
		// Handle query execution errors
		if err != nil {
			errors.HandleHTTPError(w, http.StatusInternalServerError, "Не удалось загрузить посты")
			return
		}
		defer rows.Close()

		// Parse the results
		var posts []models.PostWithDetails
		for rows.Next() {
			// Scan post data
			var p models.PostWithDetails
			if err := rows.Scan(&p.ID, &p.UserID, &p.Title, &p.Body, &p.CreatedAt,
				&p.Username, &p.Likes, &p.Dislikes); err != nil {
				errors.HandleHTTPError(w, http.StatusInternalServerError, "Ошибка при чтении постов")
				return
			}

			// Fetch categories for the post
			catRows, err := db.QueryContext(r.Context(), `
				SELECT c.id, c.name
				FROM categories c
				JOIN post_categories pc ON pc.category_id = c.id
				WHERE pc.post_id = ?`, p.ID)
			// If there's an error fetching categories, we log it but continue
			// since categories are not critical for displaying the post.
			if err == nil {
				for catRows.Next() {
					// Scan category data
					var c models.Category
					if err := catRows.Scan(&c.ID, &c.Name); err == nil {
						p.Categories = append(p.Categories, c)
					}
				}
				catRows.Close()
			}

			// Append the post to the list
			posts = append(posts, p)
		}
		// Check for errors from iterating over rows.
		if err := rows.Err(); err != nil {
			errors.HandleHTTPError(w, http.StatusInternalServerError, "Ошибка при загрузке постов")
			return
		}

		// Render the posts using the template
		ui.RenderTemplate(w, "posts.html", map[string]any{
			"Posts": posts,
		})
	}
}
