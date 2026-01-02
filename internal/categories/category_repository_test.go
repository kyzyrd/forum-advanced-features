package categories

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
	CREATE TABLE categories (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT UNIQUE NOT NULL
	);`

	if _, err := db.Exec(schema); err != nil {
		t.Fatalf("Failed to create schema: %v", err)
	}

	return db
}

//--------------------------------------------------------------------------------------|

func TestCategoryRepository(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	repo := NewRepository(db)
	ctx := context.Background()

	t.Run("Create and Get Categories", func(t *testing.T) {
		cat, err := repo.CreateCategory(ctx, "General")
		if err != nil {
			t.Fatalf("Failed to create category: %v", err)
		}
		if cat.Name != "General" {
			t.Errorf("Expected name 'General', got %v", cat.Name)
		}

		cats, err := repo.GetCategories(ctx)
		if err != nil {
			t.Fatalf("Failed to get categories: %v", err)
		}
		if len(cats) != 1 {
			t.Errorf("Expected 1 category, got %v", len(cats))
		}
	})

	t.Run("Duplicate Category", func(t *testing.T) {
		_, err := repo.CreateCategory(ctx, "General")
		if err == nil {
			t.Errorf("Expected error for duplicate category, got nil")
		}
	})
}
