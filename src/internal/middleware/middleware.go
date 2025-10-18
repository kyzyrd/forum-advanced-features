package middleware

import (
	"log"
	"net/http"
	"src/internal/errormsg"
	"src/internal/web"
	"strings"
)

//--------------------------------------------------------------------------------------|
// AuthMiddleware is a middleware that checks if the user is authenticated
//--------------------------------------------------------------------------------------|

type AuthMiddleware struct{}

//--------------------------------------------------------------------------------------|
// PageHandler is a function that returns a template name and data
//--------------------------------------------------------------------------------------|

type PageHandler func(http.ResponseWriter, *http.Request) (string, any, error)

//--------------------------------------------------------------------------------------|
// NewAuthMiddleware returns a new instance of AuthMiddleware struct
//--------------------------------------------------------------------------------------|

func NewAuthMiddleware() *AuthMiddleware {
	return &AuthMiddleware{}
}

//--------------------------------------------------------------------------------------|
// WithHTML renders a template for a PageHandler
// if the PageHandler returns a template name and data
//--------------------------------------------------------------------------------------|

func WithHTML(ts *web.TemplateStore, h PageHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tmplName, data, err := h(w, r)
		if err != nil {
			errormsg.RespondError(w, errormsg.AsHTTPError(err, http.StatusInternalServerError), r)
			return
		}

		// Check for redirect
		var redirect string
		var ok bool
		if m, isMap := data.(map[string]interface{}); isMap {
			if val, exists := m["Redirect"]; exists {
				redirect, ok = val.(string)
			}
		} else if m, isStrMap := data.(map[string]string); isStrMap {
			redirect, ok = m["Redirect"]
		}
		if ok {
			http.Redirect(w, r, redirect, http.StatusSeeOther)
			return
		}

		if tmplName == "" {
			log.Printf("[middleware] no template for %s (probably redirect)", r.URL.Path)
			return
		}

		if err := ts.RenderTemplate(w, tmplName, data); err != nil {
			httpErr := errormsg.WrapError(err, http.StatusInternalServerError, "template render error")
			log.Printf("[middleware] template render failed (%s → %q): %v", r.URL.Path, tmplName, err)
			errormsg.RespondError(w, httpErr, r)
			return
		}
	}
}

//--------------------------------------------------------------------------------------|
// FormMiddleware decodes form data if the request method is POST and the content type is
// "application/x-www-form-urlencoded" or "application/json" and returns the decoded form data as
// a map of key-value pairs if the content type is "application/x-www-form-urlencoded"
//--------------------------------------------------------------------------------------|

func FormMiddleware(next PageHandler) PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		if r.Method == http.MethodPost {
			ct := r.Header.Get("Content-Type")
			if strings.HasPrefix(ct, "application/x-www-form-urlencoded") {
				if err := r.ParseForm(); err != nil {
					return "", nil, errormsg.HTTPError{
						Code:    http.StatusBadRequest,
						Message: "Invalid form data",
					}
				}
			} else if strings.HasPrefix(ct, "application/json") {
				// JSON body can be decoded in handler
			} else {
				return "", nil, errormsg.HTTPError{
					Code:    http.StatusUnsupportedMediaType,
					Message: "Unsupported content type",
				}
			}
		}
		return next(w, r)
	}
}
