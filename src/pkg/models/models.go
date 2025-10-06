package models

import "time"

//--------------------------------------------------------------------------------------|

// User represents a user in the system.
type User struct {
	ID           int    `db:"id" json:"id"`             // Primary key
	Email        string `db:"email" json:"email"`       // Unique
	Username     string `db:"username" json:"username"` // Unique
	PasswordHash string `db:"password_hash" json:"-"`   // Unique
}

//--------------------------------------------------------------------------------------|

// Post represents a forum post.
type Post struct {
	ID        int       `db:"id" json:"id"`                 // Primary key
	UserID    int       `db:"user_id" json:"user_id"`       // Foreign key to User
	Title     string    `db:"title" json:"title"`           // Indexed
	Body      string    `db:"body" json:"body"`             // Full-text search
	CreatedAt time.Time `db:"created_at" json:"created_at"` // Indexed
}

//--------------------------------------------------------------------------------------|

// PostWithDetails extends Post with additional details like username, categories, likes, and dislikes.
type PostWithDetails struct {
	Post                  // Embedding Post struct
	Username   string     `json:"username"`             // Author's username
	Categories []Category `json:"categories,omitempty"` // Associated categories
	Likes      int        `json:"likes"`                // Count of likes
	Dislikes   int        `json:"dislikes"`             // Count of dislikes
}

//--------------------------------------------------------------------------------------|

// PostCategory represents the association between a post and a category.
type PostCategory struct {
	PostID     int `db:"post_id" json:"post_id"`         // Foreign key to Post
	CategoryID int `db:"category_id" json:"category_id"` // Foreign key to Category
}

//--------------------------------------------------------------------------------------|

// Category represents a category for posts.
type Category struct {
	ID   int    `db:"id" json:"id"`     // Primary key
	Name string `db:"name" json:"name"` // Unique
}

//--------------------------------------------------------------------------------------|

// Comment represents a comment on a post.
type Comment struct {
	ID        int       `db:"id" json:"id"`                 // Primary key
	UserID    int       `db:"user_id" json:"user_id"`       // Foreign key to User
	PostID    int       `db:"post_id" json:"post_id"`       // Foreign key to Post
	Content   string    `db:"content" json:"content"`       // Comment text
	CreatedAt time.Time `db:"created_at" json:"created_at"` // Indexed
}

//--------------------------------------------------------------------------------------|

// CommentWithDetails extends Comment with additional details like username, likes, and dislikes.
type CommentWithDetails struct {
	Comment         // Embedding Comment struct
	Username string `json:"username"` // Commenter's username
	Likes    int    `json:"likes"`    // Count of likes
	Dislikes int    `json:"dislikes"` // Count of dislikes
}

//--------------------------------------------------------------------------------------|

// Like represents a like or dislike on a post or comment.
type Like struct {
	ID         int    `db:"id" json:"id"`                   // Primary key
	UserID     int    `db:"user_id" json:"user_id"`         // Foreign key to User
	TargetID   int    `db:"target_id" json:"target_id"`     // ID of the post or comment
	TargetType string `db:"target_type" json:"target_type"` // "post" or "comment"
	Value      int    `db:"value" json:"value"`             // 1 for like, -1 for dislike
}

//--------------------------------------------------------------------------------------|

// Session represents a user session.
type Session struct {
	ID        string    `db:"id" json:"id"`                 // Primary key
	UserID    int       `db:"user_id" json:"user_id"`       // Foreign key to User
	IPAddress string    `db:"ip_address" json:"ip_address"` // IP address of the user
	UserAgent string    `db:"user_agent" json:"user_agent"` // User agent string
	CreatedAt time.Time `db:"created_at" json:"created_at"` // Indexed
	ExpiresAt time.Time `db:"expires_at" json:"expires_at"` // Indexed
}
