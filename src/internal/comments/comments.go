package comments

import (
	"database/sql"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"src/internal/errormsg"
	"src/internal/middleware"
	"src/internal/security"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|
// Constants
//--------------------------------------------------------------------------------------|

const (
	mxCmmntCntnt = 1250 // maximum allowed length for comment content
)

//--------------------------------------------------------------------------------------|
// CreateCommentHndlr handles creating new comments on posts.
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
		if token == "" || !csrfStore.ValidateCSRF(token) {
			return "", nil, errormsg.HTTPError{Code: http.StatusForbidden, Message: "Invalid or missing CSRF token"}
		}

		// Initialize TemplateStore
		ts, err := web.NewTemplateStore(os.Getenv("TEMPLATE_DIR"))
		if err != nil {
			log.Fatalf("Failed to initialize TemplateStore: %v", err)
		}

		// Sanitize and validate inputs
		postID := ts.Sanitize(r.FormValue("post_id"))
		content := strings.TrimSpace(ts.Sanitize(r.FormValue("content")))
		parentID := ts.Sanitize(r.FormValue("parent_id"))

		if postID == "" || content == "" {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Post ID and comment content required"}
		}
		if len([]rune(content)) > mxCmmntCntnt {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Comment too long (max 1250 chars)"}
		}

		// Convert postID to int
		postIDInt, err := strconv.Atoi(postID)
		if err != nil {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid post_id"}
		}

		// Verify post exists
		var exists bool
		err = db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM posts WHERE id = ?)`, postIDInt).Scan(&exists)
		if err != nil || !exists {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Post not found"}
		}

		// Handle parent comment
		var parentIDInt sql.NullInt64
		if parentID != "" {
			pid, err := strconv.Atoi(parentID)
			if err != nil {
				return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid parent_id"}
			}
			parentIDInt = sql.NullInt64{Int64: int64(pid), Valid: true}

			// Verify parent comment exists and belongs to the same post
			var count int
			err = db.QueryRowContext(r.Context(),
				`SELECT COUNT(*) FROM comments WHERE id = ? AND post_id = ?`,
				parentIDInt.Int64, postIDInt).Scan(&count)
			if err != nil || count == 0 {
				return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Parent comment not found or mismatched post"}
			}
		}

		// Insert new comment
		if parentIDInt.Valid {
			_, err = db.ExecContext(r.Context(),
				`INSERT INTO comments (user_id, post_id, parent_id, content, created_at)
                 VALUES (?, ?, ?, ?, ?)`,
				userID, postIDInt, parentIDInt.Int64, content, time.Now())
		} else {
			_, err = db.ExecContext(r.Context(),
				`INSERT INTO comments (user_id, post_id, content, created_at)
                 VALUES (?, ?, ?, ?)`,
				userID, postIDInt, content, time.Now())
		}
		if err != nil {
			log.Printf("Failed to save comment: %v", err)
			return "", nil, fmt.Errorf("failed to save comment: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database insertion failed"})
		}

		// Redirect back to the post page
		http.Redirect(w, r, fmt.Sprintf("/posts/%d", postIDInt), http.StatusSeeOther)
		return "", nil, nil
	}
}

//--------------------------------------------------------------------------------------|
// DeleteCommentHndlr handles POST requests to delete a comment by ID.
// Redirects to the post page or returns an error if invalid.
//--------------------------------------------------------------------------------------|

func DeleteCommentHndlr(db *sql.DB) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		// Check if the request method is POST
		if r.Method != http.MethodPost {
			return "", nil, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"}
		}

		// Parse the form
		commentIDStr := r.FormValue("comment_id")    // comment_id is the name of the input field
		commentID, err := strconv.Atoi(commentIDStr) // convert string to int
		if err != nil {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid comment ID"}
		}

		// Get the post ID
		var postID int

		// Verify comment exists
		err = db.QueryRowContext(r.Context(), `SELECT post_id FROM comments WHERE id = ?`, commentID).Scan(&postID)
		if err != nil {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Comment not found"}
		}

		// Delete the comment
		_, err = db.ExecContext(r.Context(), `DELETE FROM comments WHERE id = ?`, commentID)
		if err != nil {
			return "", nil, fmt.Errorf("failed to delete comment: %w", err)
		}

		// Redirect to the post page
		http.Redirect(w, r, fmt.Sprintf("/posts/%d", postID), http.StatusSeeOther)
		return "", nil, nil
	}
}
