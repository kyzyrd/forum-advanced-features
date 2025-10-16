package middleware

import (
	"log"
	"net/http"
	"src/internal/errormsg"
	"src/internal/web"
	"strings"
)

//--------------------------------------------------------------------------------------|

type HTTPError struct {
	Code    int
	Message string
}

type AuthMiddleware struct{}

type PageHandler func(http.ResponseWriter, *http.Request) (string, any, error)

//--------------------------------------------------------------------------------------|

func NewAuthMiddleware() *AuthMiddleware {
	return &AuthMiddleware{}
}

func (e HTTPError) Error() string { return e.Message }

//--------------------------------------------------------------------------------------|

func WithHTML(ts *web.TemplateStore, h PageHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tmplName, data, err := h(w, r)
		if err != nil {
			if httpErr, ok := err.(errormsg.HTTPError); ok {
				errormsg.RespondError(w, httpErr)
				return
			}
			errormsg.RespondError(w, errormsg.HTTPError{
				Code:    http.StatusInternalServerError,
				Message: "Internal server error",
			})
			return
		}

		if tmplName == "" {
			errormsg.WrapError(err, http.StatusInternalServerError, "Template name missing")
			log.Printf("missing template name in handler for %s", r.URL.Path)
			return
		}

		if err := ts.RenderTemplate(w, tmplName, data); err != nil {
			errormsg.WrapError(err, http.StatusInternalServerError, "Template render error")
			log.Printf("Template render error: %v", err)
		}

	}
}

//--------------------------------------------------------------------------------------|

func FormMiddleware(ts *web.TemplateStore, next PageHandler) PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		if r.Method == http.MethodPost {
			if err := r.ParseForm(); err != nil {
				log.Printf("Failed to parse form: %v", err)
				return "", nil, errormsg.HTTPError{
					Code:    http.StatusBadRequest,
					Message: "Invalid form data",
				}
			}
			for key, values := range r.Form {
				for i, value := range values {
					r.Form[key][i] = strings.TrimSpace(ts.Sanitize(value))
				}
			}
		}
		return next(w, r)
	}
}
