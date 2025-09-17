package filter

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"

	"src/internal/auth"
	"src/pkg/models"
)

// GetPostsHandler retrieves posts with filtering by category, date, or likes.
func GetPostsHandler(db *sql.DB) http.HandlerFunc {
	return auth.WithJSON(func(w http.ResponseWriter, r *http.Request) error {
		if r.Method != http.MethodGet {
			return auth.HTTPError{Code: http.StatusMethodNotAllowed, Message: "method not allowed"}
		}

		query := `SELECT p.id, p.user_id, p.title, p.body, p.created_at, u.username
			FROM posts p JOIN users u ON p.user_id = u.id`
		var args []interface{}
		var conditions []string

		// Filter by category
		if categoryID := r.URL.Query().Get("category_id"); categoryID != "" {
			query += ` JOIN post_categories pc ON p.id = pc.post_id`
			conditions = append(conditions, `pc.category_id = ?`)
			args = append(args, categoryID)
		}

		// Filter by date range
		if startDate := r.URL.Query().Get("start_date"); startDate != "" {
			conditions = append(conditions, `p.created_at >= ?`)
			args = append(args, startDate)
		}
		if endDate := r.URL.Query().Get("end_date"); endDate != "" {
			conditions = append(conditions, `p.created_at <= ?`)
			args = append(args, endDate)
		}

		// Filter by likes (e.g., posts with positive likes)
		if likes := r.URL.Query().Get("likes"); likes == "positive" {
			query += ` LEFT JOIN likes l ON p.id = l.target_id AND l.target_type = 'post'`
			conditions = append(conditions, `l.value = 1`)
		}

		if len(conditions) > 0 {
			query += ` WHERE ` + strings.Join(conditions, " AND ")
		}

		// Pagination
		limit := 10
		if l := r.URL.Query().Get("limit"); l != "" {
			fmt.Sscanf(l, "%d", &limit)
		}
		offset := 0
		if o := r.URL.Query().Get("offset"); o != "" {
			fmt.Sscanf(o, "%d", &offset)
		}
		query += ` LIMIT ? OFFSET ?`
		args = append(args, limit, offset)

		rows, err := db.QueryContext(r.Context(), query, args...)
		if err != nil {
			return auth.HTTPError{Code: http.StatusInternalServerError, Message: "failed to fetch posts"}
		}
		defer rows.Close()

		var posts []models.Post
		for rows.Next() {
			var p models.Post
			var username string
			if err := rows.Scan(&p.ID, &p.UserID, &p.Title, &p.Body, &p.CreatedAt, &username); err != nil {
				return auth.HTTPError{Code: http.StatusInternalServerError, Message: "failed to scan post"}
			}
			posts = append(posts, p)
		}

		auth.WriteJSON(w, http.StatusOK, posts)
		return nil
	})
}
