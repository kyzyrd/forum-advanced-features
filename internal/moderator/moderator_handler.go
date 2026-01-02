// Package moderator provides functionality for handling moderator requests
// and managing moderator-specific features.
package moderator

import (
	"errors"
	"forum/internal/models"
	"forum/internal/utils"
	"forum/internal/web"
	"net/http"
)

//--------------------------------------------------------------------------------------|

type Handler struct {
	Repo      Repository
	Templates *web.TemplateStore
}

//--------------------------------------------------------------------------------------|

func (h *Handler) RequestModerator(w http.ResponseWriter, r *http.Request) error {
	identity := models.GetIdentity(r.Context())
	if identity.ID == 0 {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return nil
	}

	if r.Method == http.MethodGet {
		h.Templates.RenderTemplate(w, "moderator_request.html", web.LayoutData{
			UserID:   identity.ID,
			UserRole: identity.Role,
			Data:     map[string]any{},
		})
		return nil
	}

	if r.Method != http.MethodPost {
		return web.StatusError{Code: http.StatusMethodNotAllowed, Err: errors.New("Method not allowed")}
	}

	err := h.Repo.CreateModRequest(r.Context(), identity.ID)
	if err != nil {
		return err
	}

	http.Redirect(w, r, "/posts", http.StatusSeeOther)
	return nil
}

//--------------------------------------------------------------------------------------|

func (h *Handler) ReportContent(w http.ResponseWriter, r *http.Request) error {
	identity := models.GetIdentity(r.Context())

	if r.Method != http.MethodPost {
		return web.StatusError{Code: http.StatusMethodNotAllowed, Err: errors.New("Method not allowed")}
	}

	targetType := r.FormValue("target_type")
	targetID := utils.ParseInt(r.FormValue("target_id"))
	reason := r.FormValue("reason")
	description := r.FormValue("description")

	err := h.Repo.CreateReport(r.Context(), identity.ID, targetID, targetType, reason, description)
	if err != nil {
		return err
	}

	redirectURL := r.Header.Get("Referer")
	if redirectURL == "" {
		redirectURL = "/posts"
	}
	http.Redirect(w, r, redirectURL, http.StatusSeeOther)
	return nil
}
