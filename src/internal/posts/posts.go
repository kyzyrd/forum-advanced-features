package posts

import (
	"database/sql"
	"fmt"
	"html/template"
	"log"
	"net/http"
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

// PostView represents a post with user info, categories, and like/dislike counts.
type PostView struct {
	models.Post
	Username   string
	Likes      int
	Dislikes   int
	Categories []models.Category
}

// CommentView represents a comment with user info and like/dislike counts.
type CommentView struct {
	models.Comment
	Username string
	Likes    int
	Dislikes int
}

//--------------------------------------------------------------------------------------|
// CreatePostHndlr handles the creation of new posts.
//--------------------------------------------------------------------------------------|

func CreatePostHndlr(db *sql.DB, tmpl *template.Template, csrfStore *security.CSRFStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		// Show the post creation form on GET requests.
		// Handle form submission on POST requests.
		if r.Method == http.MethodGet {
			rows, err := db.QueryContext(r.Context(), `SELECT id, name FROM categories ORDER BY name ASC`)
			if err != nil {
				log.Printf("Failed to load categories: %v", err)
				return "create_post.html", map[string]any{"Error": "Failed to load categories"}, nil
			}
			defer rows.Close()

			// Load categories for selection in the form.
			var categories []models.Category
			for rows.Next() {
				// Scan each category into a Category struct.
				var c models.Category
				if err := rows.Scan(&c.ID, &c.Name); err != nil {
					log.Printf("Failed to scan category: %v", err)
					return "create_post.html", map[string]any{"Error": "Failed to read categories"}, nil
				}
				categories = append(categories, c)
			}
			if err := rows.Err(); err != nil {
				log.Printf("Failed to load categories: %v", err)
				return "create_post.html", map[string]any{"Error": "Failed to load categories"}, nil
			}

			// Generate a CSRF token for the form.
			token, err := csrfStore.GenerateCSRF()
			// Handle errors in token generation.
			if err != nil {
				log.Printf("Failed to generate CSRF token: %v", err)
				return "create_post.html", map[string]any{"Error": "Failed to generate CSRF token"}, nil
			}
			return "create_post.html", map[string]any{"CSRFToken": token, "Categories": categories}, nil
		}

		// Handle form submission on POST requests.
		if r.Method != http.MethodPost {
			return "", nil, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"}
		}

		// Ensure the user is authenticated.
		userID, ok := r.Context().Value("user_id").(int)
		if !ok {
			return "", nil, errormsg.HTTPError{Code: http.StatusUnauthorized, Message: "User not authenticated"}
		}

		// Parse and validate form data.
		if err := r.ParseForm(); err != nil {
			return "create_post.html", map[string]any{"Error": "Invalid form data"}, nil
		}

		// Validate CSRF token.
		token := r.FormValue("csrf_token")
		if token == "" {
			return "create_post.html", map[string]any{"Error": "CSRF token missing"}, nil
		}
		if !csrfStore.ValidateCSRF(token) {
			return "create_post.html", map[string]any{"Error": "Invalid or expired CSRF token"}, nil
		}

		// Sanitize and validate input fields.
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

		// Validate category IDs.
		for _, catID := range categoryIDs {
			if _, err := strconv.Atoi(catID); err != nil {
				return "create_post.html", map[string]any{"Error": "Invalid category ID"}, nil
			}
		}

		// Start a transaction for creating the post and assigning categories.
		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			log.Printf("Failed to start transaction for post creation by user %d: %v", userID, err)
			return "", nil, fmt.Errorf("failed to start transaction: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database transaction error"})
		}
		defer func() {
			if err := tx.Rollback(); err != nil && err != sql.ErrTxDone {
				log.Printf("Failed to rollback transaction: %v", err)
			}
		}()

		// Insert the new post.
		now := time.Now()
		res, err := tx.ExecContext(r.Context(),
			`INSERT INTO posts (user_id, title, body, created_at) VALUES (?, ?, ?, ?)`,
			userID, title, body, now)
		if err != nil {
			log.Printf("Failed to create post by user %d: %v", userID, err)
			return "", nil, fmt.Errorf("failed to create post: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database insertion failed"})
		}

		// Get the ID of the newly created post.
		id, _ := res.LastInsertId()

		// Assign categories to the post.
		for _, catID := range categoryIDs {
			_, err := tx.ExecContext(r.Context(), `INSERT INTO post_categories (post_id, category_id) VALUES (?, ?)`, id, catID)
			if err != nil {
				log.Printf("Failed to assign category %s to post %d: %v", catID, id, err)
				return "", nil, fmt.Errorf("failed to assign categories: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database insertion failed"})
			}
		}

		// Commit the transaction.
		if err := tx.Commit(); err != nil {
			log.Printf("Failed to commit transaction for post %d: %v", id, err)
			return "", nil, fmt.Errorf("failed to commit transaction: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database commit failed"})
		}

		// Redirect to the newly created post.
		http.Redirect(w, r, fmt.Sprintf("/posts/%d", id), http.StatusSeeOther)
		return "", nil, nil
	}
}

//--------------------------------------------------------------------------------------|
// GetPostsHndlr retrieves and displays a list of posts with pagination and filtering.
//--------------------------------------------------------------------------------------|

func GetPostsHndlr(db *sql.DB, tmpl *template.Template, csrfStore *security.CSRFStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		// Only allow GET requests.
		if r.Method != http.MethodGet {
			return "", nil, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"}
		}

		// Parse pagination parameters.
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

		// Build the SQL query.
		query := `
			SELECT p.id, p.user_id, p.title, p.body, p.created_at, u.username,
			       COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 END), 0) AS likes,
			       COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 END), 0) AS dislikes,
			       GROUP_CONCAT(c.id) AS category_ids,
			       GROUP_CONCAT(c.name) AS category_names
			FROM posts p
			JOIN users u ON p.user_id = u.id
			LEFT JOIN likes l ON p.id = l.target_id AND l.target_type = 'post'
			LEFT JOIN post_categories pc ON p.id = pc.post_id
			LEFT JOIN categories c ON pc.category_id = c.id
		`

		// Apply filters based on query parameters.
		var args []any
		var conditions []string

		// Filter by category ID.
		if categoryID := r.URL.Query().Get("category_id"); categoryID != "" {
			if _, err := strconv.Atoi(categoryID); err != nil {
				return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid category_id: must be an integer"}
			}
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

		// Combine conditions into the query.
		if len(conditions) > 0 {
			query += ` WHERE ` + strings.Join(conditions, " AND ")
		}
		query += ` GROUP BY p.id ORDER BY p.created_at DESC LIMIT ? OFFSET ?`
		args = append(args, limit, offset)

		// Execute the query.
		rows, err := db.QueryContext(r.Context(), query, args...)
		if err != nil {
			log.Printf("Failed to load posts: %v", err)
			return "", nil, fmt.Errorf("failed to load posts: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database query failed"})
		}
		defer rows.Close()

		// Parse the results.
		var posts []PostView
		for rows.Next() {
			// Scan each post into a PostView struct.
			var p PostView
			var catIDs, catNames sql.NullString
			if err := rows.Scan(&p.ID, &p.UserID, &p.Title, &p.Body, &p.CreatedAt,
				&p.Username, &p.Likes, &p.Dislikes, &catIDs, &catNames); err != nil {
				log.Printf("Failed to read posts: %v", err)
				return "", nil, fmt.Errorf("failed to read posts: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database scan failed"})
			}

			// Parse categories from concatenated strings.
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

		// Check for errors during iteration.
		if err := rows.Err(); err != nil {
			log.Printf("Failed to load posts: %v", err)
			return "", nil, fmt.Errorf("failed to load posts: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database iteration failed"})
		}

		// Generate a CSRF token for any forms on the page.
		token, err := csrfStore.GenerateCSRF()
		if err != nil {
			log.Printf("Failed to generate CSRF token: %v", err)
			return "", nil, fmt.Errorf("failed to generate CSRF token: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "CSRF generation failed"})
		}

		// Render the posts page with the retrieved posts and CSRF token.
		return "posts.html", map[string]any{
			"Posts":     posts,
			"CSRFToken": token,
		}, nil
	}
}

//--------------------------------------------------------------------------------------|
// GetPostByIDHndlr retrieves and displays a single post by ID with its comments.
//--------------------------------------------------------------------------------------|

func GetPostByIDHndlr(db *sql.DB, tmpl *template.Template, csrfStore *security.CSRFStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		// Only allow GET requests.
		if r.Method != http.MethodGet {
			return "", nil, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"}
		}

		// Extract post ID from the URL path.
		postID := r.URL.Path[len("/posts/"):]
		if _, err := strconv.Atoi(postID); err != nil {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid post ID: must be an integer"}
		}

		// Load the post with user info, categories, and like/dislike counts.
		var post PostView
		err := db.QueryRowContext(r.Context(), `
			SELECT p.id, p.user_id, p.title, p.body, p.created_at, u.username,
			       COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 END), 0) AS likes,
			       COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 END), 0) AS dislikes,
			       GROUP_CONCAT(c.id) AS category_ids,
			       GROUP_CONCAT(c.name) AS category_names
			FROM posts p
			JOIN users u ON p.user_id = u.id
			LEFT JOIN likes l ON l.target_id = p.id AND l.target_type = 'post'
			LEFT JOIN post_categories pc ON p.id = pc.post_id
			LEFT JOIN categories c ON pc.category_id = c.id
			WHERE p.id = ?
			GROUP BY p.id
		`, postID).Scan(&post.ID, &post.UserID, &post.Title, &post.Body,
			&post.CreatedAt, &post.Username, &post.Likes, &post.Dislikes,
			&sql.NullString{}, &sql.NullString{})
		if err == sql.ErrNoRows {
			return "", nil, errormsg.HTTPError{Code: http.StatusNotFound, Message: "Post not found"}
		}
		if err != nil {
			log.Printf("Failed to load post %s: %v", postID, err)
			return "", nil, fmt.Errorf("failed to load post: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database query failed"})
		}

		// Load comments for the post with user info and like/dislike counts.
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
		`, postID)
		if err != nil {
			log.Printf("Failed to load comments for post %s: %v", postID, err)
		} else {
			for commentRows.Next() {
				var c CommentView
				if err := commentRows.Scan(&c.ID, &c.UserID, &c.PostID, &c.Content,
					&c.CreatedAt, &c.Username, &c.Likes, &c.Dislikes); err != nil {
					log.Printf("Failed to scan comment for post %s: %v", postID, err)
					continue
				}
				comments = append(comments, c)
			}
			commentRows.Close()
		}

		// Generate a CSRF token for any forms on the page.
		token, err := csrfStore.GenerateCSRF()
		if err != nil {
			log.Printf("Failed to generate CSRF token for post %s: %v", postID, err)
			return "", nil, fmt.Errorf("failed to generate CSRF token: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "CSRF generation failed"})
		}

		// Render the post detail page with the post, comments, and CSRF token.
		return "post.html", map[string]any{
			"Post":      post,
			"Comments":  comments,
			"CSRFToken": token,
		}, nil
	}
}
