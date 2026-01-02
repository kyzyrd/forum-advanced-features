package categories

import (
	"context"
	"forum/internal/models"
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
	GetCategoriesFunc  func(ctx context.Context) ([]models.Category, error)
	CreateCategoryFunc func(ctx context.Context, name string) (*models.Category, error)
}

//--------------------------------------------------------------------------------------|

func (m *MockRepository) GetCategories(ctx context.Context) ([]models.Category, error) {
	return m.GetCategoriesFunc(ctx)
}

func (m *MockRepository) CreateCategory(ctx context.Context, name string) (*models.Category, error) {
	return m.CreateCategoryFunc(ctx, name)
}

//--------------------------------------------------------------------------------------|

func setupTestTemplates(t *testing.T) (string, *web.TemplateStore) {
	tempDir, err := os.MkdirTemp("", "templates_categories_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}

	files := []string{"layout.html", "post.html", "posts.html", "login.html", "register.html", "categories.html", "create_post.html", "edit_post.html", "category_create.html", "admin_dashboard.html", "moderator_request.html", "notifications.html", "error.html", "like_dislike.html", "comments.html"}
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

func TestHandler_List(t *testing.T) {
	tempDir, ts := setupTestTemplates(t)
	defer os.RemoveAll(tempDir)

	mockRepo := &MockRepository{
		GetCategoriesFunc: func(ctx context.Context) ([]models.Category, error) {
			return []models.Category{{ID: 1, Name: "General"}}, nil
		},
	}

	h := &Handler{
		Repo:      mockRepo,
		Templates: ts,
	}

	req := httptest.NewRequest("GET", "/categories", nil)
	w := httptest.NewRecorder()
	wrapped := web.NewAppHandler(ts, h.List)
	wrapped(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("List status = %v, want %v", w.Code, http.StatusOK)
	}
}

//--------------------------------------------------------------------------------------|

func TestHandler_Create(t *testing.T) {
	tempDir, ts := setupTestTemplates(t)
	defer os.RemoveAll(tempDir)

	mockRepo := &MockRepository{
		CreateCategoryFunc: func(ctx context.Context, name string) (*models.Category, error) {
			if name == "Duplicate" {
				return nil, models.ErrUniqueConstraint
			}
			return &models.Category{ID: 1, Name: name}, nil
		},
	}

	h := &Handler{
		Repo:      mockRepo,
		Templates: ts,
	}

	t.Run("GET Form", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/categories/create", nil)
		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(ts, h.Create)
		wrapped(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("GET /categories/create status = %v, want %v", w.Code, http.StatusOK)
		}
	})

	t.Run("POST Success", func(t *testing.T) {
		form := url.Values{}
		form.Add("name", "New Category")

		req := httptest.NewRequest("POST", "/categories/create", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(ts, h.Create)
		wrapped(w, req)

		if w.Code != http.StatusSeeOther {
			t.Errorf("POST /categories/create status = %v, want %v", w.Code, http.StatusSeeOther)
		}
	})

	t.Run("POST Validation Error", func(t *testing.T) {
		form := url.Values{}
		form.Add("name", "") // Empty name

		req := httptest.NewRequest("POST", "/categories/create", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(ts, h.Create)
		wrapped(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("POST /categories/create validation error status = %v, want %v", w.Code, http.StatusOK)
		}
	})

	t.Run("POST Duplicate", func(t *testing.T) {
		form := url.Values{}
		form.Add("name", "Duplicate")

		req := httptest.NewRequest("POST", "/categories/create", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		wrapped := web.NewAppHandler(ts, h.Create)
		wrapped(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("POST /categories/create duplicate status = %v, want %v", w.Code, http.StatusOK)
		}
	})
}
