package comments

import (
	"context"
	"database/sql"
	"fmt"
	"forum/internal/models"
	"forum/internal/validator"
	"log"
	"strings"
)

//--------------------------------------------------------------------------------------|

type Repository interface {
	CreateComment(ctx context.Context, userID, postID int, isPrivileged bool, body string, parentID sql.NullInt64) error
	DeleteComment(ctx context.Context, commentID int) (int, error)
	GetComment(ctx context.Context, commentID int) (*models.Comment, error)
	GetPendingComments(ctx context.Context) ([]models.Comment, error)
	ApproveComment(ctx context.Context, commentID int) error
	RejectComment(ctx context.Context, commentID int) error
}

//--------------------------------------------------------------------------------------|

type sqlRepository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) Repository {
	return &sqlRepository{db: db}
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) CreateComment(ctx context.Context, userID, postID int, isPrivileged bool, body string, parentID sql.NullInt64) error {
	var depth int
	if parentID.Valid {
		err := r.db.QueryRowContext(ctx, `SELECT depth FROM comments WHERE id = ?`, parentID.Int64).Scan(&depth)

		if err == sql.ErrNoRows {
			return models.ErrParentCommentNotFound
		}
		if err != nil {
			log.Printf("Error checking parent comment depth: %v", err)
			return fmt.Errorf("database query error: %w", err)
		}
		if depth >= models.MaxCommentDepth {
			return validator.ErrCommentDepthExceeded
		}
		depth++
	}

	approvalStatus := models.StatusPending
	approved := 0
	if isPrivileged {
		approvalStatus = models.StatusApproved
		approved = 1
	}

	_, err := r.db.ExecContext(ctx, `
		INSERT INTO comments (user_id, post_id, parent_id, body, depth, approval_status, approved)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, userID, postID, parentID, body, depth, approvalStatus, approved)
	if err != nil {
		if strings.Contains(err.Error(), "FOREIGN KEY constraint failed") {
			return models.ErrForeignKeyConstraint
		}
		return fmt.Errorf("create comment failed: %w", err)
	}
	return nil
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) DeleteComment(ctx context.Context, commentID int) (int, error) {
	var postID int
	err := r.db.QueryRowContext(ctx, `SELECT post_id FROM comments WHERE id = ?`, commentID).Scan(&postID)
	if err == sql.ErrNoRows {
		return 0, models.ErrCommentNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("database query error: %w", err)
	}

	_, err = r.db.ExecContext(ctx, `DELETE FROM comments WHERE id = ?`, commentID)
	if err != nil {
		return 0, fmt.Errorf("delete comment failed: %w", err)
	}
	return postID, nil
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) GetComment(ctx context.Context, commentID int) (*models.Comment, error) {
	var c models.Comment
	var parentID sql.NullInt64
	err := r.db.QueryRowContext(ctx, `
		SELECT id, user_id, post_id, parent_id, body, depth, approval_status, approved, created_at 
		FROM comments WHERE id = ?`, commentID).Scan(
		&c.ID, &c.UserID, &c.PostID, &parentID, &c.Body, &c.Depth, &c.ApprovalStatus, &c.Approved, &c.CreatedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, models.ErrCommentNotFound
		}
		return nil, fmt.Errorf("get comment failed: %w", err)
	}
	c.ParentID = parentID
	return &c, nil
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) GetPendingComments(ctx context.Context) ([]models.Comment, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT c.id, c.user_id, c.post_id, u.username, c.body, c.created_at, c.parent_id, c.depth, c.approval_status, c.approved
		FROM comments c
		JOIN users u ON c.user_id = u.id
		WHERE c.approval_status = ?
		ORDER BY c.created_at ASC`, models.StatusPending)
	if err != nil {
		return nil, fmt.Errorf("get pending comments failed: %w", err)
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

func (r *sqlRepository) ApproveComment(ctx context.Context, commentID int) error {
	_, err := r.db.ExecContext(ctx, `UPDATE comments SET approval_status = ?, approved = 1 WHERE id = ?`, models.StatusApproved, commentID)
	if err != nil {
		return fmt.Errorf("approve comment failed: %w", err)
	}
	return nil
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) RejectComment(ctx context.Context, commentID int) error {
	_, err := r.db.ExecContext(ctx, `UPDATE comments SET approval_status = ?, approved = 0 WHERE id = ?`, models.StatusRejected, commentID)
	if err != nil {
		return fmt.Errorf("reject comment failed: %w", err)
	}
	return nil
}

//--------------------------------------------------------------------------------------|
