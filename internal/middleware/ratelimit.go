package middleware

import (
	"net"
	"net/http"
	"sync"
	"time"
)

//--------------------------------------------------------------------------------------|

type RateLimiter struct {
	visitors map[string]*visitor
	mu       sync.RWMutex
	rate     int           
	window   time.Duration 
}

type visitor struct {
	windowStart time.Time
	count       int
}

//--------------------------------------------------------------------------------------|

func NewRateLimiter(requestsPerMinute int) *RateLimiter {
	rl := &RateLimiter{
		visitors: make(map[string]*visitor),
		rate:     requestsPerMinute,
		window:   time.Minute,
	}

	// Clean up old visitors every 5 minutes
	go rl.cleanupVisitors()

	return rl
}

//--------------------------------------------------------------------------------------|

// Limit is a middleware that enforces rate limiting
func (rl *RateLimiter) Limit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Skip rate limiting for static files
		if len(r.URL.Path) >= 8 && r.URL.Path[:8] == "/static/" {
			next.ServeHTTP(w, r)
			return
		}

		ip := getIP(r)

		rl.mu.Lock()
		v, exists := rl.visitors[ip]
		now := time.Now()

		if !exists {
			rl.visitors[ip] = &visitor{
				windowStart: now,
				count:       1,
			}
			rl.mu.Unlock()
			next.ServeHTTP(w, r)
			return
		}

		// Reset count if window has passed
		if now.Sub(v.windowStart) > rl.window {
			v.count = 1
			v.windowStart = now
			rl.mu.Unlock()
			next.ServeHTTP(w, r)
			return
		}

		// Check if rate limit exceeded
		if v.count >= rl.rate {
			rl.mu.Unlock()
			http.Error(w, "Rate limit exceeded. Please try again later.", http.StatusTooManyRequests)
			return
		}

		v.count++
		// We don't update windowStart here to maintain a fixed window
		rl.mu.Unlock()

		next.ServeHTTP(w, r)
	})
}

//--------------------------------------------------------------------------------------|

// cleanupVisitors removes old visitor entries
func (rl *RateLimiter) cleanupVisitors() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		rl.mu.Lock()
		for ip, v := range rl.visitors {
			if time.Since(v.windowStart) > 10*time.Minute {
				delete(rl.visitors, ip)
			}
		}
		rl.mu.Unlock()
	}
}

//--------------------------------------------------------------------------------------|

// getIP extracts the client IP address from the request
func getIP(r *http.Request) string {
	// Check X-Forwarded-For header first (for proxies)
	forwarded := r.Header.Get("X-Forwarded-For")
	if forwarded != "" {
		return forwarded
	}

	// Check X-Real-IP header
	realIP := r.Header.Get("X-Real-IP")
	if realIP != "" {
		return realIP
	}

	// Fall back to RemoteAddr, stripping port
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
