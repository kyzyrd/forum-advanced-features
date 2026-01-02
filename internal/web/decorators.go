package web

import (
	"errors"
	"forum/internal/models"
	"net/http"
)

//--------------------------------------------------------------------------------------|
// OnlyMethod returns a StatusError if the request method is not the expected one.
//--------------------------------------------------------------------------------------|

func OnlyMethod(method string, h AppHandler) AppHandler {
	return func(w http.ResponseWriter, r *http.Request) error {
		if r.Method != method {
			return StatusError{Code: http.StatusMethodNotAllowed, Err: errors.New("Method not allowed")}
		}
		return h(w, r)
	}
}

//--------------------------------------------------------------------------------------|
// RequireAuth ensures that a user is logged in before proceeding.
//--------------------------------------------------------------------------------------|

func RequireAuth(h AppHandler) AppHandler {
	return func(w http.ResponseWriter, r *http.Request) error {
		identity := models.GetIdentity(r.Context())
		if identity.ID == 0 {
			http.Redirect(w, r, RouteLogin, http.StatusSeeOther)
			return nil
		}
		return h(w, r)
	}
}

//--------------------------------------------------------------------------------------|
// RequireGuest ensures that a user is NOT logged in before proceeding (e.g. for login/register pages).
//--------------------------------------------------------------------------------------|

func RequireGuest(h AppHandler) AppHandler {
	return func(w http.ResponseWriter, r *http.Request) error {
		identity := models.GetIdentity(r.Context())
		if identity.ID != 0 {
			http.Redirect(w, r, RoutePosts, http.StatusSeeOther)
			return nil
		}
		return h(w, r)
	}
}
