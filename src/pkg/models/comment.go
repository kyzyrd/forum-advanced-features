package models

import "time"

//--------------------------------------------------------------------------------------|

type Comment struct {
	ID        int       `db:"id" json:"id"`
	UserID    int       `db:"user_id" json:"user_id"`
	PostID    int       `db:"post_id" json:"post_id"`
	Content   string    `db:"content" json:"content"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}

//--------------------------------------------------------------------------------------|

type CommentWithUser struct {
	Comment
	Username string `json:"username"`
}
