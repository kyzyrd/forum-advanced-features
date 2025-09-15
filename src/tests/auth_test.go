package tests

import (
	"context"
	"database/sql"
	"testing"

	"src/internal/auth"

	_ "modernc.org/sqlite"
)

//--------------------------------------------------------------------------------------|

func setupTestDB(t *testing.T) *sql.DB {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("failed to open sqlite: %v", err)
	}
	_, err = db.Exec(`CREATE TABLE users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		email TEXT UNIQUE NOT NULL,
		username TEXT UNIQUE NOT NULL,
		password_hash TEXT NOT NULL
	)`)
	if err != nil {
		t.Fatalf("failed to create schema: %v", err)
	}
	return db
}

//--------------------------------------------------------------------------------------|

func TestRegisterDuplicateEmail(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	ctx := context.Background()
	repo := auth.NewDBRepo(db)

	_, err := repo.Register(ctx, "a@example.com", "user1", "secret")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_, err = repo.Register(ctx, "a@example.com", "user2", "secret")
	if err == nil {
		t.Fatalf("expected duplicate email error, got nil")
	}
}

//--------------------------------------------------------------------------------------|

func TestRegisterDuplicateUsername(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	ctx := context.Background()
	repo := auth.NewDBRepo(db)

	_, err := repo.Register(ctx, "b@example.com", "user3", "secret")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_, err = repo.Register(ctx, "c@example.com", "user3", "secret")
	if err == nil {
		t.Fatalf("expected duplicate username error, got nil")
	}
}

//--------------------------------------------------------------------------------------|

func TestRegisterValidInput(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	ctx := context.Background()
	repo := auth.NewDBRepo(db)

	u, err := repo.Register(ctx, "d@example.com", "user4", "secret")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if u.Email != "d@example.com" || u.Username != "user4" {
		t.Errorf("unexpected user returned: %+v", u)
	}
	if len(u.PasswordHash) == 0 {
		t.Errorf("password hash should not be empty")
	}
}

//--------------------------------------------------------------------------------------|

func TestLoginWrongPassword(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	ctx := context.Background()
	repo := auth.NewDBRepo(db)

	_, err := repo.Register(ctx, "e@example.com", "user5", "correctpass")
	if err != nil {
		t.Fatalf("unexpected error registering user: %v", err)
	}

	_, err = repo.Login(ctx, "e@example.com", "wrongpass")
	if err == nil {
		t.Fatalf("expected login failure with wrong password, got nil")
	}
}

//--------------------------------------------------------------------------------------|

func TestLoginCorrectPassword(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	ctx := context.Background()
	repo := auth.NewDBRepo(db)

	_, err := repo.Register(ctx, "f@example.com", "user6", "mypassword")
	if err != nil {
		t.Fatalf("unexpected error registering user: %v", err)
	}

	u, err := repo.Login(ctx, "f@example.com", "mypassword")
	if err != nil {
		t.Fatalf("unexpected login error: %v", err)
	}
	if u.Email != "f@example.com" || u.Username != "user6" {
		t.Errorf("unexpected user returned: %+v", u)
	}
}
