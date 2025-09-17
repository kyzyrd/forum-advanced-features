package models

import "time"

//--------------------------------------------------------------------------------------|

type Post struct {
	ID        int       `db:"id" json:"id"`
	UserID    int       `db:"user_id" json:"user_id"`
	Title     string    `db:"title" json:"title"`
	Body      string    `db:"body" json:"body"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}

//--------------------------------------------------------------------------------------|

type PostWithUser struct {
	Post
	Username string `json:"username"`
}
