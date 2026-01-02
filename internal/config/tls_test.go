package config

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

//--------------------------------------------------------------------------------------|

func TestRedirectToHTTPS(t *testing.T) {
	tests := []struct {
		name       string
		host       string
		path       string
		query      string
		destPort   int
		wantTarget string
	}{
		{
			"Basic redirect",
			"localhost:8080",
			"/posts",
			"",
			8443,
			"https://localhost:8443/posts",
		},
		{
			"Redirect with query",
			"example.com",
			"/search",
			"q=test",
			443,
			"https://example.com:443/search?q=test",
		},
		{
			"Redirect without port in host",
			"127.0.0.1",
			"/",
			"",
			8443,
			"https://127.0.0.1:8443/",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url := "http://" + tt.host + tt.path
			if tt.query != "" {
				url += "?" + tt.query
			}
			req := httptest.NewRequest("GET", url, nil)
			req.Host = tt.host // httptest.NewRequest doesn't always set Host correctly if it's in the URL
			w := httptest.NewRecorder()

			RedirectToHTTPS(tt.destPort)(w, req)

			if w.Code != http.StatusMovedPermanently {
				t.Errorf("RedirectToHTTPS() status = %d, want %d", w.Code, http.StatusMovedPermanently)
			}

			if loc := w.Header().Get("Location"); loc != tt.wantTarget {
				t.Errorf("RedirectToHTTPS() Location = %s, want %s", loc, tt.wantTarget)
			}
		})
	}
}
