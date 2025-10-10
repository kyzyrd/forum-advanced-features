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
// Constants and Variables
//--------------------------------------------------------------------------------------|

// tmplts holds the parsed HTML templates.
var tmplts *template.Template

//--------------------------------------------------------------------------------------|
// Initialization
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
// Sanitize escapes special HTML characters in the input string to prevent XSS attacks.
//--------------------------------------------------------------------------------------|

func Sanitize(input string) string {
	return html.EscapeString(input)
}

//--------------------------------------------------------------------------------------|
// RndrTmplt renders the specified template with the provided data and
// writes it to the response writer.
//--------------------------------------------------------------------------------------|

func RndrTmplt(w http.ResponseWriter, name string, data any) {
	// Execute the specified template within the base layout.
	err := tmplts.ExecuteTemplate(w, name, data)
	if err != nil {
		log.Printf("Template rendering failed for %s: %v", name, err)
		http.Error(w, fmt.Sprintf("Template rendering error: %v", err), http.StatusInternalServerError)
	}
}
