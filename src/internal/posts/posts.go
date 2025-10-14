package posts

import (
	"context"
	"database/sql"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"src/internal/auth"
	"src/internal/errormsg"
	"src/internal/middleware"
	"src/internal/models"
	"src/internal/security"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|
// Constants and Types
//--------------------------------------------------------------------------------------|

// PostView represents a post with additional details (like username, likes, and categories)
type PostView struct {
	models.Post                   // Embeds the base Post model
	Username    string            // Author's username
	Likes       int               // Number of likes
	Dislikes    int               // Number of dislikes
	Categories  []models.Category // Associated categories
}

// CommentView represents a comment with additional details (like username, likes, and replies)
type CommentView struct {
	models.Comment                // Embeds the base Comment model
	Username       string         // Commenter's username
	Likes          int            // Number of likes
	Dislikes       int            // Number of dislikes
	Children       []*CommentView // Nested replies
}

// CommentWithDetails represents a comment with additional details (like username, likes, and replies)
type CommentWithDetails struct {
	models.CommentWithDetails        // Embeds the base CommentWithDetails model
	Username                  string `json:"username"` // Commenter's username
	Likes                     int    `json:"likes"`    // Number of likes
	Dislikes                  int    `json:"dislikes"` // Number of dislikes
}

// Repository interface
type Repository interface {
	GetPosts(ctx context.Context, userID int, filter string, limit, offset int) ([]models.Post, error)          // Fetches posts
	GetPostByID(ctx context.Context, id int) (*models.Post, error)                                              // Fetches a post by ID
	CreatePost(ctx context.Context, userID int, title, content string, categoryIDs []int) (*models.Post, error) // Creates a new post
	DeletePost(ctx context.Context, id int) error                                                               // Deletes a post
}

// GetPostsHndlr handles the "/posts" route
func GetPostsHndlr(db *sql.DB, ts *web.TemplateStore, csrfStore *security.CSRFStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {

		// Get user ID
		ctx := r.Context()
		userID, _ := ctx.Value("user_id").(int)
		filter := r.URL.Query().Get("filter")
		limit, offset := web.GetLimitOffset(r)

		// Fetch posts
		repo := auth.NewDBRepo(db)
		posts, err := repo.GetPosts(ctx, userID, filter, limit, offset)
		if err != nil {
			log.Printf("Failed to get posts: %v", err)
			return "", nil, errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Failed to fetch posts"}
		}

		// Generate CSRF token
		token, err := csrfStore.GenerateCSRF()
		if err != nil {
			log.Printf("Failed to generate CSRF token: %v", err)
			return "", nil, errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "CSRF generation failed"}
		}

		// Render the template
		return "posts.html", map[string]any{
			"Posts":     posts,
			"CSRFToken": token,
			"Filter":    filter,
		}, nil
	}
}

//--------------------------------------------------------------------------------------|
// CreatePostHndlr — Handles post creation
//--------------------------------------------------------------------------------------|

func CreatePostHndlr(db *sql.DB, ts *web.TemplateStore, csrfStore *security.CSRFStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {

		// Check if the request method is POST
		if r.Method != http.MethodPost {
			return "", nil, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"}
		}

		// Parse the form
		if err := r.ParseForm(); err != nil {
			log.Printf("Failed to parse form: %v", err)
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid form data"}
		}

		// Validate the CSRF token
		token := r.FormValue("csrf_token")
		if token == "" || !csrfStore.ValidateCSRF(token) {
			return "", nil, errormsg.HTTPError{Code: http.StatusForbidden, Message: "Invalid or missing CSRF token"}
		}

		// Get the user ID
		userID, _ := r.Context().Value("user_id").(int)

		if userID == 0 {
			return "", nil, errormsg.HTTPError{Code: http.StatusUnauthorized, Message: "Unauthorized"}
		}

		// Get the title and content
		title := ts.Sanitize(r.FormValue("title"))
		content := ts.Sanitize(r.FormValue("content"))
		if title == "" || content == "" {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Title and content required"}
		}

		// Parse category IDs
		var categoryIDs []int
		for _, idStr := range r.Form["category_ids"] {
			id, err := strconv.Atoi(idStr)
			if err == nil {
				categoryIDs = append(categoryIDs, id)
			}
		}

		// Create the post
		repo := auth.NewDBRepo(db)
		_, err := repo.CreatePost(r.Context(), userID, title, content, categoryIDs)
		if err != nil {
			log.Printf("Failed to create post: %v", err)
			return "", nil, errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Failed to create post"}
		}
		return "", nil, nil
	}
}

//--------------------------------------------------------------------------------------|
// DeletePostHndlr handles POST requests to delete a post by "post_id".
// Only POST is allowed; errors for invalid ID or DB failure.
//--------------------------------------------------------------------------------------|

func DeletePostHndlr(db *sql.DB) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		// Check if the request method is POST
		if r.Method != http.MethodPost {
			return "", nil, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"}
		}

		// Parse the form
		postIDStr := r.FormValue("post_id")
		postID, err := strconv.Atoi(postIDStr)
		if err != nil {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid post ID"}
		}

		// Delete the post
		_, err = db.ExecContext(r.Context(), `DELETE FROM posts WHERE id = ?`, postID)
		if err != nil {
			return "", nil, fmt.Errorf("failed to delete post: %w", err)
		}

		// Redirect to the posts page
		http.Redirect(w, r, "/posts", http.StatusSeeOther)
		return "", nil, nil
	}
}

//--------------------------------------------------------------------------------------|
// GetPostByIDHndlr — Retrieves a single post and builds its comment tree
//--------------------------------------------------------------------------------------|

func GetPostByIDHndlr(db *sql.DB, tmpl *template.Template, csrfStore *security.CSRFStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		// Check if the request method is GET
		if r.Method != http.MethodGet {
			return "", nil, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"}
		}

		// Extract the post ID from the URL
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

		// Scan categories into slice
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

		// Scan comments into slice
		var flatComments []CommentView
		for rows.Next() {
			var c CommentView
			var parentID sql.NullInt64
			if err := rows.Scan(&c.ID, &c.PostID, &c.UserID, &parentID, &c.Content, &c.CreatedAt, &c.Username, &c.Likes, &c.Dislikes); err != nil {
				return "", nil, fmt.Errorf("failed to scan comment: %w", err)
			}
			if parentID.Valid {
				c.ParentID = &c.ID
			} else {
				c.ParentID = nil
			}
			flatComments = append(flatComments, c)
		}

		// Check for errors from iterating over rows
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

		// Check if user is admin
		userID, _ := r.Context().Value("user_id").(int)
		var isAdmin bool
		if userID != 0 {
			db.QueryRowContext(r.Context(), `SELECT role = 'admin' FROM users WHERE id = ?`, userID).Scan(&isAdmin)
		}

		// Render template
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
