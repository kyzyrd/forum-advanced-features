package web

import (
	"fmt"
	"html"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"text/template"
)

type TemplateStore struct {
	tmpl *template.Template
}

func NewTemplateStore(templateDir string) (*TemplateStore, error) {
	tmpl, err := template.ParseGlob(filepath.Join(templateDir, "*.html"))
	if err != nil {
		return nil, fmt.Errorf("failed to load templates: %v", err)
	}
	return &TemplateStore{tmpl: tmpl}, nil
}

func (ts *TemplateStore) Sanitize(input string) string {
	return html.EscapeString(input)
}

func (ts *TemplateStore) RndrTmplt(w http.ResponseWriter, name string, data any) error {
	err := ts.tmpl.ExecuteTemplate(w, name, data)
	if err != nil {
		log.Printf("Template rendering failed for %s: %v", name, err)
		return fmt.Errorf("template rendering error: %v", err)
	}
	return nil
}

func GetLimitOffset(r *http.Request) (int, int) {
	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || limit <= 0 {
		limit = 10 // Default limit
	}
	offset, err := strconv.Atoi(r.URL.Query().Get("offset"))
	if err != nil || offset < 0 {
		offset = 0 // Default offset
	}
	return limit, offset
}
