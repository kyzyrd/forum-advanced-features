package posts

import (
	"database/sql"
	"fmt"
	"html/template"
	"log"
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
// Types
//--------------------------------------------------------------------------------------|

type PostView struct {
	models.Post
	Username   string
	Likes      int
	Dislikes   int
	Categories []models.Category
}

type CommentView struct {
	models.Comment
	Username string
	Likes    int
	Dislikes int
	Children []*CommentView
}

//--------------------------------------------------------------------------------------|
// CreatePostHndlr — Handles post creation
//--------------------------------------------------------------------------------------|

func CreatePostHndlr(db *sql.DB, tmpl *template.Template, csrfStore *security.CSRFStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		switch r.Method {

		//--------------------- GET — Show form ---------------------//
		case http.MethodGet:
			rows, err := db.QueryContext(r.Context(), `SELECT id, name FROM categories ORDER BY name ASC`)
			if err != nil {
				log.Printf("Failed to load categories: %v", err)
				return "create_post.html", map[string]any{"Error": "Failed to load categories"}, nil
			}
			defer rows.Close()

			var categories []models.Category
			for rows.Next() {
				var c models.Category
				if err := rows.Scan(&c.ID, &c.Name); err != nil {
					log.Printf("Failed to scan category: %v", err)
					return "create_post.html", map[string]any{"Error": "Failed to read categories"}, nil
				}
				categories = append(categories, c)
			}

			if err := rows.Err(); err != nil {
				return "create_post.html", map[string]any{"Error": "Failed to load categories"}, nil
			}

			token, err := csrfStore.GenerateCSRF()
			if err != nil {
				return "create_post.html", map[string]any{"Error": "Failed to generate CSRF token"}, nil
			}

			return "create_post.html", map[string]any{
				"Categories": categories,
				"CSRFToken":  token,
			}, nil

		//--------------------- POST — Handle submission ---------------------//
		case http.MethodPost:
			userID, ok := r.Context().Value("user_id").(int)
			if !ok {
				return "", nil, errormsg.HTTPError{Code: http.StatusUnauthorized, Message: "User not authenticated"}
			}

			if err := r.ParseForm(); err != nil {
				return "create_post.html", map[string]any{"Error": "Invalid form data"}, nil
			}

			// Validate CSRF token
			token := r.FormValue("csrf_token")
			if token == "" || !csrfStore.ValidateCSRF(token) {
				return "create_post.html", map[string]any{"Error": "Invalid or expired CSRF token"}, nil
			}

			title := web.Sanitize(r.FormValue("title"))
			body := web.Sanitize(r.FormValue("body"))
			categoryIDs := r.Form["category_ids"]

			if title == "" || body == "" {
				return "create_post.html", map[string]any{"Error": "Title and body required"}, nil
			}
			if len([]rune(title)) > 200 {
				return "create_post.html", map[string]any{"Error": "Title too long (max 200 chars)"}, nil
			}
			if len([]rune(body)) > 3000 {
				return "create_post.html", map[string]any{"Error": "Body too long (max 3000 chars)"}, nil
			}

			for _, catID := range categoryIDs {
				if _, err := strconv.Atoi(catID); err != nil {
					return "create_post.html", map[string]any{"Error": "Invalid category ID"}, nil
				}
			}

			tx, err := db.BeginTx(r.Context(), nil)
			if err != nil {
				return "", nil, fmt.Errorf("failed to start transaction: %w", err)
			}
			defer func() {
				if err := tx.Rollback(); err != nil && err != sql.ErrTxDone {
					log.Printf("Failed to rollback transaction: %v", err)
				}
			}()

			res, err := tx.ExecContext(r.Context(),
				`INSERT INTO posts (user_id, title, body, created_at) VALUES (?, ?, ?, ?)`,
				userID, title, body, time.Now())
			if err != nil {
				return "", nil, fmt.Errorf("failed to create post: %w", err)
			}

			postID, _ := res.LastInsertId()

			for _, catID := range categoryIDs {
				if _, err := tx.ExecContext(r.Context(),
					`INSERT INTO post_categories (post_id, category_id) VALUES (?, ?)`, postID, catID); err != nil {
					return "", nil, fmt.Errorf("failed to assign categories: %w", err)
				}
			}

			if err := tx.Commit(); err != nil {
				return "", nil, fmt.Errorf("failed to commit transaction: %w", err)
			}

			http.Redirect(w, r, fmt.Sprintf("/posts/%d", postID), http.StatusSeeOther)
			return "", nil, nil

		default:
			return "", nil, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"}
		}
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

		limit := 20
		if l := r.URL.Query().Get("limit"); l != "" {
			if n, err := strconv.Atoi(l); err == nil && n > 0 {
				limit = n
			}
		}
		offset := 0
		if o := r.URL.Query().Get("offset"); o != "" {
			if n, err := strconv.Atoi(o); err == nil && n >= 0 {
				offset = n
			}
		}

		query := `
			SELECT 
				p.id, p.user_id, p.title, p.body, p.created_at, 
				u.username,
				COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 END), 0) AS likes,
				COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 END), 0) AS dislikes,
				GROUP_CONCAT(c.id), GROUP_CONCAT(c.name)
			FROM posts p
			JOIN users u ON p.user_id = u.id
			LEFT JOIN likes l ON l.target_id = p.id AND l.target_type = 'post'
			LEFT JOIN post_categories pc ON p.id = pc.post_id
			LEFT JOIN categories c ON pc.category_id = c.id
		`

		var conditions []string
		var args []any

		if categoryID := r.URL.Query().Get("category_id"); categoryID != "" {
			if _, err := strconv.Atoi(categoryID); err != nil {
				return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid category_id"}
			}
			conditions = append(conditions, "pc.category_id = ?")
			args = append(args, categoryID)
		}
		if start := r.URL.Query().Get("start_date"); start != "" {
			conditions = append(conditions, "p.created_at >= ?")
			args = append(args, start)
		}
		if end := r.URL.Query().Get("end_date"); end != "" {
			conditions = append(conditions, "p.created_at <= ?")
			args = append(args, end)
		}

		if len(conditions) > 0 {
			query += " WHERE " + strings.Join(conditions, " AND ")
		}
		query += " GROUP BY p.id ORDER BY p.created_at DESC LIMIT ? OFFSET ?"
		args = append(args, limit, offset)

		rows, err := db.QueryContext(r.Context(), query, args...)
		if err != nil {
			return "", nil, fmt.Errorf("failed to load posts: %w", err)
		}
		defer rows.Close()

		var posts []PostView
		for rows.Next() {
			var p PostView
			var catIDs, catNames sql.NullString
			if err := rows.Scan(&p.ID, &p.UserID, &p.Title, &p.Body, &p.CreatedAt,
				&p.Username, &p.Likes, &p.Dislikes, &catIDs, &catNames); err != nil {
				return "", nil, fmt.Errorf("failed to read posts: %w", err)
			}

			if catIDs.Valid && catNames.Valid {
				ids := strings.Split(catIDs.String, ",")
				names := strings.Split(catNames.String, ",")
				for i := range ids {
					if ids[i] != "" {
						id, _ := strconv.Atoi(ids[i])
						p.Categories = append(p.Categories, models.Category{ID: id, Name: names[i]})
					}
				}
			}
			posts = append(posts, p)
		}

		token, err := csrfStore.GenerateCSRF()
		if err != nil {
			return "", nil, fmt.Errorf("failed to generate CSRF token: %w", err)
		}

		return "posts.html", map[string]any{
			"Posts":     posts,
			"CSRFToken": token,
		}, nil
	}
}

//--------------------------------------------------------------------------------------|
// GetPostByIDHndlr — Retrieves a single post and builds its comment tree
//--------------------------------------------------------------------------------------|

//--------------------------------------------------------------------------------------|
// GetPostByIDHndlr — Retrieves a single post and builds its comment tree
//--------------------------------------------------------------------------------------|

func GetPostByIDHndlr(db *sql.DB, tmpl *template.Template, csrfStore *security.CSRFStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		if r.Method != http.MethodGet {
			return "", nil, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"}
		}

		postIDStr := strings.TrimPrefix(r.URL.Path, "/posts/")
		postID, err := strconv.Atoi(postIDStr)
		if err != nil {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid post ID"}
		}

		var post PostView
		err = db.QueryRowContext(r.Context(), `
			SELECT p.id, p.user_id, p.title, p.body, p.created_at, u.username,
			       COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 END), 0),
			       COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 END), 0),
			       GROUP_CONCAT(c.id), GROUP_CONCAT(c.name)
			FROM posts p
			JOIN users u ON p.user_id = u.id
			LEFT JOIN likes l ON l.target_id = p.id AND l.target_type = 'post'
			LEFT JOIN post_categories pc ON p.id = pc.post_id
			LEFT JOIN categories c ON pc.category_id = c.id
			WHERE p.id = ?
			GROUP BY p.id
		`, postID).Scan(&post.ID, &post.UserID, &post.Title, &post.Body, &post.CreatedAt,
			&post.Username, &post.Likes, &post.Dislikes, &sql.NullString{}, &sql.NullString{})
		if err == sql.ErrNoRows {
			return "", nil, errormsg.HTTPError{Code: http.StatusNotFound, Message: "Post not found"}
		}
		if err != nil {
			return "", nil, fmt.Errorf("failed to load post: %w", err)
		}

		var comments []CommentView
		rows, err := db.QueryContext(r.Context(), `
			SELECT c.id, c.user_id, c.post_id, c.parent_id, c.content, c.created_at,
			       u.username,
			       COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 END), 0),
			       COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 END), 0)
			FROM comments c
			JOIN users u ON c.user_id = u.id
			LEFT JOIN likes l ON l.target_id = c.id AND l.target_type = 'comment'
			WHERE c.post_id = ?
			GROUP BY c.id
			ORDER BY c.created_at ASC
		`, postID)
		if err != nil {
			return "", nil, fmt.Errorf("failed to load comments: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var c CommentView
			if err := rows.Scan(&c.ID, &c.UserID, &c.PostID, &c.ParentID, &c.Content,
				&c.CreatedAt, &c.Username, &c.Likes, &c.Dislikes); err == nil {
				// Defensive check: avoid self-reference only if ParentID not nil
				if c.ParentID == nil || *c.ParentID != c.ID {
					comments = append(comments, c)
				}
			}
		}

		commentTree := buildCommentTree(comments)

		token, err := csrfStore.GenerateCSRF()
		if err != nil {
			return "", nil, fmt.Errorf("failed to generate CSRF token: %w", err)
		}

		return "post.html", map[string]any{
			"Post":      post,
			"Comments":  commentTree,
			"CSRFToken": token,
		}, nil
	}
}

//--------------------------------------------------------------------------------------|
// buildCommentTree — converts flat comment list into nested structure
//--------------------------------------------------------------------------------------|

func buildCommentTree(flat []CommentView) []*CommentView {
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
