package moderator

import (
	"net/http"
	"src/internal/auth"
	"src/internal/models"
	"src/internal/sessions"
	"src/internal/utils"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|

// RequestModeratorHandler handles the user workflow for requesting a moderator role.
func RequestModeratorHandler(repo *DBRepo, authRepo *auth.DBRepo, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := utils.GetUserID(r.Context(), r, sm)
		if userID == 0 {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		user, err := authRepo.GetByID(r.Context(), userID)
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID, models.RoleUser)
			return
		}

		role := models.RoleUser
		if user != nil {
			role = user.Role
		}

		if r.Method == http.MethodGet {
			ts.RenderTemplate(w, "moderator_request.html", map[string]any{
				"UserID":   userID,
				"UserRole": role,
			})
			return
		}

		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		err = repo.CreateModRequest(r.Context(), userID)
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID, role)
			return
		}

		http.Redirect(w, r, "/posts", http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

// ReportContentHandler handles HTTP requests to report a post or comment.
func ReportContentHandler(repo *DBRepo, authRepo *auth.DBRepo, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := utils.GetUserID(r.Context(), r, sm)
		user, _ := authRepo.GetByID(r.Context(), userID)
		role := models.RoleUser
		if user != nil {
			role = user.Role
		}

		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		targetType := r.FormValue("target_type")
		targetID := utils.GetIntValue(r.FormValue("target_id"))
		reason := r.FormValue("reason")
		description := r.FormValue("description")

		err := repo.CreateReport(r.Context(), userID, targetID, targetType, reason, description)
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID, role)
			return
		}

		redirectURL := r.Header.Get("Referer")
		if redirectURL == "" {
			redirectURL = "/posts"
		}
		http.Redirect(w, r, redirectURL, http.StatusSeeOther)
	}
}
