package auth

import (
	"net/http"
	"sync"
	"time"
)

//--------------------------------------------------------------------------------------|

type RateLimiter struct {
	attempts map[string]int
	times    map[string]time.Time
	mu       sync.Mutex
	limit    int
	window   time.Duration
}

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

func (rl *RateLimiter) Allow(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()

	if t, ok := rl.times[ip]; ok && now.Sub(t) >= rl.window {
		delete(rl.attempts, ip)
		delete(rl.times, ip)
	}

	if rl.attempts[ip] >= rl.limit {
		return false
	}

	rl.attempts[ip]++
	rl.times[ip] = now
	return true
}

//--------------------------------------------------------------------------------------|

func RateLimitMiddleware(next http.Handler, rl *RateLimiter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !rl.Allow(ClientIP(r)) {
			http.Error(w, "Слишком много попыток входа. Попробуйте позже.", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	}
}
