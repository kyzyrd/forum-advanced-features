package web

import (
	"log"
	"net/http"
	"src/internal/utils"
	"strconv"
	"strings"
	"text/template"
)

//--------------------------------------------------------------------------------------|

const (
	DefaultTemplateDir = "internal/web/templates"
	DefaultStaticDir   = "internal/web/static"
)

//--------------------------------------------------------------------------------------|

type TemplateStore struct {
	templates *template.Template
}

//--------------------------------------------------------------------------------------|

func NewTemplateStore() (*TemplateStore, error) {
	templateDir := utils.Getenv("TEMPLATE_DIR", DefaultTemplateDir)
	tmpl, err := template.ParseGlob(templateDir + "/*.html")
	if err != nil {
		return nil, err
	}

	log.Printf("[templates] loaded: %v", tmpl.DefinedTemplates())

	return &TemplateStore{templates: tmpl}, nil
}

//--------------------------------------------------------------------------------------|

func (ts *TemplateStore) RenderTemplate(w http.ResponseWriter, name string, data any) error {
	layout := ts.templates.Lookup("layout.html")
	if layout != nil {
		return ts.templates.ExecuteTemplate(w, "layout.html", data)
	}
	return ts.templates.ExecuteTemplate(w, name, data)
}

//--------------------------------------------------------------------------------------|

func (ts *TemplateStore) Sanitize(input string) string {
	return strings.TrimSpace(template.HTMLEscapeString(input))
}

//--------------------------------------------------------------------------------------|

func FileServer() http.Handler {
	return http.FileServer(http.Dir(utils.Getenv("STATIC_DIR", DefaultStaticDir)))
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
