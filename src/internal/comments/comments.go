package comments

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"src/internal/errmsg"
	"src/internal/sessions"
	"src/internal/utils"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|

type CommentRepository interface {
	CreateComment(ctx context.Context, userID, postID int, body string, parentID sql.NullInt64) error
	DeleteComment(ctx context.Context, commentID, userID int) error
}

//--------------------------------------------------------------------------------------|

type DBRepo struct {
	db *sql.DB
}

func NewDBRepo(db *sql.DB) *DBRepo {
	return &DBRepo{db: db}
}

//--------------------------------------------------------------------------------------|

func CreateCommentHandler(db *sql.DB, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// utils.LogHandler(r) //////////////////////////////DEBUG

		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		userID := utils.GetUserID(r.Context(), r, sm)
		if userID == 0 {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		if err := r.ParseForm(); err != nil {
			http.Error(w, "Invalid form data", http.StatusBadRequest)
			return
		}

		postID, err := strconv.Atoi(r.FormValue("post_id"))
		if err != nil {
			http.Redirect(w, r, "/posts", http.StatusSeeOther)
			return
		}
		body := r.FormValue("body")
		if err := errmsg.ValidateCommentBody(body); err != nil {
			log.Printf("Comment validation failed for post %d: %v", postID, err)
			http.Redirect(w, r, fmt.Sprintf("/posts/%d", postID), http.StatusSeeOther)
			return
		}

		var parentID sql.NullInt64
		if parentIDStr := r.FormValue("parent_id"); parentIDStr != "" {
			p, err := strconv.Atoi(parentIDStr)
			if err == nil {
				parentID = sql.NullInt64{Int64: int64(p), Valid: true}
			}
		}

		repo := NewDBRepo(db)
		if err := repo.CreateComment(r.Context(), userID, postID, body, parentID); err != nil {
			if errors.Is(err, errmsg.ErrCommentDepthExceeded) {
				http.Error(w, "Reply depth limit reached", http.StatusBadRequest)
				return
			}

			if errors.Is(err, errmsg.ErrParentCommentNotFound) {
				http.Error(w, "Parent comment not found", http.StatusBadRequest)
				return
			}

			if errors.Is(err, errmsg.ErrPostNotFound) {
				http.Redirect(w, r, "/posts", http.StatusSeeOther)
				return
			}

			log.Printf("CreateComment failed: %v", err)
			http.Error(w, "Failed to save comment", http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, fmt.Sprintf("/posts/%d", postID), http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

func DeleteCommentHandler(db *sql.DB, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// utils.LogHandler(r) //////////////////////////////DEBUG

		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		userID := utils.GetUserID(r.Context(), r, sm)
		if userID == 0 {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		if err := r.ParseForm(); err != nil {
			http.Error(w, "Invalid form data", http.StatusBadRequest)
			return
		}

		commentID, err := strconv.Atoi(r.FormValue("comment_id"))
		if err != nil {
			http.Error(w, "Invalid comment ID", http.StatusBadRequest)
			return
		}

		var postID int
		err = db.QueryRowContext(r.Context(), `SELECT post_id FROM comments WHERE id = ?`, commentID).Scan(&postID)
		if err == sql.ErrNoRows {
			http.Redirect(w, r, "/posts", http.StatusNotFound)
			return
		}
		if err != nil {
			log.Printf("Error retrieving post ID for comment %d: %v", commentID, err)
			http.Error(w, "Failed to process request", http.StatusInternalServerError)
			return
		}

		repo := NewDBRepo(db)
		if err := repo.DeleteComment(r.Context(), commentID, userID); err != nil {
			if errors.Is(err, errmsg.ErrCommentNotFound) {
				http.Error(w, "You are not authorized to delete this comment", http.StatusUnauthorized)
				return
			}
			log.Printf("Failed to delete comment %d: %v", commentID, err)
			http.Error(w, "Failed to delete comment", http.StatusInternalServerError)
			return
		}

		http.Redirect(w, r, fmt.Sprintf("/posts/%d", postID), http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

func (r *DBRepo) CreateComment(ctx context.Context, userID, postID int, body string, parentID sql.NullInt64) error {
	var depth int
	if parentID.Valid {
		err := r.db.QueryRowContext(ctx, `SELECT depth FROM comments WHERE id = ?`, parentID.Int64).Scan(&depth)

		if err == sql.ErrNoRows {
			return errmsg.ErrParentCommentNotFound
		}
		if err != nil {
			log.Printf("Error checking parent comment depth: %v", err)
			return fmt.Errorf("database query error: %w", err)
		}
		if depth >= 9 {
			return errmsg.ErrCommentDepthExceeded
		}
		depth++
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO comments (user_id, post_id, parent_id, body, depth)
		VALUES (?, ?, ?, ?, ?)`, userID, postID, parentID, body, depth)
	if err != nil {
		if strings.Contains(err.Error(), "FOREIGN KEY constraint failed") {
			return errmsg.ErrPostNotFound
		}
		log.Printf("CreateComment error: %v", err)
	}
	return err
}

//--------------------------------------------------------------------------------------|

func (r *DBRepo) DeleteComment(ctx context.Context, commentID, userID int) error {
	var commentUserID int
	err := r.db.QueryRowContext(ctx, `SELECT user_id FROM comments WHERE id = ?`, commentID).Scan(&commentUserID)
	if err == sql.ErrNoRows {
		return errmsg.ErrCommentNotFound
	}
	if err != nil {
		log.Printf("Error retrieving user ID for comment %d: %v", commentID, err)
		return fmt.Errorf("database query error: %w", err)
	}

	if commentUserID != userID {
		return errmsg.ErrCommentNotFound
	}
	_, err = r.db.ExecContext(ctx, `DELETE FROM comments WHERE id = ?`, commentID)
	return err
}
