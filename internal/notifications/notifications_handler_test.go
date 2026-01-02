package notifications

import (
	"context"
	"errors"
	"forum/internal/models"
	"forum/internal/testutil"
	"forum/internal/web"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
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
	wrapped := web.NewAppHandler(h.Templates, web.OnlyMethod(http.MethodPost, h.MarkAllAsRead))
	wrapped(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("MarkAllRead status = %v, want %v", w.Code, http.StatusSeeOther)
	}

	t.Run("Method Not Allowed", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/notifications/read-all", nil)
		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(h.Templates, web.OnlyMethod(http.MethodPost, h.MarkAllAsRead))
		wrapped(w, req)
		if w.Code != http.StatusMethodNotAllowed {
			t.Errorf("MarkAllRead GET status = %v, want %v", w.Code, http.StatusMethodNotAllowed)
		}
	})
}

//--------------------------------------------------------------------------------------|

func TestHandler_MarkAsRead(t *testing.T) {
	mockRepo := &MockRepository{
		MarkAsReadFunc: func(ctx context.Context, notificationID, userID int) error {
			return nil
		},
	}

	h := &Handler{
		Repo: mockRepo,
	}

	form := url.Values{}
	form.Add("notification_id", "1")

	req := httptest.NewRequest("POST", "/notifications/1/read", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	ctx := context.WithValue(req.Context(), models.UserKey, &models.UserIdentity{ID: 1, Role: models.RoleUser})
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	wrapped := web.NewAppHandler(h.Templates, web.OnlyMethod(http.MethodPost, h.MarkAsRead))
	wrapped(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("MarkAsRead status = %v, want %v", w.Code, http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

func TestHandler_GetUnreadCount(t *testing.T) {
	mockRepo := &MockRepository{
		GetUnreadCountFunc: func(ctx context.Context, userID int) (int, error) {
			return 5, nil
		},
	}

	h := &Handler{
		Repo: mockRepo,
	}

	req := httptest.NewRequest("GET", "/notifications/count", nil)
	count := h.GetUnreadCount(req, 1)

	if count != 5 {
		t.Errorf("GetUnreadCount() = %d, want 5", count)
	}

	t.Run("Guest User", func(t *testing.T) {
		count := h.GetUnreadCount(req, 0)
		if count != 0 {
			t.Errorf("GetUnreadCount(guest) = %d, want 0", count)
		}
	})

	t.Run("Database Error", func(t *testing.T) {
		mockRepo.GetUnreadCountFunc = func(ctx context.Context, userID int) (int, error) {
			return 0, errors.New("db error")
		}
		count := h.GetUnreadCount(req, 1)
		if count != 0 {
			t.Errorf("GetUnreadCount(error) = %d, want 0", count)
		}
	})
}

//--------------------------------------------------------------------------------------|

func TestHandler_MarkAsRead_Errors(t *testing.T) {
	h := &Handler{Repo: &MockRepository{}}

	t.Run("Invalid ID", func(t *testing.T) {
		form := url.Values{}
		form.Add("notification_id", "abc")
		req := httptest.NewRequest("POST", "/read", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(nil, web.OnlyMethod(http.MethodPost, h.MarkAsRead))
		wrapped(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("MarkAsRead(invalid ID) status = %v, want %v", w.Code, http.StatusBadRequest)
		}
	})

	t.Run("Method Not Allowed", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/read", nil)
		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(nil, web.OnlyMethod(http.MethodPost, h.MarkAsRead))
		wrapped(w, req)
		if w.Code != http.StatusMethodNotAllowed {
			t.Errorf("MarkAsRead GET status = %v, want %v", w.Code, http.StatusMethodNotAllowed)
		}
	})
}
