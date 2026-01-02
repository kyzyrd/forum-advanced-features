package admin

import (
	"context"
	"database/sql"
	"testing"

	"forum/internal/models"

	_ "github.com/mattn/go-sqlite3"
)

//--------------------------------------------------------------------------------------|

func setupTestDB(t *testing.T) *sql.DB {
	db, err := sql.Open("sqlite3", ":memory:?_foreign_keys=on")
	if err != nil {
		t.Fatalf("Failed to open test db: %v", err)
	}

	schema := `
	CREATE TABLE users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		username TEXT,
		email TEXT,
		role TEXT DEFAULT 'user'
	);
	CREATE TABLE moderator_requests (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER,
		status TEXT DEFAULT 'pending',
		requested_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY(user_id) REFERENCES users(id)
	);
	CREATE TABLE reports (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		reporter_id INTEGER,
		target_type TEXT,
		target_id INTEGER,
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

func TestAdminRepository(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	repo := NewRepository(db)
	ctx := context.Background()

	db.Exec(`INSERT INTO users (id, username, email) VALUES (1, 'user1', 'u1@ex.com')`)

	t.Run("Update User Role", func(t *testing.T) {
		err := repo.UpdateUserRole(ctx, 1, models.RoleModerator)
		if err != nil {
			t.Fatalf("Failed to update role: %v", err)
		}

		var role string
		db.QueryRow(`SELECT role FROM users WHERE id = 1`).Scan(&role)
		if role != models.RoleModerator {
			t.Errorf("Expected role 'moderator', got %v", role)
		}
	})

	t.Run("Moderator Requests", func(t *testing.T) {
		db.Exec(`INSERT INTO moderator_requests (user_id) VALUES (1)`)

		reqs, err := repo.GetPendingModRequests(ctx)
		if err != nil {
			t.Fatalf("Failed to get mod requests: %v", err)
		}
		if len(reqs) != 1 {
			t.Errorf("Expected 1 req, got %v", len(reqs))
		}

		err = repo.ResolveModRequest(ctx, 1, "approved")
		if err != nil {
			t.Fatalf("Failed to resolve mod request: %v", err)
		}
	})

	t.Run("Reports", func(t *testing.T) {
		db.Exec(`INSERT INTO reports (reporter_id, target_type, target_id, reason, description) VALUES (1, 'post', 10, 'spam', 'desc')`)

		reps, err := repo.GetPendingReports(ctx)
		if err != nil {
			t.Fatalf("Failed to get reports: %v", err)
		}
		if len(reps) != 1 {
			t.Errorf("Expected 1 report, got %v", len(reps))
		}

		err = repo.ResolveReport(ctx, reps[0].ID, "resolved")
		if err != nil {
			t.Fatalf("Failed to resolve report: %v", err)
		}
	})
}
