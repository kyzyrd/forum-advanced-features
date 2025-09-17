package tests

import (
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

// TestMigrate checks that the database schema is applied correctly.
func TestMigrate(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("failed to open sqlite: %v", err)
	}
	defer db.Close()

	if err := db.Migrate(db); err != nil {
		t.Fatalf("migration failed: %v", err)
	}

	// Check if tables exist
	tables := []string{"users", "sessions", "posts", "comments", "categories", "post_categories", "likes"}
	for _, table := range tables {
		var name string
		err := db.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&name)
		if err != nil {
			t.Errorf("table %s not found: %v", table, err)
		}
	}
}
