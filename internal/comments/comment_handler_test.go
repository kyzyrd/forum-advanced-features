package comments

import (
	"context"
	"database/sql"
	"forum/internal/models"
	"forum/internal/posts"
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

type MockCommentsRepo struct {
	CreateCommentFunc func(ctx context.Context, userID, postID int, isPrivileged bool, body string, parentID sql.NullInt64) error
	GetCommentFunc    func(ctx context.Context, id int) (*models.Comment, error)
	DeleteCommentFunc func(ctx context.Context, id int) (int, error)
}

func (m *MockCommentsRepo) CreateComment(ctx context.Context, userID, postID int, isPrivileged bool, body string, parentID sql.NullInt64) error {
	return m.CreateCommentFunc(ctx, userID, postID, isPrivileged, body, parentID)
}

func (m *MockCommentsRepo) GetComment(ctx context.Context, id int) (*models.Comment, error) {
	return m.GetCommentFunc(ctx, id)
}

func (m *MockCommentsRepo) DeleteComment(ctx context.Context, id int) (int, error) {
	return m.DeleteCommentFunc(ctx, id)
}

func (m *MockCommentsRepo) GetPendingComments(ctx context.Context) ([]models.Comment, error) {
	return nil, nil
}

func (m *MockCommentsRepo) ApproveComment(ctx context.Context, commentID int) error { return nil }
func (m *MockCommentsRepo) RejectComment(ctx context.Context, commentID int) error  { return nil }

func (m *MockCommentsRepo) GetPostComments(ctx context.Context, postID, userID int, role string) ([]models.Comment, error) {
	return nil, nil
}

//--------------------------------------------------------------------------------------|

type MockPostsRepo struct {
	posts.Repository
	GetPostFunc func(ctx context.Context, postID, userID int) (*models.Post, error)
}

func (m *MockPostsRepo) GetPost(ctx context.Context, postID, userID int) (*models.Post, error) {
	return m.GetPostFunc(ctx, postID, userID)
}

//--------------------------------------------------------------------------------------|

type MockNotificationsRepo struct {
	CreateNotificationFunc func(ctx context.Context, userID, actorID int, targetType string, targetID int, notificationType string) error
}

func (m *MockNotificationsRepo) CreateNotification(ctx context.Context, userID, actorID int, targetType string, targetID int, notificationType string) error {
	if m.CreateNotificationFunc != nil {
		return m.CreateNotificationFunc(ctx, userID, actorID, targetType, targetID, notificationType)
	}
	return nil
}

func (m *MockNotificationsRepo) GetUserNotifications(ctx context.Context, userID, limit, offset int) ([]models.Notification, error) {
	return nil, nil
}

func (m *MockNotificationsRepo) GetUnreadCount(ctx context.Context, userID int) (int, error) {
	return 0, nil
}

func (m *MockNotificationsRepo) MarkAsRead(ctx context.Context, notificationID, userID int) error {
	return nil
}

func (m *MockNotificationsRepo) MarkAllAsRead(ctx context.Context, userID int) error { return nil }

//--------------------------------------------------------------------------------------|

func TestHandler_Create(t *testing.T) {
	tempDir, ts := testutil.SetupTemplates(t)
	defer os.RemoveAll(tempDir)

	mockRepo := &MockCommentsRepo{
		CreateCommentFunc: func(ctx context.Context, userID, postID int, isPrivileged bool, body string, parentID sql.NullInt64) error {
			return nil
		},
	}
	mockPosts := &MockPostsRepo{
		GetPostFunc: func(ctx context.Context, postID, userID int) (*models.Post, error) {
			return &models.Post{ID: 1, UserID: 1}, nil
		},
	}

	h := &Handler{
		Repo:              mockRepo,
		PostsRepo:         mockPosts,
		NotificationsRepo: &MockNotificationsRepo{},
		Templates:         ts,
	}

	form := url.Values{}
	form.Add("post_id", "1")
	form.Add("body", "Test comment content")

	req := httptest.NewRequest("POST", "/comments", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	wrapped := web.NewAppHandler(ts, h.Create)
	wrapped(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("Create status = %v, want %v", w.Code, http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

func TestHandler_Delete(t *testing.T) {
	tempDir, ts := testutil.SetupTemplates(t)
	defer os.RemoveAll(tempDir)

	mockRepo := &MockCommentsRepo{
		GetCommentFunc: func(ctx context.Context, id int) (*models.Comment, error) {
			return &models.Comment{ID: 1, UserID: 1}, nil
		},
		DeleteCommentFunc: func(ctx context.Context, id int) (int, error) {
			return 1, nil
		},
	}

	h := &Handler{
		Repo:      mockRepo,
		Templates: ts,
	}

	form := url.Values{}
	form.Add("comment_id", "1")

	req := httptest.NewRequest("POST", "/comments/delete", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	// Inject identity into context
	ctx := context.WithValue(req.Context(), models.UserKey, &models.UserIdentity{
		ID:   1,
		Role: models.RoleUser,
	})
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()

	wrapped := web.NewAppHandler(ts, h.Delete)
	wrapped(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("Delete status = %v, want %v", w.Code, http.StatusSeeOther)
	}
}
