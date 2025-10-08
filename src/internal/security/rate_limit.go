package security

import (
	"net/http"
	"src/internal/middleware"
	"sync"
	"time"
)

//--------------------------------------------------------------------------------------|

// RateLimiter struct to track attempts and timestamps per IP address.
type RateLimiter struct {
	attempts map[string]int       // IP address to attempt count
	times    map[string]time.Time // IP address to last attempt time
	mu       sync.Mutex           // Mutex for concurrent access
	limit    int                  // Max attempts allowed
	window   time.Duration        // Time window for rate limiting
}

//--------------------------------------------------------------------------------------|

// NewRateLimiter creates a new RateLimiter with the specified limit and time window.
func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		attempts: make(map[string]int),       // IP address to attempt count
		times:    make(map[string]time.Time), // IP address to last attempt time
		limit:    limit,                      // Max attempts allowed
		window:   window,                     // Time window for rate limiting
	}
}

//--------------------------------------------------------------------------------------|

// Allow checks if a request from the given IP is allowed based on the rate limit.
func (rl *RateLimiter) Allow(ip string) bool {
	// Lock for thread-safe access
	rl.mu.Lock()
	defer rl.mu.Unlock()

	// Get the current time
	now := time.Now()

	// Reset attempts if the time window has passed
	if t, ok := rl.times[ip]; ok && now.Sub(t) >= rl.window {
		delete(rl.attempts, ip)
		delete(rl.times, ip)
	}

	// Check if the limit has been reached
	if rl.attempts[ip] >= rl.limit {
		return false
	}

	// Record the attempt
	rl.attempts[ip]++
	rl.times[ip] = now
	return true
}

//--------------------------------------------------------------------------------------|

// RateLimitMiddleware is an HTTP middleware that applies rate limiting based on client IP.
func RateLimitMiddleware(next http.Handler, rl *RateLimiter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Check if the request is allowed
		if !rl.Allow(middleware.ClientIP(r)) {
			http.Error(w, "Слишком много попыток входа. Попробуйте позже.", http.StatusTooManyRequests)
			return
		}
		// Proceed to the next handler
		next.ServeHTTP(w, r)
	}
}
