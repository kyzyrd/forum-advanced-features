package models

//--------------------------------------------------------------------------------------|

type Like struct {
	ID         int    `db:"id" json:"id"`
	UserID     int    `db:"user_id" json:"user_id"`
	TargetID   int    `db:"target_id" json:"target_id"`
	TargetType string `db:"target_type" json:"target_type"`
	Value      int    `db:"value" json:"value"`
}
