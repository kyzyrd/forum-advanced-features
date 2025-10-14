package posts

import (
	"database/sql"
	"fmt"
	"html/template"
	"net/http"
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

		//
		title := web.Sanitize(r.FormValue("title"))
		body := web.Sanitize(r.FormValue("body"))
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
		if r.Method != http.MethodGet {
			return "", nil, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"}
		}

		// Parse query parameters for filtering
		query := r.URL.Query()
		categoryIDStr := query.Get("category")
		filterType := query.Get("filter")
		userID, _ := r.Context().Value("user_id").(int)
		var isAdmin bool
		if userID != 0 {
			db.QueryRowContext(r.Context(), `SELECT role = 'admin' FROM users WHERE id = ?`, userID).Scan(&isAdmin)
		}

		// Fetch categories for filter dropdown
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

		// Build query for posts
		querySQL := `
			SELECT p.id, p.user_id, p.title, p.body, p.created_at, u.username,
				COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 ELSE 0 END), 0) AS likes,
				COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 ELSE 0 END), 0) AS dislikes
			FROM posts p
			JOIN users u ON p.user_id = u.id
			LEFT JOIN likes l ON l.target_id = p.id AND l.target_type = 'post'`
		args := []interface{}{}
		conditions := []string{}
		if categoryIDStr != "" {
			categoryID, err := strconv.Atoi(categoryIDStr)
			if err == nil {
				conditions = append(conditions, "p.id IN (SELECT post_id FROM post_categories WHERE category_id = ?)")
				args = append(args, categoryID)
			}
		}
		if filterType == "created" && userID != 0 {
			conditions = append(conditions, "p.user_id = ?")
			args = append(args, userID)
		}
		if filterType == "liked" && userID != 0 {
			conditions = append(conditions, "p.id IN (SELECT target_id FROM likes WHERE user_id = ? AND target_type = 'post' AND value = 1)")
			args = append(args, userID)
		}
		if len(conditions) > 0 {
			querySQL += " WHERE " + strings.Join(conditions, " AND ")
		}
		querySQL += " GROUP BY p.id ORDER BY p.created_at DESC"

		// Fetch posts
		rows, err = db.QueryContext(r.Context(), querySQL, args...)
		if err != nil {
			return "", nil, fmt.Errorf("failed to fetch posts: %w", err)
		}
		defer rows.Close()
		var posts []models.PostWithDetails
		for rows.Next() {
			var p models.PostWithDetails
			if err := rows.Scan(&p.ID, &p.UserID, &p.Title, &p.Body, &p.CreatedAt, &p.Username, &p.Likes, &p.Dislikes); err != nil {
				return "", nil, fmt.Errorf("failed to scan post: %w", err)
			}
			// Fetch categories for each post
			catRows, err := db.QueryContext(r.Context(),
				`SELECT c.id, c.name FROM categories c JOIN post_categories pc ON c.id = pc.category_id WHERE pc.post_id = ?`, p.ID)
			if err != nil {
				return "", nil, fmt.Errorf("failed to fetch categories for post %d: %w", p.ID, err)
			}
			for catRows.Next() {
				var cat models.Category
				if err := catRows.Scan(&cat.ID, &cat.Name); err != nil {
					catRows.Close()
					return "", nil, fmt.Errorf("failed to scan category: %w", err)
				}
				p.Categories = append(p.Categories, cat)
			}
			catRows.Close()
			posts = append(posts, p)
		}
		if err := rows.Err(); err != nil {
			return "", nil, fmt.Errorf("error iterating posts: %w", err)
		}

		// Generate CSRF token
		token, err := csrfStore.GenerateCSRF()
		if err != nil {
			return "", nil, fmt.Errorf("failed to generate CSRF token: %w", err)
		}

		return "posts.html", map[string]any{
			"Posts":          posts,
			"Categories":     categories,
			"FilterCategory": categoryIDStr,
			"FilterType":     filterType,
			"CSRFToken":      token,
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
