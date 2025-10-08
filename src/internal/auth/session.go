package auth

import (
	"context"
	"time"

	"src/internal/models"
)

// --------------------------------------------------------------------------------------|
// SessionStorage defines the interface for persistent session operations.
// --------------------------------------------------------------------------------------|
type SessionStorage interface {
	CreateSession(ctx context.Context, userID int, ip, userAgent string) (*models.Session, error)
	GetSession(ctx context.Context, id string) (*models.Session, error)
	DeleteSession(ctx context.Context, id string) error
}

// --------------------------------------------------------------------------------------|
// SessionManager provides a hybrid in-memory + persistent session system.
// --------------------------------------------------------------------------------------|
type SessionManager struct {
	cache   *syncmap.SyncMap[string, models.Session] // Fast local cache
	storage SessionStorage                           // Persistent backend
	ttl     time.Duration                            // Cache TTL
}

// --------------------------------------------------------------------------------------|
// NewSessionManager creates a new session manager.
// --------------------------------------------------------------------------------------|
func NewSessionManager(storage SessionStorage, ttl time.Duration) *SessionManager {
	return &SessionManager{
		cache:   syncmap.New,
		storage: storage,
		ttl:     ttl,
	}
}

// --------------------------------------------------------------------------------------|
// Create creates a new session and caches it.
// --------------------------------------------------------------------------------------|
func (sm *SessionManager) Create(ctx context.Context, userID int, ip, ua string) (*models.Session, error) {
	s, err := sm.storage.CreateSession(ctx, userID, ip, ua)
	if err != nil {
		return nil, err
	}
	sm.cache.Insert(s.ID, *s)
	return s, nil
}

// --------------------------------------------------------------------------------------|
// Get retrieves a session from cache or persistent storage.
// --------------------------------------------------------------------------------------|
func (sm *SessionManager) Get(ctx context.Context, id string) (*models.Session, error) {
	if s, ok := sm.cache.Read(id); ok {
		if s.ExpiresAt.After(time.Now()) {
			return &s, nil
		}
		// Expired in cache → remove
		sm.cache.Delete(id)
	}
	s, err := sm.storage.GetSession(ctx, id)
	if err != nil {
		return nil, err
	}
	// Re-cache if still valid
	if s.ExpiresAt.After(time.Now()) {
		sm.cache.Insert(id, *s)
	}
	return s, nil
}

// --------------------------------------------------------------------------------------|
// Delete removes a session from cache and persistent storage.
// --------------------------------------------------------------------------------------|
func (sm *SessionManager) Delete(ctx context.Context, id string) error {
	sm.cache.Delete(id)
	return sm.storage.DeleteSession(ctx, id)
}

// --------------------------------------------------------------------------------------|
// Cleanup removes expired sessions from cache periodically.
// --------------------------------------------------------------------------------------|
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
