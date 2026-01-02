package admin

import (
	"context"
	"forum/internal/comments"
	"forum/internal/models"
	"forum/internal/posts"
	"forum/internal/web"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

//--------------------------------------------------------------------------------------|

type MockRepository struct {
	Repository
	GetPendingModRequestsFunc func(ctx context.Context) ([]models.ModeratorRequest, error)
	GetPendingReportsFunc     func(ctx context.Context) ([]models.Report, error)
	UpdateUserRoleFunc        func(ctx context.Context, userID int, role string) error
	ResolveModRequestFunc     func(ctx context.Context, userID int, status string) error
	ResolveReportFunc         func(ctx context.Context, reportID int, status string) error
}

//--------------------------------------------------------------------------------------|

type MockPostsRepo struct {
	posts.Repository
	GetPendingPostsFunc func(ctx context.Context) ([]models.Post, error)
}

func (m *MockPostsRepo) GetPendingPosts(ctx context.Context) ([]models.Post, error) {
	return m.GetPendingPostsFunc(ctx)
}

func (m *MockPostsRepo) ApprovePost(ctx context.Context, id int) error { return nil }
func (m *MockPostsRepo) RejectPost(ctx context.Context, id int) error  { return nil }

type MockCommentsRepo struct {
	comments.Repository
	GetPendingCommentsFunc func(ctx context.Context) ([]models.Comment, error)
}

func (m *MockCommentsRepo) GetPendingComments(ctx context.Context) ([]models.Comment, error) {
	return m.GetPendingCommentsFunc(ctx)
}

func (m *MockCommentsRepo) ApproveComment(ctx context.Context, id int) error { return nil }
func (m *MockCommentsRepo) RejectComment(ctx context.Context, id int) error  { return nil }

func (m *MockRepository) GetPendingModRequests(ctx context.Context) ([]models.ModeratorRequest, error) {
	return m.GetPendingModRequestsFunc(ctx)
}

func (m *MockRepository) GetPendingReports(ctx context.Context) ([]models.Report, error) {
	return m.GetPendingReportsFunc(ctx)
}

func (m *MockRepository) UpdateUserRole(ctx context.Context, userID int, role string) error {
	return m.UpdateUserRoleFunc(ctx, userID, role)
}

func (m *MockRepository) ResolveModRequest(ctx context.Context, userID int, status string) error {
	return m.ResolveModRequestFunc(ctx, userID, status)
}

func (m *MockRepository) ResolveReport(ctx context.Context, reportID int, status string) error {
	return m.ResolveReportFunc(ctx, reportID, status)
}

//--------------------------------------------------------------------------------------|

func setupTestTemplates(t *testing.T) (string, *web.TemplateStore) {
	tempDir, err := os.MkdirTemp("", "templates_admin_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}

	files := []string{
		"layout.html",
		"post.html",
		"posts.html",
		"login.html",
		"register.html",
		"categories.html",
		"create_post.html",
		"edit_post.html",
		"category_create.html",
		"admin_dashboard.html",
		"moderator_request.html",
		"notifications.html",
		"error.html",
		"like_dislike.html",
		"comments.html",
	}
	for _, f := range files {
		content := `{{define "layout"}}{{.}}{{template "content" .}}{{end}}{{define "content"}}{{end}}{{define "like_dislike"}}{{end}}{{define "comments"}}{{end}}`
		err = os.WriteFile(filepath.Join(tempDir, f), []byte(content), 0644)
		if err != nil {
			t.Fatalf("Failed to write %s: %v", f, err)
		}
	}

	ts, err := web.NewTemplateStore(tempDir)
	if err != nil {
		t.Fatalf("Failed to create TemplateStore: %v", err)
	}
	return tempDir, ts
}

//--------------------------------------------------------------------------------------|

func TestHandler_Dashboard(t *testing.T) {
	tempDir, ts := setupTestTemplates(t)
	defer os.RemoveAll(tempDir)

	mockRepo := &MockRepository{
		GetPendingModRequestsFunc: func(ctx context.Context) ([]models.ModeratorRequest, error) {
			return []models.ModeratorRequest{}, nil
		},
		GetPendingReportsFunc: func(ctx context.Context) ([]models.Report, error) {
			return []models.Report{}, nil
		},
	}

	mockPosts := &MockPostsRepo{
		GetPendingPostsFunc: func(ctx context.Context) ([]models.Post, error) {
			return []models.Post{}, nil
		},
	}
	mockComments := &MockCommentsRepo{
		GetPendingCommentsFunc: func(ctx context.Context) ([]models.Comment, error) {
			return []models.Comment{}, nil
		},
	}

	h := &Handler{
		Repo:         mockRepo,
		PostsRepo:    mockPosts,
		CommentsRepo: mockComments,
		Templates:    ts,
	}

	req := httptest.NewRequest("GET", "/admin", nil)
	ctx := context.WithValue(req.Context(), models.UserKey, &models.UserIdentity{ID: 1, Role: models.RoleAdmin})
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	wrapped := web.NewAppHandler(ts, h.Dashboard)
	wrapped(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Dashboard status = %v, want %v", w.Code, http.StatusOK)
	}
}

//--------------------------------------------------------------------------------------|

func TestHandler_PromoteUser(t *testing.T) {
	mockRepo := &MockRepository{
		ResolveModRequestFunc: func(ctx context.Context, userID int, status string) error {
			return nil
		},
		UpdateUserRoleFunc: func(ctx context.Context, userID int, role string) error {
			return nil
		},
	}

	h := &Handler{
		Repo: mockRepo,
	}

	form := url.Values{}
	form.Add("user_id", "1")

	req := httptest.NewRequest("POST", "/admin/promote", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	ctx := context.WithValue(req.Context(), models.UserKey, &models.UserIdentity{ID: 1, Role: models.RoleAdmin})
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	wrapped := web.NewAppHandler(h.Templates, h.PromoteUser)
	wrapped(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("PromoteUser status = %v, want %v", w.Code, http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

func TestHandler_ApproveRejectContent(t *testing.T) {
	h := &Handler{
		PostsRepo:    &MockPostsRepo{},
		CommentsRepo: &MockCommentsRepo{},
	}

	tests := []struct {
		name    string
		handler web.AppHandler
		idParam string
	}{
		{"Approve Post", h.ApprovePost, "post_id"},
		{"Reject Post", h.RejectPost, "post_id"},
		{"Approve Comment", h.ApproveComment, "comment_id"},
		{"Reject Comment", h.RejectComment, "comment_id"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			form := url.Values{}
			form.Add(tt.idParam, "1")

			req := httptest.NewRequest("POST", "/admin/action", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			ctx := context.WithValue(req.Context(), models.UserKey, &models.UserIdentity{ID: 1, Role: models.RoleAdmin})
			req = req.WithContext(ctx)

			w := httptest.NewRecorder()
			wrapped := web.NewAppHandler(h.Templates, tt.handler)
			wrapped(w, req)

			if w.Code != http.StatusSeeOther {
				t.Errorf("%s status = %v, want %v", tt.name, w.Code, http.StatusSeeOther)
			}
		})
	}
}

//--------------------------------------------------------------------------------------|

func TestHandler_ResolveReport(t *testing.T) {
	mockRepo := &MockRepository{
		ResolveReportFunc: func(ctx context.Context, reportID int, status string) error {
			return nil
		},
	}

	h := &Handler{
		Repo:         mockRepo,
		PostsRepo:    &MockPostsRepo{},
		CommentsRepo: &MockCommentsRepo{},
	}

	t.Run("Dismiss Report", func(t *testing.T) {
		form := url.Values{}
		form.Add("report_id", "1")
		form.Add("action", "dismiss")

		req := httptest.NewRequest("POST", "/admin/reports/resolve", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		ctx := context.WithValue(req.Context(), models.UserKey, &models.UserIdentity{ID: 1, Role: models.RoleAdmin})
		req = req.WithContext(ctx)

		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(h.Templates, h.ResolveReport)
		wrapped(w, req)

		if w.Code != http.StatusSeeOther {
			t.Errorf("ResolveReport status = %v, want %v", w.Code, http.StatusSeeOther)
		}
	})

	t.Run("Accept Report", func(t *testing.T) {
		form := url.Values{}
		form.Add("report_id", "1")
		form.Add("action", "accept")
		form.Add("target_type", models.TargetPost)
		form.Add("target_id", "10")

		req := httptest.NewRequest("POST", "/admin/reports/resolve", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		ctx := context.WithValue(req.Context(), models.UserKey, &models.UserIdentity{ID: 1, Role: models.RoleAdmin})
		req = req.WithContext(ctx)

		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(h.Templates, h.ResolveReport)
		wrapped(w, req)

		if w.Code != http.StatusSeeOther {
			t.Errorf("ResolveReport status = %v, want %v", w.Code, http.StatusSeeOther)
		}
	})
}
