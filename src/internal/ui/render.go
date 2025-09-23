package ui

import (
	"html/template"
	"net/http"
	"path/filepath"
)

//--------------------------------------------------------------------------------------|

// Preload templates
var templates = template.Must(template.ParseGlob(filepath.Join("internal/ui/templates/html", "*.html")))

//--------------------------------------------------------------------------------------|

// RenderTemplate renders a template with the given name and data, embedding it in the base layout.
func RenderTemplate(w http.ResponseWriter, name string, data any) {
	// Execute the base template with the specified content template and data
	err := templates.ExecuteTemplate(w, "base", map[string]any{
		"Content": name,
		"Data":    data,
	})
	// Handle potential template execution errors
	if err != nil {
		http.Error(w, "Ошибка шаблона: "+err.Error(), http.StatusInternalServerError)
	}
}
