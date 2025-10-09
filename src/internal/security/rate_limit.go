package security

import (
	"fmt"
	"log"
	"net/http"
	"src/internal/errormsg"
	"src/internal/middleware"
	"sync"
	"time"
)

//--------------------------------------------------------------------------------------|
// RateLimiter manages rate limiting for client IPs.
//--------------------------------------------------------------------------------------|

type RateLimiter struct {
	attempts map[string]int
	times    map[string]time.Time
	mu       sync.Mutex
	limit    int
	window   time.Duration
}

//--------------------------------------------------------------------------------------|
// NewRateLimiter creates a new RateLimiter with specified limit and window.
//--------------------------------------------------------------------------------------|

func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		attempts: make(map[string]int),
		times:    make(map[string]time.Time),
		limit:    limit,
		window:   window,
	}
}

//--------------------------------------------------------------------------------------|
// Allow checks if a request from the given IP is allowed under rate limits.
//--------------------------------------------------------------------------------------|

func (rl *RateLimiter) Allow(ip string) bool {
	// Lock for thread-safe access
	rl.mu.Lock()
	defer rl.mu.Unlock()

	// Reset count if window has passed
	now := time.Now()
	if t, ok := rl.times[ip]; ok && now.Sub(t) >= rl.window {
		delete(rl.attempts, ip)
		delete(rl.times, ip)
	}

	// Check if limit is exceeded
	if rl.attempts[ip] >= rl.limit {
		log.Printf("Rate limit exceeded for IP %s: %d attempts in %v", ip, rl.attempts[ip], rl.window)
		return false
	}

	// Record the attempt
	rl.attempts[ip]++
	rl.times[ip] = now
	return true
}

//--------------------------------------------------------------------------------------|
// Cleanup removes expired rate limit entries.
//--------------------------------------------------------------------------------------|

func (rl *RateLimiter) Cleanup(interval time.Duration, stop <-chan struct{}) {
	// Periodically clean up old entries
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// Run cleanup loop
	for {
		select {
		case <-ticker.C:
			rl.mu.Lock()
			now := time.Now()
			for ip, t := range rl.times {
				if now.Sub(t) >= rl.window {
					delete(rl.attempts, ip)
					delete(rl.times, ip)
				}
			}
			rl.mu.Unlock()
		case <-stop:
			return
		}
	}
}

//--------------------------------------------------------------------------------------|
// RateLimitMiddleware applies rate limiting based on client IP.
//--------------------------------------------------------------------------------------|

func RateLimitMiddleware(next http.Handler, rl *RateLimiter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Check if the request is allowed
		if !rl.Allow(middleware.ClientIP(r)) {
			errormsg.RespondError(w, errormsg.HTTPError{
				Code:    http.StatusTooManyRequests,
				Message: fmt.Sprintf("Too many requests. Try again after %v.", rl.window),
			})
			return
		}
		next.ServeHTTP(w, r)
	}
}
