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
// Constants
//--------------------------------------------------------------------------------------|

const (
	defaultTemplateDir = "internal/web/templates"
	defaultStaticDir   = "internal/web/static"
)

//--------------------------------------------------------------------------------------|
// Types
//--------------------------------------------------------------------------------------|

type TemplateStore struct {
	templates *template.Template
}

//--------------------------------------------------------------------------------------|
// Functions
//--------------------------------------------------------------------------------------|

//--------------------------------------------------------------------------------------|
// NewTemplateStore returns a new TemplateStore instance
//--------------------------------------------------------------------------------------|

func NewTemplateStore() (*TemplateStore, error) {
	// load templates
	templateDir := utils.Getenv("TEMPLATE_DIR", defaultTemplateDir)
	tmpl, err := template.ParseGlob(templateDir + "/*.html")
	if err != nil {
		return nil, err
	}

	// log loaded templates
	log.Printf("[templates] loaded: %v", tmpl.DefinedTemplates())

	// create template store
	return &TemplateStore{templates: tmpl}, nil
}

//--------------------------------------------------------------------------------------|
// RenderTemplate renders a template with the given name and data to the given writer
//--------------------------------------------------------------------------------------|

func (ts *TemplateStore) RenderTemplate(w http.ResponseWriter, name string, data any) error {
	// lookup template
	tmpl := ts.templates.Lookup(name)
	if tmpl == nil {
		return errormsg.HTTPError{
			Code:    http.StatusInternalServerError,
			Message: fmt.Sprintf("template %q not found", name),
		}
	}

	// execute template
	return tmpl.ExecuteTemplate(w, "layout.html", data)
}

//--------------------------------------------------------------------------------------|
// Sanitize returns the given input string escaped for HTML output
//--------------------------------------------------------------------------------------|

func (ts *TemplateStore) Sanitize(input string) string {
	return template.HTMLEscapeString(input)
}

//--------------------------------------------------------------------------------------|
// FileServer returns a http.Handler that serves static files from the given directory
//--------------------------------------------------------------------------------------|

func FileServer() http.Handler {
	fs := http.FileServer(http.Dir(utils.Getenv("STATIC_DIR", defaultStaticDir)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// In web.go FileServer
		w.Header().Set("Cache-Control", "public, max-age=31536000")
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		fs.ServeHTTP(w, r)
	})
}

//--------------------------------------------------------------------------------------|
// GetLimitOffset returns the limit and offset values from the request query parameters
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
