package sessions

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"log"
	"net/http"
	"sync"
	"time"

	"src/internal/errormsg"
	"src/internal/models"
)

//--------------------------------------------------------------------------------------|
// Constants
//--------------------------------------------------------------------------------------|

const defaultSessionTTL = 24 * time.Hour

//--------------------------------------------------------------------------------------|
// Interfaces
//--------------------------------------------------------------------------------------|

//--------------------------------------------------------------------------------------|
// SessionStorage interface for session storage operations in the database and cache
//--------------------------------------------------------------------------------------|

type SessionStorage interface {
	CreateSession(
		ctx context.Context,
		userID int,
		ip, userAgent string,
	) (*models.Session, error)
	GetSession(ctx context.Context, id string) (*models.Session, error)
	DeleteSession(ctx context.Context, id string) error
}

//--------------------------------------------------------------------------------------|
// SessionService interface for session service operations in the database and cache
//--------------------------------------------------------------------------------------|

type SessionService interface {
	CreateSession(
		ctx context.Context,
		userID int,
		ip, userAgent string,
	) (*models.Session, error)
	GetSession(ctx context.Context, id string) (*models.Session, error)
	DeleteSession(ctx context.Context, id string) error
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
// Functions
//--------------------------------------------------------------------------------------|

//--------------------------------------------------------------------------------------|
// NewDBSessionStorage returns a new DBSessionStorage instance
// with the provided database connection
//--------------------------------------------------------------------------------------|

func NewDBSessionStorage(db *sql.DB) *DBSessionStorage {
	return &DBSessionStorage{db: db}
}

// --------------------------------------------------------------------------------------|
// NewSessionID returns a new session ID as a base64 encoded string
// of 32 bytes of random data
// --------------------------------------------------------------------------------------|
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
// CleanupExpiredSessions deletes expired sessions from the database every interval
//--------------------------------------------------------------------------------------|

func CleanupExpiredSessions(db *sql.DB, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for range ticker.C {
		if _, err := db.Exec(`DELETE FROM sessions WHERE expires_at <= CURRENT_TIMESTAMP`); err != nil {
			log.Printf("Failed to cleanup expired sessions: %v", err)
		}
	}
}

//--------------------------------------------------------------------------------------|
// CreateSession creates a new session in the database and returns it as a Session object
//--------------------------------------------------------------------------------------|

func (s *DBSessionStorage) CreateSession(
	ctx context.Context,
	userID int,
	ip, ua string,
) (*models.Session, error) {
	id, err := NewSessionID()
	if err != nil {
		return nil, err
	}
	expiresAt := time.Now().Add(defaultSessionTTL)

	// Insert the session into the database with the provided parameters
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO sessions (id, user_id, ip_address, user_agent, created_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		id, userID, ip, ua, time.Now(), expiresAt)
	if err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"failed to create session",
		)
	}

	// Return the created session as a Session object
	return &models.Session{
		ID:        id,
		UserID:    userID,
		IPAddress: ip,
		UserAgent: ua,
		CreatedAt: time.Now(),
		ExpiresAt: expiresAt,
	}, nil
}

//--------------------------------------------------------------------------------------|
// GetSession returns the session with the provided ID from the database if it exists
//--------------------------------------------------------------------------------------|

func (s *DBSessionStorage) GetSession(ctx context.Context, id string) (*models.Session, error) {
	var session models.Session
	err := s.db.QueryRowContext(ctx,
		`SELECT id, user_id, ip_address, user_agent, created_at, expires_at FROM sessions WHERE id = ?`,
		id,
	).Scan(
		&session.ID,
		&session.UserID,
		&session.IPAddress,
		&session.UserAgent,
		&session.CreatedAt,
		&session.ExpiresAt,
	)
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
// DeleteSession deletes the session with the provided ID from the database if it exists
//--------------------------------------------------------------------------------------|

func (s *DBSessionStorage) DeleteSession(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM sessions WHERE id = ?`,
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

	c.mutex.Lock()
	defer c.mutex.Unlock()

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
	sm.cache.Store(s.ID, *s)
	return s, nil
}

//--------------------------------------------------------------------------------------|
// GetSession returns the session with the provided ID from the database if it exists
//--------------------------------------------------------------------------------------|

func (sm *SessionManager) GetSession(
	ctx context.Context,
	id string,
) (*models.Session, error) {
	// check cache
	if s, ok := sm.cache.Load(id); ok && s.ExpiresAt.After(time.Now()) {
		return &s, nil
	}

	// check database
	s, err := sm.storage.GetSession(ctx, id)
	if err != nil {
		return nil, err
	}

	// store in cache
	if s.ExpiresAt.After(time.Now()) {
		sm.cache.Store(id, *s)
	}

	return s, nil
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
		case <-stop:
			return
		}
	}
}
