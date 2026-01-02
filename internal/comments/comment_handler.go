// Package comments provides functionality for creating, managing,
// and moderating user comments with support for nested replies
// and depth limitations.
package comments

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"

	"forum/internal/auth"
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

// Create handles the creation of a new comment on a post.
// Validates the comment body, checks for parent comment depth limits,
// and automatically approves comments from privileged users (moderators/admins).
// Returns StatusError for validation failures or method not allowed.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) error {
	identity := models.GetIdentity(r.Context())
	if r.Method != http.MethodPost {
		return web.StatusError{Code: http.StatusMethodNotAllowed, Err: errors.New("Method not allowed")}
	}

	if err := r.ParseForm(); err != nil {
		return web.StatusError{Code: http.StatusBadRequest, Err: errors.New("Invalid form data")}
	}

	postID := utils.ParseInt(r.FormValue("post_id"))
	if postID == 0 {
		return web.StatusError{Code: http.StatusBadRequest, Err: errors.New("Invalid post ID")}
	}
	body := r.FormValue("body")

	if err := validator.ValidateCommentBody(body); err != nil {
		h.renderPostWithCommentError(w, identity, postID, body, err.Error())
		return nil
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
			return web.StatusError{Code: http.StatusBadRequest, Err: errors.New("Reply depth limit reached")}
		}
		if errors.Is(err, models.ErrParentCommentNotFound) {
			return web.StatusError{Code: http.StatusBadRequest, Err: errors.New("Parent comment not found")}
		}
		if errors.Is(err, models.ErrForeignKeyConstraint) {
			return web.StatusError{Code: http.StatusNotFound, Err: models.ErrPostNotFound}
		}
		return err
	}

	// Create notification for the post author
	post, err := h.PostsRepo.GetPost(r.Context(), postID, 0)
	if err == nil && post.UserID > 0 {
		h.NotificationsRepo.CreateNotification(r.Context(), post.UserID, identity.ID, models.TargetPost, postID, models.NotificationTypeComment)
	}

	http.Redirect(w, r, fmt.Sprintf("/posts/%d", postID), http.StatusSeeOther)
	return nil
}

//--------------------------------------------------------------------------------------|

// Delete handles the deletion of a comment.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) error {
	identity := models.GetIdentity(r.Context())
	if r.Method != http.MethodPost {
		return web.StatusError{Code: http.StatusMethodNotAllowed, Err: errors.New("Method not allowed")}
	}
	if err := r.ParseForm(); err != nil {
		return web.StatusError{Code: http.StatusBadRequest, Err: errors.New("Invalid form data")}
	}

	commentID := utils.ParseInt(r.FormValue("comment_id"))
	if commentID == 0 {
		return web.StatusError{Code: http.StatusBadRequest, Err: errors.New("Invalid comment ID")}
	}

	comment, err := h.Repo.GetComment(r.Context(), commentID)
	if err != nil {
		return err
	}

	if !auth.CanManageContent(identity, comment.UserID) {
		log.Printf("[security] user %d (role %s) attempted to delete comment %d (author %d) without permission", identity.ID, identity.Role, commentID, comment.UserID)
		return web.StatusError{Code: http.StatusForbidden, Err: errors.New("Forbidden")}
	}

	postID, err := h.Repo.DeleteComment(r.Context(), commentID)
	if err != nil {
		return err
	}

	http.Redirect(w, r, fmt.Sprintf("/posts/%d", postID), http.StatusSeeOther)
	return nil
}

//--------------------------------------------------------------------------------------|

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
