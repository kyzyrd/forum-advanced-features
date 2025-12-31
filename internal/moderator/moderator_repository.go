package moderator

import (
	"context"
	"database/sql"
	"forum/internal/models"
)

//--------------------------------------------------------------------------------------|

type Repository interface {
	CreateModRequest(ctx context.Context, userID int) error
	CreateReport(ctx context.Context, reporterID, targetID int, targetType, reason, description string) error
}

type sqlRepository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) Repository {
	return &sqlRepository{db: db}
}

//--------------------------------------------------------------------------------------|

// CreateModRequest saves a new moderator request to the database.
func (r *sqlRepository) CreateModRequest(ctx context.Context, userID int) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO moderator_requests (user_id, status)
		VALUES (?, ?)
		ON CONFLICT(user_id) DO UPDATE SET status = ?, requested_at = CURRENT_TIMESTAMP`, userID, models.StatusPending, models.StatusPending)
	return err
}

//--------------------------------------------------------------------------------------|

// CreateReport saves a content report to the database.
func (r *sqlRepository) CreateReport(ctx context.Context, reporterID, targetID int, targetType, reason, description string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO reports (reporter_id, target_type, target_id, reason, description, status)
		VALUES (?, ?, ?, ?, ?, ?)`, reporterID, targetType, targetID, reason, description, models.StatusPending)
	return err
}
