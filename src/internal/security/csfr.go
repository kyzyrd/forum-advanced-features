package security

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"log"
	"net/http"
	"src/internal/errormsg"
	"sync"
	"time"
)

//--------------------------------------------------------------------------------------|
// CSRF Protection
//--------------------------------------------------------------------------------------|

// CSRFTokenLength is the length of the CSRF token in bytes.
const CSRFTokenLength = 32

// CSRFTokenTTL is the duration a CSRF token remains valid.
const CSRFTokenTTL = 1 * time.Hour

// CSRFCleanupInterval is the interval for cleaning up expired CSRF tokens.
const CSRFCleanupInterval = 1 * time.Hour

// CSRFStore manages CSRF tokens and their expiration times.
type CSRFStore struct {
	tokens map[string]time.Time
	mu     sync.Mutex
}

//--------------------------------------------------------------------------------------|
// NewCSRFStore initializes and returns a new CSRFStore.
//--------------------------------------------------------------------------------------|

func NewCSRFStore() *CSRFStore {
	return &CSRFStore{
		tokens: make(map[string]time.Time),
	}
}

//--------------------------------------------------------------------------------------|
// GenerateCSRF generates a new CSRF token, stores it with an expiration time,
// and returns it.
//--------------------------------------------------------------------------------------|

func (s *CSRFStore) GenerateCSRF() (string, error) {
	// Generate a random token
	b := make([]byte, CSRFTokenLength)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("failed to generate CSRF token: %w", err)
	}
	token := base64.URLEncoding.EncodeToString(b)

	// Store the token with its expiration time
	s.mu.Lock()
	s.tokens[token] = time.Now().Add(CSRFTokenTTL)
	s.mu.Unlock()

	// Return the generated token
	return token, nil
}

//--------------------------------------------------------------------------------------|
// ValidateCSRF checks if the provided token is valid and not expired,
// removing it upon validation.
//--------------------------------------------------------------------------------------|

func (s *CSRFStore) ValidateCSRF(token string) bool {
	// Check if the token exists and is not expired
	s.mu.Lock()
	defer s.mu.Unlock()

	// Validate the token
	exp, exists := s.tokens[token]
	if !exists || exp.Before(time.Now()) {
		if exists {
			log.Printf("Expired or invalid CSRF token: %s", token)
			delete(s.tokens, token)
		}
		return false
	}
	delete(s.tokens, token)
	return true
}

//--------------------------------------------------------------------------------------|
// Cleanup removes expired CSRF tokens from the store.
//--------------------------------------------------------------------------------------|

func (s *CSRFStore) Cleanup(interval time.Duration, stop <-chan struct{}) {
	// Periodically clean up expired tokens
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// Cleanup loop
	for {
		select {
		case <-ticker.C:
			s.mu.Lock()
			now := time.Now()
			for token, exp := range s.tokens {
				if exp.Before(now) {
					delete(s.tokens, token)
				}
			}
			s.mu.Unlock()
		case <-stop:
			return
		}
	}
}

//--------------------------------------------------------------------------------------|
// CSRFMiddleware applies CSRF protection for POST requests.
//--------------------------------------------------------------------------------------|

func CSRFMiddleware(next http.HandlerFunc, store *CSRFStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Only validate CSRF token for POST requests
		if r.Method == http.MethodPost {
			if err := r.ParseForm(); err != nil {
				errormsg.RespondError(w, errormsg.HTTPError{
					Code:    http.StatusBadRequest,
					Message: "Invalid form data",
				})
				return
			}

			// Extract CSRF token from form data
			token := r.FormValue("csrf_token")
			if token == "" {
				errormsg.RespondError(w, errormsg.HTTPError{
					Code:    http.StatusForbidden,
					Message: "CSRF token missing",
				})
				return
			}

			// Validate the CSRF token
			if !store.ValidateCSRF(token) {
				errormsg.RespondError(w, errormsg.HTTPError{
					Code:    http.StatusForbidden,
					Message: "Invalid or expired CSRF token",
				})
				return
			}
		}
		next.ServeHTTP(w, r)
	}
}
