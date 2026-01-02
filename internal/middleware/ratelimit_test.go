package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

//--------------------------------------------------------------------------------------|

func TestRateLimiter(t *testing.T) {
	t.Run("Basic rate limiting", func(t *testing.T) {
		rl := NewRateLimiter(2) // 2 requests per minute
		handler := rl.Limit(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		// First request - OK
		r1 := httptest.NewRequest(http.MethodGet, "/", nil)
		r1.RemoteAddr = "1.2.3.4:1234"
		w1 := httptest.NewRecorder()
		handler.ServeHTTP(w1, r1)
		if w1.Code != http.StatusOK {
			t.Errorf("First request: status = %d, want %d", w1.Code, http.StatusOK)
		}

		// Second request - OK
		r2 := httptest.NewRequest(http.MethodGet, "/", nil)
		r2.RemoteAddr = "1.2.3.4:1234"
		w2 := httptest.NewRecorder()
		handler.ServeHTTP(w2, r2)
		if w2.Code != http.StatusOK {
			t.Errorf("Second request: status = %d, want %d", w2.Code, http.StatusOK)
		}

		// Third request - Blocked
		r3 := httptest.NewRequest(http.MethodGet, "/", nil)
		r3.RemoteAddr = "1.2.3.4:1234"
		w3 := httptest.NewRecorder()
		handler.ServeHTTP(w3, r3)
		if w3.Code != http.StatusTooManyRequests {
			t.Errorf("Third request: status = %d, want %d", w3.Code, http.StatusTooManyRequests)
		}
	})

	t.Run("Static file exemption", func(t *testing.T) {
		rl := NewRateLimiter(0) // Block everything by default
		handler := rl.Limit(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		r := httptest.NewRequest(http.MethodGet, "/static/style.css", nil)
		r.RemoteAddr = "1.2.3.4:1234"
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)

		if w.Code != http.StatusOK {
			t.Errorf("Static file request: status = %d, want %d", w.Code, http.StatusOK)
		}
	})

	t.Run("Different IPs", func(t *testing.T) {
		rl := NewRateLimiter(1)
		handler := rl.Limit(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		// IP 1 - OK
		r1 := httptest.NewRequest(http.MethodGet, "/", nil)
		r1.RemoteAddr = "1.1.1.1:1234"
		w1 := httptest.NewRecorder()
		handler.ServeHTTP(w1, r1)
		if w1.Code != http.StatusOK {
			t.Errorf("IP 1 request: status = %d, want %d", w1.Code, http.StatusOK)
		}

		// IP 2 - OK
		r2 := httptest.NewRequest(http.MethodGet, "/", nil)
		r2.RemoteAddr = "2.2.2.2:1234"
		w2 := httptest.NewRecorder()
		handler.ServeHTTP(w2, r2)
		if w2.Code != http.StatusOK {
			t.Errorf("IP 2 request: status = %d, want %d", w2.Code, http.StatusOK)
		}
	})
}

//--------------------------------------------------------------------------------------|

func TestGetIP(t *testing.T) {
	tests := []struct {
		name     string
		headers  map[string]string
		remote   string
		expected string
	}{
		{"X-Forwarded-For", map[string]string{"X-Forwarded-For": "10.0.0.1"}, "127.0.0.1:1234", "10.0.0.1"},
		{"X-Real-IP", map[string]string{"X-Real-IP": "10.0.0.2"}, "127.0.0.1:1234", "10.0.0.2"},
		{"RemoteAddr", nil, "10.0.0.3:5678", "10.0.0.3"},
		{"Invalid RemoteAddr", nil, "invalid", "invalid"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/", nil)
			for k, v := range tt.headers {
				req.Header.Set(k, v)
			}
			req.RemoteAddr = tt.remote

			got := getIP(req)
			if got != tt.expected {
				t.Errorf("getIP() = %v, want %v", got, tt.expected)
			}
		})
	}
}
