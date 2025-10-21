package web

import (
	"html/template"
	"net/http"
	"path/filepath"
	"src/internal/utils"
	"strconv"
)

//--------------------------------------------------------------------------------------|

const (
	defaultTemplateDir = "assets/templates/"
	defaultStaticDir   = "assets/static/"
)

//--------------------------------------------------------------------------------------|

type TemplateStore struct {
	templates *template.Template
}

//--------------------------------------------------------------------------------------|

func NewTemplateStore() (*TemplateStore, error) {
	templateDir := utils.Getenv("TEMPLATE_DIR", defaultTemplateDir)

	pattern := filepath.Join(templateDir, "*.html")
	tmpl, err := template.ParseGlob(pattern)
	if err != nil {
		return nil, err
	}

	return &TemplateStore{templates: tmpl}, nil
}

//--------------------------------------------------------------------------------------|

func (ts *TemplateStore) RenderTemplate(w http.ResponseWriter, name string, data any) error {
	return ts.templates.ExecuteTemplate(w, name, data)
}

//--------------------------------------------------------------------------------------|

func FileServer() http.Handler {
	return http.FileServer(http.Dir(utils.Getenv("STATIC_DIR", defaultStaticDir)))
}

//--------------------------------------------------------------------------------------|

func GetLimitOffset(r *http.Request) (int, int) {
	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || limit <= 0 {
		limit = 10
	}
	offset, err := strconv.Atoi(r.URL.Query().Get("offset"))
	if err != nil || offset < 0 {
		offset = 0
	}
	return limit, offset
}
