package models

//--------------------------------------------------------------------------------------|

type PostCategory struct {
	PostID     int `db:"post_id" json:"post_id"`
	CategoryID int `db:"category_id" json:"category_id"`
}
