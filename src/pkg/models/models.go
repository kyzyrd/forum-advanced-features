package models

import "time"

//--------------------------------------------------------------------------------------|

type User struct {
	ID           int    `db:"id" json:"id"`
	Email        string `db:"email" json:"email"`
	Username     string `db:"username" json:"username"`
	PasswordHash string `db:"password_hash" json:"-"`
}

//--------------------------------------------------------------------------------------|

type Post struct {
	ID        int       `db:"id" json:"id"`
	UserID    int       `db:"user_id" json:"user_id"`
	Title     string    `db:"title" json:"title"`
	Body      string    `db:"body" json:"body"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}

//--------------------------------------------------------------------------------------|

type PostWithDetails struct {
	Post
	Username   string     `json:"username"`
	Categories []Category `json:"categories,omitempty"`
	Likes      int        `json:"likes"`
	Dislikes   int        `json:"dislikes"`
}

//--------------------------------------------------------------------------------------|

type PostCategory struct {
	PostID     int `db:"post_id" json:"post_id"`
	CategoryID int `db:"category_id" json:"category_id"`
}

//--------------------------------------------------------------------------------------|

type Category struct {
	ID   int    `db:"id" json:"id"`
	Name string `db:"name" json:"name"`
}

//--------------------------------------------------------------------------------------|

type Comment struct {
	ID        int       `db:"id" json:"id"`
	UserID    int       `db:"user_id" json:"user_id"`
	PostID    int       `db:"post_id" json:"post_id"`
	Content   string    `db:"content" json:"content"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}

//--------------------------------------------------------------------------------------|

type CommentWithDetails struct {
	Comment
	Username string `json:"username"`
	Likes    int    `json:"likes"`
	Dislikes int    `json:"dislikes"`
}

//--------------------------------------------------------------------------------------|

type Like struct {
	ID         int    `db:"id" json:"id"`
	UserID     int    `db:"user_id" json:"user_id"`
	TargetID   int    `db:"target_id" json:"target_id"`
	TargetType string `db:"target_type" json:"target_type"`
	Value      int    `db:"value" json:"value"`
}

//--------------------------------------------------------------------------------------|

type Session struct {
	ID        string    `db:"id" json:"id"`
	UserID    int       `db:"user_id" json:"user_id"`
	IPAddress string    `db:"ip_address" json:"ip_address"`
	UserAgent string    `db:"user_agent" json:"user_agent"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	ExpiresAt time.Time `db:"expires_at" json:"expires_at"`
}
