package ui

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"sync"
	"time"
)

//--------------------------------------------------------------------------------------|

type CSRFStore struct {
	tokens map[string]time.Time
	mu     sync.Mutex
}

//--------------------------------------------------------------------------------------|

func NewCSRFStore() *CSRFStore {
	return &CSRFStore{
		tokens: make(map[string]time.Time),
	}
}

//--------------------------------------------------------------------------------------|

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

//--------------------------------------------------------------------------------------|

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

//--------------------------------------------------------------------------------------|

func CSRFMiddleware(next http.HandlerFunc, store *CSRFStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			token := r.FormValue("csrf_token")
			if !store.ValidateCSRF(token) {
				http.Error(w, "invalid CSRF token", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	}
}
