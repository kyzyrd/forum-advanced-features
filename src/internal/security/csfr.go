package security


import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"sync"
	"time"
)

//--------------------------------------------------------------------------------------|

// CSRFStore manages CSRF tokens and their expiration times.
type CSRFStore struct {
	tokens map[string]time.Time // map of token to expiration time
	mu     sync.Mutex           // mutex to protect access to the tokens map
}

//--------------------------------------------------------------------------------------|

// NewCSRFStore initializes and returns a new CSRFStore.
func NewCSRFStore() *CSRFStore {
	return &CSRFStore{
		tokens: make(map[string]time.Time), // initialize the map
	}
}

//--------------------------------------------------------------------------------------|

// GenerateCSRF generates a new CSRF token, stores it with an expiration time, and returns it.
func (s *CSRFStore) GenerateCSRF() (string, error) {
	// Generate a random 32-byte token
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	// Encode the token to a URL-safe base64 string
	token := base64.StdEncoding.EncodeToString(b)

	// Store the token with an expiration time (e.g., 1 hour)
	s.mu.Lock()
	s.tokens[token] = time.Now().Add(1 * time.Hour) // Token valid for 1 hour
	s.mu.Unlock()

	return token, nil
}

//--------------------------------------------------------------------------------------|

// ValidateCSRF checks if the provided token exists and is not expired. If valid, it removes the token to prevent reuse.
func (s *CSRFStore) ValidateCSRF(token string) bool {
	// Check if the token exists and is not expired
	s.mu.Lock()
	defer s.mu.Unlock()

	// If valid, remove it to prevent reuse
	exp, exists := s.tokens[token]
	if !exists || exp.Before(time.Now()) {
		return false
	}
	// Token is valid, remove it
	delete(s.tokens, token)

	return true
}

//--------------------------------------------------------------------------------------|

// CSRFMiddleware is an HTTP middleware that checks for a valid CSRF token on POST requests.
func CSRFMiddleware(next http.HandlerFunc, store *CSRFStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Only check CSRF token for POST requests
		if r.Method == http.MethodPost {
			// Parse form data if not already done
			token := r.FormValue("csrf_token")
			// Validate the CSRF token
			if !store.ValidateCSRF(token) {
				http.Error(w, "invalid CSRF token", http.StatusForbidden)
				return
			}
		}
		// Call the next handler
		next.ServeHTTP(w, r)
	}
}
