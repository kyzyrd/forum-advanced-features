package models

import (
	"database/sql"
	"time"
)

//--------------------------------------------------------------------------------------|

type Model interface {
	Table() string
}

//--------------------------------------------------------------------------------------|

type User struct {
	ID           int       `db:"id" json:"id"`
	Username     string    `db:"username" json:"username"`
	Email        string    `db:"email" json:"email"`
	PasswordHash string    `db:"password_hash" json:"-"`
	CreatedAt    time.Time `db:"created_at" json:"created_at"`
	Role         string    `db:"role" json:"role"`
}

func (User) Table() string { return "users" }

//--------------------------------------------------------------------------------------|

type Post struct {
	ID         int           `db:"id" json:"id"`
	UserID     int           `db:"user_id" json:"user_id"`
	Username   string        `db:"username" json:"username"`
	Title      string        `db:"title" json:"title"`
	Body       string        `db:"body" json:"body"`
	CreatedAt  time.Time     `db:"created_at" json:"created_at"`
	Likes      int           `db:"likes" json:"likes"`
	Dislikes   int           `db:"dislikes" json:"dislikes"`
	UserLike   sql.NullInt64 `db:"user_like" json:"user_like"`
	Categories []Category    `json:"categories"`
}

func (Post) Table() string { return "posts" }

//--------------------------------------------------------------------------------------|

type Comment struct {
	ID        int           `db:"id" json:"id"`
	PostID    int           `db:"post_id" json:"post_id"`
	UserID    int           `db:"user_id" json:"user_id"`
	Username  string        `db:"username" json:"username"`
	ParentID  sql.NullInt64 `db:"parent_id" json:"parent_id,omitempty"`
	Body      string        `db:"body" json:"body"`
	CreatedAt time.Time     `db:"created_at" json:"created_at"`
	Likes     int           `db:"likes" json:"likes"`
	Dislikes  int           `db:"dislikes" json:"dislikes"`
	UserLike  sql.NullInt64 `db:"user_like" json:"user_like"`
	Depth     int           `json:"depth"`
	MaxDepth  int           `json:"max_depth"`
	Children  []Comment     `json:"children"`
}

func (Comment) Table() string { return "comments" }

//--------------------------------------------------------------------------------------|

type Category struct {
	ID   int    `db:"id" json:"id"`
	Name string `db:"name" json:"name"`
}

func (Category) Table() string { return "categories" }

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
