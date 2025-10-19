package comments

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"src/internal/errormsg"
	"src/internal/middleware"
	"src/internal/utils"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|
// CreateCommentHandler creates a new comment and redirects to the post
//--------------------------------------------------------------------------------------|

func CreateCommentHandler(db *sql.DB, ts *web.TemplateStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Printf("[handler] %s %s triggered", r.Method, r.URL.Path)

		// Only allow POST requests
		if r.Method != http.MethodPost {
			return "", nil, errormsg.ErrMethodNotAllowed
		}

		// Get user ID from context
		userID, ok := r.Context().Value(utils.CtxKeyUserID{}).(int)
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return "", nil, nil
		}

		// Get form values and validate them
		postID := r.FormValue("post_id")
		comment := ts.Sanitize(r.FormValue("comment"))
		parentID := r.FormValue("parent_id")

		// Validate the comment
		if err := errormsg.ValidateComment(comment); err != nil {
			return "create_comment.html", map[string]any{
				"Error": err.Error(),
			}, nil
		}

		// Check if the post exists
		postIDInt, err := strconv.Atoi(postID)
		if err != nil {
			return "", nil, errormsg.ErrInvalidPostID
		}

		// Check if the post exists
		var exists bool
		err = db.QueryRowContext(
			r.Context(),
			`SELECT EXISTS(SELECT 1 
			FROM posts 
			WHERE id = ?)`,
			postIDInt,
		).Scan(&exists)
		if err != nil || !exists {
			return "", nil, errormsg.ErrPostNotFound
		}

		// Check if the parent comment exists and belongs to the post we're commenting on
		// If the parent ID is empty, it's a root comment and doesn't need to be checked
		var parentIDInt sql.NullInt64
		if parentID != "" {
			var count int
			if err := db.QueryRowContext(
				r.Context(),
				`SELECT COUNT(*) 
				FROM comments 
				WHERE id = ? AND post_id = ?`,
				parentID,
				postIDInt,
			).Scan(&count); err != nil || count == 0 {
				return "", nil, errormsg.ErrParentCommentNotFound
			}
			var p int
			if err := db.QueryRowContext(
				r.Context(),
				`SELECT id 
				FROM comments 
				WHERE id = ?`,
				parentID,
			).Scan(&p); err == nil {
				parentIDInt = sql.NullInt64{Int64: int64(p), Valid: true}
			}
		}

		// Save the comment to the database
		if parentIDInt.Valid {
			_, err = db.ExecContext(
				r.Context(),
				`INSERT INTO comments (user_id, post_id, parent_id, content, created_at)
				 VALUES (?, ?, ?, ?, ?)`,
				userID,
				postIDInt,
				parentIDInt.Int64,
				comment,
				time.Now(),
			)
		} else {
			_, err = db.ExecContext(
				r.Context(),
				`INSERT INTO comments (user_id, post_id, content, created_at)
				 VALUES (?, ?, ?, ?)`,
				userID,
				postIDInt,
				comment,
				time.Now(),
			)
		}
		if err != nil {
			log.Printf("Failed to save comment: %v", err)
			return "", nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"Failed to save comment",
			)
		}

		// Redirect to the post
		http.Redirect(w, r, fmt.Sprintf("/posts/%d", postIDInt), http.StatusSeeOther)
		return "", nil, nil
	}
}

//--------------------------------------------------------------------------------------|
// DeleteCommentHandler deletes a comment and redirects to the post
//--------------------------------------------------------------------------------------|

func DeleteCommentHandler(db *sql.DB) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Printf("[handler] %s %s triggered", r.Method, r.URL.Path)

		if r.Method != http.MethodPost {
			return "", nil, errormsg.ErrMethodNotAllowed
		}

		userID, ok := r.Context().Value(utils.CtxKeyUserID{}).(int)
		if !ok || userID == 0 {
			return "", nil, errormsg.ErrUnauthorized
		}

		isAdmin, _ := r.Context().Value(utils.CtxKeyIsAdmin{}).(bool)

		commentIDStr := r.FormValue("comment_id")
		commentID, err := strconv.Atoi(commentIDStr)
		if err != nil {
			return "", nil, errormsg.ErrInvalidCommentID
		}

		var postID, commentUserID int
		err = db.QueryRowContext(
			r.Context(),
			`SELECT post_id, user_id FROM comments WHERE id = ?`,
			commentID,
		).Scan(&postID, &commentUserID)
		if err != nil {
			return "", nil, errormsg.ErrInvalidCommentID
		}

		if !isAdmin && commentUserID != userID {
			return "", nil, errormsg.ErrForbidden
		}

		_, err = db.ExecContext(
			r.Context(),
			`DELETE FROM comments WHERE id = ?`,
			commentID,
		)
		if err != nil {
			return "", nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"Failed to delete comment",
			)
		}

		http.Redirect(w, r, fmt.Sprintf("/posts/%d", postID), http.StatusSeeOther)
		return "", nil, nil
	}
}
