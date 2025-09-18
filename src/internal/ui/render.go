package ui

import (
	"html/template"
	"net/http"
	"path/filepath"
)

//--------------------------------------------------------------------------------------|

var templates = template.Must(template.ParseGlob(filepath.Join("internal/ui/templates/html", "*.html")))

//--------------------------------------------------------------------------------------|

func RenderTemplate(w http.ResponseWriter, name string, data any) {
	err := templates.ExecuteTemplate(w, "base", map[string]any{
		"Content": name,
		"Data":    data,
	})
	if err != nil {
		http.Error(w, "Ошибка шаблона: "+err.Error(), http.StatusInternalServerError)
	}
}
