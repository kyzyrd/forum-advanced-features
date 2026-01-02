package notifications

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
		username TEXT UNIQUE,
		email TEXT UNIQUE,
		password_hash TEXT,
		role TEXT DEFAULT 'user',
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE posts (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER,
		title TEXT,
		body TEXT,
		FOREIGN KEY(user_id) REFERENCES users(id)
	);

	CREATE TABLE comments (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER,
		post_id INTEGER,
		body TEXT,
		FOREIGN KEY(user_id) REFERENCES users(id),
		FOREIGN KEY(post_id) REFERENCES posts(id)
	);

	CREATE TABLE notifications (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL,
		actor_id INTEGER NOT NULL,
		target_type TEXT NOT NULL,
		target_id INTEGER NOT NULL,
		notification_type TEXT NOT NULL,
		is_read BOOLEAN DEFAULT 0,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY(user_id) REFERENCES users(id),
		FOREIGN KEY(actor_id) REFERENCES users(id)
	);`

	if _, err := db.Exec(schema); err != nil {
		t.Fatalf("Failed to create schema: %v", err)
	}

	return db
}

//--------------------------------------------------------------------------------------|

func TestNotificationsRepository(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	repo := NewRepository(db)
	ctx := context.Background()

	db.Exec(`INSERT INTO users (id, username) VALUES (1, 'owner'), (2, 'actor')`)
	db.Exec(`INSERT INTO posts (id, user_id, title) VALUES (10, 1, 'Owner Post')`)

	t.Run("Create and Get Notifications", func(t *testing.T) {
		err := repo.CreateNotification(ctx, 1, 2, models.TargetPost, 10, models.NotificationTypeComment)
		if err != nil {
			t.Fatalf("Failed to create notification: %v", err)
		}

		err = repo.CreateNotification(ctx, 2, 2, models.TargetPost, 11, models.NotificationTypeComment)
		if err != nil {
			t.Fatalf("CreateNotification error: %v", err)
		}

		notes, err := repo.GetUserNotifications(ctx, 1, 10, 0)
		if err != nil {
			t.Fatalf("Failed to get notifications: %v", err)
		}

		if len(notes) != 1 {
			t.Errorf("Expected 1 notification, got %v", len(notes))
		}

		if notes[0].ActorUsername != "actor" {
			t.Errorf("Expected actor_username 'actor', got %v", notes[0].ActorUsername)
		}

		count, _ := repo.GetUnreadCount(ctx, 1)
		if count != 1 {
			t.Errorf("Expected unread count 1, got %v", count)
		}
	})

	t.Run("Mark as Read", func(t *testing.T) {
		notes, _ := repo.GetUserNotifications(ctx, 1, 1, 0)
		noteID := notes[0].ID

		err := repo.MarkAsRead(ctx, noteID, 1)
		if err != nil {
			t.Fatalf("Failed to mark as read: %v", err)
		}

		count, _ := repo.GetUnreadCount(ctx, 1)
		if count != 0 {
			t.Errorf("Expected unread count 0, got %v", count)
		}
	})

	t.Run("Mark All as Read", func(t *testing.T) {
		repo.CreateNotification(ctx, 1, 2, models.TargetPost, 10, models.NotificationTypeLike)
		repo.CreateNotification(ctx, 1, 2, models.TargetPost, 10, models.NotificationTypeLike)

		count, _ := repo.GetUnreadCount(ctx, 1)
		if count != 2 {
			t.Errorf("Expected 2 unread notifications, got %v", count)
		}

		err := repo.MarkAllAsRead(ctx, 1)
		if err != nil {
			t.Fatalf("Failed to mark all as read: %v", err)
		}

		count, _ = repo.GetUnreadCount(ctx, 1)
		if count != 0 {
			t.Errorf("Expected 0 unread after mark all, got %v", count)
		}
	})
}
