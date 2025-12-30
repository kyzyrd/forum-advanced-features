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

	"src/internal/auth"
	"src/internal/errmsg"
	"src/internal/models"
	"src/internal/posts"
	"src/internal/sessions"
	"src/internal/utils"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|

type DBRepo struct {
	db *sql.DB
}

func NewDBRepo(db *sql.DB) *DBRepo {
	return &DBRepo{db: db}
}

//--------------------------------------------------------------------------------------|

// CreateCommentHandler handles the creation of a new comment.
func CreateCommentHandler(db *sql.DB, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := utils.GetUserID(r.Context(), r, sm)
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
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

		renderForm := func(w http.ResponseWriter, errorMsg, body string, postID, userID int) {
			postsRepo := posts.NewDBRepo(db)
			post, err := postsRepo.GetPost(r.Context(), postID, userID)
			if err != nil {
				web.InternalServerError(w, r, ts, err, userID)
				return
			}

			comments, err := postsRepo.GetPostComments(r.Context(), postID, userID)
			if err != nil {
				web.InternalServerError(w, r, ts, err, userID)
				return
			}

			organized := posts.OrganizeComments(comments, models.MaxCommentDepth)
			ts.RenderTemplate(w, "post.html", map[string]any{
				"Post":     post,
				"Comments": organized,
				"UserID":   userID,
				"Error":    errorMsg,
				"Body":     body,
			})
		}

		if err := errmsg.ValidateCommentBody(body); err != nil {
			renderForm(w, err.Error(), body, postID, userID)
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
				http.Error(w, "Post not found", http.StatusNotFound)
				return
			}

			web.InternalServerError(w, r, ts, err, userID)
			return
		}
		http.Redirect(w, r, fmt.Sprintf("/posts/%d", postID), http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

// DeleteCommentHandler handles the deletion of a comment.
func DeleteCommentHandler(db *sql.DB, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := utils.GetUserID(r.Context(), r, sm)
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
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
		postID, err := repo.DeleteComment(r.Context(), commentID, userID)

		if err != nil {
			if errors.Is(err, errmsg.ErrCommentNotFound) {
				web.NotFound(w, r, ts, userID)
				return
			}

			web.InternalServerError(w, r, ts, err, userID)
			return
		}

		http.Redirect(w, r, fmt.Sprintf("/posts/%d", postID), http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

// CreateComment adds a internal/models.Comment to the database.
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
		if depth >= models.MaxCommentDepth {
			return errmsg.ErrCommentDepthExceeded
		}
		depth++
	}
	authRepo := auth.NewDBRepo(r.db)
	user, _ := authRepo.GetByID(ctx, userID)

	approvalStatus := models.StatusPending
	approved := 0
	if user != nil && (user.Role == models.RoleModerator || user.Role == models.RoleAdmin) {
		approvalStatus = models.StatusApproved
		approved = 1
	}

	_, err := r.db.ExecContext(ctx, `
		INSERT INTO comments (user_id, post_id, parent_id, body, depth, approval_status, approved)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, userID, postID, parentID, body, depth, approvalStatus, approved)
	if err != nil {
		if strings.Contains(err.Error(), "FOREIGN KEY constraint failed") {
			return errmsg.ErrForeignKeyConstraint
		}
		log.Printf("CreateComment error: %v", err)
	}
	return err
}

//--------------------------------------------------------------------------------------|

// DeleteComment removes a comment from the database.
func (r *DBRepo) DeleteComment(ctx context.Context, commentID, userID int) (int, error) {
	var postID int
	var commentUserID int

	err := r.db.QueryRowContext(ctx,
		`SELECT post_id, user_id FROM comments WHERE id = ?`, commentID).Scan(&postID, &commentUserID)
	if err == sql.ErrNoRows {
		return 0, errmsg.ErrCommentNotFound
	}
	if err != nil {
		log.Printf("Error retrieving details for comment %d: %v", commentID, err)
		return 0, fmt.Errorf("database query error: %w", err)
	}

	_, err = r.db.ExecContext(ctx, `DELETE FROM comments WHERE id = ?`, commentID)
	if err != nil {
		log.Printf("Error deleting comment %d: %v", commentID, err)
		return 0, fmt.Errorf("database exec error: %w", err)
	}

	return postID, nil
}
