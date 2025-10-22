package comments

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"

	"src/internal/errmsg"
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

func CreateCommentHandler(db *sql.DB, ts *web.TemplateStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		utils.LogHandler(r) //////////////////////////////DEBUG

		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		userID := utils.GetUserID(db, r)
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
			http.Error(w, "Invalid post ID", http.StatusBadRequest)
			return
		}
		body := r.FormValue("body")
		if err := errmsg.ValidateCommentBody(body); err != nil {
			ts.RenderTemplate(w, "create_post.html", map[string]any{"Error": err.Error()})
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
			http.Error(w, "Failed to save comment", http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, fmt.Sprintf("/posts/%d", postID), http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

func DeleteCommentHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		utils.LogHandler(r) //////////////////////////////DEBUG

		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		userID := utils.GetUserID(db, r)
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

		repo := NewDBRepo(db)
		if err := repo.DeleteComment(r.Context(), commentID, userID); err != nil {
			http.Error(w, "Failed to delete comment", http.StatusInternalServerError)
			return
		}

		var postID int
		err = db.QueryRowContext(r.Context(), `SELECT post_id FROM comments WHERE id = ?`, commentID).Scan(&postID)
		if err != nil {
			http.Redirect(w, r, "/posts", http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, fmt.Sprintf("/posts/%d", postID), http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

func (r *DBRepo) CreateComment(ctx context.Context, userID, postID int, body string, parentID sql.NullInt64) error {
	var depth int
	if parentID.Valid {
		_ = r.db.QueryRowContext(ctx, `SELECT depth FROM comments WHERE id = ?`, parentID.Int64).Scan(&depth)
		if depth >= 5 {
			return errors.New("depth limit reached")
		}
		depth++
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO comments (user_id, post_id, parent_id, body, depth)
		VALUES (?, ?, ?, ?, ?)`, userID, postID, parentID, body, depth)
	if err != nil {
		log.Printf("CreateComment error: %v", err)
	}
	return err
}

//--------------------------------------------------------------------------------------|

func (r *DBRepo) DeleteComment(ctx context.Context, commentID, userID int) error {
	var commentUserID int
	err := r.db.QueryRowContext(ctx, `SELECT user_id FROM comments WHERE id = ?`, commentID).Scan(&commentUserID)
	if err != nil || commentUserID != userID {
		return errmsg.ErrCommentNotFound
	}
	_, err = r.db.ExecContext(ctx, `DELETE FROM comments WHERE id = ?`, commentID)
	return err
}
