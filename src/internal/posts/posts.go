package posts

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"time"

	"src/internal/auth"
	"src/internal/errors"
	"src/internal/models"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|

// CreatePostHandler handles the creation of a new forum post.
func CreatePostHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Only allow POST method for post creation
		if r.Method != http.MethodPost {
			errors.HandleHTTPError(w, http.StatusMethodNotAllowed, "Метод не разрешён")
			return
		}

		// Ensure user is authenticated
		cookie, err := r.Cookie("session_id")
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		// Validate session
		sessionRepo := auth.NewSessionRepo(db)
		session, err := sessionRepo.GetSession(r.Context(), cookie.Value)
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		// Parse form data
		if err := r.ParseForm(); err != nil {
			errors.HandleHTTPError(w, http.StatusBadRequest, "Некорректные данные формы")
			return
		}

		// Validate reqwebred fields
		title := web.Sanitize(r.FormValue("title"))
		body := web.Sanitize(r.FormValue("body"))

		// Validate input
		if title == "" || body == "" {
			errors.HandleHTTPError(w, http.StatusBadRequest, "Заголовок и текст обязательны")
			return
		}

		// Insert new post into the database
		now := time.Now()
		// Execute the insert query
		res, err := db.ExecContext(r.Context(),
			`INSERT INTO posts (user_id, title, body, created_at) VALUES (?, ?, ?, ?)`,
			session.UserID, title, body, now,
		)
		// Handle potential database errors
		if err != nil {
			errors.HandleHTTPError(w, http.StatusInternalServerError, "Не удалось создать пост")
			return
		}

		// Redirect to the newly created post
		id, _ := res.LastInsertId()
		http.Redirect(w, r, fmt.Sprintf("/posts/%d", id), http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

// GetPostsHandler returns an HTTP handler that retrieves and displays posts with optional filtering.
func GetPostsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Only allow GET requests
		if r.Method != http.MethodGet {
			errors.HandleHTTPError(w, http.StatusMethodNotAllowed, "Метод не разрешён")
			return
		}

		// Bwebld the base query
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
		web.RenderTemplate(w, "posts.html", map[string]any{
			"Posts": posts,
		})
	}
}

//--------------------------------------------------------------------------------------|

// GetPostByIDHandler retrieves and displays a single post by its ID, including comments.
func GetPostByIDHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Extract post ID from URL
		postID := r.URL.Path[len("/posts/"):]

		// Fetch post with user info and like/dislike counts
		var post models.PostWithDetails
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

		// Handle potential database errors
		if err == sql.ErrNoRows {
			errors.HandleHTTPError(w, http.StatusNotFound, "Пост не найден")
			return
		}
		if err != nil {
			errors.HandleHTTPError(w, http.StatusInternalServerError, "Не удалось загрузить пост")
			return
		}

		// Fetch categories for the post
		catRows, err := db.QueryContext(r.Context(), `
			SELECT c.id, c.name
			FROM categories c
			JOIN post_categories pc ON pc.category_id = c.id
			WHERE pc.post_id = ?`, post.ID)

		// Handle potential database errors
		if err == nil {
			for catRows.Next() {
				// Scan category details
				var c models.Category
				if err := catRows.Scan(&c.ID, &c.Name); err == nil {
					post.Categories = append(post.Categories, c)
				}
			}
			catRows.Close()
		}

		// Fetch comments for the post with user info and like/dislike counts
		var comments []models.CommentWithDetails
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
		// Handle potential database errors
		if err == nil {
			for commentRows.Next() {
				// Scan comment details
				var c models.CommentWithDetails
				if err := commentRows.Scan(&c.ID, &c.UserID, &c.PostID, &c.Content,
					&c.CreatedAt, &c.Username, &c.Likes, &c.Dislikes); err == nil {
					comments = append(comments, c)
				}
			}
			commentRows.Close()
		}

		// Render post template with comments
		web.RenderTemplate(w, "post.html", map[string]any{
			"Post":     post,
			"Comments": comments,
			"Session":  r.Context().Value("session"),
		})
	}
}
