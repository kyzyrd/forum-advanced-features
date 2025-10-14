package filter

import (
	"database/sql"
	"fmt"
	"html/template"
	"net/http"
	"src/internal/errormsg"
	"src/internal/middleware"
	"src/internal/models"
	"src/internal/security"
	"src/internal/web"
	"strconv"
	"strings"
)

//--------------------------------------------------------------------------------------|
// GetPostsHndlr — Retrieves posts with pagination and optional filters
//--------------------------------------------------------------------------------------|

func GetPostsHndlr(db *sql.DB, tmpl *template.Template, csrfStore *security.CSRFStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		userID, _ := r.Context().Value("user_id").(int) // Get user ID
		filter := r.URL.Query().Get("filter")           // Get filter
		categoryIDStr := r.URL.Query().Get("category")  // Get category ID
		limit, offset := web.GetLimitOffset(r)          // Get limit and offset

		// Build the query
		var query string
		var args []interface{}
		if categoryIDStr != "" {
			categoryID, err := strconv.Atoi(categoryIDStr)
			if err != nil {
				return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid category ID"}
			}
			query = `
                     SELECT p.id, p.user_id, p.title, p.body, p.created_at, u.username,
                            COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 END), 0) AS likes,
                            COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 END), 0) AS dislikes,
                            GROUP_CONCAT(c.id) AS category_ids,
                            GROUP_CONCAT(c.name) AS category_names
                     FROM posts p
                     JOIN users u ON p.user_id = u.id
                     JOIN post_categories pc ON p.id = pc.post_id
                     JOIN categories c ON pc.category_id = c.id
                     LEFT JOIN likes l ON l.target_id = p.id AND l.target_type = 'post'
                     WHERE pc.category_id = ?
                     GROUP BY p.id
                     ORDER BY p.created_at DESC
                     LIMIT ? OFFSET ?
                 `
			args = []interface{}{categoryID, limit, offset}
		} else if filter == "created" && userID != 0 {
			query = `
                     SELECT p.id, p.user_id, p.title, p.body, p.created_at, u.username,
                            COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 END), 0) AS likes,
                            COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 END), 0) AS dislikes,
                            GROUP_CONCAT(c.id) AS category_ids,
                            GROUP_CONCAT(c.name) AS category_names
                     FROM posts p
                     JOIN users u ON p.user_id = u.id
                     LEFT JOIN post_categories pc ON p.id = pc.post_id
                     LEFT JOIN categories c ON pc.category_id = c.id
                     LEFT JOIN likes l ON l.target_id = p.id AND l.target_type = 'post'
                     WHERE p.user_id = ?
                     GROUP BY p.id
                     ORDER BY p.created_at DESC
                     LIMIT ? OFFSET ?
                 `
			args = []interface{}{userID, limit, offset}
		} else if filter == "liked" && userID != 0 {
			query = `
                     SELECT p.id, p.user_id, p.title, p.body, p.created_at, u.username,
                            COALESCE(SUM(CASE WHEN l2.value = 1 THEN 1 END), 0) AS likes,
                            COALESCE(SUM(CASE WHEN l2.value = -1 THEN 1 END), 0) AS dislikes,
                            GROUP_CONCAT(c.id) AS category_ids,
                            GROUP_CONCAT(c.name) AS category_names
                     FROM posts p
                     JOIN users u ON p.user_id = u.id
                     JOIN likes l ON l.target_id = p.id AND l.target_type = 'post' AND l.user_id = ? AND l.value = 1
                     LEFT JOIN post_categories pc ON p.id = pc.post_id
                     LEFT JOIN categories c ON pc.category_id = c.id
                     LEFT JOIN likes l2 ON l2.target_id = p.id AND l2.target_type = 'post'
                     GROUP BY p.id
                     ORDER BY p.created_at DESC
                     LIMIT ? OFFSET ?
                 `
			args = []interface{}{userID, limit, offset}
		} else {
			query = `
                     SELECT p.id, p.user_id, p.title, p.body, p.created_at, u.username,
                            COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 END), 0) AS likes,
                            COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 END), 0) AS dislikes,
                            GROUP_CONCAT(c.id) AS category_ids,
                            GROUP_CONCAT(c.name) AS category_names
                     FROM posts p
                     JOIN users u ON p.user_id = u.id
                     LEFT JOIN post_categories pc ON p.id = pc.post_id
                     LEFT JOIN categories c ON pc.category_id = c.id
                     LEFT JOIN likes l ON l.target_id = p.id AND l.target_type = 'post'
                     GROUP BY p.id
                     ORDER BY p.created_at DESC
                     LIMIT ? OFFSET ?
                 `
			args = []interface{}{limit, offset}
		}

		// Execute the query
		rows, err := db.QueryContext(r.Context(), query, args...)
		if err != nil {
			return "", nil, fmt.Errorf("failed to load posts: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database query failed"})
		}
		defer rows.Close()

		// Fetch the posts
		var posts []models.PostWithDetails
		for rows.Next() {
			var p models.PostWithDetails
			var catIDs, catNames sql.NullString
			if err := rows.Scan(&p.ID, &p.UserID, &p.Title, &p.Body, &p.CreatedAt, &p.Username, &p.Likes, &p.Dislikes, &catIDs, &catNames); err != nil {
				return "", nil, fmt.Errorf("failed to scan post: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database scan failed"})
			}
			if catIDs.Valid && catNames.Valid {
				ids := strings.Split(catIDs.String, ",")
				names := strings.Split(catNames.String, ",")
				for i, id := range ids {
					if id != "" {
						catID, _ := strconv.Atoi(id)
						p.Categories = append(p.Categories, models.Category{ID: catID, Name: names[i]})
					}
				}
			}
			posts = append(posts, p)
		}
		if err := rows.Err(); err != nil {
			return "", nil, fmt.Errorf("failed to iterate posts: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database iteration failed"})
		}

		// Load categories
		var categories []models.Category
		rows, err = db.QueryContext(r.Context(), `SELECT id, name FROM categories`)
		if err != nil {
			return "", nil, fmt.Errorf("failed to load categories: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database query failed"})
		}
		defer rows.Close()
		for rows.Next() {
			var c models.Category
			if err := rows.Scan(&c.ID, &c.Name); err != nil {
				return "", nil, fmt.Errorf("failed to scan category: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database scan failed"})
			}
			categories = append(categories, c)
		}

		// Generate a CSRF token
		token, err := csrfStore.GenerateCSRF(w,r)
		if err != nil {
			return "", nil, fmt.Errorf("failed to generate CSRF token: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "CSRF generation failed"})
		}

		// Check if the user is an admin
		isAdmin := false
		if userID != 0 {
			db.QueryRowContext(r.Context(), `SELECT role = 'admin' FROM users WHERE id = ?`, userID).Scan(&isAdmin)
		}

		// Pass the data to the template
		return "posts.html", map[string]any{
			"Posts":          posts,
			"Categories":     categories,
			"CSRFToken":      token,
			"FilterType":     filter,
			"FilterCategory": categoryIDStr,
			"UserID":         userID,
			"IsAdmin":        isAdmin,
		}, nil
	}
}

//--------------------------------------------------------------------------------------|
// GetCreatedPostsHndlr handles GET requests to filter posts created by
// the logged-in user
//--------------------------------------------------------------------------------------|

func GetCreatedPostsHndlr(db *sql.DB, tmpl *template.Template, csrfStore *security.CSRFStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		userID, ok := r.Context().Value("user_id").(int) // get the user_id from the context
		if !ok || userID == 0 {
			return "", nil, errormsg.HTTPError{Code: http.StatusUnauthorized, Message: "Not authenticated"}
		}

		limit, offset := web.GetLimitOffset(r) // get the limit and offset from the request

		// Query the database
		query := `
                 SELECT p.id, p.user_id, p.title, p.body, p.created_at, u.username,
                        COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 END), 0) AS likes,
                        COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 END), 0) AS dislikes,
                        GROUP_CONCAT(c.id) AS category_ids,
                        GROUP_CONCAT(c.name) AS category_names
                 FROM posts p
                 JOIN users u ON p.user_id = u.id
                 LEFT JOIN post_categories pc ON p.id = pc.post_id
                 LEFT JOIN categories c ON pc.category_id = c.id
                 LEFT JOIN likes l ON l.target_id = p.id AND l.target_type = 'post'
                 WHERE p.user_id = ?
                 GROUP BY p.id
                 ORDER BY p.created_at DESC
                 LIMIT ? OFFSET ?
             `
		rows, err := db.QueryContext(r.Context(), query, userID, limit, offset)
		if err != nil {
			return "", nil, fmt.Errorf("failed to load created posts: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database query failed"})
		}
		defer rows.Close()

		// Load posts
		var posts []models.PostWithDetails
		for rows.Next() {
			var p models.PostWithDetails
			var catIDs, catNames sql.NullString
			if err := rows.Scan(&p.ID, &p.UserID, &p.Title, &p.Body, &p.CreatedAt, &p.Username, &p.Likes, &p.Dislikes, &catIDs, &catNames); err != nil {
				return "", nil, fmt.Errorf("failed to scan post: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database scan failed"})
			}
			if catIDs.Valid && catNames.Valid {
				ids := strings.Split(catIDs.String, ",")
				names := strings.Split(catNames.String, ",")
				for i, id := range ids {
					if id != "" {
						catID, _ := strconv.Atoi(id)
						p.Categories = append(p.Categories, models.Category{ID: catID, Name: names[i]})
					}
				}
			}
			posts = append(posts, p)
		}
		if err := rows.Err(); err != nil {
			return "", nil, fmt.Errorf("failed to iterate posts: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database iteration failed"})
		}

		// Generate a CSRF token
		token, err := csrfStore.GenerateCSRF(w,r)
		if err != nil {
			return "", nil, fmt.Errorf("failed to generate CSRF token: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "CSRF generation failed"})
		}

		// Pass the data to the template
		return "posts.html", map[string]any{
			"Posts":     posts,
			"CSRFToken": token,
			"Filter":    "created",
		}, nil
	}
}

//--------------------------------------------------------------------------------------|
// GetLikedPostsHndlr handles GET requests to filter posts liked by the logged-in user
//--------------------------------------------------------------------------------------|

func GetLikedPostsHndlr(db *sql.DB, tmpl *template.Template, csrfStore *security.CSRFStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		userID, ok := r.Context().Value("user_id").(int) // get the user_id from the context
		if !ok || userID == 0 {
			return "", nil, errormsg.HTTPError{Code: http.StatusUnauthorized, Message: "Not authenticated"}
		}

		limit, offset := web.GetLimitOffset(r) // get the limit and offset from the request

		// Query the database
		query := `
                 SELECT p.id, p.user_id, p.title, p.body, p.created_at, u.username,
                        COALESCE(SUM(CASE WHEN l2.value = 1 THEN 1 END), 0) AS likes,
                        COALESCE(SUM(CASE WHEN l2.value = -1 THEN 1 END), 0) AS dislikes,
                        GROUP_CONCAT(c.id) AS category_ids,
                        GROUP_CONCAT(c.name) AS category_names
                 FROM posts p
                 JOIN users u ON p.user_id = u.id
                 JOIN likes l ON l.target_id = p.id AND l.target_type = 'post' AND l.user_id = ? AND l.value = 1
                 LEFT JOIN post_categories pc ON p.id = pc.post_id
                 LEFT JOIN categories c ON pc.category_id = c.id
                 LEFT JOIN likes l2 ON l2.target_id = p.id AND l2.target_type = 'post'
                 GROUP BY p.id
                 ORDER BY p.created_at DESC
                 LIMIT ? OFFSET ?
             `
		rows, err := db.QueryContext(r.Context(), query, userID, limit, offset)
		if err != nil {
			return "", nil, fmt.Errorf("failed to load liked posts: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database query failed"})
		}
		defer rows.Close()

		// Load posts
		var posts []models.PostWithDetails
		for rows.Next() {
			var p models.PostWithDetails
			var catIDs, catNames sql.NullString
			if err := rows.Scan(&p.ID, &p.UserID, &p.Title, &p.Body, &p.CreatedAt, &p.Username, &p.Likes, &p.Dislikes, &catIDs, &catNames); err != nil {
				return "", nil, fmt.Errorf("failed to scan post: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database scan failed"})
			}
			if catIDs.Valid && catNames.Valid {
				ids := strings.Split(catIDs.String, ",")
				names := strings.Split(catNames.String, ",")
				for i, id := range ids {
					if id != "" {
						catID, _ := strconv.Atoi(id)
						p.Categories = append(p.Categories, models.Category{ID: catID, Name: names[i]})
					}
				}
			}
			posts = append(posts, p)
		}
		if err := rows.Err(); err != nil {
			return "", nil, fmt.Errorf("failed to iterate posts: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database iteration failed"})
		}

		// Generate a CSRF token
		token, err := csrfStore.GenerateCSRF(w,r)
		if err != nil {
			return "", nil, fmt.Errorf("failed to generate CSRF token: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "CSRF generation failed"})
		}

		// Pass the data to the template
		return "posts.html", map[string]any{
			"Posts":     posts,
			"CSRFToken": token,
			"Filter":    "liked",
		}, nil
	}
}
