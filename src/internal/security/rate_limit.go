package security

import (
	"log"
	"net/http"
	"sync"
	"time"

	"src/internal/errormsg"
	"src/internal/middleware"
	"src/internal/utils"
)

//--------------------------------------------------------------------------------------|
// RateLimiter is a rate limiter for IP addresses to prevent brute force attacks
//--------------------------------------------------------------------------------------|

type RateLimiter struct {
	attempts map[string]int
	times    map[string]time.Time
	limit    int
	window   time.Duration
	mutex    sync.Mutex
}

//--------------------------------------------------------------------------------------|
// NewRateLimiter creates a new rate limiter with the given limit and window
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
// Allow checks if the IP address is allowed to make a request based on the rate limit
//--------------------------------------------------------------------------------------|

func (rl *RateLimiter) Allow(ip string) bool {
	// Lock the mutex to prevent concurrent access
	rl.mutex.Lock()
	defer rl.mutex.Unlock()

	// Check if the IP address has exceeded the rate limit
	lastAttempt, exists := rl.times[ip]
	if !exists || time.Since(lastAttempt) > rl.window {
		rl.attempts[ip] = 1
		rl.times[ip] = time.Now()
		return true
	}

	// If the IP address has exceeded the rate limit, return false
	rl.attempts[ip]++
	if rl.attempts[ip] > rl.limit {
		log.Printf("Rate limit exceeded for IP %s: %d attempts in %v", ip, rl.attempts[ip], rl.window)
		return false
	}

	// If the IP address has not exceeded the rate limit, return true
	rl.times[ip] = time.Now()
	return true
}

//--------------------------------------------------------------------------------------|
// Cleanup removes expired IP addresses from the rate limiter
//--------------------------------------------------------------------------------------|

func (rl *RateLimiter) Cleanup(interval time.Duration, stop <-chan struct{}) {
	// Create a ticker to check for expired IP addresses
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// Loop until the stop channel is closed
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
// RateLimitMiddleware is a middleware that limits the number of requests per IP address
//--------------------------------------------------------------------------------------|

func RateLimitMiddleware(limiter *RateLimiter) func(middleware.PageHandler) middleware.PageHandler {
	return func(next middleware.PageHandler) middleware.PageHandler {
		return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
			// Check if the rate limiter allows the request
			ip := utils.GetClientIP(r)
			if !limiter.Allow(ip) {
				return "", nil, errormsg.HTTPError{
					Code:    http.StatusTooManyRequests,
					Message: "Too Many Requests",
				}
			}
			// If the rate limiter allows the request, call the next middleware
			return next(w, r)
		}
	}
}
