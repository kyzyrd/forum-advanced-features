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

//--------------------------------------------------------------------------------------|

func GetIdentity(ctx interface{ Value(any) any }) *UserIdentity {
	if ctx == nil {
		return &UserIdentity{ID: 0, Role: "user"}
	}
	if identity, ok := ctx.Value(UserKey).(*UserIdentity); ok {
		return identity
	}
	return &UserIdentity{ID: 0, Role: "user"}
}
