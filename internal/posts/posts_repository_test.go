package posts

import (
	"context"
	"database/sql"
	"forum/internal/models"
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

	CREATE TABLE categories (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE
	);

	CREATE TABLE post_categories (
		post_id INTEGER NOT NULL,
		category_id INTEGER NOT NULL,
		PRIMARY KEY (post_id, category_id),
		FOREIGN KEY (post_id) REFERENCES posts(id) ON DELETE CASCADE,
		FOREIGN KEY (category_id) REFERENCES categories(id) ON DELETE CASCADE
	);

	CREATE TABLE likes (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL,
		target_id INTEGER NOT NULL,
		target_type TEXT NOT NULL,
		value INTEGER NOT NULL,
		UNIQUE(user_id, target_id, target_type),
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
		FOREIGN KEY (post_id) REFERENCES posts(id) ON DELETE CASCADE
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
	_, err = db.Exec("INSERT INTO categories (id, name) VALUES (1, 'Go'), (2, 'Testing')")
	if err != nil {
		t.Fatalf("Failed to insert test categories: %v", err)
	}

	return db
}

//--------------------------------------------------------------------------------------|

func TestPostsRepository(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	repo := NewRepository(db)
	ctx := context.Background()
	userID := 1

	t.Run("Create and Get Post", func(t *testing.T) {
		title := "My first post"
		body := "Hello world"
		categoryIDs := []int{1, 2}

		// Test CreatePost
		post, err := repo.CreatePost(ctx, userID, true, title, body, categoryIDs, "")
		if err != nil {
			t.Fatalf("CreatePost() error = %v", err)
		}
		if post.Title != title || post.Body != body {
			t.Errorf("CreatePost() post = %+v, want title %s, body %s", post, title, body)
		}

		// Test GetPost
		found, err := repo.GetPost(ctx, post.ID, userID)
		if err != nil {
			t.Fatalf("GetPost() error = %v", err)
		}
		if found.ID != post.ID {
			t.Errorf("GetPost() ID = %d, want %d", found.ID, post.ID)
		}
		if len(found.Categories) != 2 {
			t.Errorf("GetPost() categories count = %d, want 2", len(found.Categories))
		}
	})

	t.Run("Vote and Filters", func(t *testing.T) {
		// Create a post
		post, _ := repo.CreatePost(ctx, userID, true, "Title", "Body", []int{1}, "")

		// Test Voting
		err := repo.Vote(ctx, userID, post.ID, models.TargetPost, 1) // Like
		if err != nil {
			t.Fatalf("Vote() error = %v", err)
		}

		// Verify Vote in GetPost
		found, _ := repo.GetPost(ctx, post.ID, userID)
		if found.Likes != 1 {
			t.Errorf("GetPost() likes = %d, want 1", found.Likes)
		}
		if found.UserLike.Int64 != 1 {
			t.Errorf("GetPost() UserLike = %d, want 1", found.UserLike.Int64)
		}

		// Test Filtering: GetPosts by "liked"
		posts, err := repo.GetPosts(ctx, userID, models.RoleUser, nil, "liked", 10, 0)
		if err != nil {
			t.Fatalf("GetPosts(liked) error = %v", err)
		}
		if len(posts) != 1 {
			t.Errorf("GetPosts(liked) count = %d, want 1", len(posts))
		}

		// Test Multi-category filtering
		posts, err = repo.GetPosts(ctx, userID, models.RoleUser, []int{1, 2}, "", 10, 0)
		if err != nil {
			t.Fatalf("GetPosts(multi-cat) error = %v", err)
		}
		
		// Based on the test data setup, we should have at least the posts created above.
		if len(posts) == 0 {
			t.Errorf("GetPosts(multi-cat) count = 0, want > 0")
		}
	})

	t.Run("Moderation Flow", func(t *testing.T) {
		// Create a pending post
		p, _ := repo.CreatePost(ctx, userID, false, "Pending", "Body", []int{1}, "")

		pending, _ := repo.GetPendingPosts(ctx)
		if len(pending) != 1 {
			t.Errorf("GetPendingPosts() count = %d, want 1", len(pending))
		}

		// Approve
		err := repo.ApprovePost(ctx, p.ID)
		if err != nil {
			t.Fatalf("ApprovePost() error = %v", err)
		}

		found, _ := repo.GetPost(ctx, p.ID, userID)
		if !found.Approved {
			t.Error("Post should be approved")
		}
	})

	t.Run("Delete Post and Cascading", func(t *testing.T) {
		p, _ := repo.CreatePost(ctx, userID, true, "To Delete", "Body", []int{1}, "")

		err := repo.DeletePost(ctx, p.ID)
		if err != nil {
			t.Fatalf("DeletePost() error = %v", err)
		}

		_, err = repo.GetPost(ctx, p.ID, userID)
		if err == nil {
			t.Error("GetPost() should return error for deleted post")
		}
	})

	t.Run("Update Post", func(t *testing.T) {
		p, _ := repo.CreatePost(ctx, userID, true, "Old Title", "Old Body", []int{1}, "")
		err := repo.UpdatePost(ctx, p.ID, "New Title", "New Body content that is updated.", []int{2})
		if err != nil {
			t.Fatalf("UpdatePost() error = %v", err)
		}

		updated, _ := repo.GetPost(ctx, p.ID, userID)
		if updated.Title != "New Title" || updated.Body != "New Body content that is updated." {
			t.Errorf("UpdatePost() failed to update content")
		}
		if len(updated.Categories) != 1 || updated.Categories[0].ID != 2 {
			t.Errorf("UpdatePost() failed to update categories")
		}
	})

	t.Run("Reject Post", func(t *testing.T) {
		p, _ := repo.CreatePost(ctx, userID, false, "To Reject", "Body", []int{1}, "")
		err := repo.RejectPost(ctx, p.ID)
		if err != nil {
			t.Fatalf("RejectPost() error = %v", err)
		}

		found, _ := repo.GetPendingPosts(ctx)
		for _, post := range found {
			if post.ID == p.ID {
				t.Error("Rejected post should not be in pending list")
			}
		}
	})

	t.Run("Post Comments", func(t *testing.T) {
		p, _ := repo.CreatePost(ctx, userID, true, "Title", "Body", []int{1}, "")
		// Insert a comment directly into DB for testing repository method
		if _, err := db.Exec("INSERT INTO comments (user_id, post_id, body, approved) VALUES (?, ?, ?, ?)", userID, p.ID, "Test Comment", 1); err != nil {
			t.Fatalf("Failed to insert test comment: %v", err)
		}

		comments, err := repo.GetPostComments(ctx, p.ID, userID, models.RoleUser)
		if err != nil {
			t.Fatalf("GetPostComments() error = %v", err)
		}
		if len(comments) != 1 {
			t.Errorf("GetPostComments() count = %d, want 1", len(comments))
		}
	})

	t.Run("Helpers", func(t *testing.T) {
		p, _ := repo.CreatePost(ctx, userID, true, "Title", "Body", []int{1}, "")

		authorID, err := repo.GetTargetAuthor(ctx, p.ID, models.TargetPost)
		if err != nil || authorID != userID {
			t.Errorf("GetTargetAuthor(post) = %d, err = %v; want %d", authorID, err, userID)
		}

		parentID, err := repo.GetParentPostID(ctx, p.ID, models.TargetPost)
		if err != nil || parentID != p.ID {
			t.Errorf("GetParentPostID(post) = %d, err = %v; want %d", parentID, err, p.ID)
		}

		// Comment helpers
		res, _ := db.Exec("INSERT INTO comments (user_id, post_id, body, approved) VALUES (?, ?, ?, ?)", userID, p.ID, "C", 1)
		cID, _ := res.LastInsertId()

		authorID, err = repo.GetTargetAuthor(ctx, int(cID), models.TargetComment)
		if err != nil || authorID != userID {
			t.Errorf("GetTargetAuthor(comment) = %d, err = %v; want %d", authorID, err, userID)
		}

		parentID, err = repo.GetParentPostID(ctx, int(cID), models.TargetComment)
		if err != nil || parentID != p.ID {
			t.Errorf("GetParentPostID(comment) = %d, err = %v; want %d", parentID, err, p.ID)
		}

		// Invalid cases
		_, err = repo.GetTargetAuthor(ctx, p.ID, "invalid")
		if err == nil {
			t.Error("GetTargetAuthor(invalid) should return error")
		}
		err = repo.Vote(ctx, userID, p.ID, "invalid", 1)
		if err == nil {
			t.Error("Vote(invalid) should return error")
		}
	})
}
