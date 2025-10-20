package middleware

import (
	"encoding/json"
	"html/template"
	"log"
	"net/http"
	"src/internal/errormsg"
	"src/web"
	"strings"
)

//--------------------------------------------------------------------------------------|
// PageHandler is a function that returns a template name and data
//--------------------------------------------------------------------------------------|

type PageHandler func(http.ResponseWriter, *http.Request) (string, any, error)

//--------------------------------------------------------------------------------------|
// WithHTML renders a template for a PageHandler
//--------------------------------------------------------------------------------------|

func WithHTML(ts *web.TemplateStore, h PageHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tmplName, data, err := h(w, r)
		if err != nil {
			errormsg.RespondError(
				w,
				errormsg.AsHTTPError(err, http.StatusInternalServerError),
				r,
			)
			return
		}

		if tmplName == "" {
			return
		}

		if err := ts.RenderTemplate(w, tmplName, data); err != nil {
			httpErr := errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"template render error",
			)
			log.Println("Error during template render:", err)
			errormsg.RespondError(w, httpErr, r)
			return
		}
	}
}

//--------------------------------------------------------------------------------------|
// FormMiddleware decodes form data if the request method is POST
//--------------------------------------------------------------------------------------|

func FormMiddleware(next PageHandler) PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		if r.Method == http.MethodPost {
			ct := r.Header.Get("Content-Type")
			if strings.HasPrefix(ct, "application/x-www-form-urlencoded") {
				if err := r.ParseForm(); err != nil {
					log.Printf("Form parsing failed: %v", err)
					return "", nil, errormsg.ErrInvalidFormData
				}
				for key, values := range r.Form {
					escaped := make([]string, len(values))
					for i, v := range values {
						escaped[i] = template.HTMLEscapeString(v)
					}
					r.Form[key] = escaped
				}
			} else if strings.HasPrefix(ct, "application/json") {
				var formData map[string]interface{}
				if err := json.NewDecoder(r.Body).Decode(&formData); err != nil {
					log.Printf("JSON decoding failed: %v", err)
					return "", nil, errormsg.ErrInvalidFormData
				}
				r.Form = make(map[string][]string)
				for key, value := range formData {
					switch v := value.(type) {
					case string:
						r.Form[key] = []string{template.HTMLEscapeString(v)}
					case []interface{}:
						values := make([]string, 0, len(v))
						for _, item := range v {
							if s, ok := item.(string); ok {
								values = append(values, template.HTMLEscapeString(s))
							} else {
								log.Printf("Non-string JSON array element ignored for key %s: %v", key, item)
							}
						}
						if len(values) > 0 {
							r.Form[key] = values
						}
					}
				}
			} else {
				return "", nil, errormsg.ErrUnsupportedContentType
			}
		}
		return next(w, r)
	}
}
