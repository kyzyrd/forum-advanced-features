package auth

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"src/internal/models"

	"github.com/google/uuid"
)

//--------------------------------------------------------------------------------------|

// SessionRepo defines the interface for session management operations.
type SessionRepo struct {
	db *sql.DB
}

//--------------------------------------------------------------------------------------|

// NewSessionRepo creates a new SessionRepo with the given database connection.
func NewSessionRepo(db *sql.DB) *SessionRepo {
	return &SessionRepo{db: db}
}

//--------------------------------------------------------------------------------------|

// CreateSession creates a new session for the given user ID, IP address, and user agent.
func (r *SessionRepo) CreateSession(ctx context.Context, userID int, ip, userAgent string) (*models.Session, error) {
	// Generate a new UuiD for the session ID
	id := uuid.New().String()
	now := time.Now()
	expiresAt := now.Add(1 * time.Hour) // срок жизни сессии: 1 час

	// Insert the new session into the database
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO sessions (id, user_id, ip_address, user_agent, created_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		id, userID, ip, userAgent, now, expiresAt,
	)
	// Handle potential errors
	if err != nil {
		return nil, err
	}

	// Return the created session
	return &models.Session{
		ID:        id,
		UserID:    userID,
		IPAddress: ip,
		UserAgent: userAgent,
		CreatedAt: now,
		ExpiresAt: expiresAt,
	}, nil
}

//--------------------------------------------------------------------------------------|

// GetSession retrieves a session by its ID.
func (r *SessionRepo) GetSession(ctx context.Context, id string) (*models.Session, error) {
	// Query the session by ID
	row := r.db.QueryRowContext(ctx,
		`SELECT id, user_id, ip_address, user_agent, created_at, expires_at
		 FROM sessions WHERE id = ?`, id)

	// Scan the result into a Session struct
	var s models.Session
	if err := row.Scan(&s.ID, &s.UserID, &s.IPAddress, &s.UserAgent, &s.CreatedAt, &s.ExpiresAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, sql.ErrNoRows
		}
		return nil, err
	}

	// Return the retrieved session
	return &s, nil
}

//--------------------------------------------------------------------------------------|

// DeleteSession deletes a session by its ID.
func (r *SessionRepo) DeleteSession(ctx context.Context, id string) error {
	// Delete the session from the database
	res, err := r.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, id)
	if err != nil {
		return err
	}
	// Check if any row was affected (i.e., session existed)
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}
