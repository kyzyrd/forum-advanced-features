package middleware

import (
	"context"
	"forum/internal/models"
	"testing"
)

//--------------------------------------------------------------------------------------|

type mockUserLoader struct{}

//--------------------------------------------------------------------------------------|

func (m *mockUserLoader) GetByID(ctx context.Context, id int) (*models.User, error) {
	if id == 1 {
		return &models.User{ID: 1, Role: models.RoleAdmin}, nil
	}
	return nil, nil
}

//--------------------------------------------------------------------------------------|

func TestGetIdentity(t *testing.T) {
	t.Run("Identity present in context", func(t *testing.T) {
		expected := &models.UserIdentity{ID: 1, Role: models.RoleAdmin}
		ctx := context.WithValue(context.Background(), models.UserKey, expected)

		got := models.GetIdentity(ctx)
		if got.ID != expected.ID || got.Role != expected.Role {
			t.Errorf("GetIdentity() = %v, want %v", got, expected)
		}
	})

	t.Run("Identity missing from context", func(t *testing.T) {
		got := models.GetIdentity(context.Background())
		if got.ID != 0 || got.Role != models.RoleUser {
			t.Errorf("GetIdentity() = %v, want ID 0, Role user", got)
		}
	})
}
