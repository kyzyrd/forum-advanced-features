package models

import "time"

//--------------------------------------------------------------------------------------|
// Base interface for all models
//--------------------------------------------------------------------------------------|

type Model interface {
	Table() string
}

//--------------------------------------------------------------------------------------|
// User — represents a registered user.
//--------------------------------------------------------------------------------------|

type User struct {
	ID           int       `db:"id" json:"id"`                 // Primary key
	Username     string    `db:"username" json:"username"`     // Unique username
	Email        string    `db:"email" json:"email"`           // Unique email
	PasswordHash string    `db:"password_hash" json:"-"`       // Hashed password
	CreatedAt    time.Time `db:"created_at" json:"created_at"` // Account creation time
}

func (User) Table() string { return "users" }

//--------------------------------------------------------------------------------------|
// Post — represents a post created by a user.
//--------------------------------------------------------------------------------------|

type Post struct {
	ID        int       `db:"id" json:"id"`                 // Primary key
	UserID    int       `db:"user_id" json:"user_id"`       // Foreign key to User
	Title     string    `db:"title" json:"title"`           // Post title
	Body      string    `db:"body" json:"body"`             // Post content
	CreatedAt time.Time `db:"created_at" json:"created_at"` // Creation timestamp
}

func (Post) Table() string { return "posts" }

//--------------------------------------------------------------------------------------|
// Comment — represents a comment under a post.
//--------------------------------------------------------------------------------------|

type Comment struct {
	ID        int       `db:"id" json:"id"`                 // Primary key
	PostID    int       `db:"post_id" json:"post_id"`       // Foreign key to Post
	UserID    int       `db:"user_id" json:"user_id"`       // Foreign key to User
	Content   string    `db:"content" json:"content"`       // Comment text
	CreatedAt time.Time `db:"created_at" json:"created_at"` // Creation timestamp
}

func (Comment) Table() string { return "comments" }

//--------------------------------------------------------------------------------------|
// Like — represents a like or dislike on a post or comment.
//--------------------------------------------------------------------------------------|

type Like struct {
	ID         int    `db:"id" json:"id"`                   // Primary key
	UserID     int    `db:"user_id" json:"user_id"`         // Foreign key to User
	TargetID   int    `db:"target_id" json:"target_id"`     // ID of post or comment
	TargetType string `db:"target_type" json:"target_type"` // "post" or "comment"
	Value      int    `db:"value" json:"value"`             // 1 for like, -1 for dislike
}

func (Like) Table() string { return "likes" }

//--------------------------------------------------------------------------------------|
// Tag — represents a tag assigned to posts (many-to-many).
//--------------------------------------------------------------------------------------|

type Tag struct {
	ID   int    `db:"id" json:"id"`     // Primary key
	Name string `db:"name" json:"name"` // Unique tag name
}

func (Tag) Table() string { return "tags" }

//--------------------------------------------------------------------------------------|
// PostTag — represents a link between a Post and a Tag.
//--------------------------------------------------------------------------------------|

type PostTag struct {
	PostID int `db:"post_id" json:"post_id"` // Foreign key to Post
	TagID  int `db:"tag_id" json:"tag_id"`   // Foreign key to Tag
}

func (PostTag) Table() string { return "post_tags" }

//--------------------------------------------------------------------------------------|
// Session — represents a user session (authentication).
//--------------------------------------------------------------------------------------|

type Session struct {
	ID        string    `db:"id" json:"id"`                 // Primary key (UUID or token)
	UserID    int       `db:"user_id" json:"user_id"`       // Foreign key to User
	IPAddress string    `db:"ip_address" json:"ip_address"` // IP address
	UserAgent string    `db:"user_agent" json:"user_agent"` // User agent string
	CreatedAt time.Time `db:"created_at" json:"created_at"` // Session creation
	ExpiresAt time.Time `db:"expires_at" json:"expires_at"` // Session expiration
}

func (Session) Table() string { return "sessions" }
