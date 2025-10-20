package sessions

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"src/internal/errormsg"
	"src/internal/models"
)

//--------------------------------------------------------------------------------------|
// Constants and variables
//--------------------------------------------------------------------------------------|

const defaultSessionTTL = 24 * time.Hour

//--------------------------------------------------------------------------------------|
// SessionStorage interface for session storage operations in the database and cache
//--------------------------------------------------------------------------------------|

type SessionStorage interface {
	CreateSession(ctx context.Context, userID int, ip, userAgent string) (*models.Session, error)
	GetSession(ctx context.Context, id string) (*models.Session, error)
	DeleteSession(ctx context.Context, id string) error
	UpdateSessionExpiry(ctx context.Context, id string, expiresAt time.Time) error
}

//--------------------------------------------------------------------------------------|
// SessionService interface for session service operations in the database and cache
//--------------------------------------------------------------------------------------|

type SessionService interface {
	CreateSession(ctx context.Context, userID int, ip, userAgent string) (*models.Session, error)
	GetSession(ctx context.Context, id string) (*models.Session, error)
	DeleteSession(ctx context.Context, id string) error
	UpdateSessionExpiry(ctx context.Context, id string, expiresAt time.Time) error
}

//--------------------------------------------------------------------------------------|
// DBSessionStorage struct for session storage operations in the database
//--------------------------------------------------------------------------------------|

type DBSessionStorage struct {
	db *sql.DB
}

//--------------------------------------------------------------------------------------|
// SessionManager struct for session service operations in the database and cache
//--------------------------------------------------------------------------------------|

type SessionManager struct {
	cache   *lruCache
	storage SessionStorage
	ttl     time.Duration
}

//--------------------------------------------------------------------------------------|
// lruCache struct for session cache operations in the database
//--------------------------------------------------------------------------------------|

type lruCache struct {
	cache   map[string]models.Session
	keys    []string
	maxSize int
	mutex   sync.Mutex
}

//--------------------------------------------------------------------------------------|
// NewDBSessionStorage returns a new DBSessionStorage instance
// with the provided database connection
//--------------------------------------------------------------------------------------|

func NewDBSessionStorage(db *sql.DB, ctx context.Context) *DBSessionStorage {
	return &DBSessionStorage{db: db}
}

//--------------------------------------------------------------------------------------|
// NewSessionID returns a new session ID as a base64 encoded string
// of 32 bytes of random data
//--------------------------------------------------------------------------------------|

func NewSessionID() (string, error) {
	b := make([]byte, 32)
	_, err := rand.Read(b)
	if err != nil {
		return "", errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"failed to generate session ID",
		)
	}
	return base64.URLEncoding.EncodeToString(b), nil
}

//--------------------------------------------------------------------------------------|
// CreateSession creates a new session in the database and returns it as a Session object
//--------------------------------------------------------------------------------------|

func (s *DBSessionStorage) CreateSession(
	ctx context.Context,
	userID int,
	ip, ua string,
) (*models.Session, error) {
	const maxRetries = 3
	var lastErr error

	for attempt := 0; attempt < maxRetries; attempt++ {
		id, err := NewSessionID()
		if err != nil {
			return nil, err
		}
		expiresAt := time.Now().Add(defaultSessionTTL)

		_, err = s.db.ExecContext(ctx,
			`INSERT INTO sessions (id, user_id, ip_address, user_agent, created_at, expires_at)
			 VALUES (?, ?, ?, ?, ?, ?)`,
			id, userID, ip, ua, time.Now(), expiresAt)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed") ||
				strings.Contains(err.Error(), "Duplicate entry") {
				lastErr = err
				continue
			}
			return nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"failed to create session",
			)
		}

		return &models.Session{
			ID:        id,
			UserID:    userID,
			IPAddress: ip,
			UserAgent: ua,
			CreatedAt: time.Now(),
			ExpiresAt: expiresAt,
		}, nil
	}

	return nil, errormsg.WrapError(
		lastErr,
		http.StatusInternalServerError,
		"failed to create unique session ID after retries",
	)
}

//--------------------------------------------------------------------------------------|
// GetSession returns the session with the provided ID from the database if it exists
//--------------------------------------------------------------------------------------|

func (s *DBSessionStorage) GetSession(ctx context.Context, id string) (*models.Session, error) {
	var session models.Session
	err := s.db.QueryRowContext(
		ctx,
		`SELECT id, user_id, ip_address, user_agent, created_at, expires_at 
		FROM sessions 
		WHERE id = ?`,
		id,
	).Scan(
		&session.ID,
		&session.UserID,
		&session.IPAddress,
		&session.UserAgent,
		&session.CreatedAt,
		&session.ExpiresAt,
	)
	if err == sql.ErrNoRows {
		return nil, errormsg.ErrUnauthorized
	}
	if err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"failed to get session",
		)
	}
	return &session, nil
}

//--------------------------------------------------------------------------------------|
// UpdateSessionExpiry updates the session's expiration time in the database
//--------------------------------------------------------------------------------------|

func (s *DBSessionStorage) UpdateSessionExpiry(ctx context.Context, id string, expiresAt time.Time) error {
	result, err := s.db.ExecContext(
		ctx,
		`UPDATE sessions 
		SET expires_at = ? 
		WHERE id = ?`,
		expiresAt,
		id,
	)
	if err != nil {
		return errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"failed to update session expiry",
		)
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"failed to check rows affected",
		)
	}
	if rowsAffected == 0 {
		return errormsg.ErrUnauthorized
	}
	return nil
}

//--------------------------------------------------------------------------------------|
// DeleteSession deletes the session with the provided ID from the database if it exists
//--------------------------------------------------------------------------------------|

func (s *DBSessionStorage) DeleteSession(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE 
		FROM sessions 
		WHERE id = ?`,
		id,
	)
	if err != nil {
		return errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"failed to delete session",
		)
	}
	return nil
}

//--------------------------------------------------------------------------------------|
// NewLRUCache returns a new lruCache instance with the provided maximum size for the cache
//--------------------------------------------------------------------------------------|

func NewLRUCache(maxSize int) *lruCache {
	return &lruCache{
		cache:   make(map[string]models.Session),
		keys:    make([]string, 0, maxSize),
		maxSize: maxSize,
	}
}

//--------------------------------------------------------------------------------------|
// Store stores the session with the provided key in the cache if it is not expired
//--------------------------------------------------------------------------------------|

func (c *lruCache) Store(key string, value models.Session) {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	if value.ExpiresAt.Before(time.Now()) {
		return
	}

	if len(c.cache) >= c.maxSize {
		delete(c.cache, c.keys[0])
		c.keys = c.keys[1:]
	}
	c.cache[key] = value
	c.keys = append(c.keys, key)
}

//--------------------------------------------------------------------------------------|
// Load returns the session with the provided key from the cache
// if it exists and is not expired
//--------------------------------------------------------------------------------------|

func (c *lruCache) Load(key string) (models.Session, bool) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	s, ok := c.cache[key]
	return s, ok
}

//--------------------------------------------------------------------------------------|
// Delete deletes the session with the provided key from the cache if it exists
//--------------------------------------------------------------------------------------|

func (c *lruCache) Delete(key string) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	delete(c.cache, key)
	for i, k := range c.keys {
		if k == key {
			c.keys = append(c.keys[:i], c.keys[i+1:]...)
			break
		}
	}
}

//--------------------------------------------------------------------------------------|
// NewSessionManager returns a new SessionManager
// instance with the provided storage and ttl
//--------------------------------------------------------------------------------------|

func NewSessionManager(storage SessionStorage, ttl time.Duration) *SessionManager {
	return &SessionManager{
		cache:   NewLRUCache(1000),
		storage: storage,
		ttl:     ttl,
	}
}

//--------------------------------------------------------------------------------------|
// CreateSession creates a new session in the database
// and cache and returns it as a Session object
//--------------------------------------------------------------------------------------|

func (sm *SessionManager) CreateSession(
	ctx context.Context,
	userID int,
	ip, ua string,
) (*models.Session, error) {
	s, err := sm.storage.CreateSession(ctx, userID, ip, ua)
	if err != nil {
		return nil, err
	}
	if s.ExpiresAt.After(time.Now()) {
		sm.cache.Store(s.ID, *s)
	}
	return s, nil
}

//--------------------------------------------------------------------------------------|
// GetSession returns the session with the provided ID from the database if it exists
//--------------------------------------------------------------------------------------|

func (sm *SessionManager) GetSession(
	ctx context.Context,
	id string,
) (*models.Session, error) {
	if s, ok := sm.cache.Load(id); ok && s.ExpiresAt.After(time.Now()) {
		return &s, nil
	}

	s, err := sm.storage.GetSession(ctx, id)
	if err != nil {
		return nil, err
	}

	if s.ExpiresAt.After(time.Now()) {
		sm.cache.Store(id, *s)
	}
	return s, nil
}

//--------------------------------------------------------------------------------------|
// UpdateSessionExpiry updates the session's expiration time in the cache and database
//--------------------------------------------------------------------------------------|

func (sm *SessionManager) UpdateSessionExpiry(ctx context.Context, id string, expiresAt time.Time) error {
	if s, ok := sm.cache.Load(id); ok {
		s.ExpiresAt = expiresAt
		if s.ExpiresAt.After(time.Now()) {
			sm.cache.Store(id, s)
		} else {
			sm.cache.Delete(id)
		}
	}
	return sm.storage.UpdateSessionExpiry(ctx, id, expiresAt)
}

//--------------------------------------------------------------------------------------|
// DeleteSession deletes the session with the provided ID from the database if it exists
//--------------------------------------------------------------------------------------|

func (sm *SessionManager) DeleteSession(ctx context.Context, id string) error {
	sm.cache.Delete(id)
	return sm.storage.DeleteSession(ctx, id)
}

//--------------------------------------------------------------------------------------|
// Cleanup deletes expired sessions from the database and cache every interval seconds
//--------------------------------------------------------------------------------------|

func (sm *SessionManager) Cleanup(
	interval time.Duration,
	stop <-chan struct{},
) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			now := time.Now()
			sm.cache.mutex.Lock()
			for i := 0; i < len(sm.cache.keys); {
				key := sm.cache.keys[i]
				if s, ok := sm.cache.cache[key]; ok && s.ExpiresAt.Before(now) {
					delete(sm.cache.cache, key)
					sm.cache.keys = append(sm.cache.keys[:i], sm.cache.keys[i+1:]...)
					continue
				}
				i++
			}
			sm.cache.mutex.Unlock()

			if dbStorage, ok := sm.storage.(*DBSessionStorage); ok {
				_, err := dbStorage.db.ExecContext(context.Background(),
					`DELETE FROM sessions WHERE expires_at <= CURRENT_TIMESTAMP`)
				if err != nil {
					log.Printf("[error] failed to cleanup expired sessions in database: %v", err)
				}
			}
		case <-stop:
			return
		}
	}
}
