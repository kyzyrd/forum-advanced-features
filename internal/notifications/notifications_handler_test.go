package notifications

import (
	"context"
	"forum/internal/models"
	"forum/internal/testutil"
	"forum/internal/web"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

//--------------------------------------------------------------------------------------|

type MockRepository struct {
	CreateNotificationFunc   func(ctx context.Context, userID, actorID int, targetType string, targetID int, notificationType string) error
	GetUserNotificationsFunc func(ctx context.Context, userID, limit, offset int) ([]models.Notification, error)
	GetUnreadCountFunc       func(ctx context.Context, userID int) (int, error)
	MarkAsReadFunc           func(ctx context.Context, notificationID, userID int) error
	MarkAllAsReadFunc        func(ctx context.Context, userID int) error
}

func (m *MockRepository) CreateNotification(ctx context.Context, userID, actorID int, targetType string, targetID int, notificationType string) error {
	return m.CreateNotificationFunc(ctx, userID, actorID, targetType, targetID, notificationType)
}
func (m *MockRepository) GetUserNotifications(ctx context.Context, userID, limit, offset int) ([]models.Notification, error) {
	return m.GetUserNotificationsFunc(ctx, userID, limit, offset)
}
func (m *MockRepository) GetUnreadCount(ctx context.Context, userID int) (int, error) {
	return m.GetUnreadCountFunc(ctx, userID)
}
func (m *MockRepository) MarkAsRead(ctx context.Context, notificationID, userID int) error {
	return m.MarkAsReadFunc(ctx, notificationID, userID)
}
func (m *MockRepository) MarkAllAsRead(ctx context.Context, userID int) error {
	return m.MarkAllAsReadFunc(ctx, userID)
}

//--------------------------------------------------------------------------------------|

func TestHandler_List(t *testing.T) {
	tempDir, ts := testutil.SetupTemplates(t)
	defer os.RemoveAll(tempDir)

	mockRepo := &MockRepository{
		GetUserNotificationsFunc: func(ctx context.Context, userID, limit, offset int) ([]models.Notification, error) {
			return []models.Notification{{ID: 1, UserID: userID}}, nil
		},
		GetUnreadCountFunc: func(ctx context.Context, userID int) (int, error) {
			return 1, nil
		},
	}

	h := &Handler{
		Repo:      mockRepo,
		Templates: ts,
	}

	req := httptest.NewRequest("GET", "/notifications", nil)
	ctx := context.WithValue(req.Context(), models.UserKey, &models.UserIdentity{ID: 1, Role: models.RoleUser})
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	wrapped := web.NewAppHandler(ts, h.List)
	wrapped(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("List status = %v, want %v", w.Code, http.StatusOK)
	}
}

//--------------------------------------------------------------------------------------|

func TestHandler_MarkAllRead(t *testing.T) {
	mockRepo := &MockRepository{
		MarkAllAsReadFunc: func(ctx context.Context, userID int) error {
			return nil
		},
	}

	h := &Handler{
		Repo: mockRepo,
	}

	req := httptest.NewRequest("POST", "/notifications/read-all", nil)
	ctx := context.WithValue(req.Context(), models.UserKey, &models.UserIdentity{ID: 1, Role: models.RoleUser})
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	wrapped := web.NewAppHandler(h.Templates, h.MarkAllAsRead)
	wrapped(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("MarkAllRead status = %v, want %v", w.Code, http.StatusSeeOther)
	}
}
