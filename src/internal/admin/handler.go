package admin

import (
	"net/http"
	"src/internal/models"
	"src/internal/sessions"
	"src/internal/utils"
	"src/internal/web"
	"strconv"
)

//--------------------------------------------------------------------------------------|

// AdminDashboardHandler renders the administrator control panel.
func AdminDashboardHandler(repo *DBRepo, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := utils.GetUserID(r.Context(), r, sm)

		requests, err := repo.GetPendingModRequests(r.Context())
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID, models.RoleAdmin)
			return
		}

		reports, err := repo.GetPendingReports(r.Context())
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID, models.RoleAdmin)
			return
		}

		ts.RenderTemplate(w, "admin_dashboard.html", map[string]any{
			"Requests": requests,
			"Reports":  reports,
			"UserID":   userID,
			"UserRole": models.RoleAdmin,
		})
	}
}

//--------------------------------------------------------------------------------------|

// PromoteUserHandler handles HTTP requests to promote a user to moderator.
func PromoteUserHandler(repo *DBRepo, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := utils.GetUserID(r.Context(), r, sm)
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		userIDStr := r.FormValue("user_id")
		targetUserID, err := strconv.Atoi(userIDStr)
		if err != nil {
			http.Error(w, "Invalid user ID", http.StatusBadRequest)
			return
		}

		err = repo.UpdateUserRole(r.Context(), targetUserID, models.RoleModerator)
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID, models.RoleAdmin)
			return
		}

		http.Redirect(w, r, "/admin", http.StatusSeeOther)
	}
}
