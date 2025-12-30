package admin

import (
	"net/http"
	"src/internal/auth"
	"src/internal/comments"
	"src/internal/models"
	"src/internal/posts"
	"src/internal/sessions"
	"src/internal/utils"
	"src/internal/web"
	"strconv"
)

//--------------------------------------------------------------------------------------|

// AdminDashboardHandler renders the control panel for moderators and administrators.
func AdminDashboardHandler(repo *DBRepo, postsRepo *posts.DBRepo, commentsRepo *comments.DBRepo, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := utils.GetUserID(r.Context(), r, sm)
		authRepo := auth.NewDBRepo(repo.db)
		user, _ := authRepo.GetByID(r.Context(), userID)
		role := models.RoleUser
		if user != nil {
			role = user.Role
		}

		requests, err := repo.GetPendingModRequests(r.Context())
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID, role)
			return
		}

		reports, err := repo.GetPendingReports(r.Context())
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID, role)
			return
		}

		pendingPosts, err := postsRepo.GetPendingPosts(r.Context())
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID, role)
			return
		}

		pendingComments, err := commentsRepo.GetPendingComments(r.Context())
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID, role)
			return
		}

		ts.RenderTemplate(w, "admin_dashboard.html", web.LayoutData{
			UserID:   userID,
			UserRole: role,
			Data: map[string]any{
				"Requests":        requests,
				"Reports":         reports,
				"PendingPosts":    pendingPosts,
				"PendingComments": pendingComments,
			},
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

//--------------------------------------------------------------------------------------|

// ApprovePostHandler handles the administrative approval of a post.
func ApprovePostHandler(postsRepo *posts.DBRepo, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := utils.GetUserID(r.Context(), r, sm)
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		postID, _ := strconv.Atoi(r.FormValue("post_id"))
		if err := postsRepo.ApprovePost(r.Context(), postID); err != nil {
			web.InternalServerError(w, r, ts, err, userID, models.RoleAdmin)
			return
		}

		http.Redirect(w, r, "/admin", http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

// RejectPostHandler handles the administrative rejection of a post.
func RejectPostHandler(postsRepo *posts.DBRepo, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := utils.GetUserID(r.Context(), r, sm)
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		postID, _ := strconv.Atoi(r.FormValue("post_id"))
		if err := postsRepo.RejectPost(r.Context(), postID); err != nil {
			web.InternalServerError(w, r, ts, err, userID, models.RoleAdmin)
			return
		}

		http.Redirect(w, r, "/admin", http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

// ApproveCommentHandler handles the administrative approval of a comment.
func ApproveCommentHandler(commentsRepo *comments.DBRepo, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := utils.GetUserID(r.Context(), r, sm)
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		commentID, _ := strconv.Atoi(r.FormValue("comment_id"))
		if err := commentsRepo.ApproveComment(r.Context(), commentID); err != nil {
			web.InternalServerError(w, r, ts, err, userID, models.RoleAdmin)
			return
		}

		http.Redirect(w, r, "/admin", http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

// RejectCommentHandler handles the administrative rejection of a comment.
func RejectCommentHandler(commentsRepo *comments.DBRepo, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := utils.GetUserID(r.Context(), r, sm)
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		commentID, _ := strconv.Atoi(r.FormValue("comment_id"))
		if err := commentsRepo.RejectComment(r.Context(), commentID); err != nil {
			web.InternalServerError(w, r, ts, err, userID, models.RoleAdmin)
			return
		}

		http.Redirect(w, r, "/admin", http.StatusSeeOther)
	}
}
