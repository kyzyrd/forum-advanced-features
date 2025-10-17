package middleware

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"src/internal/errormsg"
	"src/internal/utils"
	"src/internal/web"
	"strings"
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
			ct := r.Header.Get("Content-Type")
			if strings.HasPrefix(ct, "forum/x-www-form-urlencoded") {
				if err := r.ParseForm(); err != nil {
					return "", nil, errormsg.HTTPError{
						Code:    http.StatusBadRequest,
						Message: "Invalid form data",
					}
				}
			} else if strings.HasPrefix(ct, "forum/json") {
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

//--------------------------------------------------------------------------------------|

func ParseRequestBody(r *http.Request, dst any) error {
	contentType := r.Header.Get("Content-Type")
	if strings.HasPrefix(contentType, "application/json") {
		dec := json.NewDecoder(r.Body)
		return dec.Decode(dst)
	}
	if strings.HasPrefix(contentType, "application/x-www-form-urlencoded") ||
		strings.HasPrefix(contentType, "multipart/form-data") {
		if err := r.ParseForm(); err != nil {
			return err
		}
		// Map form values to dst manually or via a helper
		return utils.MapFormValues(r.Form, dst)
	}
	return fmt.Errorf("unsupported content type: %s", contentType)
}
