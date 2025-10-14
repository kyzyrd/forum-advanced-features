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
// Constants and Types
//--------------------------------------------------------------------------------------|

const (
	CSRFTokenLength     = 32            // in bytes (256 bits)
	CSRFTokenTTL        = 1 * time.Hour // token time-to-live
	CSRFCleanupInterval = 1 * time.Hour // cleanup interval
)

// CSRFStore manages CSRF tokens and their expiration times.
type CSRFStore struct {
	tokens map[string]time.Time // map of token to expiration time
	mu     sync.Mutex           // mutex for concurrent access
}

//--------------------------------------------------------------------------------------|
// NewCSRFStore initializes and returns a new CSRFStore.
//--------------------------------------------------------------------------------------|

func NewCSRFStore() *CSRFStore {
	return &CSRFStore{
		tokens: make(map[string]time.Time), // Initialize the token map
	}
}

//--------------------------------------------------------------------------------------|
// GenerateCSRF creates a new CSRF token, stores it, and returns it.
//--------------------------------------------------------------------------------------|

func (s *CSRFStore) GenerateCSRF(w http.ResponseWriter, r *http.Request) (string, error) {
	b := make([]byte, CSRFTokenLength)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("failed to generate CSRF token: %w", err)
	}
	token := base64.URLEncoding.EncodeToString(b)

	s.mu.Lock()
	s.tokens[token] = time.Now().Add(CSRFTokenTTL)
	s.mu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name:     "csrf_token",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   false, // set to true in production with HTTPS
	})

	return token, nil
}

//--------------------------------------------------------------------------------------|
// ValidateCSRF checks if the provided CSRF token is valid and not expired.
//--------------------------------------------------------------------------------------|

func (s *CSRFStore) ValidateCSRF(r *http.Request, formToken string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Get CSRF token from cookie
	cookie, err := r.Cookie("csrf_token")
	if err != nil {
		log.Println("CSRF cookie not found")
		return false
	}

	cookieToken := cookie.Value
	if cookieToken != formToken {
		log.Printf("CSRF token mismatch: cookie=%s form=%s", cookieToken, formToken)
		return false
	}

	exp, exists := s.tokens[cookieToken]
	if !exists || exp.Before(time.Now()) {
		if exists {
			delete(s.tokens, cookieToken)
		}
		log.Printf("Expired or invalid CSRF token: %s", cookieToken)
		return false
	}

	// Remove token after successful validation
	delete(s.tokens, cookieToken)
	return true
}

//--------------------------------------------------------------------------------------|
// Cleanup removes expired CSRF tokens from the store periodically.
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
// CSRFMddlwr is the HTTP middleware that validates CSRF tokens for POST requests.
//--------------------------------------------------------------------------------------|

func CSRFMddlwr(next http.HandlerFunc, store *CSRFStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if err := r.ParseForm(); err != nil {
				errormsg.RespondError(w, errormsg.HTTPError{
					Code:    http.StatusBadRequest,
					Message: "Invalid form data",
				})
				return
			}

			token := r.FormValue("csrf_token")
			if token == "" {
				errormsg.RespondError(w, errormsg.HTTPError{
					Code:    http.StatusForbidden,
					Message: "CSRF token missing",
				})
				return
			}

			if !store.ValidateCSRF(r, token) {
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
