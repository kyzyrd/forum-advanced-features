package config

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

//--------------------------------------------------------------------------------------|

func TestMigrate(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("failed to open in-memory db: %v", err)
	}
	defer db.Close()

	// Create a temporary schema file
	tempDir := t.TempDir()
	schemaPath := filepath.Join(tempDir, "schema.sql")
	schemaContent := `
	CREATE TABLE IF NOT EXISTS users (id INTEGER PRIMARY KEY AUTOINCREMENT, username TEXT UNIQUE);
	CREATE TABLE IF NOT EXISTS posts (id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT);
	CREATE TABLE IF NOT EXISTS moderator_requests (id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER);
	CREATE TABLE IF NOT EXISTS reports (id INTEGER PRIMARY KEY AUTOINCREMENT, reporter_id INTEGER);
	CREATE TABLE IF NOT EXISTS comments (id INTEGER PRIMARY KEY AUTOINCREMENT, body TEXT);
	`
	if err := os.WriteFile(schemaPath, []byte(schemaContent), 0644); err != nil {
		t.Fatalf("failed to write schema file: %v", err)
	}

	t.Run("Initial Migration", func(t *testing.T) {
		if err := Migrate(db, schemaPath); err != nil {
			t.Errorf("Migrate() failed: %v", err)
		}
	})

	t.Run("Idempotency", func(t *testing.T) {
		if err := Migrate(db, schemaPath); err != nil {
			t.Errorf("Migrate() failed on second run: %v", err)
		}
	})

	t.Run("Missing Schema File", func(t *testing.T) {
		err := Migrate(db, "non_existent_path.sql")
		if err == nil {
			t.Errorf("Expected error for missing schema file, got nil")
		}
	})
}

//--------------------------------------------------------------------------------------|

func TestAddColumn(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("failed to open in-memory db: %v", err)
	}
	defer db.Close()

	if _, err := db.Exec("CREATE TABLE test_table (id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatalf("Failed to create test table: %v", err)
	}

	t.Run("Add Simple Column", func(t *testing.T) {
		err := addColumn(db, "test_table", "new_col")
		if err != nil {
			t.Errorf("addColumn() failed: %v", err)
		}

		// Verify column exists
		_, err = db.Exec("SELECT new_col FROM test_table")
		if err != nil {
			t.Errorf("Column new_col not found: %v", err)
		}
	})

	t.Run("Add Column with Default", func(t *testing.T) {
		err := addColumn(db, "test_table", "default_col", "some_default")
		if err != nil {
			t.Errorf("addColumn() failed with default: %v", err)
		}

		// Verify column exists and has default
		if _, err := db.Exec("INSERT INTO test_table (id) VALUES (1)"); err != nil {
			t.Fatalf("Failed to insert test row: %v", err)
		}
		var val string
		err = db.QueryRow("SELECT default_col FROM test_table WHERE id = 1").Scan(&val)
		if err != nil {
			t.Errorf("Failed to scan default_col: %v", err)
		}
		if val != "some_default" {
			t.Errorf("Expected default 'some_default', got '%s'", val)
		}
	})

	t.Run("Idempotency", func(t *testing.T) {
		err := addColumn(db, "test_table", "new_col")
		if err != nil {
			t.Errorf("addColumn() failed on second run (duplicate column): %v", err)
		}
	})

	t.Run("Non-existent Table", func(t *testing.T) {
		err := addColumn(db, "missing_table", "some_col")
		if err == nil {
			t.Errorf("Expected error for non-existent table, got nil")
		}
	})
}
