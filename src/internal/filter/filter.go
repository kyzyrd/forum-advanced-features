package filter

import (
	"database/sql"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"src/internal/auth"
	"src/internal/errormsg"
	"src/internal/middleware"
	"src/internal/models"
	"src/internal/posts"
	"src/internal/web"
	"strconv"
	"strings"
)

func GetPostsHndlr(db *sql.DB, tmpl *template.Template) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		userID, _ := r.Context().Value(auth.CtxKeyUserID{}).(int)
		filter := r.URL.Query().Get("filter")
		categoryIDStr := r.URL.Query().Get("category")
		limit, offset := web.GetLimitOffset(r)

		var query string
		var args []interface{}
		if categoryIDStr != "" {
			categoryID, err := strconv.Atoi(categoryIDStr)
			if err != nil {
				return "", nil, errormsg.HTTPError{
					Code:    http.StatusBadRequest,
					Message: "Invalid category ID",
				}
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

		rows, err := db.QueryContext(r.Context(), query, args...)
		if err != nil {
			return "", nil, errormsg.WrapError(err, http.StatusInternalServerError, "Failed to load posts")
		}
		defer rows.Close()

		var posts []models.PostWithDetails
		for rows.Next() {
			var p models.PostWithDetails
			var catIDs, catNames sql.NullString
			if err := rows.Scan(&p.ID, &p.UserID, &p.Title, &p.Body, &p.CreatedAt, &p.Username, &p.Likes, &p.Dislikes, &catIDs, &catNames); err != nil {
				return "", nil, errormsg.WrapError(err, http.StatusInternalServerError, "Failed to scan post")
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
			return "", nil, errormsg.WrapError(err, http.StatusInternalServerError, "Failed to iterate posts")
		}

		return "posts.html", map[string]any{
			"Posts":  posts,
			"Filter": filter,
		}, nil
	}
}

func GetCreatedPostsHndlr(db *sql.DB, tmpl *template.Template) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		userID, ok := r.Context().Value("user_id").(int)
		if !ok || userID == 0 {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusUnauthorized,
				Message: "Not authenticated",
			}
		}

		limit, offset := web.GetLimitOffset(r)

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
			return "", nil, fmt.Errorf("failed to load created posts: %w", errormsg.HTTPError{
				Code:    http.StatusInternalServerError,
				Message: "Database query failed",
			})
		}
		defer rows.Close()

		var posts []models.PostWithDetails
		for rows.Next() {
			var p models.PostWithDetails
			var catIDs, catNames sql.NullString
			if err := rows.Scan(&p.ID, &p.UserID, &p.Title, &p.Body, &p.CreatedAt, &p.Username, &p.Likes, &p.Dislikes, &catIDs, &catNames); err != nil {
				return "", nil, fmt.Errorf("failed to scan post: %w", errormsg.HTTPError{
					Code:    http.StatusInternalServerError,
					Message: "Database scan failed",
				})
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
			return "", nil, fmt.Errorf("failed to iterate posts: %w", errormsg.HTTPError{
				Code:    http.StatusInternalServerError,
				Message: "Database iteration failed",
			})
		}

		return "posts.html", map[string]any{
			"Posts":  posts,
			"Filter": "created",
		}, nil
	}
}

func GetLikedPostsHndlr(db *sql.DB, tmpl *template.Template) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		userID, ok := r.Context().Value(auth.CtxKeyUserID{}).(int)
		if !ok || userID == 0 {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusUnauthorized,
				Message: "Not authenticated",
			}
		}

		limit, offset := web.GetLimitOffset(r)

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
			return "", nil, errormsg.WrapError(err, http.StatusInternalServerError, "Failed to load liked posts")
		}
		defer rows.Close()

		var posts []models.PostWithDetails
		for rows.Next() {
			var p models.PostWithDetails
			var catIDs, catNames sql.NullString
			if err := rows.Scan(&p.ID, &p.UserID, &p.Title, &p.Body, &p.CreatedAt, &p.Username, &p.Likes, &p.Dislikes, &catIDs, &catNames); err != nil {
				return "", nil, errormsg.WrapError(err, http.StatusInternalServerError, "Failed to scan post")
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
			return "", nil, errormsg.WrapError(err, http.StatusInternalServerError, "Failed to iterate posts")
		}

		return "posts.html", map[string]any{
			"Posts":  posts,
			"Filter": "liked",
		}, nil
	}
}

func GetPostsByCategoryHndlr(db *sql.DB, ts *web.TemplateStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		categoryIDStr := r.URL.Query().Get("category_id")
		categoryID, err := strconv.Atoi(categoryIDStr)
		if err != nil {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusBadRequest,
				Message: "Invalid category ID",
			}
		}

		limit, offset := web.GetLimitOffset(r)
		repo := posts.NewDBRepo(db)

		posts, err := repo.GetPosts(r.Context(), 0, "", categoryID, limit, offset)
		if err != nil {
			log.Printf("Failed to load posts for category %d: %v", categoryID, err)
			return "", nil, err
		}

		return "posts.html", map[string]any{
			"Posts": posts,
		}, nil
	}
}
