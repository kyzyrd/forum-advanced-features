package web

import (
	"fmt"
	"html"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"text/template"
)

//--------------------------------------------------------------------------------------|
// This file contains utilities for rendering HTML templates and sanitizing user input.
// It uses the "text/template" package for templating and "bluemonday" for sanitization.
//--------------------------------------------------------------------------------------|

// tmplts holds the parsed HTML tmplts.
var tmplts *template.Template

//--------------------------------------------------------------------------------------|
// Initialization: Load templates from the specified directory or default location.
//--------------------------------------------------------------------------------------|

func init() {
	// Determine the template directory from the environment variable or use the default path.
	tmpltDir := os.Getenv("TEMPLATE_DIR")
	if tmpltDir == "" {
		tmpltDir = "./internal/web/templates"
	}

	// Parse all HTML templates in the specified directory.
	var err error
	tmplts, err = template.ParseGlob(filepath.Join(tmpltDir, "*.html"))
	if err != nil {
		log.Fatalf("Failed to load templates: %v", err)
	}
}

//--------------------------------------------------------------------------------------|
// Sanitize removes potentially harmful content from user input to prevent XSS.
//--------------------------------------------------------------------------------------|

func Sanitize(input string) string {
	return html.EscapeString(input)
}

//--------------------------------------------------------------------------------------|
// RenderTemplate renders a template with the given name and data,
// embedding it in the base layout.
//--------------------------------------------------------------------------------------|

func RndrTmplt(w http.ResponseWriter, name string, data any) {
	// Execute the specified template within the base layout.
	err := tmplts.ExecuteTemplate(w, name, data)
	if err != nil {
		log.Printf("Template rendering failed for %s: %v", name, err)
		http.Error(w, fmt.Sprintf("Template rendering error: %v", err), http.StatusInternalServerError)
	}
}
