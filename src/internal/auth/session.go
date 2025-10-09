package auth

import (
	"context"
	"database/sql"
	"sync"
	"time"

	"src/internal/models"
)

//--------------------------------------------------------------------------------------|
// SessionStorage defines session storage operations.
//--------------------------------------------------------------------------------------|

type SessionStorage interface {
	CreateSession(ctx context.Context, userID int, ip, userAgent string) (*models.Session, error)
	GetSession(ctx context.Context, id string) (*models.Session, error)
	DeleteSession(ctx context.Context, id string) error
}

//--------------------------------------------------------------------------------------|
// DBSessionStorage implements SessionStorage with sql.DB.
//--------------------------------------------------------------------------------------|

type DBSessionStorage struct {
	db *sql.DB
}

//--------------------------------------------------------------------------------------|
// NewDBSessionStorage creates a new DBSessionStorage.
//--------------------------------------------------------------------------------------|

func NewDBSessionStorage(db *sql.DB) *DBSessionStorage {
	return &DBSessionStorage{db: db}
}

//--------------------------------------------------------------------------------------|
// NewSessionID generates a new session ID.
//--------------------------------------------------------------------------------------|

func NewSessionID() string {
	return RandString(32)
}

//--------------------------------------------------------------------------------------|
// DBSessionStorage methods
//--------------------------------------------------------------------------------------|

func (s *DBSessionStorage) CreateSession(ctx context.Context, userID int, ip, ua string) (*models.Session, error) {
	// Insert session into database
	id := NewSessionID()
	expiresAt := time.Now().Add(24 * time.Hour)

	// Execute insert query
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (id, user_id, ip, user_agent, expires_at)
		 VALUES (?, ?, ?, ?, ?)`,
		id, userID, ip, ua, expiresAt)
	if err != nil {
		return nil, err
	}

	// Return the created session
	return &models.Session{
		ID:        id,
		UserID:    userID,
		ExpiresAt: expiresAt,
	}, nil
}

//--------------------------------------------------------------------------------------|
// GetSession retrieves a session by ID.
//--------------------------------------------------------------------------------------|

func (s *DBSessionStorage) GetSession(ctx context.Context, id string) (*models.Session, error) {
	// Query session from database
	var session models.Session
	err := s.db.QueryRowContext(ctx,
		`SELECT id, user_id, expires_at FROM sessions WHERE id = ?`,
		id,
	).Scan(&session.ID, &session.UserID, &session.ExpiresAt)
	if err != nil {
		return nil, err
	}

	// Return the retrieved session
	return &session, nil
}

//--------------------------------------------------------------------------------------|
// DeleteSession deletes a session by ID.
//--------------------------------------------------------------------------------------|

func (s *DBSessionStorage) DeleteSession(ctx context.Context, id string) error {
	// Execute delete query
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, id)
	return err
}

//--------------------------------------------------------------------------------------|
// SessionManager manages sessions with cache and storage.
//--------------------------------------------------------------------------------------|

type SessionManager struct {
	cache   sync.Map
	storage SessionStorage
	ttl     time.Duration
}

//--------------------------------------------------------------------------------------|
// NewSessionManager creates a new SessionManager.
//--------------------------------------------------------------------------------------|

func NewSessionManager(storage SessionStorage, ttl time.Duration) *SessionManager {
	return &SessionManager{
		cache:   sync.Map{},
		storage: storage,
		ttl:     ttl,
	}
}

//--------------------------------------------------------------------------------------|
// CreateSession creates a new session and stores it in both cache and storage.
//--------------------------------------------------------------------------------------|

func (sm *SessionManager) CreateSession(ctx context.Context, userID int, ip, ua string) (*models.Session, error) {
	// Create session in storage
	s, err := sm.storage.CreateSession(ctx, userID, ip, ua)
	if err != nil {
		return nil, err
	}
	sm.cache.Store(s.ID, *s)
	return s, nil
}

//--------------------------------------------------------------------------------------|
// GetSession retrieves a session from cache or storage.
//--------------------------------------------------------------------------------------|

func (sm *SessionManager) GetSession(ctx context.Context, id string) (*models.Session, error) {
	// Check cache first
	if val, ok := sm.cache.Load(id); ok {
		if s, ok := val.(models.Session); ok && s.ExpiresAt.After(time.Now()) {
			return &s, nil
		}
	}

	// Fallback to storage
	s, err := sm.storage.GetSession(ctx, id)
	if err != nil {
		return nil, err
	}

	// Cache the session if it's still valid
	if s.ExpiresAt.After(time.Now()) {
		sm.cache.Store(id, *s)
	}

	return s, nil
}

//--------------------------------------------------------------------------------------|
// DeleteSession removes a session from both cache and storage.
//--------------------------------------------------------------------------------------|

func (sm *SessionManager) DeleteSession(ctx context.Context, id string) error {
	// Remove from cache and storage
	sm.cache.Delete(id)
	// Delete from storage
	return sm.storage.DeleteSession(ctx, id)
}

//--------------------------------------------------------------------------------------|
// Cleanup periodically removes expired sessions from the cache.
//--------------------------------------------------------------------------------------|

func (sm *SessionManager) Cleanup(interval time.Duration, stop <-chan struct{}) {
	// Use a ticker to trigger cleanup at regular intervals
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// Run cleanup loop
	for {
		select {
		case <-ticker.C:
			now := time.Now()
			sm.cache.Range(func(key, value interface{}) bool {
				if s, ok := value.(models.Session); ok && s.ExpiresAt.Before(now) {
					sm.cache.Delete(key)
				}
				return true
			})
		case <-stop:
			return
		}
	}
}

//--------------------------------------------------------------------------------------|
// RandString generates a new session ID. TODO: Replace with crypto/rand for better security.
//--------------------------------------------------------------------------------------|

func RandString(n int) string {
	// Simple random string generator
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = letters[time.Now().UnixNano()%int64(len(letters))]
	}
	return string(b)
}
