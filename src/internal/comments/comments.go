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
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|

type ctxKeyUserID struct{}

//--------------------------------------------------------------------------------------|

func CreateCommentHandler(db *sql.DB, ts *web.TemplateStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Println(">>> /comments/create handler triggered")

		if r.Method != http.MethodPost {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}
		}

		userID, ok := r.Context().Value(ctxKeyUserID{}).(int)
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return "", nil, nil
		}

		postID := r.FormValue("post_id")
		content := ts.Sanitize(r.FormValue("content"))
		parentID := r.FormValue("parent_id")

		if postID == "" || content == "" {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusBadRequest,
				Message: "Post ID and comment content required",
			}
		}
		if len([]rune(content)) > 1250 {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusBadRequest,
				Message: "Comment too long (max 1250 chars)",
			}
		}

		postIDInt, err := strconv.Atoi(postID)
		if err != nil {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusBadRequest,
				Message: "Invalid post_id",
			}
		}

		var exists bool
		err = db.QueryRowContext(
			r.Context(),
			`SELECT EXISTS(SELECT 1 FROM posts WHERE id = ?)`,
			postIDInt,
		).Scan(&exists)
		if err != nil || !exists {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusBadRequest,
				Message: "Post not found",
			}
		}

		var parentIDInt sql.NullInt64
		if parentID != "" {
			var count int
			if err := db.QueryRowContext(r.Context(),
				`SELECT COUNT(*) FROM comments WHERE id = ? AND post_id = ?`,
				parentID, postIDInt).Scan(&count); err != nil || count == 0 {
				return "", nil, errormsg.HTTPError{
					Code:    http.StatusBadRequest,
					Message: "Parent comment not found or mismatched post",
				}
			}
			var p int
			if err := db.QueryRowContext(
				r.Context(),
				`SELECT id FROM comments WHERE id = ?`,
				parentID,
			).Scan(&p); err == nil {
				parentIDInt = sql.NullInt64{Int64: int64(p), Valid: true}
			}
		}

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
			return "", nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"Failed to save comment",
			)
		}

		http.Redirect(w, r, fmt.Sprintf("/posts/%d", postIDInt), http.StatusSeeOther)
		return "", nil, nil
	}
}

//--------------------------------------------------------------------------------------|

func DeleteCommentHandler(db *sql.DB) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Println(">>> /comments/delete handler triggered")

		if r.Method != http.MethodPost {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}
		}

		commentIDStr := r.FormValue("comment_id")
		commentID, err := strconv.Atoi(commentIDStr)
		if err != nil {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusBadRequest,
				Message: "Invalid comment ID",
			}
		}

		var postID int
		err = db.QueryRowContext(r.Context(),
			`SELECT post_id FROM comments WHERE id = ?`,
			commentID,
		).Scan(&postID)
		if err != nil {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusBadRequest,
				Message: "Comment not found",
			}
		}

		_, err = db.ExecContext(r.Context(),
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
