package sessions

import (
	"context"
	"database/sql"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

//--------------------------------------------------------------------------------------|

func setupTestDB(t *testing.T) *sql.DB {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("Failed to open in-memory db: %v", err)
	}

	schema := `
	CREATE TABLE users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		email TEXT NOT NULL UNIQUE,
		username TEXT NOT NULL UNIQUE,
		password_hash TEXT,
		google_id TEXT UNIQUE,
		github_id TEXT UNIQUE,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		role TEXT NOT NULL DEFAULT 'user'
	);

	CREATE TABLE sessions (
		id TEXT PRIMARY KEY,
		user_id INTEGER NOT NULL,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		expires_at DATETIME NOT NULL,
		FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
	);
	`
	_, err = db.Exec(schema)
	if err != nil {
		t.Fatalf("Failed to create schema: %v", err)
	}

	return db
}

//--------------------------------------------------------------------------------------|

func TestSessionManager(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	sm := NewSessionManager(db, 1*time.Hour)
	ctx := context.Background()
	userID := 1

	// Insert a dummy user to satisfy foreign key constraint (though SQLite in-memory might not enforce it by default unless PRAGMA is set, but it's good practice)
	_, err := db.Exec("INSERT INTO users (id, email, username) VALUES (?, ?, ?)", userID, "test@example.com", "testuser")
	if err != nil {
		t.Fatalf("Failed to insert test user: %v", err)
	}

	// Test CreateSession
	session, err := sm.CreateSession(ctx, userID)
	if err != nil {
		t.Fatalf("CreateSession() error = %v", err)
	}
	if session.UserID != userID {
		t.Errorf("session.UserID = %d, want %d", session.UserID, userID)
	}

	// Test GetSession
	retrieved, err := sm.GetSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetSession() error = %v", err)
	}
	if retrieved.ID != session.ID {
		t.Errorf("retrieved.ID = %s, want %s", retrieved.ID, session.ID)
	}

	// Test GetSession expired
	smExpired := NewSessionManager(db, -1*time.Hour)
	expiredSession, _ := smExpired.CreateSession(ctx, userID)
	_, err = sm.GetSession(ctx, expiredSession.ID)
	if err == nil {
		t.Error("GetSession() for expired session should return error")
	}

	// Test DeleteSession
	err = sm.DeleteSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("DeleteSession() error = %v", err)
	}

	_, err = sm.GetSession(ctx, session.ID)
	if err == nil {
		t.Error("GetSession() after DeleteSession should return error")
	}
}

//--------------------------------------------------------------------------------------|

func TestNewSessionManager(t *testing.T) {
	sm := NewSessionManager(nil, 0)
	if sm.ttl != DefaultSessionTTL {
		t.Errorf("ttl = %v, want %v", sm.ttl, DefaultSessionTTL)
	}
}
