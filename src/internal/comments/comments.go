package comments

import (
	"context"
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
// CommentRepository interface for comment-related database operations
//--------------------------------------------------------------------------------------|

type CommentRepository interface {
	CreateComment(ctx context.Context, userID, postID int, body string, parentID sql.NullInt64) error
	DeleteComment(ctx context.Context, commentID, userID int, isAdmin bool) error
}

//--------------------------------------------------------------------------------------|
// DBRepo implements CommentRepository using a database connection
//--------------------------------------------------------------------------------------|

type DBRepo struct {
	db                   *sql.DB
	createStmt           *sql.Stmt
	createWithParentStmt *sql.Stmt
	deleteStmt           *sql.Stmt
	existsPostStmt       *sql.Stmt
	existsParentStmt     *sql.Stmt
	commentOwnerStmt     *sql.Stmt
}

func NewDBRepo(db *sql.DB, ctx context.Context) *DBRepo {
	createStmt, _ := db.PrepareContext(ctx,
		`INSERT INTO comments (user_id, post_id, content, created_at)
		 VALUES (?, ?, ?, ?)`)
	createWithParentStmt, _ := db.PrepareContext(ctx,
		`INSERT INTO comments (user_id, post_id, parent_id, content, created_at)
		 VALUES (?, ?, ?, ?, ?)`)
	deleteStmt, _ := db.PrepareContext(ctx,
		`DELETE FROM comments WHERE id = ?`)
	existsPostStmt, _ := db.PrepareContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM posts WHERE id = ?)`)
	existsParentStmt, _ := db.PrepareContext(ctx,
		`SELECT COUNT(*) FROM comments WHERE id = ? AND post_id = ?`)
	commentOwnerStmt, _ := db.PrepareContext(ctx,
		`SELECT post_id, user_id FROM comments WHERE id = ?`)

	return &DBRepo{
		db:                   db,
		createStmt:           createStmt,
		createWithParentStmt: createWithParentStmt,
		deleteStmt:           deleteStmt,
		existsPostStmt:       existsPostStmt,
		existsParentStmt:     existsParentStmt,
		commentOwnerStmt:     commentOwnerStmt,
	}
}

//--------------------------------------------------------------------------------------|
// CreateComment creates a new comment in the database
//--------------------------------------------------------------------------------------|

func (r *DBRepo) CreateComment(
	ctx context.Context,
	userID, postID int,
	body string,
	parentID sql.NullInt64,
) error {
	var exists bool
	if err := r.existsPostStmt.QueryRowContext(
		ctx,
		postID,
	).Scan(&exists); err != nil || !exists {
		return errormsg.ErrPostNotFound
	}

	if parentID.Valid {
		var count int
		if err := r.existsParentStmt.QueryRowContext(
			ctx,
			parentID.Int64,
			postID,
		).Scan(&count); err != nil || count == 0 {
			return errormsg.ErrParentCommentNotFound
		}
		_, err := r.createWithParentStmt.ExecContext(
			ctx,
			userID,
			postID,
			parentID.Int64,
			body,
			time.Now(),
		)
		return err
	}
	_, err := r.createStmt.ExecContext(ctx, userID, postID, body, time.Now())
	return err
}

//--------------------------------------------------------------------------------------|
// DeleteComment deletes a comment from the database
//--------------------------------------------------------------------------------------|

func (r *DBRepo) DeleteComment(
	ctx context.Context,
	commentID, userID int,
	isAdmin bool,
) error {
	var postID, commentUserID int
	if err := r.commentOwnerStmt.QueryRowContext(
		ctx,
		commentID,
	).Scan(&postID, &commentUserID); err != nil {
		return errormsg.ErrInvalidCommentID
	}

	if !isAdmin && commentUserID != userID {
		return errormsg.ErrForbidden
	}

	_, err := r.deleteStmt.ExecContext(ctx, commentID)
	return err
}

//--------------------------------------------------------------------------------------|
// CreateCommentHandler creates a new comment and redirects to the post
//--------------------------------------------------------------------------------------|

func CreateCommentHandler(
	repo CommentRepository,
	ts *web.TemplateStore,
) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Printf("[handler] %s %s triggered", r.Method, r.URL.Path)

		if r.Method != http.MethodPost {
			return "", nil, errormsg.ErrMethodNotAllowed
		}

		userID, ok := r.Context().Value(utils.CtxKeyUserID{}).(int)
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return "", nil, nil
		}

		postIDStr := r.FormValue("post_id")
		comment := r.FormValue("comment")
		parentIDStr := r.FormValue("parent_id")

		if err := errormsg.ValidateComment(comment); err != nil {
			return "create_comment.html", map[string]any{"Error": err.Error()}, nil
		}

		postID, err := strconv.Atoi(postIDStr)
		if err != nil {
			return "", nil, errormsg.ErrInvalidPostID
		}

		var parentID sql.NullInt64
		if parentIDStr != "" {
			p, err := strconv.Atoi(parentIDStr)
			if err == nil {
				parentID = sql.NullInt64{Int64: int64(p), Valid: true}
			}
		}

		if err := repo.CreateComment(r.Context(), userID, postID, comment, parentID); err != nil {
			log.Printf("Failed to save comment: %v", err)
			return "", nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"Failed to save comment",
			)
		}

		http.Redirect(w, r, fmt.Sprintf("/posts/%d", postID), http.StatusSeeOther)
		return "", nil, nil
	}
}

//--------------------------------------------------------------------------------------|
// DeleteCommentHandler deletes a comment and redirects to the post
//--------------------------------------------------------------------------------------|

func DeleteCommentHandler(repo CommentRepository) middleware.PageHandler {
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

		if err := repo.DeleteComment(r.Context(), commentID, userID, isAdmin); err != nil {
			return "", nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"Failed to delete comment",
			)
		}

		var postID int
		if err := repo.(*DBRepo).commentOwnerStmt.QueryRowContext(
			r.Context(),
			commentID,
		).Scan(&postID, new(int)); err == nil {
			http.Redirect(w, r, fmt.Sprintf("/posts/%d", postID), http.StatusSeeOther)
		} else {
			http.Redirect(w, r, "/posts", http.StatusSeeOther)
		}
		return "", nil, nil
	}
}
