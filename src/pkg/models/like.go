package models

type Like struct {
	ID         int    `db:"id" json:"id"`
	UserID     int    `db:"user_id" json:"user_id"`
	TargetID   int    `db:"target_id" json:"target_id"`
	TargetType string `db:"target_type" json:"target_type"` // "post" | "comment"
	Value      int    `db:"value" json:"value"`             // 1 = like, -1 = dislike
}
