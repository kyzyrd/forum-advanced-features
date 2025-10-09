package web

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"text/template"

	"github.com/microcosm-cc/bluemonday"
)

//--------------------------------------------------------------------------------------|
// This file contains utilities for rendering HTML templates and sanitizing user input.
// It uses the "text/template" package for templating and "bluemonday" for sanitization.
//--------------------------------------------------------------------------------------|

// templates holds the parsed HTML templates.
var templates *template.Template

//--------------------------------------------------------------------------------------|
// Initialization: Load templates from the specified directory or default location.
//--------------------------------------------------------------------------------------|

func init() {
	// Determine the template directory from the environment variable or use the default path.
	templateDir := os.Getenv("TEMPLATE_DIR")
	if templateDir == "" {
		templateDir = "./internal/web/templates"
	}

	// Parse all HTML templates in the specified directory.
	var err error
	templates, err = template.ParseGlob(filepath.Join(templateDir, "*.html"))
	if err != nil {
		log.Fatalf("Failed to load templates: %v", err)
	}
}

//--------------------------------------------------------------------------------------|
// Sanitize removes potentially harmful content from user input to prevent XSS.
//--------------------------------------------------------------------------------------|

func Sanitize(input string) string {
	p := bluemonday.UGCPolicy()
	return p.Sanitize(input)
}

//--------------------------------------------------------------------------------------|
// RenderTemplate renders a template with the given name and data,
// embedding it in the base layout.
//--------------------------------------------------------------------------------------|

func RenderTemplate(w http.ResponseWriter, name string, data any) {
	// Execute the specified template within the base layout.
	err := templates.ExecuteTemplate(w, name, data)
	if err != nil {
		log.Printf("Template rendering failed for %s: %v", name, err)
		http.Error(w, fmt.Sprintf("Template rendering error: %v", err), http.StatusInternalServerError)
	}
}
