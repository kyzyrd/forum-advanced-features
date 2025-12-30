package moderator

import (
	"context"
	"database/sql"
	"net/http"
	"src/internal/auth"
	"src/internal/models"
	"src/internal/sessions"
	"src/internal/utils"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|

// DBRepo handles database operations for the moderator package.
type DBRepo struct {
	db *sql.DB
}

// NewDBRepo creates a new moderator repository.
func NewDBRepo(db *sql.DB) *DBRepo {
	return &DBRepo{db: db}
}

//--------------------------------------------------------------------------------------|

// RequestModeratorHandler handles the user workflow for requesting a moderator role.
func RequestModeratorHandler(db *sql.DB, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := utils.GetUserID(r.Context(), r, sm)
		if userID == 0 {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		authRepo := auth.NewDBRepo(db)
		user, err := authRepo.GetByID(r.Context(), userID)
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID)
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

		repo := NewDBRepo(db)
		err = repo.CreateModRequest(r.Context(), userID)
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID)
			return
		}

		http.Redirect(w, r, "/posts", http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

// CreateModRequest saves a new moderator request to the database.
func (r *DBRepo) CreateModRequest(ctx context.Context, userID int) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO moderator_requests (user_id, status)
		VALUES (?, 'pending')
		ON CONFLICT(user_id) DO UPDATE SET status = 'pending', requested_at = CURRENT_TIMESTAMP`, userID)
	return err
}

//--------------------------------------------------------------------------------------|

// ReportContentHandler handles HTTP requests to report a post or comment.
func ReportContentHandler(db *sql.DB, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := utils.GetUserID(r.Context(), r, sm)

		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		targetType := r.FormValue("target_type")
		targetID := utils.GetIntValue(r.FormValue("target_id"))
		reason := r.FormValue("reason")
		description := r.FormValue("description")

		repo := NewDBRepo(db)
		err := repo.CreateReport(r.Context(), userID, targetID, targetType, reason, description)
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID)
			return
		}

		redirectURL := r.Header.Get("Referer")
		if redirectURL == "" {
			redirectURL = "/posts"
		}
		http.Redirect(w, r, redirectURL, http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

// CreateReport saves a content report to the database.
func (r *DBRepo) CreateReport(ctx context.Context, reporterID, targetID int, targetType, reason, description string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO reports (reporter_id, target_type, target_id, reason, description, status)
		VALUES (?, ?, ?, ?, ?, 'pending')`, reporterID, targetType, targetID, reason, description)
	return err
}
