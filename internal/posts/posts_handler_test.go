package posts

import (
	"bytes"
	"context"
	"forum/internal/models"
	"forum/internal/testutil"
	"forum/internal/web"
	"mime/multipart"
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
	GetPostsFunc func(ctx context.Context, userID int, role string, categoryIDs []int, filter string, limit, offset int) ([]models.Post, error)
	GetPostFunc  func(ctx context.Context, postID, userID int) (*models.Post, error)
	VoteFunc     func(ctx context.Context, userID, targetID int, targetType string, value int) error
}

func (m *MockPostsRepo) GetPosts(ctx context.Context, userID int, role string, categoryIDs []int, filter string, limit, offset int) ([]models.Post, error) {
	return m.GetPostsFunc(ctx, userID, role, categoryIDs, filter, limit, offset)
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
		GetPostsFunc: func(ctx context.Context, userID int, role string, categoryIDs []int, filter string, limit, offset int) ([]models.Post, error) {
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

//--------------------------------------------------------------------------------------|

func TestHandler_CreatePost(t *testing.T) {
	tempDir, ts := testutil.SetupTemplates(t)
	defer os.RemoveAll(tempDir)

	mockCats := &MockCategoriesRepo{
		GetCategoriesFunc: func(ctx context.Context) ([]models.Category, error) {
			return []models.Category{{ID: 1, Name: "General"}}, nil
		},
	}

	h := &Handler{
		Repo:           &MockPostsRepo{},
		CategoriesRepo: mockCats,
		Templates:      ts,
	}

	t.Run("GET Form", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/posts/create", nil)
		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(ts, h.CreatePost)
		wrapped(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("CreatePost(GET) status = %v, want %v", w.Code, http.StatusOK)
		}
	})

	t.Run("POST Success", func(t *testing.T) {
		form := url.Values{}
		form.Add("title", "A Very Valid Title")
		form.Add("body", "This is a very valid body content that should definitely pass validation.")
		form.Add("category_ids", "1")

		req := httptest.NewRequest("POST", "/posts/create", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		ctx := context.WithValue(req.Context(), models.UserKey, &models.UserIdentity{ID: 1, Role: models.RoleUser})
		req = req.WithContext(ctx)

		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(ts, h.CreatePost)
		wrapped(w, req)

		if w.Code != http.StatusSeeOther {
			t.Errorf("CreatePost(POST) status = %v, want %v. Body: %s", w.Code, http.StatusSeeOther, w.Body.String())
		}
	})

	t.Run("POST Validation Error", func(t *testing.T) {
		var b bytes.Buffer
		writer := multipart.NewWriter(&b)
		_ = writer.WriteField("title", "")
		_ = writer.WriteField("body", "Too short")
		writer.Close()

		req := httptest.NewRequest("POST", "/posts/create", &b)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		ctx := context.WithValue(req.Context(), models.UserKey, &models.UserIdentity{ID: 1, Role: models.RoleUser})
		req = req.WithContext(ctx)

		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(ts, h.CreatePost)
		wrapped(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("CreatePost(POST) validation error status = %v, want %v", w.Code, http.StatusOK)
		}
	})
}

//--------------------------------------------------------------------------------------|

func TestHandler_EditPost(t *testing.T) {
	tempDir, ts := testutil.SetupTemplates(t)
	defer os.RemoveAll(tempDir)

	mockPosts := &MockPostsRepo{
		GetPostFunc: func(ctx context.Context, postID, userID int) (*models.Post, error) {
			return &models.Post{ID: 1, UserID: 1, Title: "Original Title", Body: "Original Body content that is long enough."}, nil
		},
	}
	mockCats := &MockCategoriesRepo{
		GetCategoriesFunc: func(ctx context.Context) ([]models.Category, error) {
			return []models.Category{{ID: 1, Name: "General"}}, nil
		},
	}

	h := &Handler{
		Repo:           mockPosts,
		CategoriesRepo: mockCats,
		Templates:      ts,
	}

	t.Run("GET Edit Form", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/posts/edit/1", nil)
		ctx := context.WithValue(req.Context(), models.UserKey, &models.UserIdentity{ID: 1, Role: models.RoleUser})
		req = req.WithContext(ctx)

		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(ts, h.EditPost)
		wrapped(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("EditPost(GET) status = %v, want %v", w.Code, http.StatusOK)
		}
	})

	t.Run("POST Edit Success", func(t *testing.T) {
		form := url.Values{}
		form.Add("title", "Updated Title")
		form.Add("body", "Updated body content that is also long enough.")

		req := httptest.NewRequest("POST", "/posts/edit/1", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		ctx := context.WithValue(req.Context(), models.UserKey, &models.UserIdentity{ID: 1, Role: models.RoleUser})
		req = req.WithContext(ctx)

		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(ts, h.EditPost)
		wrapped(w, req)

		if w.Code != http.StatusSeeOther {
			t.Errorf("EditPost(POST) status = %v, want %v", w.Code, http.StatusSeeOther)
		}
	})

	t.Run("Forbidden Edit", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/posts/edit/1", nil)
		// User 2 trying to edit User 1's post
		ctx := context.WithValue(req.Context(), models.UserKey, &models.UserIdentity{ID: 2, Role: models.RoleUser})
		req = req.WithContext(ctx)

		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(ts, h.EditPost)
		wrapped(w, req)

		if w.Code != http.StatusForbidden {
			t.Errorf("EditPost(GET) forbidden status = %v, want %v", w.Code, http.StatusForbidden)
		}
	})

	t.Run("POST Edit Validation Error", func(t *testing.T) {
		form := url.Values{}
		form.Add("title", "") // Invalid title
		form.Add("body", "Short body")

		req := httptest.NewRequest("POST", "/posts/edit/1", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		ctx := context.WithValue(req.Context(), models.UserKey, &models.UserIdentity{ID: 1, Role: models.RoleUser})
		req = req.WithContext(ctx)

		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(ts, h.EditPost)
		wrapped(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("EditPost(POST) validation error status = %v, want %v", w.Code, http.StatusOK)
		}
	})
}

//--------------------------------------------------------------------------------------|

func TestHandler_DeletePost(t *testing.T) {
	tempDir, ts := testutil.SetupTemplates(t)
	defer os.RemoveAll(tempDir)

	mockPosts := &MockPostsRepo{
		GetPostFunc: func(ctx context.Context, postID, userID int) (*models.Post, error) {
			return &models.Post{ID: 1, UserID: 1}, nil
		},
	}

	h := &Handler{
		Repo:      mockPosts,
		Templates: ts,
	}

	t.Run("Delete Success", func(t *testing.T) {
		form := url.Values{}
		form.Add("post_id", "1")

		req := httptest.NewRequest("POST", "/posts/delete", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		ctx := context.WithValue(req.Context(), models.UserKey, &models.UserIdentity{ID: 1, Role: models.RoleUser})
		req = req.WithContext(ctx)

		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(ts, h.DeletePost)
		wrapped(w, req)

		if w.Code != http.StatusSeeOther {
			t.Errorf("DeletePost status = %v, want %v", w.Code, http.StatusSeeOther)
		}
	})

	t.Run("Delete Forbidden", func(t *testing.T) {
		form := url.Values{}
		form.Add("post_id", "1")

		req := httptest.NewRequest("POST", "/posts/delete", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		// User 2 trying to delete User 1's post
		ctx := context.WithValue(req.Context(), models.UserKey, &models.UserIdentity{ID: 2, Role: models.RoleUser})
		req = req.WithContext(ctx)

		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(ts, h.DeletePost)
		wrapped(w, req)

		if w.Code != http.StatusForbidden {
			t.Errorf("DeletePost forbidden status = %v, want %v", w.Code, http.StatusForbidden)
		}
	})
}
