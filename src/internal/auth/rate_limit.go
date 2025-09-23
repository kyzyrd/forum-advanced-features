package auth

import (
	"net/http"
	"sync"
	"time"
)

//--------------------------------------------------------------------------------------|

// RateLimiter struct to track attempts and timestamps per IP address.
type RateLimiter struct {
	attempts map[string]int
	times    map[string]time.Time
	mu       sync.Mutex
	limit    int
	window   time.Duration
}

//--------------------------------------------------------------------------------------|

// NewRateLimiter creates a new RateLimiter with the specified limit and time window.
func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		attempts: make(map[string]int),
		times:    make(map[string]time.Time),
		limit:    limit,
		window:   window,
	}
}

//--------------------------------------------------------------------------------------|

// Allow checks if a request from the given IP is allowed based on the rate limit.
func (rl *RateLimiter) Allow(ip string) bool {
	// Lock for thread-safe access
	rl.mu.Lock()
	defer rl.mu.Unlock()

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
		if !rl.Allow(ClientIP(r)) {
			http.Error(w, "Слишком много попыток входа. Попробуйте позже.", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	}
}
