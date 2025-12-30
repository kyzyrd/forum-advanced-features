package admin

import (
	"log"
	"net/http"
	"src/internal/comments"
	"src/internal/middleware"
	"src/internal/models"
	"src/internal/posts"
	"src/internal/utils"
	"src/internal/web"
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
	identity := middleware.GetIdentity(r.Context())
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	postID := utils.ParseInt(r.FormValue("post_id"))
	if err := h.PostsRepo.ApprovePost(r.Context(), postID); err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

//--------------------------------------------------------------------------------------|

// RejectPost handles the administrative rejection of a post.
func (h *Handler) RejectPost(w http.ResponseWriter, r *http.Request) {
	identity := middleware.GetIdentity(r.Context())
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	postID := utils.ParseInt(r.FormValue("post_id"))
	if err := h.PostsRepo.RejectPost(r.Context(), postID); err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

//--------------------------------------------------------------------------------------|

// ApproveComment handles the administrative approval of a comment.
func (h *Handler) ApproveComment(w http.ResponseWriter, r *http.Request) {
	identity := middleware.GetIdentity(r.Context())
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	commentID := utils.ParseInt(r.FormValue("comment_id"))
	if err := h.CommentsRepo.ApproveComment(r.Context(), commentID); err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

//--------------------------------------------------------------------------------------|

// RejectComment handles the administrative rejection of a comment.
func (h *Handler) RejectComment(w http.ResponseWriter, r *http.Request) {
	identity := middleware.GetIdentity(r.Context())
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	commentID := utils.ParseInt(r.FormValue("comment_id"))
	if err := h.CommentsRepo.RejectComment(r.Context(), commentID); err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}
