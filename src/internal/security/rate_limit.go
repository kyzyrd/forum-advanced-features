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
// Cleanup removes expired IP addresses from the rate limiter
//--------------------------------------------------------------------------------------|

func (rl *RateLimiter) Cleanup(interval time.Duration, stop <-chan struct{}) {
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
// RateLimitMiddleware is a middleware that limits the number of requests per IP address
//--------------------------------------------------------------------------------------|

func RateLimitMiddleware(limiter *RateLimiter) func(middleware.PageHandler) middleware.PageHandler {
	return func(next middleware.PageHandler) middleware.PageHandler {
		return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
			ip := utils.GetClientIP(r)
			if !limiter.Allow(ip) {
				return "", nil, errormsg.HTTPError{
					Code:    http.StatusTooManyRequests,
					Message: "Too Many Requests",
				}
			}
			return next(w, r)
		}
	}
}
