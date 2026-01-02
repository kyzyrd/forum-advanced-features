package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

//--------------------------------------------------------------------------------------|

func TestChain(t *testing.T) {
	var sequence []string

	m1 := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sequence = append(sequence, "m1-start")
			next.ServeHTTP(w, r)
			sequence = append(sequence, "m1-end")
		})
	}

	m2 := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sequence = append(sequence, "m2-start")
			next.ServeHTTP(w, r)
			sequence = append(sequence, "m2-end")
		})
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sequence = append(sequence, "handler")
	})

	chained := Chain(m1, m2)(handler)

	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()

	chained.ServeHTTP(w, req)

	expected := []string{"m1-start", "m2-start", "handler", "m2-end", "m1-end"}
	if len(sequence) != len(expected) {
		t.Fatalf("Sequence length = %d, want %d", len(sequence), len(expected))
	}

	for i, v := range sequence {
		if v != expected[i] {
			t.Errorf("sequence[%d] = %s, want %s", i, v, expected[i])
		}
	}
}
