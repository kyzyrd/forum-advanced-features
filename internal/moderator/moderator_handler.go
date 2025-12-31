package moderator

import (
	"net/http"
	"forum/internal/middleware"
	"forum/internal/utils"
	"forum/internal/web"
)

//--------------------------------------------------------------------------------------|

type Handler struct {
	Repo      Repository
	Templates *web.TemplateStore
}

//--------------------------------------------------------------------------------------|

// RequestModerator handles the user workflow for requesting a moderator role.
func (h *Handler) RequestModerator(w http.ResponseWriter, r *http.Request) {
	identity := middleware.GetIdentity(r.Context())
	if identity.ID == 0 {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	if r.Method == http.MethodGet {
		h.Templates.RenderTemplate(w, "moderator_request.html", web.LayoutData{
			UserID:   identity.ID,
			UserRole: identity.Role,
			Data:     map[string]any{},
		})
		return
	}

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	err := h.Repo.CreateModRequest(r.Context(), identity.ID)
	if err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	http.Redirect(w, r, "/posts", http.StatusSeeOther)
}

//--------------------------------------------------------------------------------------|

// ReportContent handles HTTP requests to report a post or comment.
func (h *Handler) ReportContent(w http.ResponseWriter, r *http.Request) {
	identity := middleware.GetIdentity(r.Context())

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	targetType := r.FormValue("target_type")
	targetID := utils.ParseInt(r.FormValue("target_id"))
	reason := r.FormValue("reason")
	description := r.FormValue("description")

	err := h.Repo.CreateReport(r.Context(), identity.ID, targetID, targetType, reason, description)
	if err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	redirectURL := r.Header.Get("Referer")
	if redirectURL == "" {
		redirectURL = "/posts"
	}
	http.Redirect(w, r, redirectURL, http.StatusSeeOther)
}
