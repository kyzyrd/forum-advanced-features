package models

import "time"

//--------------------------------------------------------------------------------------|

// User represents a user in the system.
type User struct {
	ID           int    `db:"id" json:"id"`
	Email        string `db:"email" json:"email"`
	Username     string `db:"username" json:"username"`
	PasswordHash string `db:"password_hash" json:"-"`
}

//--------------------------------------------------------------------------------------|

// Post represents a forum post.
type Post struct {
	ID        int       `db:"id" json:"id"`
	UserID    int       `db:"user_id" json:"user_id"`
	Title     string    `db:"title" json:"title"`
	Body      string    `db:"body" json:"body"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}

//--------------------------------------------------------------------------------------|

// PostWithDetails extends Post with additional details like username, categories, likes, and dislikes.
type PostWithDetails struct {
	Post
	Username   string     `json:"username"`
	Categories []Category `json:"categories,omitempty"`
	Likes      int        `json:"likes"`
	Dislikes   int        `json:"dislikes"`
}

//--------------------------------------------------------------------------------------|

// PostCategory represents the association between a post and a category.
type PostCategory struct {
	PostID     int `db:"post_id" json:"post_id"`
	CategoryID int `db:"category_id" json:"category_id"`
}

//--------------------------------------------------------------------------------------|

// Category represents a category for posts.
type Category struct {
	ID   int    `db:"id" json:"id"`
	Name string `db:"name" json:"name"`
}

//--------------------------------------------------------------------------------------|

// Comment represents a comment on a post.
type Comment struct {
	ID        int       `db:"id" json:"id"`
	UserID    int       `db:"user_id" json:"user_id"`
	PostID    int       `db:"post_id" json:"post_id"`
	Content   string    `db:"content" json:"content"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}

//--------------------------------------------------------------------------------------|

// CommentWithDetails extends Comment with additional details like username, likes, and dislikes.
type CommentWithDetails struct {
	Comment
	Username string `json:"username"`
	Likes    int    `json:"likes"`
	Dislikes int    `json:"dislikes"`
}

//--------------------------------------------------------------------------------------|

// Like represents a like or dislike on a post or comment.
type Like struct {
	ID         int    `db:"id" json:"id"`
	UserID     int    `db:"user_id" json:"user_id"`
	TargetID   int    `db:"target_id" json:"target_id"`
	TargetType string `db:"target_type" json:"target_type"`
	Value      int    `db:"value" json:"value"`
}

//--------------------------------------------------------------------------------------|

// Session represents a user session.
type Session struct {
	ID        string    `db:"id" json:"id"`
	UserID    int       `db:"user_id" json:"user_id"`
	IPAddress string    `db:"ip_address" json:"ip_address"`
	UserAgent string    `db:"user_agent" json:"user_agent"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	ExpiresAt time.Time `db:"expires_at" json:"expires_at"`
}
