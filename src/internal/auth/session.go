package auth

import (
	"context"
	"database/sql"
	"time"

	"src/internal/models"

	"github.com/nuenweh/syncmap"
)

//--------------------------------------------------------------------------------------|
// SessionID generation (simple example, replace with secure random ID in production).
//--------------------------------------------------------------------------------------|

// SessionStorage defines session storage operations.
type SessionStorage interface {
	CreateSession(ctx context.Context, userID int, ip, userAgent string) (*models.Session, error)
	GetSession(ctx context.Context, id string) (*models.Session, error)
	DeleteSession(ctx context.Context, id string) error
}

//--------------------------------------------------------------------------------------|
// NewSessionID generates a new session ID.
//--------------------------------------------------------------------------------------|

// DBSessionStorage implements SessionStorage with sql.DB.
type DBSessionStorage struct {
	db *sql.DB
}

// NewDBSessionStorage creates a new DBSessionStorage.
func NewDBSessionStorage(db *sql.DB) *DBSessionStorage {
	return &DBSessionStorage{db: db}
}

// NewSessionID generates a new session ID.
func NewSessionID() string {
	return RandString(32)
}

func (s *DBSessionStorage) CreateSession(ctx context.Context, userID int, ip, ua string) (*models.Session, error) {
	id := NewSessionID()
	expiresAt := time.Now().Add(24 * time.Hour)

	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (id, user_id, ip, user_agent, expires_at)
		 VALUES (?, ?, ?, ?, ?)`,
		id, userID, ip, ua, expiresAt)
	if err != nil {
		return nil, err
	}

	return &models.Session{
		ID:        id,
		UserID:    userID,
		ExpiresAt: expiresAt,
	}, nil
}

func (s *DBSessionStorage) GetSession(ctx context.Context, id string) (*models.Session, error) {
	var session models.Session
	err := s.db.QueryRowContext(ctx,
		`SELECT id, user_id, expires_at FROM sessions WHERE id = ?`,
		id,
	).Scan(&session.ID, &session.UserID, &session.ExpiresAt)
	if err != nil {
		return nil, err
	}

	return &session, nil
}

func (s *DBSessionStorage) DeleteSession(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, id)
	return err
}

// SessionManager manages sessions with cache and storage.
type SessionManager struct {
	cache   *syncmap.SyncMap[string, models.Session]
	storage SessionStorage
	ttl     time.Duration
}

// NewSessionManager creates a new SessionManager.
func NewSessionManager(storage SessionStorage, ttl time.Duration) *SessionManager {
	return &SessionManager{
		cache:   syncmap.New[string, models.Session](32),
		storage: storage,
		ttl:     ttl,
	}
}

// CreateSession creates a new session and stores it in both cache and storage.
func (sm *SessionManager) CreateSession(ctx context.Context, userID int, ip, ua string) (*models.Session, error) {
	s, err := sm.storage.CreateSession(ctx, userID, ip, ua)
	if err != nil {
		return nil, err
	}
	sm.cache.Insert(s.ID, *s)
	return s, nil
}

// GetSession retrieves a session from cache or storage.
func (sm *SessionManager) GetSession(ctx context.Context, id string) (*models.Session, error) {
	if s, ok := sm.cache.Read(id); ok && s.ExpiresAt.After(time.Now()) {
		return &s, nil
	}

	s, err := sm.storage.GetSession(ctx, id)
	if err != nil {
		return nil, err
	}

	if s.ExpiresAt.After(time.Now()) {
		sm.cache.Insert(id, *s)
	}

	return s, nil
}

// DeleteSession removes a session from both cache and storage.
func (sm *SessionManager) DeleteSession(ctx context.Context, id string) error {
	sm.cache.Delete(id)
	return sm.storage.DeleteSession(ctx, id)
}

// Cleanup periodically removes expired sessions from the cache.
func (sm *SessionManager) Cleanup(interval time.Duration, stop <-chan struct{}) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			now := time.Now()
			sm.cache.Range(func(id string, s models.Session) bool {
				if s.ExpiresAt.Before(now) {
					sm.cache.Delete(id)
				}
				return true
			})
		case <-stop:
			return
		}
	}
}

//--------------------------------------------------------------------------------------|
// SessionID generation (simple example, replace with secure random ID in production).
//--------------------------------------------------------------------------------------|

// NewSessionID generates a new session ID.
func RandString(n int) string {
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = letters[time.Now().UnixNano()%int64(len(letters))]
	}
	return string(b)
}
