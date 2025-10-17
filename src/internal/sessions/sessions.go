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

const defaultSessionTTL = 24 * time.Hour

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

type DBSessionStorage struct {
	db *sql.DB
}

//--------------------------------------------------------------------------------------|

type SessionManager struct {
	cache   *lruCache
	storage SessionStorage
	ttl     time.Duration
}

//--------------------------------------------------------------------------------------|

type lruCache struct {
	cache   map[string]models.Session
	keys    []string
	maxSize int
	mutex   sync.Mutex
}

//--------------------------------------------------------------------------------------|

func NewDBSessionStorage(db *sql.DB) *DBSessionStorage {
	return &DBSessionStorage{db: db}
}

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

func NewLRUCache(maxSize int) *lruCache {
	return &lruCache{
		cache:   make(map[string]models.Session),
		keys:    make([]string, 0, maxSize),
		maxSize: maxSize,
	}
}

//--------------------------------------------------------------------------------------|

func (c *lruCache) Store(key string, value models.Session) {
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

func (c *lruCache) Load(key string) (models.Session, bool) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	s, ok := c.cache[key]
	return s, ok
}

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

func NewSessionManager(storage SessionStorage, ttl time.Duration) *SessionManager {
	return &SessionManager{
		cache:   NewLRUCache(1000),
		storage: storage,
		ttl:     ttl,
	}
}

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

func (sm *SessionManager) DeleteSession(ctx context.Context, id string) error {
	sm.cache.Delete(id)
	return sm.storage.DeleteSession(ctx, id)
}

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
