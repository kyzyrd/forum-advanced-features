package web

import (
	"database/sql"
	"errors"
	"forum/internal/models"
	"forum/internal/validator"
	"html/template"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

//--------------------------------------------------------------------------------------|

func TestExtractIDFromPath(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		index   int
		want    int
		wantErr bool
	}{
		{"Valid ID at index 2", "/posts/123", 2, 123, false},
		{"Valid ID at index 3", "/posts/edit/456", 3, 456, false},
		{"Invalid ID (string)", "/posts/abc", 2, 0, true},
		{"Index out of bounds", "/posts", 2, 0, true},
		{"Empty path", "", 2, 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ExtractIDFromPath(tt.path, tt.index)
			if (err != nil) != tt.wantErr {
				t.Errorf("ExtractIDFromPath() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("ExtractIDFromPath() = %v, want %v", got, tt.want)
			}
		})
	}
}

//--------------------------------------------------------------------------------------|

func TestGetLimitOffset(t *testing.T) {
	tests := []struct {
		name       string
		url        string
		wantLimit  int
		wantOffset int
	}{
		{"Defaults", "/posts", DefaultLimit, 0},
		{"Custom valid values", "/posts?limit=25&offset=50", 25, 50},
		{"Max limit enforcement", "/posts?limit=200", MaxLimit, 0},
		{"Invalid values (negative)", "/posts?limit=-1&offset=-10", DefaultLimit, 0},
		{"Non-numeric values", "/posts?limit=abc&offset=xyz", DefaultLimit, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", tt.url, nil)
			limit, offset := GetLimitOffset(req)
			if limit != tt.wantLimit {
				t.Errorf("GetLimitOffset() limit = %v, want %v", limit, tt.wantLimit)
			}
			if offset != tt.wantOffset {
				t.Errorf("GetLimitOffset() offset = %v, want %v", offset, tt.wantOffset)
			}
		})
	}
}

//--------------------------------------------------------------------------------------|

func TestRenderTemplate(t *testing.T) {
	// Create a dummy template
	tmpl, err := template.New("layout").Parse(`{{define "layout"}}Layout: {{.}} {{end}}`)
	if err != nil {
		t.Fatalf("Failed to parse dummy template: %v", err)
	}

	ts := &TemplateStore{
		templates: map[string]*template.Template{
			"test.html": tmpl,
		},
	}

	w := httptest.NewRecorder()
	err = ts.RenderTemplate(w, "test.html", "Hello")
	if err != nil {
		t.Errorf("RenderTemplate() error = %v", err)
	}

	if w.Code != http.StatusOK {
		t.Errorf("RenderTemplate() status = %v, want %v", w.Code, http.StatusOK)
	}

	wantBody := "Layout: Hello "
	if w.Body.String() != wantBody {
		t.Errorf("RenderTemplate() body = %q, want %q", w.Body.String(), wantBody)
	}

	// Test missing template
	w2 := httptest.NewRecorder()
	err = ts.RenderTemplate(w2, "missing.html", nil)
	if err == nil {
		t.Error("RenderTemplate() expected error for missing template")
	}
}

//--------------------------------------------------------------------------------------|

func TestNewAppHandler(t *testing.T) {
	ts := &TemplateStore{templates: make(map[string]*template.Template)}

	tests := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{"Success", nil, http.StatusOK},
		{"StatusError", StatusError{Code: http.StatusForbidden, Err: errors.New("forbidden")}, http.StatusForbidden},
		{"NotFound sql.ErrNoRows", sql.ErrNoRows, http.StatusNotFound},
		{"NotFound models.ErrPostNotFound", models.ErrPostNotFound, http.StatusNotFound},
		{"InternalServerError", errors.New("something went wrong"), http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := func(w http.ResponseWriter, r *http.Request) error {
				return tt.err
			}

			wrapped := NewAppHandler(ts, h)
			req := httptest.NewRequest("GET", "/", nil)
			w := httptest.NewRecorder()

			wrapped(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("NewAppHandler() status = %v, want %v", w.Code, tt.wantStatus)
			}
		})
	}
}

//--------------------------------------------------------------------------------------|

func TestHandleImageUpload(t *testing.T) {
	tempDir, _ := os.MkdirTemp("", "uploads_test")
	defer os.RemoveAll(tempDir)

	oldUploadDir := UploadDir
	UploadDir = tempDir
	defer func() { UploadDir = oldUploadDir }()

	t.Run("No Multipart", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/upload", nil)
		_, err := HandleImageUpload(req, 1)
		if !errors.Is(err, http.ErrMissingFile) {
			t.Errorf("Expected http.ErrMissingFile, got %v", err)
		}
	})

	t.Run("Valid Upload", func(t *testing.T) {
		body := &strings.Builder{}
		writer := multipart.NewWriter(body)
		part, _ := writer.CreateFormFile("image", "test.jpg")
		part.Write([]byte("fake image data"))
		writer.Close()

		req := httptest.NewRequest("POST", "/upload", strings.NewReader(body.String()))
		req.Header.Set("Content-Type", writer.FormDataContentType())

		url, err := HandleImageUpload(req, 1)
		if err != nil {
			t.Fatalf("HandleImageUpload() error = %v", err)
		}
		if !strings.HasPrefix(url, UploadURLPrefix) {
			t.Errorf("URL = %s, want prefix %s", url, UploadURLPrefix)
		}

		// Check if file exists
		fileName := strings.TrimPrefix(url, UploadURLPrefix)
		if _, err := os.Stat(filepath.Join(tempDir, fileName)); os.IsNotExist(err) {
			t.Errorf("File %s was not created", fileName)
		}
	})

	t.Run("Too Large", func(t *testing.T) {
		body := &strings.Builder{}
		writer := multipart.NewWriter(body)
		part, _ := writer.CreateFormFile("image", "large.png")
		part.Write(make([]byte, 21*1024*1024)) // max is 20MB
		writer.Close()

		req := httptest.NewRequest("POST", "/upload", strings.NewReader(body.String()))
		req.Header.Set("Content-Type", writer.FormDataContentType())

		_, err := HandleImageUpload(req, 1)
		if err == nil || !errors.Is(err, validator.ErrImageTooBig) {
			t.Errorf("Expected ErrImageTooBig, got %v", err)
		}
	})

	t.Run("Invalid Format", func(t *testing.T) {
		body := &strings.Builder{}
		writer := multipart.NewWriter(body)
		part, _ := writer.CreateFormFile("image", "test.txt")
		part.Write([]byte("not an image"))
		writer.Close()

		req := httptest.NewRequest("POST", "/upload", strings.NewReader(body.String()))
		req.Header.Set("Content-Type", writer.FormDataContentType())

		_, err := HandleImageUpload(req, 1)
		if err == nil || !errors.Is(err, validator.ErrInvalidImageFormat) {
			t.Errorf("Expected ErrInvalidImageFormat, got %v", err)
		}
	})
}
