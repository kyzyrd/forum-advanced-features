package security

import (
	"log"
	"net/http"
	"sync"
	"time"

	"src/internal/errormsg"
)

//--------------------------------------------------------------------------------------|
// Constants and Types
//--------------------------------------------------------------------------------------|

type RateLimiter struct {
	attempts map[string]int
	times    map[string]time.Time
	limit    int
	window   time.Duration
	mutex    sync.Mutex
}

//--------------------------------------------------------------------------------------|
// NewRateLimiter initializes and returns a new RateLimiter.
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
// Allow checks if a request from the given IP is allowed.
//--------------------------------------------------------------------------------------|

func (rl *RateLimiter) Allow(ip string) bool {
	rl.mutex.Lock()
	defer rl.mutex.Unlock()

	lastAttempt, exists := rl.times[ip]
	if !exists || time.Since(lastAttempt) > rl.window {
		rl.attempts[ip] = 1
		rl.times[ip] = time.Now()
		return true
	}

	rl.attempts[ip]++
	if rl.attempts[ip] > rl.limit {
		log.Printf("Rate limit exceeded for IP %s: %d attempts in %v", ip, rl.attempts[ip], rl.window)
		return false
	}

	rl.times[ip] = time.Now()
	return true
}

//--------------------------------------------------------------------------------------|
// Cleanup removes old entries from the rate limiter.
//--------------------------------------------------------------------------------------|

func (rl *RateLimiter) Cleanup(interval time.Duration, stop chan struct{}) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			rl.mutex.Lock()
			for ip, t := range rl.times {
				if time.Since(t) > rl.window {
					delete(rl.attempts, ip)
					delete(rl.times, ip)
				}
			}
			rl.mutex.Unlock()
		case <-stop:
			return
		}
	}
}

//--------------------------------------------------------------------------------------|
// RtLmtMddlwr is the HTTP middleware that applies rate limiting.
//--------------------------------------------------------------------------------------|

func RtLmtMddlwr(next http.Handler, rl *RateLimiter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip := r.RemoteAddr
		if !rl.Allow(ip) {
			errormsg.RespondError(w, errormsg.HTTPError{
				Code:    http.StatusTooManyRequests,
				Message: "Rate limit exceeded. Please try again later.",
			})
			return
		}
		next.ServeHTTP(w, r)
	}
}
