package web

import (
	"fmt"
	"log"
	"net/http"
	"src/internal/errormsg"
	"src/internal/utils"
	"strconv"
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
	tmpl := ts.templates.Lookup(name)
	if tmpl == nil {
		return errormsg.HTTPError{
			Code:    http.StatusInternalServerError,
			Message: fmt.Sprintf("template %q not found", name),
		}
	}

	return tmpl.ExecuteTemplate(w, "layout.html", data)
}

//--------------------------------------------------------------------------------------|

func (ts *TemplateStore) Sanitize(input string) string {
	return template.HTMLEscapeString(input)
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
