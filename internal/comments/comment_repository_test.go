package comments

import (
	"context"
	"database/sql"
	"forum/internal/models"
	"strings"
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

	CREATE TABLE posts (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL,
		title TEXT NOT NULL,
		body TEXT NOT NULL,
		image_url TEXT,
		approval_status TEXT NOT NULL DEFAULT 'pending',
		approved BOOLEAN NOT NULL DEFAULT 0,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
	);

	CREATE TABLE comments (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL,
		post_id INTEGER NOT NULL,
		parent_id INTEGER,
		body TEXT NOT NULL,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		depth INTEGER NOT NULL DEFAULT 0,
		approval_status TEXT NOT NULL DEFAULT 'pending',
		approved BOOLEAN NOT NULL DEFAULT 0,
		FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
		FOREIGN KEY (post_id) REFERENCES posts(id) ON DELETE CASCADE,
		FOREIGN KEY (parent_id) REFERENCES comments(id) ON DELETE CASCADE
	);
	`
	_, err = db.Exec(schema)
	if err != nil {
		t.Fatalf("Failed to create schema: %v", err)
	}

	// Insert test data
	_, err = db.Exec("INSERT INTO users (id, email, username) VALUES (1, 'user@example.com', 'user1')")
	if err != nil {
		t.Fatalf("Failed to insert test user: %v", err)
	}
	_, err = db.Exec("INSERT INTO posts (id, user_id, title, body, approved) VALUES (1, 1, 'Post 1', 'Body 1', 1)")
	if err != nil {
		t.Fatalf("Failed to insert test post: %v", err)
	}

	return db
}

//--------------------------------------------------------------------------------------|

func TestCommentRepository(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	repo := NewRepository(db)
	ctx := context.Background()
	userID := 1
	postID := 1

	t.Run("Create and Get Comment", func(t *testing.T) {
		body := "This is a comment"

		// Test CreateComment
		err := repo.CreateComment(ctx, userID, postID, true, body, sql.NullInt64{})
		if err != nil {
			t.Fatalf("CreateComment() error = %v", err)
		}

		// Test GetPendingComments (should be empty because we passed isPrivileged=true)
		pending, _ := repo.GetPendingComments(ctx)
		if len(pending) != 0 {
			t.Errorf("GetPendingComments() count = %d, want 0", len(pending))
		}

		// Since we don't have a GetComments method in the interface (it's in posts repo),s
		// we use GetComment by ID. We assume ID 1 for now.
		c, err := repo.GetComment(ctx, 1)
		if err != nil {
			t.Fatalf("GetComment() error = %v", err)
		}
		if c.Body != body {
			t.Errorf("GetComment() body = %s, want %s", c.Body, body)
		}
	})

	t.Run("Nested Comments", func(t *testing.T) {
		parentID := sql.NullInt64{Int64: 1, Valid: true}
		body := "This is a nested comment"

		// Test CreateComment (nested)
		err := repo.CreateComment(ctx, userID, postID, true, body, parentID)
		if err != nil {
			t.Fatalf("CreateComment(nested) error = %v", err)
		}

		c, _ := repo.GetComment(ctx, 2)
		if c.ParentID.Int64 != 1 || c.Depth != 1 {
			t.Errorf("Nested comment: ParentID = %d, Depth = %d; want ParentID 1, Depth 1", c.ParentID.Int64, c.Depth)
		}
	})

	t.Run("Moderation Flow", func(t *testing.T) {
		// Create a pending comment
		err := repo.CreateComment(ctx, userID, postID, false, "Pending", sql.NullInt64{})
		if err != nil {
			t.Fatalf("CreateComment(pending) error = %v", err)
		}

		pending, _ := repo.GetPendingComments(ctx)
		if len(pending) != 1 {
			t.Errorf("GetPendingComments() count = %d, want 1", len(pending))
		}

		commentID := pending[0].ID

		// Approve
		err = repo.ApproveComment(ctx, commentID)
		if err != nil {
			t.Fatalf("ApproveComment() error = %v", err)
		}

		c, _ := repo.GetComment(ctx, commentID)
		if !c.Approved {
			t.Error("Comment should be approved")
		}
	})

	t.Run("Delete Comment", func(t *testing.T) {
		// We have comments 1, 2, 3 now. Let's delete 3.
		postIDFromDelete, err := repo.DeleteComment(ctx, 3)
		if err != nil {
			t.Fatalf("DeleteComment() error = %v", err)
		}
		if postIDFromDelete != postID {
			t.Errorf("DeleteComment() postID = %d, want %d", postIDFromDelete, postID)
		}

		_, err = repo.GetComment(ctx, 3)
		if err == nil {
			t.Error("GetComment() should return error for deleted comment")
		}
	})

	t.Run("Reject Comment", func(t *testing.T) {
		repo.CreateComment(ctx, userID, postID, false, "To Reject", sql.NullInt64{})
		pending, _ := repo.GetPendingComments(ctx)
		commentID := 0
		for _, c := range pending {
			if c.Body == "To Reject" {
				commentID = c.ID
			}
		}

		err := repo.RejectComment(ctx, commentID)
		if err != nil {
			t.Fatalf("RejectComment() error = %v", err)
		}

		c, _ := repo.GetComment(ctx, commentID)
		if c.Approved {
			t.Error("Comment should not be approved")
		}
		if c.ApprovalStatus != models.StatusRejected {
			t.Errorf("Status = %s, want %s", c.ApprovalStatus, models.StatusRejected)
		}
	})
}

//--------------------------------------------------------------------------------------|

func TestCommentRepository_Errors(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	repo := NewRepository(db)
	ctx := context.Background()

	t.Run("Parent Not Found", func(t *testing.T) {
		err := repo.CreateComment(ctx, 1, 1, false, "Test", sql.NullInt64{Int64: 999, Valid: true})
		if err != models.ErrParentCommentNotFound {
			t.Errorf("Expected ErrParentCommentNotFound, got %v", err)
		}
	})

	t.Run("Foreign Key Post Not Found", func(t *testing.T) {
		err := repo.CreateComment(ctx, 1, 999, false, "Test", sql.NullInt64{})
		if err == nil || !IsForeignKeyError(err) {
			t.Errorf("Expected foreign key error, got %v", err)
		}
	})

	t.Run("Comment Not Found", func(t *testing.T) {
		_, err := repo.GetComment(ctx, 999)
		if err != models.ErrCommentNotFound {
			t.Errorf("Expected ErrCommentNotFound, got %v", err)
		}
	})

	t.Run("Delete Comment Not Found", func(t *testing.T) {
		_, err := repo.DeleteComment(ctx, 999)
		if err != models.ErrCommentNotFound {
			t.Errorf("Expected ErrCommentNotFound, got %v", err)
		}
	})
}

//--------------------------------------------------------------------------------------|

func IsForeignKeyError(err error) bool {
	if err == nil {
		return false
	}
	return err == models.ErrForeignKeyConstraint || (err.Error() != "" && (contains(err.Error(), "FOREIGN KEY") || contains(err.Error(), "constraint failed")))
}

//--------------------------------------------------------------------------------------|

func contains(s, substr string) bool {
	return strings.Contains(s, substr)
}
