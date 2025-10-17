package middleware

import (
	"log"
	"net/http"
	"src/internal/errormsg"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|

type AuthMiddleware struct{}

type PageHandler func(http.ResponseWriter, *http.Request) (string, any, error)

//--------------------------------------------------------------------------------------|

func NewAuthMiddleware() *AuthMiddleware {
	return &AuthMiddleware{}
}

//--------------------------------------------------------------------------------------|

func WithHTML(ts *web.TemplateStore, h PageHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tmplName, data, err := h(w, r)

		if err != nil {
			errormsg.RespondError(
				w,
				errormsg.AsHTTPError(
					err,
					http.StatusInternalServerError,
				),
			)
			return
		}

		if tmplName == "" {
			log.Printf("[middleware] no template for %s (probably redirect)", r.URL.Path)
			return
		}

		if err := ts.RenderTemplate(w, tmplName, data); err != nil {
			httpErr := errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"template render error",
			)
			log.Printf("[middleware] template render failed (%s → %q): %v", r.URL.Path, tmplName, err)
			errormsg.RespondError(w, httpErr)
			return
		}
	}
}

//--------------------------------------------------------------------------------------|

func FormMiddleware(next PageHandler) PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		if r.Method == http.MethodPost {
			if err := r.ParseForm(); err != nil {
				return "", nil, errormsg.HTTPError{
					Code:    http.StatusBadRequest,
					Message: "Invalid form data",
				}
			}
		}
		return next(w, r)
	}
}
