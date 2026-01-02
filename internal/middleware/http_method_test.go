package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

//--------------------------------------------------------------------------------------|

func TestRequireMethod(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	tests := []struct {
		name           string
		requiredMethod string
		requestMethod  string
		wantStatus     int
	}{
		{"GET on RequireGET", http.MethodGet, http.MethodGet, http.StatusOK},
		{"POST on RequireGET", http.MethodGet, http.MethodPost, http.StatusMethodNotAllowed},
		{"POST on RequirePOST", http.MethodPost, http.MethodPost, http.StatusOK},
		{"GET on RequirePOST", http.MethodPost, http.MethodGet, http.StatusMethodNotAllowed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(tt.requestMethod, "/", nil)
			w := httptest.NewRecorder()

			middleware := RequireMethod(tt.requiredMethod)
			middleware(handler).ServeHTTP(w, r)

			if w.Code != tt.wantStatus {
				t.Errorf("RequireMethod() status = %d, want %d", w.Code, tt.wantStatus)
			}
		})
	}
}

//--------------------------------------------------------------------------------------|

func TestRequirePOST(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	r := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()

	RequirePOST(handler).ServeHTTP(w, r)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("RequirePOST() with GET status = %d, want %d", w.Code, http.StatusMethodNotAllowed)
	}
}

//--------------------------------------------------------------------------------------|

func TestRequireGET(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	r := httptest.NewRequest(http.MethodPost, "/", nil)
	w := httptest.NewRecorder()

	RequireGET(handler).ServeHTTP(w, r)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("RequireGET() with POST status = %d, want %d", w.Code, http.StatusMethodNotAllowed)
	}
}
