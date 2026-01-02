package models

import (
	"context"
	"testing"
)

//--------------------------------------------------------------------------------------|

func TestGetIdentity(t *testing.T) {
	t.Run("Identity present in context", func(t *testing.T) {
		identity := &UserIdentity{ID: 1, Role: RoleUser}
		ctx := context.WithValue(context.Background(), UserKey, identity)

		got := GetIdentity(ctx)

		if got.ID != identity.ID {
			t.Errorf("GetIdentity() ID = %d, want %d", got.ID, identity.ID)
		}
		if got.Role != identity.Role {
			t.Errorf("GetIdentity() Role = %s, want %s", got.Role, identity.Role)
		}
	})

	t.Run("Identity missing from context", func(t *testing.T) {
		ctx := context.Background()

		got := GetIdentity(ctx)

		if got.ID != 0 {
			t.Errorf("GetIdentity() ID = %d, want 0", got.ID)
		}
		if got.Role != "user" {
			t.Errorf("GetIdentity() Role = %s, want 'user'", got.Role)
		}
	})

	t.Run("Incorrect type in context", func(t *testing.T) {
		ctx := context.WithValue(context.Background(), UserKey, "not an identity")

		got := GetIdentity(ctx)

		if got.ID != 0 {
			t.Errorf("GetIdentity() ID = %d, want 0", got.ID)
		}
	})
}
