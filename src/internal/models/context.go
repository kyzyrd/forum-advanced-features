package models

//--------------------------------------------------------------------------------------|

type contextKey string

const (
	UserKey contextKey = "user"
)

//--------------------------------------------------------------------------------------|

type UserIdentity struct {
	ID   int
	Role string
}
