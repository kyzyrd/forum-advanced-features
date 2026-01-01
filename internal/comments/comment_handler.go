package comments

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"

	"forum/internal/auth"
	"forum/internal/middleware"
	"forum/internal/models"
	"forum/internal/notifications"
	"forum/internal/posts"
	"forum/internal/utils"
	"forum/internal/validator"
	"forum/internal/web"
)

//--------------------------------------------------------------------------------------|

type Handler struct {
	Repo              Repository
	PostsRepo         posts.Repository
	NotificationsRepo notifications.Repository
	Templates         *web.TemplateStore
}

//--------------------------------------------------------------------------------------|

// Create handles the creation of a new comment.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	identity := middleware.GetIdentity(r.Context())
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	postID := utils.ParseInt(r.FormValue("post_id"))
	if postID == 0 {
		http.Error(w, "Invalid post ID", http.StatusBadRequest)
		return
	}
	body := r.FormValue("body")

	if err := validator.ValidateCommentBody(body); err != nil {
		h.renderPostWithCommentError(w, identity, postID, body, err.Error())
		return
	}

	var parentID sql.NullInt64
	if parentIDStr := r.FormValue("parent_id"); parentIDStr != "" {
		if p := utils.ParseInt(parentIDStr); p != 0 {
			parentID = sql.NullInt64{Int64: int64(p), Valid: true}
		}
	}

	isPrivileged := identity.Role == models.RoleModerator || identity.Role == models.RoleAdmin
	if err := h.Repo.CreateComment(r.Context(), identity.ID, postID, isPrivileged, body, parentID); err != nil {
		if errors.Is(err, validator.ErrCommentDepthExceeded) {
			http.Error(w, "Reply depth limit reached", http.StatusBadRequest)
			return
		}

		if errors.Is(err, models.ErrParentCommentNotFound) {
			http.Error(w, "Parent comment not found", http.StatusBadRequest)
			return
		}

		if errors.Is(err, models.ErrPostNotFound) {
			http.Error(w, "Post not found", http.StatusNotFound)
			return
		}
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	// Create notification for the post author
	post, err := h.PostsRepo.GetPost(r.Context(), postID, 0)
	if err == nil && post.UserID > 0 {
		h.NotificationsRepo.CreateNotification(r.Context(), post.UserID, identity.ID, models.TargetPost, postID, models.NotificationTypeComment)
	}

	http.Redirect(w, r, fmt.Sprintf("/posts/%d", postID), http.StatusSeeOther)
}

//--------------------------------------------------------------------------------------|

// Delete handles the deletion of a comment.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	identity := middleware.GetIdentity(r.Context())
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	commentID := utils.ParseInt(r.FormValue("comment_id"))
	if commentID == 0 {
		http.Error(w, "Invalid comment ID", http.StatusBadRequest)
		return
	}

	comment, err := h.Repo.GetComment(r.Context(), commentID)
	if err != nil {
		if errors.Is(err, models.ErrCommentNotFound) {
			web.NotFound(w, r, h.Templates, identity)
			return
		}
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	if !auth.CanManageContent(identity, comment.UserID) {
		log.Printf("[security] user %d (role %s) attempted to delete comment %d (author %d) without permission", identity.ID, identity.Role, commentID, comment.UserID)
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	postID, err := h.Repo.DeleteComment(r.Context(), commentID)
	if err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	http.Redirect(w, r, fmt.Sprintf("/posts/%d", postID), http.StatusSeeOther)
}
func (h *Handler) renderPostWithCommentError(w http.ResponseWriter, identity *models.UserIdentity, postID int, body, errorMsg string) {
	ctx := context.Background()
	post, err := h.PostsRepo.GetPost(ctx, postID, identity.ID)
	if err != nil {
		log.Printf("Template error: failed to get post: %v", err)
		return
	}

	commentsList, err := h.PostsRepo.GetPostComments(ctx, postID, identity.ID, identity.Role)
	if err != nil {
		log.Printf("Template error: failed to get comments: %v", err)
		return
	}

	organized := models.OrganizeComments(commentsList, models.MaxCommentDepth)
	h.Templates.RenderTemplate(w, "post.html", web.LayoutData{
		UserID:   identity.ID,
		UserRole: identity.Role,
		Data: map[string]any{
			"Post":     post,
			"Comments": organized,
			"Error":    errorMsg,
			"Body":     body,
		},
	})
}
