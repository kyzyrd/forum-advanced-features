package web

import (
	"net/http"
	"src/internal/utils"
	"strconv"
	"strings"
	"text/template"
)

const (
	defaultTmpltDir = "internal/web/templates"
	defaultSttcDir  = "internal/web/static"
)

type TemplateStore struct {
	templates *template.Template
}

func NewTemplateStore() (*TemplateStore, error) {
	tmplDir := utils.Getenv("TEMPLATE_DIR", defaultTmpltDir)
	tmpl, err := template.ParseGlob(tmplDir + "/*.html")
	if err != nil {
		return nil, err
	}
	return &TemplateStore{templates: tmpl}, nil
}

func (ts *TemplateStore) RndrTmplt(w http.ResponseWriter, name string, data any) error {
	return ts.templates.ExecuteTemplate(w, name, data)
}

func (ts *TemplateStore) Sanitize(input string) string {
	return strings.TrimSpace(template.HTMLEscapeString(input))
}

func FileServer() http.Handler {
	return http.FileServer(http.Dir(utils.Getenv("STATIC_DIR", defaultSttcDir)))
}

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
