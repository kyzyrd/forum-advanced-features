package ui

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"sync"
	"time"

	"src/internal/auth"
)

// CSRFStore holds CSRF tokens with expiration.
type CSRFStore struct {
	tokens map[string]time.Time
	mu     sync.Mutex
}

// NewCSRFStore creates a new CSRF token store.
func NewCSRFStore() *CSRFStore {
	return &CSRFStore{
		tokens: make(map[string]time.Time),
	}
}

// GenerateCSRF generates a new CSRF token and stores it.
func (s *CSRFStore) GenerateCSRF() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := base64.StdEncoding.EncodeToString(b)
	s.mu.Lock()
	s.tokens[token] = time.Now().Add(1 * time.Hour)
	s.mu.Unlock()
	return token, nil
}

// ValidateCSRF checks if a token is valid and not expired.
func (s *CSRFStore) ValidateCSRF(token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	exp, exists := s.tokens[token]
	if !exists || exp.Before(time.Now()) {
		return false
	}
	delete(s.tokens, token) // One-time use
	return true
}

// CSRFMiddleware validates CSRF tokens for POST requests.
func CSRFMiddleware(next http.HandlerFunc, store *CSRFStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			token := r.Header.Get("X-CSRF-Token")
			if !store.ValidateCSRF(token) {
				auth.WriteJSON(w, http.StatusForbidden, map[string]string{"error": "invalid CSRF token"})
				return
			}
		}
		next.ServeHTTP(w, r)
	}
}
