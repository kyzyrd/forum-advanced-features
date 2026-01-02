// Package web provides HTTP utilities including template rendering,
// error handling, image upload processing, and request parsing.
package web

import (
	"database/sql"
	"errors"
	"fmt"
	"forum/internal/models"
	"forum/internal/utils"
	"forum/internal/validator"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
)

//--------------------------------------------------------------------------------------|

const (
	defaultTemplateDir = "./assets/templates/"
	defaultStaticDir   = "./assets/static/"
)

var (
	UploadDir       = "./assets/static/uploads"
	UploadURLPrefix = "/static/uploads/"
)

const (
	DefaultLimit = 10
	MaxLimit     = 100

	// Path segments for ID extraction
	SegmentPost         = 2 // /posts/{id}
	SegmentPostEdit     = 3 // /posts/edit/{id}
	SegmentComment      = 2 // /comments/{id}
	SegmentNotification = 2 // /notifications/{id}
)

//--------------------------------------------------------------------------------------|

type StatusError struct {
	Code int
	Err  error
}

func (se StatusError) Error() string {
	return se.Err.Error()
}

//--------------------------------------------------------------------------------------|

type AppHandler func(http.ResponseWriter, *http.Request) error

func NewAppHandler(ts *TemplateStore, h AppHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			var se StatusError
			if errors.As(err, &se) {
				if se.Code >= 500 {
					InternalServerError(w, r, ts, se.Err)
				} else {
					// For client errors, we could also render a template if needed
					http.Error(w, se.Err.Error(), se.Code)
				}
				return
			}
			if errors.Is(err, sql.ErrNoRows) ||
				errors.Is(err, models.ErrPostNotFound) ||
				errors.Is(err, models.ErrCommentNotFound) {
				NotFound(w, r, ts)
				return
			}
			InternalServerError(w, r, ts, err)
		}
	}
}

//--------------------------------------------------------------------------------------|

type TemplateStore struct {
	templates map[string]*template.Template
}

//--------------------------------------------------------------------------------------|

type LayoutData struct {
	UserID   int
	UserRole string
	Data     any
}

//--------------------------------------------------------------------------------------|

func NewTemplateStore(dir string) (*TemplateStore, error) {
	if dir == "" {
		dir = defaultTemplateDir
	}
	layout := filepath.Join(dir, "layout.html")

	templates := map[string][]string{
		"post.html":              {layout, filepath.Join(dir, "post.html"), filepath.Join(dir, "like_dislike.html"), filepath.Join(dir, "comments.html")},
		"posts.html":             {layout, filepath.Join(dir, "posts.html"), filepath.Join(dir, "like_dislike.html")},
		"login.html":             {layout, filepath.Join(dir, "login.html")},
		"register.html":          {layout, filepath.Join(dir, "register.html")},
		"categories.html":        {layout, filepath.Join(dir, "categories.html")},
		"create_post.html":       {layout, filepath.Join(dir, "create_post.html")},
		"edit_post.html":         {layout, filepath.Join(dir, "edit_post.html")},
		"category_create.html":   {layout, filepath.Join(dir, "category_create.html")},
		"admin_dashboard.html":   {layout, filepath.Join(dir, "admin_dashboard.html")},
		"moderator_request.html": {layout, filepath.Join(dir, "moderator_request.html")},
		"notifications.html":     {layout, filepath.Join(dir, "notifications.html")},
		"error.html":             {layout, filepath.Join(dir, "error.html")},
	}

	parsed := make(map[string]*template.Template)
	for name, files := range templates {
		t, err := template.ParseFiles(files...)
		if err != nil {
			return nil, err
		}
		parsed[name] = t
	}

	return &TemplateStore{templates: parsed}, nil
}

//--------------------------------------------------------------------------------------|

func (ts *TemplateStore) RenderTemplate(w http.ResponseWriter, name string, layoutData any) error {
	t, ok := ts.templates[name]
	if !ok {
		log.Printf("[error] Template '%s' not found in store", name)
		http.Error(w, "Template not found", http.StatusInternalServerError)
		return fmt.Errorf("template '%s' not found", name)
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")

	err := t.ExecuteTemplate(w, "layout", layoutData)
	if err != nil {
		log.Printf("[template error] executing template '%s': %v", name, err)
		// Header might have been sent already if template started executing
	}
	return err
}

//--------------------------------------------------------------------------------------|

func FileServer(dir string) http.Handler {
	if dir == "" {
		dir = defaultStaticDir
	}
	return http.FileServer(http.Dir(dir))
}

//--------------------------------------------------------------------------------------|

func InternalServerError(w http.ResponseWriter, r *http.Request, ts *TemplateStore, err error) {
	log.Printf("[server error] %s %s: %v", r.Method, r.URL.Path, err)
	w.WriteHeader(http.StatusInternalServerError)

	identity := models.GetIdentity(r.Context())
	_ = ts.RenderTemplate(w, TemplateError, LayoutData{
		UserID:   identity.ID,
		UserRole: identity.Role,
		Data: map[string]string{
			"Error":       "500 - Internal Server Error",
			"Description": "We're sorry, but our server encountered an internal error.\n We've logged the issue and our team is looking into it.",
		},
	})
}

//--------------------------------------------------------------------------------------|

func NotFound(w http.ResponseWriter, r *http.Request, ts *TemplateStore) {
	log.Printf("[client error] %s %s: 404 Not Found", r.Method, r.URL.Path)
	w.WriteHeader(http.StatusNotFound)

	identity := models.GetIdentity(r.Context())
	_ = ts.RenderTemplate(w, TemplateError, LayoutData{
		UserID:   identity.ID,
		UserRole: identity.Role,
		Data: map[string]string{
			"Error":       "404 - Not Found",
			"Description": "The page you are looking for does not exist.",
		},
	})
}

//--------------------------------------------------------------------------------------|

func GetLimitOffset(r *http.Request) (int, int) {
	limit := utils.ParseInt(r.URL.Query().Get("limit"))

	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}

	offset := utils.ParseInt(r.URL.Query().Get("offset"))

	if offset < 0 {
		offset = 0
	}

	return limit, offset
}

//--------------------------------------------------------------------------------------|

func ExtractIDFromPath(path string, segmentIndex int) (int, error) {
	parts := strings.Split(path, "/")
	if len(parts) <= segmentIndex {
		return 0, errors.New("invalid URL structure")
	}

	id := utils.ParseInt(parts[segmentIndex])
	if id == 0 {
		return 0, errors.New("invalid ID")
	}

	return id, nil
}

//--------------------------------------------------------------------------------------|

// HandleImageUpload processes image file uploads with validation and storage.
// Validates file size (max 20MB) and format (jpg, jpeg, png, gif).
// Saves the image to the uploads directory with a unique filename.
// Returns the URL path to the uploaded image or an error.
func HandleImageUpload(r *http.Request, userID int) (string, error) {
	const maxFileSize = 20 * 1024 * 1024

	file, header, err := r.FormFile("image")
	if err != nil {
		if errors.Is(err, http.ErrNotMultipart) {
			return "", http.ErrMissingFile
		}
		return "", err
	}
	defer file.Close()

	if header.Size > maxFileSize {
		return "", validator.ErrImageTooBig
	}

	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".gif" {
		return "", validator.ErrInvalidImageFormat
	}

	if _, err := os.Stat(UploadDir); os.IsNotExist(err) {
		if err := os.MkdirAll(UploadDir, 0755); err != nil {
			return "", fmt.Errorf("failed to create upload directory: %w", err)
		}
	}

	filename := fmt.Sprintf("%d_%s%s", userID, uuid.New().String(), ext)
	filePath := filepath.Join(UploadDir, filename)

	dst, err := os.Create(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to create file: %w", err)
	}
	defer dst.Close()

	if _, err := io.Copy(dst, file); err != nil {
		return "", fmt.Errorf("failed to save file: %w", err)
	}

	return UploadURLPrefix + filename, nil
}

//--------------------------------------------------------------------------------------|
