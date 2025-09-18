package errors

import (
	"html/template"
	"net/http"
)

//--------------------------------------------------------------------------------------|

var errorTmpl = template.Must(template.ParseFiles(
	"internal/ui/templates/html/base.html",
	"internal/ui/templates/html/error.html",
))

//--------------------------------------------------------------------------------------|

func HandleHTTPError(w http.ResponseWriter, code int, message string) {
	w.WriteHeader(code)
	data := struct {
		Code    int
		Message string
	}{
		Code:    code,
		Message: message,
	}
	_ = errorTmpl.ExecuteTemplate(w, "base", data)
}
