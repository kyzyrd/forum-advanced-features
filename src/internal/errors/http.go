package errors

import (
	"html/template"
	"net/http"
)

//--------------------------------------------------------------------------------------|

// errorTmpl is a parsed template for rendering error pages.
var errorTmpl = template.Must(template.ParseFiles(
	"internal/web/templates/base.html",
	"internal/web/templates/error.html",
))

//--------------------------------------------------------------------------------------|

// HandleHTTPError renders an error page with the given HTTP status code and message.
func HandleHTTPError(w http.ResponseWriter, code int, message string) {
	// Set the content type and status code
	w.WriteHeader(code)
	// Prepare the data for the template
	data := struct {
		Code    int
		Message string
	}{
		Code:    code,
		Message: message,
	}
	// Ignoring the error as there's not much we can do if template execution fails here.
	_ = errorTmpl.ExecuteTemplate(w, "base", data)
}
