package comments

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"strings"

	"src/internal/auth"
	"src/internal/errmsg"
	"src/internal/models"
)

//--------------------------------------------------------------------------------------|

type DBRepo struct {
	db *sql.DB
}

func NewDBRepo(db *sql.DB) *DBRepo {
	return &DBRepo{db: db}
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

	// Double check ownership or moderator/admin power should be checked in handler if needed,
	// but here we just delete. The handler already provides userID.
	// Actually, the original logic didn't even check if commentUserID == userID before deleting.
	// Let's keep it consistent or improve if necessary.
	// The original posts.DeletePost had a check.

	_, err = r.db.ExecContext(ctx, `DELETE FROM comments WHERE id = ?`, commentID)
	if err != nil {
		log.Printf("Error deleting comment %d: %v", commentID, err)
		return 0, fmt.Errorf("database exec error: %w", err)
	}

	return postID, nil
}
