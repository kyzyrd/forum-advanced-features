package auth

import (
	"context"
	"database/sql"
	"errors"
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

func (r *SessionRepo) CreateSession(ctx context.Context, userID int, ip, userAgent string) (*models.Session, error) {
	id := uuid.New().String()
	now := time.Now()
	expiresAt := now.Add(24 * time.Hour) // срок жизни сессии: 1 день

	_, err := r.db.ExecContext(ctx,
		`INSERT INTO sessions (id, user_id, ip_address, user_agent, created_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		id, userID, ip, userAgent, now, expiresAt,
	)
	if err != nil {
		return nil, err
	}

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

func (r *SessionRepo) GetSession(ctx context.Context, id string) (*models.Session, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT id, user_id, ip_address, user_agent, created_at, expires_at
		 FROM sessions WHERE id = ?`, id)

	var s models.Session
	if err := row.Scan(&s.ID, &s.UserID, &s.IPAddress, &s.UserAgent, &s.CreatedAt, &s.ExpiresAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, sql.ErrNoRows
		}
		return nil, err
	}
	return &s, nil
}

//--------------------------------------------------------------------------------------|

func (r *SessionRepo) DeleteSession(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}
