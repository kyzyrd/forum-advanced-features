package auth

import (
	"context"
	"database/sql"
	"time"

	"src/pkg/models"

	"github.com/google/uuid"
)

//--------------------------------------------------------------------------------------|

type SessionRepo struct {
	db *sql.DB
}

//--------------------------------------------------------------------------------------|

func NewSessionRepo(db *sql.DB) *SessionRepo {
	return &SessionRepo{db: db}
}

//--------------------------------------------------------------------------------------|

// Create a new session
func (r *SessionRepo) CreateSession(ctx context.Context, userID int, ip, userAgent string) (*models.Session, error) {
	id := uuid.New().String()
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO sessions (id, user_id, ip_address, user_agent, created_at)
		 VALUES (?, ?, ?, ?, ?)`,
		id, userID, ip, userAgent, time.Now(),
	)
	if err != nil {
		return nil, err
	}

	return &models.Session{
		ID:        id,
		UserID:    userID,
		IPAddress: ip,
		UserAgent: userAgent,
		CreatedAt: time.Now(),
	}, nil
}

//--------------------------------------------------------------------------------------|

// Get session by ID
func (r *SessionRepo) GetSession(ctx context.Context, id string) (*models.Session, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT id, user_id, ip_address, user_agent, created_at
		 FROM sessions WHERE id = ?`, id)

	var s models.Session
	if err := row.Scan(&s.ID, &s.UserID, &s.IPAddress, &s.UserAgent, &s.CreatedAt); err != nil {
		return nil, err
	}
	return &s, nil
}

//--------------------------------------------------------------------------------------|

// Delete session (logout)
func (r *SessionRepo) DeleteSession(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, id)
	return err
}
