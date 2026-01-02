package posts

import (
	"context"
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

// Mock repositories
type MockPostsRepo struct {
	GetPostsFunc func(ctx context.Context, userID int, role string, categoryID int, filter string, limit, offset int) ([]models.Post, error)
	GetPostFunc  func(ctx context.Context, postID, userID int) (*models.Post, error)
	VoteFunc     func(ctx context.Context, userID, targetID int, targetType string, value int) error
}

func (m *MockPostsRepo) GetPosts(ctx context.Context, userID int, role string, categoryID int, filter string, limit, offset int) ([]models.Post, error) {
	return m.GetPostsFunc(ctx, userID, role, categoryID, filter, limit, offset)
}
func (m *MockPostsRepo) GetPost(ctx context.Context, postID, userID int) (*models.Post, error) {
	return m.GetPostFunc(ctx, postID, userID)
}
func (m *MockPostsRepo) Vote(ctx context.Context, userID, targetID int, targetType string, value int) error {
	return m.VoteFunc(ctx, userID, targetID, targetType, value)
}

//--------------------------------------------------------------------------------------|

// Add the rest of Repository interface methods to MockPostsRepo
func (m *MockPostsRepo) GetPostComments(ctx context.Context, postID, userID int, role string) ([]models.Comment, error) {
	return nil, nil
}
func (m *MockPostsRepo) CreatePost(ctx context.Context, userID int, isPrivileged bool, title, body string, categoryIDs []int, imageURL string) (*models.Post, error) {
	return &models.Post{ID: 1, Title: title}, nil
}
func (m *MockPostsRepo) UpdatePost(ctx context.Context, postID int, title, body string, categoryIDs []int) error {
	return nil
}
func (m *MockPostsRepo) DeletePost(ctx context.Context, id int) error { return nil }
func (m *MockPostsRepo) GetParentPostID(ctx context.Context, targetID int, targetType string) (int, error) {
	return 1, nil
}
func (m *MockPostsRepo) GetTargetAuthor(ctx context.Context, targetID int, targetType string) (int, error) {
	return 1, nil
}
func (m *MockPostsRepo) GetPendingPosts(ctx context.Context) ([]models.Post, error) { return nil, nil }
func (m *MockPostsRepo) ApprovePost(ctx context.Context, postID int) error          { return nil }
func (m *MockPostsRepo) RejectPost(ctx context.Context, postID int) error           { return nil }

type MockCategoriesRepo struct {
	GetCategoriesFunc  func(ctx context.Context) ([]models.Category, error)
	CreateCategoryFunc func(ctx context.Context, name string) (*models.Category, error)
}

func (m *MockCategoriesRepo) GetCategories(ctx context.Context) ([]models.Category, error) {
	return m.GetCategoriesFunc(ctx)
}
func (m *MockCategoriesRepo) CreateCategory(ctx context.Context, name string) (*models.Category, error) {
	return m.CreateCategoryFunc(ctx, name)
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

func TestHandler_GetPosts(t *testing.T) {
	tempDir, ts := testutil.SetupTemplates(t)
	defer os.RemoveAll(tempDir)

	mockPosts := &MockPostsRepo{
		GetPostsFunc: func(ctx context.Context, userID int, role string, categoryID int, filter string, limit, offset int) ([]models.Post, error) {
			return []models.Post{{ID: 1, Title: "Test Post"}}, nil
		},
	}
	mockCats := &MockCategoriesRepo{
		GetCategoriesFunc: func(ctx context.Context) ([]models.Category, error) {
			return []models.Category{{ID: 1, Name: "General"}}, nil
		},
	}

	h := &Handler{
		Repo:              mockPosts,
		CategoriesRepo:    mockCats,
		NotificationsRepo: &MockNotificationsRepo{},
		Templates:         ts,
	}

	req := httptest.NewRequest("GET", "/posts", nil)
	w := httptest.NewRecorder()

	wrapped := web.NewAppHandler(ts, h.GetPosts)
	wrapped(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("GetPosts status = %v, want %v", w.Code, http.StatusOK)
	}
}

//--------------------------------------------------------------------------------------|

func TestHandler_GetPost(t *testing.T) {
	tempDir, ts := testutil.SetupTemplates(t)
	defer os.RemoveAll(tempDir)

	mockPosts := &MockPostsRepo{
		GetPostFunc: func(ctx context.Context, postID, userID int) (*models.Post, error) {
			if postID == 1 {
				return &models.Post{ID: 1, Title: "Single Post"}, nil
			}
			return nil, models.ErrPostNotFound
		},
	}

	h := &Handler{
		Repo:      mockPosts,
		Templates: ts,
	}

	t.Run("Existing Post", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/posts/1", nil)
		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(ts, h.GetPost)
		wrapped(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("GetPost status = %v, want %v", w.Code, http.StatusOK)
		}
	})

	t.Run("Non-existent Post", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/posts/999", nil)
		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(ts, h.GetPost)
		wrapped(w, req)

		if w.Code != http.StatusNotFound {
			t.Errorf("GetPost status = %v, want %v", w.Code, http.StatusNotFound)
		}
	})
}

//--------------------------------------------------------------------------------------|

func TestHandler_Like(t *testing.T) {
	tempDir, ts := testutil.SetupTemplates(t)
	defer os.RemoveAll(tempDir)

	mockPosts := &MockPostsRepo{
		VoteFunc: func(ctx context.Context, userID, targetID int, targetType string, value int) error {
			return nil
		},
		GetPostFunc: func(ctx context.Context, postID, userID int) (*models.Post, error) {
			return &models.Post{ID: 1, UserID: 1}, nil
		},
	}

	h := &Handler{
		Repo:              mockPosts,
		NotificationsRepo: &MockNotificationsRepo{},
		Templates:         ts,
	}

	form := url.Values{}
	form.Add("target_id", "1")
	form.Add("target_type", "post")
	form.Add("value", "1")

	req := httptest.NewRequest("POST", "/like", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	wrapped := web.NewAppHandler(ts, h.Like)
	wrapped(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("Like status = %v, want %v", w.Code, http.StatusSeeOther)
	}
}
