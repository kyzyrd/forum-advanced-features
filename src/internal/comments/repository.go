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
func (r *DBRepo) DeleteComment(ctx context.Context, commentID int) (int, error) {
	var postID int
	err := r.db.QueryRowContext(ctx, `SELECT post_id FROM comments WHERE id = ?`, commentID).Scan(&postID)
	if err == sql.ErrNoRows {
		return 0, errmsg.ErrCommentNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("database query error: %w", err)
	}

	_, err = r.db.ExecContext(ctx, `DELETE FROM comments WHERE id = ?`, commentID)
	return postID, err
}

//--------------------------------------------------------------------------------------|

// GetComment retrieves a single comment by its ID.
func (r *DBRepo) GetComment(ctx context.Context, commentID int) (*models.Comment, error) {
	var c models.Comment
	var parentID sql.NullInt64
	err := r.db.QueryRowContext(ctx, `
		SELECT id, user_id, post_id, parent_id, body, depth, approval_status, approved, created_at 
		FROM comments WHERE id = ?`, commentID).Scan(
		&c.ID, &c.UserID, &c.PostID, &parentID, &c.Body, &c.Depth, &c.ApprovalStatus, &c.Approved, &c.CreatedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, errmsg.ErrCommentNotFound
		}
		return nil, err
	}
	c.ParentID = parentID
	return &c, nil
}

//--------------------------------------------------------------------------------------|

// GetPendingComments retrieves all comments that are currently pending approval.
func (r *DBRepo) GetPendingComments(ctx context.Context) ([]models.Comment, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT c.id, c.user_id, c.post_id, u.username, c.body, c.created_at, c.parent_id, c.depth, c.approval_status, c.approved
		FROM comments c
		JOIN users u ON c.user_id = u.id
		WHERE c.approval_status = ?
		ORDER BY c.created_at ASC`, models.StatusPending)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var comments []models.Comment
	for rows.Next() {
		var c models.Comment
		var parentID sql.NullInt64
		if err := rows.Scan(&c.ID, &c.UserID, &c.PostID, &c.Username, &c.Body, &c.CreatedAt, &parentID, &c.Depth, &c.ApprovalStatus, &c.Approved); err != nil {
			return nil, err
		}
		c.ParentID = parentID
		comments = append(comments, c)
	}
	return comments, nil
}

//--------------------------------------------------------------------------------------|

// ApproveComment sets the status of a comment to 'approved'.
func (r *DBRepo) ApproveComment(ctx context.Context, commentID int) error {
	_, err := r.db.ExecContext(ctx, `UPDATE comments SET approval_status = ?, approved = 1 WHERE id = ?`, models.StatusApproved, commentID)
	return err
}

//--------------------------------------------------------------------------------------|

// RejectComment sets the status of a comment to 'rejected'.
func (r *DBRepo) RejectComment(ctx context.Context, commentID int) error {
	_, err := r.db.ExecContext(ctx, `UPDATE comments SET approval_status = ?, approved = 0 WHERE id = ?`, models.StatusRejected, commentID)
	return err
}
