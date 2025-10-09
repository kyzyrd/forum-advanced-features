package posts

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"time"

	"src/internal/errormsg"
	"src/internal/models"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|
// PostView represents a post with user info, tags, and like/dislike counts.
//--------------------------------------------------------------------------------------|

type PostView struct {
	models.Post
	Username   string
	Likes      int
	Dislikes   int
	Categories []models.Category
}

//--------------------------------------------------------------------------------------|
// CommentView represents a comment with user info and like/dislike counts.
//--------------------------------------------------------------------------------------|

type CommentView struct {
	models.Comment
	Username string
	Likes    int
	Dislikes int
}

//--------------------------------------------------------------------------------------|
// CreatePostHandler handles new post creation.
//--------------------------------------------------------------------------------------|

func CreatePostHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Only allow POST method for post creation
		if r.Method != http.MethodPost {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"})
			return
		}

		// Assume user ID is stored in session context
		userID, ok := r.Context().Value("user_id").(int)
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		// Parse and validate form data
		if err := r.ParseForm(); err != nil {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid form data"})
			return
		}

		// Simple sanitization (in real app, use a proper library)
		title := web.Sanitize(r.FormValue("title"))
		body := web.Sanitize(r.FormValue("body"))
		if title == "" || body == "" {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Title and body required"})
			return
		}

		// Insert the new post into the database
		now := time.Now()
		res, err := db.ExecContext(r.Context(),
			`INSERT INTO posts (user_id, title, body, created_at) VALUES (?, ?, ?, ?)`,
			userID, title, body, now)
		if err != nil {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Failed to create post"})
			return
		}

		// Redirect to the newly created post
		id, _ := res.LastInsertId()
		http.Redirect(w, r, fmt.Sprintf("/posts/%d", id), http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|
// GetPostsHandler retrieves and displays posts with filters.
//--------------------------------------------------------------------------------------|

func GetPostsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Only allow GET method for fetching posts
		if r.Method != http.MethodGet {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"})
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
		// Apply filters based on query parameters
		var args []interface{}
		var conditions []string

		// Filter by user ID
		if tagID := r.URL.Query().Get("tag_id"); tagID != "" {
			query += ` JOIN post_categories pt ON p.id = pt.post_id`
			conditions = append(conditions, `pt.tag_id = ?`)
			args = append(args, tagID)
		}
		if startDate := r.URL.Query().Get("start_date"); startDate != "" {
			conditions = append(conditions, `p.created_at >= ?`)
			args = append(args, startDate)
		}
		if endDate := r.URL.Query().Get("end_date"); endDate != "" {
			conditions = append(conditions, `p.created_at <= ?`)
			args = append(args, endDate)
		}

		// Combine conditions
		if len(conditions) > 0 {
			query += ` WHERE ` + strings.Join(conditions, " AND ")
		}
		query += ` GROUP BY p.id ORDER BY p.created_at DESC LIMIT 20`

		// Execute the query
		rows, err := db.QueryContext(r.Context(), query, args...)
		if err != nil {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Failed to load posts"})
			return
		}
		defer rows.Close()

		// Collect posts
		var posts []PostView
		for rows.Next() {
			var p PostView
			if err := rows.Scan(&p.ID, &p.UserID, &p.Title, &p.Body, &p.CreatedAt,
				&p.Username, &p.Likes, &p.Dislikes); err != nil {
				errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Failed to read posts"})
				return
			}

			// Fetch categories for each post
			tagRows, err := db.QueryContext(r.Context(), `
				SELECT t.id, t.name
				FROM tags t
				JOIN post_categories pt ON pt.tag_id = t.id
				WHERE pt.post_id = ?`, p.ID)
			if err == nil {
				for tagRows.Next() {
					var t models.Category
					if err := tagRows.Scan(&t.ID, &t.Name); err == nil {
						p.Categories = append(p.Categories, t)
					}
				}
				tagRows.Close()
			}

			posts = append(posts, p)
		}

		// Check for errors after iterating rows
		if err := rows.Err(); err != nil {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Failed to load posts"})
			return
		}

		// Render the posts template
		web.RenderTemplate(w, "posts.html", map[string]any{
			"Posts": posts,
		})
	}
}

//--------------------------------------------------------------------------------------|
// GetPostByIDHandler retrieves a single post with tags and comments.
//--------------------------------------------------------------------------------------|

func GetPostByIDHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		postID := r.URL.Path[len("/posts/"):]
		var post PostView

		// Fetch the post details
		err := db.QueryRowContext(r.Context(), `
			SELECT p.id, p.user_id, p.title, p.body, p.created_at, u.username,
			       COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 END), 0) AS likes,
			       COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 END), 0) AS dislikes
			FROM posts p
			JOIN users u ON p.user_id = u.id
			LEFT JOIN likes l ON l.target_id = p.id AND l.target_type = 'post'
			WHERE p.id = ?
			GROUP BY p.id
		`, postID).Scan(&post.ID, &post.UserID, &post.Title, &post.Body,
			&post.CreatedAt, &post.Username, &post.Likes, &post.Dislikes)

		// Handle post not found or other errors
		if err == sql.ErrNoRows {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusNotFound, Message: "Post not found"})
			return
		}
		if err != nil {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Failed to load post"})
			return
		}

		// Fetch categories for the post
		tagRows, err := db.QueryContext(r.Context(), `
			SELECT t.id, t.name
			FROM tags t
			JOIN post_categories pt ON pt.tag_id = t.id
			WHERE pt.post_id = ?`, post.ID)
		if err == nil {
			for tagRows.Next() {
				var t models.Category
				if err := tagRows.Scan(&t.ID, &t.Name); err == nil {
					post.Categories = append(post.Categories, t)
				}
			}
			tagRows.Close()
		}

		// Fetch comments for the post
		var comments []CommentView
		commentRows, err := db.QueryContext(r.Context(), `
			SELECT c.id, c.user_id, c.post_id, c.content, c.created_at, u.username,
			       COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 END), 0) AS likes,
			       COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 END), 0) AS dislikes
			FROM comments c
			JOIN users u ON c.user_id = u.id
			LEFT JOIN likes l ON l.target_id = c.id AND l.target_type = 'comment'
			WHERE c.post_id = ?
			GROUP BY c.id
			ORDER BY c.created_at ASC
		`, post.ID)
		if err == nil {
			for commentRows.Next() {
				var c CommentView
				if err := commentRows.Scan(&c.ID, &c.UserID, &c.PostID, &c.Content,
					&c.CreatedAt, &c.Username, &c.Likes, &c.Dislikes); err == nil {
					comments = append(comments, c)
				}
			}
			commentRows.Close()
		}

		// Render the post template
		web.RenderTemplate(w, "post.html", map[string]any{
			"Post":     post,
			"Comments": comments,
		})
	}
}
