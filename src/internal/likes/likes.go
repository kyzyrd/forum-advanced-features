package likes

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"strconv"

	"src/internal/db"
	"src/internal/errormsg"
	"src/internal/middleware"
	"src/internal/utils"
	"src/web"
)

//--------------------------------------------------------------------------------------|
// LikeRepo and LikeRepository implementation
//--------------------------------------------------------------------------------------|

type LikeRepo struct {
	db              *sql.DB
	insertStmt      *sql.Stmt
	postUserStmt    *sql.Stmt
	commentUserStmt *sql.Stmt
	commentPostStmt *sql.Stmt
}

//--------------------------------------------------------------------------------------|

func NewLikeRepo(db *sql.DB, ctx context.Context) *LikeRepo {
	insertStmt, _ := db.PrepareContext(ctx, `INSERT INTO likes (user_id, target_id, target_type, value) VALUES (?, ?, ?, ?) ON CONFLICT(user_id, target_id, target_type) DO UPDATE SET value = excluded.value`)
	postUserStmt, _ := db.PrepareContext(ctx, `SELECT user_id FROM posts WHERE id = ?`)
	commentUserStmt, _ := db.PrepareContext(ctx, `SELECT user_id FROM comments WHERE id = ?`)
	commentPostStmt, _ := db.PrepareContext(ctx, `SELECT post_id FROM comments WHERE id = ?`)
	return &LikeRepo{db, insertStmt, postUserStmt, commentUserStmt, commentPostStmt}
}

//--------------------------------------------------------------------------------------|

type LikeRepository interface {
	ToggleLike(
		ctx context.Context,
		userID, targetID int,
		targetType string,
		value int,
	) error
	GetTargetOwner(
		ctx context.Context,
		targetID int,
		targetType string,
	) (int, error)
	GetCommentPostID(
		ctx context.Context,
		commentID int,
	) (int, error)
}

//--------------------------------------------------------------------------------------|

func (r *LikeRepo) ToggleLike(
	ctx context.Context,
	userID, targetID int,
	targetType string,
	value int,
) error {
	_, err := r.insertStmt.ExecContext(ctx, userID, targetID, targetType, value)
	return err
}

//--------------------------------------------------------------------------------------|

func (r *LikeRepo) GetTargetOwner(
	ctx context.Context,
	targetID int,
	targetType string,
) (int, error) {
	var userID int
	stmt := r.postUserStmt
	if targetType == "comment" {
		stmt = r.commentUserStmt
	}
	err := stmt.QueryRowContext(ctx, targetID).Scan(&userID)
	return userID, err
}

//--------------------------------------------------------------------------------------|

func (r *LikeRepo) GetCommentPostID(
	ctx context.Context,
	commentID int,
) (int, error) {
	var postID int
	err := r.commentPostStmt.QueryRowContext(ctx, commentID).Scan(&postID)
	return postID, err
}

//--------------------------------------------------------------------------------------|
// ToggleLikeHandler handles POST requests to /likes to add or update a like/dislike.
//--------------------------------------------------------------------------------------|

func ToggleLikeHandler(repo LikeRepository, ts *web.TemplateStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Printf("[handler] %s %s triggered", r.Method, r.URL.Path)

		if r.Method != http.MethodPost {
			return "posts.html", map[string]any{"Error": errormsg.ErrMethodNotAllowed.Message}, nil
		}

		userID, ok := r.Context().Value(utils.CtxKeyUserID{}).(int)
		if !ok {
			return "posts.html", map[string]any{"Error": "Please log in to like content"}, nil
		}

		targetIDStr := r.FormValue("target_id")
		targetType := r.FormValue("target_type")
		valueStr := r.FormValue("value")

		if targetIDStr == "" || targetType == "" || valueStr == "" {
			return "posts.html", map[string]any{"Error": errormsg.ErrInvalidTargetType.Message}, nil
		}

		targetID, err := strconv.Atoi(targetIDStr)
		if err != nil {
			return "posts.html", map[string]any{"Error": errormsg.ErrInvalidTargetType.Message}, nil
		}

		if targetType != "post" && targetType != "comment" {
			return "posts.html", map[string]any{"Error": errormsg.ErrInvalidTargetType.Message}, nil
		}

		exists, err := db.Exists(r.Context(), repo.(*LikeRepo).db, targetType+"s", "id", targetID)
		if err != nil || !exists {
			return "posts.html", map[string]any{"Error": errormsg.ErrInvalidTargetType.Message}, nil
		}

		value, err := strconv.Atoi(valueStr)
		if err != nil || (value != 1 && value != -1) {
			return "posts.html", map[string]any{"Error": errormsg.ErrInvalidTargetType.Message}, nil
		}

		ownerID, err := repo.GetTargetOwner(r.Context(), targetID, targetType)
		if err != nil || ownerID == userID {
			return "posts.html", map[string]any{"Error": errormsg.ErrCannotLikeOwnPostOrComment.Message}, nil
		}

		if err := repo.ToggleLike(r.Context(), userID, targetID, targetType, value); err != nil {
			return "posts.html", map[string]any{"Error": "Failed to save like/dislike"}, nil
		}

		redirectURL := "/posts"
		if targetType == "post" {
			redirectURL = fmt.Sprintf("/posts/%d", targetID)
		} else {
			if postID, err := repo.GetCommentPostID(r.Context(), targetID); err == nil {
				redirectURL = fmt.Sprintf("/posts/%d", postID)
			}
		}

		http.Redirect(w, r, redirectURL, http.StatusSeeOther)
		return "", nil, nil
	}
}
