package auth

import (
	"net/http"
	"sync"
	"time"
)

// RateLimiter tracks login attempts.
type RateLimiter struct {
	attempts map[string]int
	times    map[string]time.Time
	mu       sync.Mutex
	limit    int
	window   time.Duration
}

// NewRateLimiter creates a new rate limiter.
func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		attempts: make(map[string]int),
		times:    make(map[string]time.Time),
		limit:    limit,
		window:   window,
	}
}

// Allow checks if a login attempt is allowed.
func (rl *RateLimiter) Allow(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	if t, exists := rl.times[ip]; exists && now.Sub(t) < rl.window {
		if rl.attempts[ip] >= rl.limit {
			return false
		}
		rl.attempts[ip]++
	} else {
		rl.attempts[ip] = 1
		rl.times[ip] = now
	}
	return true
}

// RateLimitMiddleware limits login attempts.
func RateLimitMiddleware(next http.HandlerFunc, rl *RateLimiter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !rl.Allow(ClientIP(r)) {
			WriteJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too many login attempts"})
			return
		}
		next.ServeHTTP(w, r)
	}
}
