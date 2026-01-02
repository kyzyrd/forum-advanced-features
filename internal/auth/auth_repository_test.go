package auth

import (
	"context"
	"database/sql"
	"forum/internal/validator"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

//--------------------------------------------------------------------------------------|

func setupTestDB(t *testing.T) *sql.DB {
	db, err := sql.Open("sqlite3", ":memory:?_foreign_keys=on")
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
	CREATE UNIQUE INDEX idx_users_email_ci ON users(LOWER(email));
	CREATE UNIQUE INDEX idx_users_username_ci ON users(LOWER(username));
	`
	_, err = db.Exec(schema)
	if err != nil {
		t.Fatalf("Failed to create schema: %v", err)
	}

	return db
}

//--------------------------------------------------------------------------------------|

func TestAuthRepository(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	repo := NewRepository(db)
	ctx := context.Background()

	t.Run("Register and Login", func(t *testing.T) {
		email := "test@example.com"
		username := "testuser"
		password := "Password123!"

		// Test Registration
		user, err := repo.Register(ctx, email, username, password)
		if err != nil {
			t.Fatalf("Register() error = %v", err)
		}
		if user.Email != email || user.Username != username {
			t.Errorf("Register() user = %v, want email %s, username %s", user, email, username)
		}

		// Test Duplicate Registration
		_, err = repo.Register(ctx, email, "otheruser", password)
		if err == nil || err != validator.ErrUserAlreadyExists {
			t.Errorf("Register() duplicate email error = %v, want %v", err, validator.ErrUserAlreadyExists)
		}

		// Test Login Success
		loggedIn, err := repo.Login(ctx, email, password)
		if err != nil {
			t.Fatalf("Login() error = %v", err)
		}
		if loggedIn.ID != user.ID {
			t.Errorf("Login() user ID = %d, want %d", loggedIn.ID, user.ID)
		}

		// Test Login Failure (Wrong Password)
		_, err = repo.Login(ctx, email, "WrongPass123!")
		if err == nil || err != validator.ErrInvalidCredentials {
			t.Errorf("Login() wrong password error = %v, want %v", err, validator.ErrInvalidCredentials)
		}

		// Test Login Failure (Wrong Email)
		_, err = repo.Login(ctx, "nonexistent@example.com", password)
		if err == nil || err != validator.ErrInvalidCredentials {
			t.Errorf("Login() wrong email error = %v, want %v", err, validator.ErrInvalidCredentials)
		}
	})

	t.Run("OAuth Flow", func(t *testing.T) {
		provider := "google"
		oauthID := "google-123"
		email := "oauth@example.com"
		username := "oauthuser"

		// Test CreateOAuthUser
		user, err := repo.CreateOAuthUser(ctx, username, email, provider, oauthID)
		if err != nil {
			t.Fatalf("CreateOAuthUser() error = %v", err)
		}
		if user.Email != email {
			t.Errorf("CreateOAuthUser() email = %s, want %s", user.Email, email)
		}

		// Test GetByOAuthID
		found, err := repo.GetByOAuthID(ctx, provider, oauthID)
		if err != nil {
			t.Fatalf("GetByOAuthID() error = %v", err)
		}
		if found.ID != user.ID {
			t.Errorf("GetByOAuthID() ID = %d, want %d", found.ID, user.ID)
		}

		// Test LinkOAuth
		newProvider := "github"
		newOAuthID := "github-456"
		err = repo.LinkOAuth(ctx, user.ID, newProvider, newOAuthID)
		if err != nil {
			t.Fatalf("LinkOAuth() error = %v", err)
		}

		foundNew, _ := repo.GetByOAuthID(ctx, newProvider, newOAuthID)
		if foundNew.ID != user.ID {
			t.Errorf("GetByOAuthID(new) ID = %d, want %d", foundNew.ID, user.ID)
		}
	})

	t.Run("Utility Methods", func(t *testing.T) {
		user, _ := repo.GetByEmail(ctx, "test@example.com")
		if user == nil {
			t.Fatal("GetByEmail() failed to find user")
		}

		foundByID, _ := repo.GetByID(ctx, user.ID)
		if foundByID.ID != user.ID {
			t.Errorf("GetByID() ID = %d, want %d", foundByID.ID, user.ID)
		}
	})
}
