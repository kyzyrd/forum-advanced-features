package posts

import (
	"database/sql"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"src/internal/errormsg"
	"src/internal/middleware"
	"src/internal/models"
	"src/internal/security"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|
// Constants and Types
//--------------------------------------------------------------------------------------|

// const (
// maxTitleLength = 200  // Maximum characters for post title
// maxBodyLength  = 3000 // Maximum chracters for post body
// maxPostsAtOnce = 20   // limit for post pagination
// )

type PostView struct {
	models.Post                   // Embeds the base Post model
	Username    string            // Author's username
	Likes       int               // Number of likes
	Dislikes    int               // Number of dislikes
	Categories  []models.Category // Associated categories
}

type CommentView struct {
	models.Comment                // Embeds the base Comment model
	Username       string         // Commenter's username
	Likes          int            // Number of likes
	Dislikes       int            // Number of dislikes
	Children       []*CommentView // Nested replies
}

//--------------------------------------------------------------------------------------|
// CreatePostHndlr — Handles post creation
//--------------------------------------------------------------------------------------|

func CreatePostHndlr(db *sql.DB, tmpl *template.Template, csrfStore *security.CSRFStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		if r.Method == http.MethodGet {
			// Fetch categories for form
			rows, err := db.QueryContext(r.Context(), `SELECT id, name FROM categories`)
			if err != nil {
				return "", nil, fmt.Errorf("failed to fetch categories: %w", err)
			}
			defer rows.Close()
			var categories []models.Category
			for rows.Next() {
				var cat models.Category
				if err := rows.Scan(&cat.ID, &cat.Name); err != nil {
					return "", nil, fmt.Errorf("failed to scan category: %w", err)
				}
				categories = append(categories, cat)
			}

			token, err := csrfStore.GenerateCSRF()
			if err != nil {
				return "", nil, fmt.Errorf("failed to generate CSRF token: %w", err)
			}

			userID, ok := r.Context().Value("user_id").(int)
			if !ok {
				userID = 0
			}
			var isAdmin bool
			if userID != 0 {
				err := db.QueryRowContext(r.Context(), `SELECT role = 'admin' FROM users WHERE id = ?`, userID).Scan(&isAdmin)
				if err != nil {
					return "", nil, fmt.Errorf("failed to check admin role: %w", err)
				}
			}

			return "create_post.html", map[string]any{
				"Categories": categories,
				"CSRFToken":  token,
				"UserID":     userID,
				"IsAdmin":    isAdmin,
			}, nil
		}

		if r.Method != http.MethodPost {
			return "", nil, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"}
		}

		if err := r.ParseForm(); err != nil {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid form data"}
		}

		// Validate CSRF token
		token := r.FormValue("csrf_token")
		if !csrfStore.ValidateCSRF(token) {
			return "", nil, errormsg.HTTPError{Code: http.StatusForbidden, Message: "Invalid CSRF token"}
		}

		ts, err := web.NewTemplateStore(os.Getenv("TEMPLATE_DIR"))
		if err != nil {
			log.Fatalf("Failed to initialize TemplateStore: %v", err)
		}

		title := ts.Sanitize(r.FormValue("title"))
		body := ts.Sanitize(r.FormValue("body"))
		if title == "" || body == "" {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Title and body are required"}
		}

		userID, _ := r.Context().Value("user_id").(int)
		if userID == 0 {
			return "", nil, errormsg.HTTPError{Code: http.StatusUnauthorized, Message: "Not authenticated"}
		}

		// Insert post
		result, err := db.ExecContext(r.Context(),
			`INSERT INTO posts (user_id, title, body, created_at) VALUES (?, ?, ?, ?)`,
			userID, title, body, time.Now())
		if err != nil {
			return "", nil, fmt.Errorf("failed to create post: %w", err)
		}

		postID, err := result.LastInsertId()
		if err != nil {
			return "", nil, fmt.Errorf("failed to get post ID: %w", err)
		}

		// Insert categories
		categoryIDs := r.Form["categories"]
		for _, catIDStr := range categoryIDs {
			catID, err := strconv.Atoi(catIDStr)
			if err != nil {
				continue // Skip invalid category IDs
			}
			_, err = db.ExecContext(r.Context(),
				`INSERT INTO post_categories (post_id, category_id) VALUES (?, ?)`,
				postID, catID)
			if err != nil {
				// Log error but continue to allow partial category assignment
				fmt.Printf("failed to assign category %d to post %d: %v\n", catID, postID, err)
			}
		}

		http.Redirect(w, r, "/posts", http.StatusSeeOther)
		return "", nil, nil
	}
}

//--------------------------------------------------------------------------------------|
// GetPostsHndlr — Retrieves posts with pagination and optional filters
//--------------------------------------------------------------------------------------|

func GetPostsHndlr(db *sql.DB, tmpl *template.Template, csrfStore *security.CSRFStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		userID, _ := r.Context().Value("user_id").(int)
		filter := r.URL.Query().Get("filter")
		categoryIDStr := r.URL.Query().Get("category")
		limit, offset := web.GetLimitOffset(r)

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

		rows, err := db.QueryContext(r.Context(), query, args...)
		if err != nil {
			return "", nil, fmt.Errorf("failed to load posts: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database query failed"})
		}
		defer rows.Close()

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

		token, err := csrfStore.GenerateCSRF()
		if err != nil {
			return "", nil, fmt.Errorf("failed to generate CSRF token: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "CSRF generation failed"})
		}

		isAdmin := false
		if userID != 0 {
			db.QueryRowContext(r.Context(), `SELECT role = 'admin' FROM users WHERE id = ?`, userID).Scan(&isAdmin)
		}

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
// GetPostByIDHndlr — Retrieves a single post and builds its comment tree
//--------------------------------------------------------------------------------------|

func GetPostByIDHndlr(db *sql.DB, tmpl *template.Template, csrfStore *security.CSRFStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		if r.Method != http.MethodGet {
			return "", nil, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"}
		}
		idStr := strings.TrimPrefix(r.URL.Path, "/posts/")
		id, err := strconv.Atoi(idStr)
		if err != nil {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid post ID"}
		}

		// Fetch post with details
		var post models.PostWithDetails
		err = db.QueryRowContext(r.Context(),
			`SELECT p.id, p.user_id, p.title, p.body, p.created_at, u.username,
				COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 ELSE 0 END), 0) AS likes,
				COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 ELSE 0 END), 0) AS dislikes
			FROM posts p
			JOIN users u ON p.user_id = u.id
			LEFT JOIN likes l ON l.target_id = p.id AND l.target_type = 'post'
			WHERE p.id = ?
			GROUP BY p.id`, id).Scan(
			&post.ID, &post.UserID, &post.Title, &post.Body, &post.CreatedAt, &post.Username,
			&post.Likes, &post.Dislikes)
		if err == sql.ErrNoRows {
			return "", nil, errormsg.HTTPError{Code: http.StatusNotFound, Message: "Post not found"}
		}
		if err != nil {
			return "", nil, fmt.Errorf("failed to fetch post: %w", err)
		}

		// Fetch categories
		rows, err := db.QueryContext(r.Context(),
			`SELECT c.id, c.name
			FROM categories c
			JOIN post_categories pc ON c.id = pc.category_id
			WHERE pc.post_id = ?`, id)
		if err != nil {
			return "", nil, fmt.Errorf("failed to fetch categories: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var cat models.Category
			if err := rows.Scan(&cat.ID, &cat.Name); err != nil {
				return "", nil, fmt.Errorf("failed to scan category: %w", err)
			}
			post.Categories = append(post.Categories, cat)
		}

		// Fetch comments with details
		rows, err = db.QueryContext(r.Context(),
			`SELECT c.id, c.post_id, c.user_id, c.parent_id, c.content, c.created_at, u.username,
				COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 ELSE 0 END), 0) AS likes,
				COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 ELSE 0 END), 0) AS dislikes
			FROM comments c
			JOIN users u ON c.user_id = u.id
			LEFT JOIN likes l ON l.target_id = c.id AND l.target_type = 'comment'
			WHERE c.post_id = ?
			GROUP BY c.id
			ORDER BY c.created_at`, id)
		if err != nil {
			return "", nil, fmt.Errorf("failed to fetch comments: %w", err)
		}
		defer rows.Close()

		var flatComments []CommentView
		for rows.Next() {
			var c CommentView
			var parentID sql.NullInt64
			if err := rows.Scan(&c.ID, &c.PostID, &c.UserID, &parentID, &c.Content, &c.CreatedAt, &c.Username, &c.Likes, &c.Dislikes); err != nil {
				return "", nil, fmt.Errorf("failed to scan comment: %w", err)
			}
			if parentID.Valid {
				c.ParentID = &c.ID // Set ParentID if valid
			} else {
				c.ParentID = nil
			}
			flatComments = append(flatComments, c)
		}
		if err := rows.Err(); err != nil {
			return "", nil, fmt.Errorf("error iterating comments: %w", err)
		}

		// Build rooted comment tree
		comments := buildCommentTree(flatComments)

		// Generate CSRF token
		token, err := csrfStore.GenerateCSRF()
		if err != nil {
			return "", nil, fmt.Errorf("failed to generate CSRF token: %w", err)
		}

		userID, _ := r.Context().Value("user_id").(int)
		var isAdmin bool
		if userID != 0 {
			db.QueryRowContext(r.Context(), `SELECT role = 'admin' FROM users WHERE id = ?`, userID).Scan(&isAdmin)
		}

		return "post.html", map[string]any{
			"Post":      post,
			"Comments":  comments,
			"CSRFToken": token,
			"UserID":    userID,
			"IsAdmin":   isAdmin,
		}, nil
	}
}

//--------------------------------------------------------------------------------------|
// buildCommentTree — converts flat comment list into nested structure
//--------------------------------------------------------------------------------------|

func buildCommentTree(flat []CommentView) []*CommentView {
	// Map of comment ID to CommentView pointer
	byID := make(map[int]*CommentView)
	var roots []*CommentView

	// Index by comment ID
	for i := range flat {
		c := &flat[i]
		byID[c.ID] = c
	}

	// Attach children to parents
	for _, c := range byID {
		if c.ParentID != nil {
			if parent, ok := byID[*c.ParentID]; ok {
				parent.Children = append(parent.Children, c)
				continue
			}
		}
		// Root-level comment
		roots = append(roots, c)
	}

	// Optional: sort children chronologically
	for _, c := range byID {
		sort.SliceStable(c.Children, func(i, j int) bool {
			return c.Children[i].CreatedAt.Before(c.Children[j].CreatedAt)
		})
	}

	return roots
}

//--------------------------------------------------------------------------------------|
// DeletePostHndlr handles POST requests to delete a post by "post_id".
// Only POST is allowed; errors for invalid ID or DB failure.
//--------------------------------------------------------------------------------------|

func DeletePostHndlr(db *sql.DB) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		if r.Method != http.MethodPost {
			return "", nil, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"}
		}

		postIDStr := r.FormValue("post_id")
		postID, err := strconv.Atoi(postIDStr)
		if err != nil {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid post ID"}
		}

		_, err = db.ExecContext(r.Context(), `DELETE FROM posts WHERE id = ?`, postID)
		if err != nil {
			return "", nil, fmt.Errorf("failed to delete post: %w", err)
		}

		http.Redirect(w, r, "/posts", http.StatusSeeOther)
		return "", nil, nil
	}
}

//--------------------------------------------------------------------------------------|
// GetCreatedPostsHndlr handles GET requests to filter posts created by
// the logged-in user
//--------------------------------------------------------------------------------------|

func GetCreatedPostsHndlr(db *sql.DB, tmpl *template.Template, csrfStore *security.CSRFStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		userID, ok := r.Context().Value("user_id").(int)
		if !ok || userID == 0 {
			return "", nil, errormsg.HTTPError{Code: http.StatusUnauthorized, Message: "Not authenticated"}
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
			return "", nil, fmt.Errorf("failed to load created posts: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database query failed"})
		}
		defer rows.Close()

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

		token, err := csrfStore.GenerateCSRF()
		if err != nil {
			return "", nil, fmt.Errorf("failed to generate CSRF token: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "CSRF generation failed"})
		}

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
		userID, ok := r.Context().Value("user_id").(int)
		if !ok || userID == 0 {
			return "", nil, errormsg.HTTPError{Code: http.StatusUnauthorized, Message: "Not authenticated"}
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
			return "", nil, fmt.Errorf("failed to load liked posts: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database query failed"})
		}
		defer rows.Close()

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

		token, err := csrfStore.GenerateCSRF()
		if err != nil {
			return "", nil, fmt.Errorf("failed to generate CSRF token: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "CSRF generation failed"})
		}

		return "posts.html", map[string]any{
			"Posts":     posts,
			"CSRFToken": token,
			"Filter":    "liked",
		}, nil
	}
}
