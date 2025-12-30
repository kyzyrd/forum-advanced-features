package moderator

import (
	"context"
	"database/sql"
)

//--------------------------------------------------------------------------------------|

// DBRepo handles database operations for the moderator package.
type DBRepo struct {
	db *sql.DB
}

// NewDBRepo creates a new moderator repository.
func NewDBRepo(db *sql.DB) *DBRepo {
	return &DBRepo{db: db}
}

//--------------------------------------------------------------------------------------|

// CreateModRequest saves a new moderator request to the database.
func (r *DBRepo) CreateModRequest(ctx context.Context, userID int) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO moderator_requests (user_id, status)
		VALUES (?, 'pending')
		ON CONFLICT(user_id) DO UPDATE SET status = 'pending', requested_at = CURRENT_TIMESTAMP`, userID)
	return err
}

//--------------------------------------------------------------------------------------|

// CreateReport saves a content report to the database.
func (r *DBRepo) CreateReport(ctx context.Context, reporterID, targetID int, targetType, reason, description string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO reports (reporter_id, target_type, target_id, reason, description, status)
		VALUES (?, ?, ?, ?, ?, 'pending')`, reporterID, targetType, targetID, reason, description)
	return err
}
