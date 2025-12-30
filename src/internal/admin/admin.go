package admin

import (
	"context"
	"database/sql"
	"net/http"
	"src/internal/models"
	"src/internal/sessions"
	"src/internal/utils"
	"src/internal/web"
	"strconv"
)

//--------------------------------------------------------------------------------------|

// DBRepo handles database operations for the admin package.
type DBRepo struct {
	db *sql.DB
}

// NewDBRepo creates a new administrative repository.
func NewDBRepo(db *sql.DB) *DBRepo {
	return &DBRepo{db: db}
}

//--------------------------------------------------------------------------------------|

// AdminDashboardHandler renders the administrator control panel.
func AdminDashboardHandler(db *sql.DB, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := utils.GetUserID(r.Context(), r, sm)
		repo := NewDBRepo(db)

		requests, err := repo.GetPendingModRequests(r.Context())
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID)
			return
		}

		reports, err := repo.GetPendingReports(r.Context())
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID)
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

// GetPendingModRequests retrieves all moderator requests with a 'pending' status.
func (r *DBRepo) GetPendingModRequests(ctx context.Context) ([]models.ModeratorRequest, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT mr.id, mr.user_id, u.username, mr.status, mr.requested_at
		FROM moderator_requests mr
		JOIN users u ON u.id = mr.user_id
		WHERE mr.status = 'pending'
		ORDER BY mr.requested_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var requests []models.ModeratorRequest
	for rows.Next() {
		var mr models.ModeratorRequest
		if err := rows.Scan(&mr.ID, &mr.UserID, &mr.Username, &mr.Status, &mr.RequestedAt); err != nil {
			return nil, err
		}
		requests = append(requests, mr)
	}
	return requests, nil
}

//--------------------------------------------------------------------------------------|

// GetPendingReports retrieves all content reports with a 'pending' status.
func (r *DBRepo) GetPendingReports(ctx context.Context) ([]models.Report, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT re.id, re.reporter_id, u.username, re.target_type, re.target_id, re.reason, re.description, re.status, re.created_at
		FROM reports re
		JOIN users u ON u.id = re.reporter_id
		WHERE re.status = 'pending'
		ORDER BY re.created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var reports []models.Report
	for rows.Next() {
		var re models.Report
		if err := rows.Scan(&re.ID, &re.ReporterID, &re.ReporterName, &re.TargetType, &re.TargetID, &re.Reason, &re.Description, &re.Status, &re.CreatedAt); err != nil {
			return nil, err
		}
		reports = append(reports, re)
	}
	return reports, nil
}

//--------------------------------------------------------------------------------------|

// PromoteUserHandler handles HTTP requests to promote a user to moderator.
func PromoteUserHandler(db *sql.DB, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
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

		repo := NewDBRepo(db)
		err = repo.UpdateUserRole(r.Context(), targetUserID, models.RoleModerator)
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID)
			return
		}

		http.Redirect(w, r, "/admin", http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

// UpdateUserRole updates the role of a user in the database.
func (r *DBRepo) UpdateUserRole(ctx context.Context, userID int, role string) error {
	_, err := r.db.ExecContext(ctx, "UPDATE users SET role = ? WHERE id = ?", role, userID)
	return err
}
