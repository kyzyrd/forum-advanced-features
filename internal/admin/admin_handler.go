package admin

import (
	"context"
	"log"
	"net/http"
	"forum/internal/comments"
	"forum/internal/middleware"
	"forum/internal/models"
	"forum/internal/posts"
	"forum/internal/utils"
	"forum/internal/web"
)

//--------------------------------------------------------------------------------------|

type Handler struct {
	Repo         Repository
	PostsRepo    posts.Repository
	CommentsRepo comments.Repository
	Templates    *web.TemplateStore
}

//--------------------------------------------------------------------------------------|

// Dashboard renders the control panel for moderators and administrators.
func (h *Handler) Dashboard(w http.ResponseWriter, r *http.Request) {
	identity := middleware.GetIdentity(r.Context())

	requests, err := h.Repo.GetPendingModRequests(r.Context())
	if err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	reports, err := h.Repo.GetPendingReports(r.Context())
	if err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	pendingPosts, err := h.PostsRepo.GetPendingPosts(r.Context())
	if err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	pendingComments, err := h.CommentsRepo.GetPendingComments(r.Context())
	if err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	h.Templates.RenderTemplate(w, "admin_dashboard.html", web.LayoutData{
		UserID:   identity.ID,
		UserRole: identity.Role,
		Data: map[string]any{
			"Requests":        requests,
			"Reports":         reports,
			"PendingPosts":    pendingPosts,
			"PendingComments": pendingComments,
		},
	})
}

//--------------------------------------------------------------------------------------|

// PromoteUser handles HTTP requests to promote a user to moderator.
func (h *Handler) PromoteUser(w http.ResponseWriter, r *http.Request) {
	identity := middleware.GetIdentity(r.Context())
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	targetUserID := utils.ParseInt(r.FormValue("user_id"))
	if targetUserID == 0 {
		http.Error(w, "Invalid user ID", http.StatusBadRequest)
		return
	}

	err := h.Repo.UpdateUserRole(r.Context(), targetUserID, models.RoleModerator)
	if err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	if err := h.Repo.ResolveModRequest(r.Context(), targetUserID, models.StatusApproved); err != nil {
		log.Printf("[warning] failed to resolve mod request for user %d: %v", targetUserID, err)
	}

	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

//--------------------------------------------------------------------------------------|

// ApprovePost handles the administrative approval of a post.
func (h *Handler) ApprovePost(w http.ResponseWriter, r *http.Request) {
	h.handleContentStatus(w, r, "post_id", h.PostsRepo.ApprovePost)
}

//--------------------------------------------------------------------------------------|

// RejectPost handles the administrative rejection of a post.
func (h *Handler) RejectPost(w http.ResponseWriter, r *http.Request) {
	h.handleContentStatus(w, r, "post_id", h.PostsRepo.RejectPost)
}

//--------------------------------------------------------------------------------------|

// ApproveComment handles the administrative approval of a comment.
func (h *Handler) ApproveComment(w http.ResponseWriter, r *http.Request) {
	h.handleContentStatus(w, r, "comment_id", h.CommentsRepo.ApproveComment)
}

//--------------------------------------------------------------------------------------|

// RejectComment handles the administrative rejection of a comment.
func (h *Handler) RejectComment(w http.ResponseWriter, r *http.Request) {
	h.handleContentStatus(w, r, "comment_id", h.CommentsRepo.RejectComment)
}

//--------------------------------------------------------------------------------------|

// ResolveReport handles the resolution of a content report.
func (h *Handler) ResolveReport(w http.ResponseWriter, r *http.Request) {
	identity := middleware.GetIdentity(r.Context())
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	reportID := utils.ParseInt(r.FormValue("report_id"))
	action := r.FormValue("action") // "accept" or "dismiss"

	if reportID == 0 {
		http.Error(w, "Invalid report ID", http.StatusBadRequest)
		return
	}

	status := models.ReportStatusDismissed
	if action == "accept" {
		status = models.ReportStatusResolved

		// If accepted, we should also reject the reported content
		targetType := r.FormValue("target_type")
		targetID := utils.ParseInt(r.FormValue("target_id"))

		if targetType == models.TargetPost {
			if err := h.PostsRepo.RejectPost(r.Context(), targetID); err != nil {
				log.Printf("[error] failed to reject post %d after report acceptance: %v", targetID, err)
			}
		} else if targetType == models.TargetComment {
			if err := h.CommentsRepo.RejectComment(r.Context(), targetID); err != nil {
				log.Printf("[error] failed to reject comment %d after report acceptance: %v", targetID, err)
			}
		}
	}

	if err := h.Repo.ResolveReport(r.Context(), reportID, status); err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

//--------------------------------------------------------------------------------------|

func (h *Handler) handleContentStatus(w http.ResponseWriter, r *http.Request, idParam string, action func(context.Context, int) error) {
	identity := middleware.GetIdentity(r.Context())
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	id := utils.ParseInt(r.FormValue(idParam))
	if err := action(r.Context(), id); err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}
