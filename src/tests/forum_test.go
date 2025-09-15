package tests

import (
	"bytes"
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"testing"

	_ "modernc.org/sqlite"

	"src/internal/auth"
	"src/internal/forum"
)

//--------------------------------------------------------------------------------------|

// setupTestDBWithPosts creates users + posts schema
func setupTestDBWithPosts(t *testing.T) *sql.DB {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("failed to open sqlite: %v", err)
	}
	_, err = database.Exec(`
		CREATE TABLE users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			email TEXT UNIQUE NOT NULL,
			username TEXT UNIQUE NOT NULL,
			password_hash TEXT NOT NULL
		);
		CREATE TABLE posts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL,
			title TEXT NOT NULL,
			body TEXT NOT NULL,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY(user_id) REFERENCES users(id)
		);
		CREATE TABLE sessions (
			id TEXT PRIMARY KEY,
			user_id INTEGER NOT NULL,
			ip_address TEXT,
			user_agent TEXT,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY(user_id) REFERENCES users(id)
		);
	`)
	if err != nil {
		t.Fatalf("failed to create schema: %v", err)
	}
	return database
}

//--------------------------------------------------------------------------------------|

func TestCreatePostRequiresAuth(t *testing.T) {
	db := setupTestDBWithPosts(t)
	defer db.Close()

	req := httptest.NewRequest(http.MethodPost, "/posts/create",
		bytes.NewBufferString(`{"title":"hello","body":"world"}`))
	rr := httptest.NewRecorder()

	handler := forum.CreatePostHandler(db)
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 Unauthorized, got %d", rr.Code)
	}
}

//--------------------------------------------------------------------------------------|

func TestCreatePostSanitized(t *testing.T) {
	db := setupTestDBWithPosts(t)
	defer db.Close()

	// Create a user + session manually
	repo := auth.NewDBRepo(db)
	user, _ := repo.Register(reqCtx(), "a@example.com", "user1", "pass")

	sessions := auth.NewSessionRepo(db)
	session, _ := sessions.CreateSession(reqCtx(), user.ID, "127.0.0.1", "test-agent")

	// Authenticated request with malicious body
	body := `{"title":"test","body":"<b>ok</b><script>alert(1)</script>"}`
	req := httptest.NewRequest(http.MethodPost, "/posts/create", bytes.NewBufferString(body))
	req.AddCookie(&http.Cookie{Name: "session_id", Value: session.ID})
	rr := httptest.NewRecorder()

	handler := forum.CreatePostHandler(db)
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", rr.Code)
	}
	// Expect sanitized body in DB
	var dbBody string
	err := db.QueryRow("SELECT body FROM posts WHERE title = ?", "test").Scan(&dbBody)
	if err != nil {
		t.Fatalf("failed to query post: %v", err)
	}
	if dbBody != "<b>ok</b>" { // script should be removed
		t.Errorf("expected sanitized body, got %q", dbBody)
	}
}

//--------------------------------------------------------------------------------------|

func reqCtx() context.Context { return context.Background() }
