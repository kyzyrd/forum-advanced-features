package comments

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
	"src/internal/security"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|
// CreateCommentHndlr handles creating new comments on posts.
//--------------------------------------------------------------------------------------|

func CreateCommentHndlr(db *sql.DB, tmpl *template.Template, csrfStore *security.CSRFStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		if r.Method != http.MethodPost {
			return "", nil, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"}
		}

		userID, ok := r.Context().Value("user_id").(int)
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return "", nil, nil
		}

		if err := r.ParseForm(); err != nil {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid form data"}
		}

		token := r.FormValue("csrf_token")
		if token == "" || !csrfStore.ValidateCSRF(token) {
			return "", nil, errormsg.HTTPError{Code: http.StatusForbidden, Message: "Invalid or missing CSRF token"}
		}

		postID := web.Sanitize(r.FormValue("post_id"))
		content := strings.TrimSpace(web.Sanitize(r.FormValue("content")))
		parentID := web.Sanitize(r.FormValue("parent_id"))

		if postID == "" || content == "" {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Post ID and comment content required"}
		}
		if len([]rune(content)) > 1250 {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Comment too long (max 1250 chars)"}
		}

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

		http.Redirect(w, r, fmt.Sprintf("/posts/%d", postIDInt), http.StatusSeeOther)
		return "", nil, nil
	}
}
