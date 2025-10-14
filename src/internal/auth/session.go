package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"fmt"
	"sync"
	"time"

	"src/internal/models"
)

//--------------------------------------------------------------------------------------|
// SessionTTL is the default session duration.
//--------------------------------------------------------------------------------------|

const SessionTTL = 24 * time.Hour

//--------------------------------------------------------------------------------------|
// SessionStrg defines session storage operations.
//--------------------------------------------------------------------------------------|

type SessionStrg interface {
	CreateSession(ctx context.Context, userID int, ip, userAgent string) (*models.Session, error) // Creates a new session
	GetSession(ctx context.Context, id string) (*models.Session, error)                           // Retrieves a session
	DeleteSession(ctx context.Context, id string) error                                           // Deletes a session
}

//--------------------------------------------------------------------------------------|
// DBSessionStrg implements SessionStorage with sql.DB.
//--------------------------------------------------------------------------------------|

type DBSessionStrg struct {
	db *sql.DB
}

//--------------------------------------------------------------------------------------|
// NewDBSessionStrg creates a new DBSessionStrg.
//--------------------------------------------------------------------------------------|

func NewDBSessionStrg(db *sql.DB) *DBSessionStrg {
	return &DBSessionStrg{db: db}
}

//--------------------------------------------------------------------------------------|
// NewSessionID generates a cryptographically secure session ID.
//--------------------------------------------------------------------------------------|

func NewSessionID() (string, error) {
	b := make([]byte, 32)
	_, err := rand.Read(b)
	if err != nil {
		return "", fmt.Errorf("failed to generate session ID: %w", err)
	}
	return base64.URLEncoding.EncodeToString(b), nil
}

//--------------------------------------------------------------------------------------|
// CreateSession creates a new session.
//--------------------------------------------------------------------------------------|

func (s *DBSessionStrg) CreateSession(ctx context.Context, userID int, ip, ua string) (*models.Session, error) {

	// Generate a new session ID
	id, err := NewSessionID()
	if err != nil {
		return nil, err
	}
	expiresAt := time.Now().Add(SessionTTL)

	// Insert the session into the database
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO sessions (id, user_id, ip_address, user_agent, created_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		id, userID, ip, ua, time.Now(), expiresAt)
	if err != nil {
		return nil, fmt.Errorf("failed to create session: %w", err)
	}

	// Return the new session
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
// GetSession retrieves a session by ID.
//--------------------------------------------------------------------------------------|

func (s *DBSessionStrg) GetSession(ctx context.Context, id string) (*models.Session, error) {
	// Retrieve the session from the database
	var session models.Session
	err := s.db.QueryRowContext(ctx,
		`SELECT id, user_id, ip_address, user_agent, created_at, expires_at FROM sessions WHERE id = ?`,
		id,
	).Scan(&session.ID, &session.UserID, &session.IPAddress, &session.UserAgent, &session.CreatedAt, &session.ExpiresAt)
	if err != nil {
		return nil, fmt.Errorf("failed to get session: %w", err)
	}
	return &session, nil
}

//--------------------------------------------------------------------------------------|
// DeleteSession deletes a session by ID.
//--------------------------------------------------------------------------------------|

func (s *DBSessionStrg) DeleteSession(ctx context.Context, id string) error {
	// Delete the session from the database
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("failed to delete session: %w", err)
	}
	return nil
}

//--------------------------------------------------------------------------------------|
// SessionMngr manages sessions with caching and persistent storage.
//--------------------------------------------------------------------------------------|

type SessionMngr struct {
	cache   *lruCache     // LRU cache
	storage SessionStrg   // Persistent storage
	ttl     time.Duration // Session TTL
}

//--------------------------------------------------------------------------------------|
// lruCache is a simple LRU cache for sessions.
//--------------------------------------------------------------------------------------|

type lruCache struct {
	cache   map[string]models.Session // Cache
	keys    []string                  // List of keys
	maxSize int                       // Maximum size
	mutex   sync.Mutex                // Mutex
}

//--------------------------------------------------------------------------------------|
// NewLRUCache creates a new LRU cache with given max size.
//--------------------------------------------------------------------------------------|

func NewLRUCache(maxSize int) *lruCache {
	return &lruCache{
		cache:   make(map[string]models.Session), // Initialize the cache
		keys:    make([]string, 0, maxSize),      // Initialize the keys
		maxSize: maxSize,                         // Set the maximum size
	}
}

//--------------------------------------------------------------------------------------|
// Store adds a session to the cache.
//--------------------------------------------------------------------------------------|

func (c *lruCache) Store(key string, value models.Session) {
	// Add the session to the cache
	c.mutex.Lock()
	defer c.mutex.Unlock()

	// Evict the oldest session if the cache is full
	if len(c.cache) >= c.maxSize {
		delete(c.cache, c.keys[0])
		c.keys = c.keys[1:]
	}
	c.cache[key] = value
	c.keys = append(c.keys, key)
}

//--------------------------------------------------------------------------------------|
// Load retrieves a session from the cache.
//--------------------------------------------------------------------------------------|

func (c *lruCache) Load(key string) (models.Session, bool) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	s, ok := c.cache[key]
	return s, ok
}

//--------------------------------------------------------------------------------------|
// Delete removes a session from the cache.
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
// NewSessionMngr creates a new SessionMngr with given storage and TTL.
//--------------------------------------------------------------------------------------|

func NewSessionMngr(storage SessionStrg, ttl time.Duration) *SessionMngr {
	return &SessionMngr{
		cache:   NewLRUCache(1000), // Configurable size
		storage: storage,           // Persistent storage
		ttl:     ttl,               // Session TTL
	}
}

//--------------------------------------------------------------------------------------|
// CreateSession creates a new session and stores it in cache and storage.
//--------------------------------------------------------------------------------------|

func (sm *SessionMngr) CreateSession(ctx context.Context, userID int, ip, ua string) (*models.Session, error) {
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

func (sm *SessionMngr) GetSession(ctx context.Context, id string) (*models.Session, error) {
	// Check if the session is in cache
	if s, ok := sm.cache.Load(id); ok && s.ExpiresAt.After(time.Now()) {
		return &s, nil
	}

	// Retrieve the session from storage
	s, err := sm.storage.GetSession(ctx, id)
	if err != nil {
		return nil, err
	}

	// Store the session in cache
	if s.ExpiresAt.After(time.Now()) {
		sm.cache.Store(id, *s)
	}

	// Return the session
	return s, nil
}

//--------------------------------------------------------------------------------------|
// DeleteSession removes a session from both cache and storage.
//--------------------------------------------------------------------------------------|

func (sm *SessionMngr) DeleteSession(ctx context.Context, id string) error {
	sm.cache.Delete(id) // Remove the session from cache
	return sm.storage.DeleteSession(ctx, id)
}

//--------------------------------------------------------------------------------------|
// Cleanup periodically removes expired sessions from the cache.
//--------------------------------------------------------------------------------------|

func (sm *SessionMngr) Cleanup(interval time.Duration, stop <-chan struct{}) {
	// Periodic cleanup of expired sessions in cache
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// Cleanup loop
	for {
		select {
		case <-ticker.C:
			now := time.Now()
			sm.cache.mutex.Lock()
			for i, key := range sm.cache.keys {
				if s, ok := sm.cache.cache[key]; ok && s.ExpiresAt.Before(now) {
					delete(sm.cache.cache, key)
					sm.cache.keys = append(sm.cache.keys[:i], sm.cache.keys[i+1:]...)
				}
			}
			sm.cache.mutex.Unlock()
		case <-stop:
			return
		}
	}
}
