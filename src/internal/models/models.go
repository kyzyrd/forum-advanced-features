package models

import (
	"database/sql"
	"time"
)

//--------------------------------------------------------------------------------------|
// Model interface for all models
//--------------------------------------------------------------------------------------|

type Model interface {
	Table() string
}

//--------------------------------------------------------------------------------------|
// User represents a registered user.
//--------------------------------------------------------------------------------------|

type User struct {
	ID           int       `db:"id" json:"id"`
	Username     string    `db:"username" json:"username"`
	Email        string    `db:"email" json:"email"`
	PasswordHash string    `db:"password_hash" json:"-"`
	CreatedAt    time.Time `db:"created_at" json:"created_at"`
	Role         string    `db:"role" json:"role"`
	Blocked      bool      `db:"blocked" json:"blocked"`
}

func (User) Table() string { return "users" }

//--------------------------------------------------------------------------------------|
// Post represents a post created by a user.
//--------------------------------------------------------------------------------------|

type Post struct {
	ID         int        `db:"id" json:"id"`
	UserID     int        `db:"user_id" json:"user_id"`
	Username   string     `db:"username" json:"username"`
	Title      string     `db:"title" json:"title"`
	Body       string     `db:"body" json:"body"`
	CreatedAt  time.Time  `db:"created_at" json:"created_at"`
	Likes      int        `db:"likes" json:"likes"`
	Dislikes   int        `db:"dislikes" json:"dislikes"`
	UserLike   int        `db:"user_like" json:"user_like"`
	Categories []Category `json:"categories"`
}

func (Post) Table() string { return "posts" }

//--------------------------------------------------------------------------------------|
// PostWithDetails represents a post with additional details.
//--------------------------------------------------------------------------------------|

type PostWithDetails struct {
	ID         int        `db:"id" json:"id"`
	UserID     int        `db:"user_id" json:"user_id"`
	Title      string     `db:"title" json:"title"`
	Body       string     `db:"body" json:"body"`
	CreatedAt  time.Time  `db:"created_at" json:"created_at"`
	Username   string     `db:"username" json:"username"`
	Likes      int        `db:"likes" json:"likes"`
	Dislikes   int        `db:"dislikes" json:"dislikes"`
	Categories []Category `json:"categories"`
}

func (PostWithDetails) Table() string { return "posts" }

//--------------------------------------------------------------------------------------|
// Comment represents a comment under a post.
//--------------------------------------------------------------------------------------|

type Comment struct {
	ID        int           `db:"id" json:"id"`
	PostID    int           `db:"post_id" json:"post_id"`
	UserID    int           `db:"user_id" json:"user_id"`
	Username  string        `db:"username" json:"username"`
	ParentID  sql.NullInt64 `db:"parent_id" json:"parent_id,omitempty"`
	Children  []Comment     `json:"children"`
	Content   string        `db:"content" json:"content"`
	CreatedAt time.Time     `db:"created_at" json:"created_at"`
	Likes     int           `db:"likes" json:"likes"`
	Dislikes  int           `db:"dislikes" json:"dislikes"`
	UserLike  int           `db:"user_like" json:"user_like"`
	Depth     int           `json:"depth"`
	MaxDepth  int           `json:"max_depth"`
}

func (Comment) Table() string { return "comments" }

//--------------------------------------------------------------------------------------|
// CommentWithDetails represents a comment with additional details.
//--------------------------------------------------------------------------------------|

type CommentWithDetails struct {
	ID        int                  `db:"id" json:"id"`
	PostID    int                  `db:"post_id" json:"post_id"`
	UserID    int                  `db:"user_id" json:"user_id"`
	ParentID  *int                 `db:"parent_id" json:"parent_id,omitempty"`
	Children  []CommentWithDetails `json:"children"`
	Content   string               `db:"content" json:"content"`
	CreatedAt time.Time            `db:"created_at" json:"created_at"`
	Username  string               `db:"username" json:"username"`
	Likes     int                  `db:"likes" json:"likes"`
	Dislikes  int                  `db:"dislikes" json:"dislikes"`
}

func (CommentWithDetails) Table() string { return "comments" }

//--------------------------------------------------------------------------------------|
// Like represents a like or dislike on a post or comment.
//--------------------------------------------------------------------------------------|

type Like struct {
	ID         int    `db:"id" json:"id"`
	UserID     int    `db:"user_id" json:"user_id"`
	TargetID   int    `db:"target_id" json:"target_id"`
	TargetType string `db:"target_type" json:"target_type"`
	Value      int    `db:"value" json:"value"`
}

func (Like) Table() string { return "likes" }

//--------------------------------------------------------------------------------------|
// Category represents a category assigned to posts.
//--------------------------------------------------------------------------------------|

type Category struct {
	ID   int    `db:"id" json:"id"`
	Name string `db:"name" json:"name"`
}

func (Category) Table() string { return "categories" }

//--------------------------------------------------------------------------------------|
// PostCategory represents a link between a Post and a Category.
//--------------------------------------------------------------------------------------|

type PostCategory struct {
	PostID     int `db:"post_id" json:"post_id"`
	CategoryID int `db:"category_id" json:"category_id"`
}

func (PostCategory) Table() string { return "post_categories" }

//--------------------------------------------------------------------------------------|
// Session represents a user session (authentication).
//--------------------------------------------------------------------------------------|

type Session struct {
	ID        string    `db:"id" json:"id"`
	UserID    int       `db:"user_id" json:"user_id"`
	IPAddress string    `db:"ip_address" json:"ip_address"`
	UserAgent string    `db:"user_agent" json:"user_agent"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	ExpiresAt time.Time `db:"expires_at" json:"expires_at"`
}

func (Session) Table() string { return "sessions" }
