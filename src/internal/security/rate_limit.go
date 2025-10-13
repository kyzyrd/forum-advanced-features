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
	attempts map[string]int       // map of IP addresses to their request counts
	times    map[string]time.Time // map of IP addresses to their last request time
	limit    int                  // max requests allowed in the time window
	window   time.Duration        // time window for rate limiting
	mutex    sync.Mutex           // mutex to protect shared data
}

//--------------------------------------------------------------------------------------|
// NewRateLimiter initializes and returns a new RateLimiter.
//--------------------------------------------------------------------------------------|

func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		attempts: make(map[string]int),       // map of IP addresses to their request counts
		times:    make(map[string]time.Time), // map of IP addresses to their last request time
		limit:    limit,                      // max requests allowed in the time window
		window:   window,                     // time window for rate limiting
	}
}

//--------------------------------------------------------------------------------------|
// Allow checks if a request from the given IP is allowed.
//--------------------------------------------------------------------------------------|

func (rl *RateLimiter) Allow(ip string) bool {
	// Lock the mutex to ensure thread safety
	rl.mutex.Lock()
	defer rl.mutex.Unlock()

	// Check the number of attempts and the time of the last attempt
	lastAttempt, exists := rl.times[ip]
	if !exists || time.Since(lastAttempt) > rl.window {
		rl.attempts[ip] = 1
		rl.times[ip] = time.Now()
		return true
	}

	// Increment the attempt count and check against the limit
	rl.attempts[ip]++
	if rl.attempts[ip] > rl.limit {
		log.Printf("Rate limit exceeded for IP %s: %d attempts in %v", ip, rl.attempts[ip], rl.window)
		return false
	}

	// Update the time of the last attempt
	rl.times[ip] = time.Now()
	return true
}

//--------------------------------------------------------------------------------------|
// Cleanup removes old entries from the rate limiter.
//--------------------------------------------------------------------------------------|

func (rl *RateLimiter) Cleanup(interval time.Duration, stop chan struct{}) {
	// Run cleanup at regular intervals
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
		// Get the client's IP address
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
