package sessions

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"src/internal/errmsg"
	"src/internal/models"
	"time"
)

//--------------------------------------------------------------------------------------|

const DefaultSessionTTL = 24 * time.Hour

//--------------------------------------------------------------------------------------|

type SessionStorage interface {
	CreateSession(ctx context.Context, userID int, ip, userAgent string) (*models.Session, error)
	GetSession(ctx context.Context, id string) (*models.Session, error)
	DeleteSession(ctx context.Context, id string) error
}

//--------------------------------------------------------------------------------------|

type DBSessionStorage struct {
	db *sql.DB
}

//--------------------------------------------------------------------------------------|

type SessionManager struct {
	storage SessionStorage
	ttl     time.Duration
}

func NewSessionManager(db *sql.DB, ttl time.Duration) *SessionManager {
	if ttl == 0 {
		ttl = DefaultSessionTTL
	}
	return &SessionManager{
		storage: &DBSessionStorage{db: db},
		ttl:     ttl,
	}
}

//--------------------------------------------------------------------------------------|

func (sm *SessionManager) CreateSession(ctx context.Context, userID int, ip, userAgent string) (*models.Session, error) {
	return sm.storage.CreateSession(ctx, userID, ip, userAgent)
}

//--------------------------------------------------------------------------------------|

func (sm *SessionManager) GetSession(ctx context.Context, id string) (*models.Session, error) {
	return sm.storage.GetSession(ctx, id)
}

//--------------------------------------------------------------------------------------|

func (sm *SessionManager) DeleteSession(ctx context.Context, id string) error {
	return sm.storage.DeleteSession(ctx, id)
}

//--------------------------------------------------------------------------------------|

func (s *DBSessionStorage) CreateSession(ctx context.Context, userID int, ip, userAgent string) (*models.Session, error) {
	idBytes := make([]byte, 32)
	if _, err := rand.Read(idBytes); err != nil {
		return nil, err
	}
	id := base64.URLEncoding.EncodeToString(idBytes)
	expiresAt := time.Now().Add(DefaultSessionTTL)

	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (id, user_id, ip_address, user_agent, created_at, expires_at) 
		 VALUES (?, ?, ?, ?, ?, ?)`,
		id, userID, ip, userAgent, time.Now(), expiresAt)
	if err != nil {
		return nil, err
	}

	return &models.Session{
		ID:        id,
		UserID:    userID,
		IPAddress: ip,
		UserAgent: userAgent,
		CreatedAt: time.Now(),
		ExpiresAt: expiresAt,
	}, nil
}

//--------------------------------------------------------------------------------------|

func (s *DBSessionStorage) GetSession(ctx context.Context, id string) (*models.Session, error) {
	var session models.Session
	err := s.db.QueryRowContext(ctx,
		`SELECT id, user_id, ip_address, user_agent, created_at, expires_at 
		 FROM sessions WHERE id = ? AND expires_at > ?`,
		id, time.Now()).Scan(
		&session.ID, &session.UserID, &session.IPAddress, &session.UserAgent, &session.CreatedAt, &session.ExpiresAt)
	if err != nil {
		return nil, errmsg.ErrSessionNotFound
	}
	return &session, nil
}

//--------------------------------------------------------------------------------------|

func (s *DBSessionStorage) DeleteSession(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, id)
	return err
}
