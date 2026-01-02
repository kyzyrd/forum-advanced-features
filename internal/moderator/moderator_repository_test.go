package moderator

import (
	"context"
	"database/sql"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

//--------------------------------------------------------------------------------------|

func setupTestDB(t *testing.T) *sql.DB {
	db, err := sql.Open("sqlite3", ":memory:?_foreign_keys=on")
	if err != nil {
		t.Fatalf("Failed to open test db: %v", err)
	}

	schema := `
	CREATE TABLE users (id INTEGER PRIMARY KEY AUTOINCREMENT, username TEXT);
	CREATE TABLE moderator_requests (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER UNIQUE,
		status TEXT DEFAULT 'pending',
		requested_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY(user_id) REFERENCES users(id)
	);
	CREATE TABLE reports (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		reporter_id INTEGER,
		target_id INTEGER,
		target_type TEXT,
		reason TEXT,
		description TEXT,
		status TEXT DEFAULT 'pending',
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY(reporter_id) REFERENCES users(id)
	);`

	if _, err := db.Exec(schema); err != nil {
		t.Fatalf("Failed to create schema: %v", err)
	}

	return db
}

//--------------------------------------------------------------------------------------|

func TestModeratorRepository(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	repo := NewRepository(db)
	ctx := context.Background()

	db.Exec(`INSERT INTO users (id, username) VALUES (1, 'user1')`)

	t.Run("Create Moderator Request", func(t *testing.T) {
		err := repo.CreateModRequest(ctx, 1)
		if err != nil {
			t.Fatalf("CreateModRequest error: %v", err)
		}

		var count int
		db.QueryRow(`SELECT COUNT(*) FROM moderator_requests WHERE user_id = 1`).Scan(&count)
		if count != 1 {
			t.Errorf("Expected 1 mod request, got %v", count)
		}
	})

	t.Run("Create Report", func(t *testing.T) {
		err := repo.CreateReport(ctx, 1, 10, "post", "spam", "bad content")
		if err != nil {
			t.Fatalf("CreateReport error: %v", err)
		}

		var count int
		db.QueryRow(`SELECT COUNT(*) FROM reports WHERE reporter_id = 1`).Scan(&count)
		if count != 1 {
			t.Errorf("Expected 1 report, got %v", count)
		}
	})
}
