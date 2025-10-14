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

// --------------------------------------------------------------------------------------|
// Constants and Types
// --------------------------------------------------------------------------------------|
type TemplateStore struct {
	tmpl *template.Template
}

//--------------------------------------------------------------------------------------|
// NewTemplateStore returns a new TemplateStore.
//--------------------------------------------------------------------------------------|

func NewTemplateStore(templateDir string) (*TemplateStore, error) {
	// Load templates
	tmpl, err := template.ParseGlob(filepath.Join(templateDir, "*.html"))
	if err != nil {
		return nil, fmt.Errorf("failed to load templates: %v", err)
	}
	return &TemplateStore{tmpl: tmpl}, nil
}

//--------------------------------------------------------------------------------------|
// Sanitize sanitizes user input to prevent cross-site scripting (XSS) attacks.
//--------------------------------------------------------------------------------------|

func (ts *TemplateStore) Sanitize(input string) string {
	return html.EscapeString(input)
}

//--------------------------------------------------------------------------------------|
// RndrTmplt renders a template with the given data.
//--------------------------------------------------------------------------------------|

func (ts *TemplateStore) RndrTmplt(w http.ResponseWriter, name string, data any) error {
	// Render the template
	err := ts.tmpl.ExecuteTemplate(w, name, data)
	if err != nil {
		log.Printf("Template rendering failed for %s: %v", name, err)
		return fmt.Errorf("template rendering error: %v", err)
	}
	return nil
}

//--------------------------------------------------------------------------------------|
// GetLimitOffset returns the limit and offset values from the request.
//--------------------------------------------------------------------------------------|

func GetLimitOffset(r *http.Request) (int, int) {
	// Get limit (default to 10)
	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || limit <= 0 {
		limit = 10
	}

	// Get offset (default to 0)
	offset, err := strconv.Atoi(r.URL.Query().Get("offset"))
	if err != nil || offset < 0 {
		offset = 0
	}

	// Return limit and offset
	return limit, offset
}
