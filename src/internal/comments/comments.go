package comments

import (
	"database/sql"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"strconv"
	"time"

	"src/internal/errormsg"
	"src/internal/middleware"
	"src/internal/security"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|
// CreateCommentHandler handles the creation of a new comment on a post.
//--------------------------------------------------------------------------------------|

func CreateCommentHndlr(db *sql.DB, tmpl *template.Template, csrfStore *security.CSRFStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		// Only allow POST requests
		if r.Method != http.MethodPost {
			return "", nil, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"}
		}

		// Ensure user is authenticated
		userID, ok := r.Context().Value("user_id").(int)
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return "", nil, nil
		}

		// Parse and validate form data
		if err := r.ParseForm(); err != nil {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid form data"}
		}

		// Validate CSRF token
		token := r.FormValue("csrf_token")
		if token == "" {
			return "", nil, errormsg.HTTPError{Code: http.StatusForbidden, Message: "CSRF token missing"}
		}
		if !csrfStore.ValidateCSRF(token) {
			return "", nil, errormsg.HTTPError{Code: http.StatusForbidden, Message: "Invalid or expired CSRF token"}
		}

		// Sanitize and validate inputs
		postID := web.Sanitize(r.FormValue("post_id"))
		content := web.Sanitize(r.FormValue("content"))
		if postID == "" || content == "" {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Post ID and comment content required"}
		}
		if len([]rune(content)) > 1250 {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Comment too long (max 1250 chars)"}
		}

		// Convert postID to integer
		postIDInt, err := strconv.Atoi(postID)
		if err != nil {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid post_id: must be an integer"}
		}

		// Verify post exists
		var exists bool
		err = db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM posts WHERE id = ?)`, postIDInt).Scan(&exists)
		if err != nil {
			log.Printf("Failed to verify post %d existence: %v", postIDInt, err)
			return "", nil, fmt.Errorf("failed to verify post: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database query failed"})
		}
		if !exists {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Post not found"}
		}

		// Insert new comment
		_, err = db.ExecContext(r.Context(),
			`INSERT INTO comments (user_id, post_id, content, created_at) VALUES (?, ?, ?, ?)`,
			userID, postIDInt, content, time.Now())
		if err != nil {
			log.Printf("Failed to save comment for post %d by user %d: %v", postIDInt, userID, err)
			return "", nil, fmt.Errorf("failed to save comment: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database insertion failed"})
		}

		// Redirect back to the post page
		http.Redirect(w, r, fmt.Sprintf("/posts/%d", postIDInt), http.StatusSeeOther)
		return "", nil, nil
	}
}
