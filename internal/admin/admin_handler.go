// Package admin provides administrative functionality for managing
// the forum including content moderation, user role management,
// and handling moderator requests.
package admin

import (
	"context"
	"errors"
	"forum/internal/comments"
	"forum/internal/models"
	"forum/internal/posts"
	"forum/internal/utils"
	"forum/internal/web"
	"log"
	"net/http"
)

//--------------------------------------------------------------------------------------|

type Handler struct {
	Repo         Repository
	PostsRepo    posts.Repository
	CommentsRepo comments.Repository
	Templates    *web.TemplateStore
}

//--------------------------------------------------------------------------------------|

func (h *Handler) Dashboard(w http.ResponseWriter, r *http.Request) error {
	identity := models.GetIdentity(r.Context())

	requests, err := h.Repo.GetPendingModRequests(r.Context())
	if err != nil {
		return err
	}

	reports, err := h.Repo.GetPendingReports(r.Context())
	if err != nil {
		return err
	}

	pendingPosts, err := h.PostsRepo.GetPendingPosts(r.Context())
	if err != nil {
		return err
	}

	pendingComments, err := h.CommentsRepo.GetPendingComments(r.Context())
	if err != nil {
		return err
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
	return nil
}

//--------------------------------------------------------------------------------------|

func (h *Handler) PromoteUser(w http.ResponseWriter, r *http.Request) error {
	if r.Method != http.MethodPost {
		return web.StatusError{Code: http.StatusMethodNotAllowed, Err: errors.New("Method not allowed")}
	}

	targetUserID := utils.ParseInt(r.FormValue("user_id"))
	if targetUserID == 0 {
		return web.StatusError{Code: http.StatusBadRequest, Err: errors.New("Invalid user ID")}
	}

	err := h.Repo.UpdateUserRole(r.Context(), targetUserID, models.RoleModerator)
	if err != nil {
		return err
	}

	if err := h.Repo.ResolveModRequest(r.Context(), targetUserID, models.StatusApproved); err != nil {
		log.Printf("[warning] failed to resolve mod request for user %d: %v", targetUserID, err)
	}

	http.Redirect(w, r, "/admin", http.StatusSeeOther)
	return nil
}

//--------------------------------------------------------------------------------------|

func (h *Handler) ApprovePost(w http.ResponseWriter, r *http.Request) error {
	return h.handleContentStatus(w, r, "post_id", h.PostsRepo.ApprovePost)
}

func (h *Handler) RejectPost(w http.ResponseWriter, r *http.Request) error {
	return h.handleContentStatus(w, r, "post_id", h.PostsRepo.RejectPost)
}

func (h *Handler) ApproveComment(w http.ResponseWriter, r *http.Request) error {
	return h.handleContentStatus(w, r, "comment_id", h.CommentsRepo.ApproveComment)
}

func (h *Handler) RejectComment(w http.ResponseWriter, r *http.Request) error {
	return h.handleContentStatus(w, r, "comment_id", h.CommentsRepo.RejectComment)
}

//--------------------------------------------------------------------------------------|

func (h *Handler) ResolveReport(w http.ResponseWriter, r *http.Request) error {
	if r.Method != http.MethodPost {
		return web.StatusError{Code: http.StatusMethodNotAllowed, Err: errors.New("Method not allowed")}
	}

	reportID := utils.ParseInt(r.FormValue("report_id"))
	action := r.FormValue("action") // "accept" or "dismiss"

	if reportID == 0 {
		return web.StatusError{Code: http.StatusBadRequest, Err: errors.New("Invalid report ID")}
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
		return err
	}

	http.Redirect(w, r, "/admin", http.StatusSeeOther)
	return nil
}

//--------------------------------------------------------------------------------------|

func (h *Handler) handleContentStatus(w http.ResponseWriter, r *http.Request, idParam string, action func(context.Context, int) error) error {
	if r.Method != http.MethodPost {
		return web.StatusError{Code: http.StatusMethodNotAllowed, Err: errors.New("Method not allowed")}
	}

	id := utils.ParseInt(r.FormValue(idParam))
	if err := action(r.Context(), id); err != nil {
		return err
	}

	http.Redirect(w, r, "/admin", http.StatusSeeOther)
	return nil
}
