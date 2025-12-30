package comments

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"

	"src/internal/auth"
	"src/internal/errmsg"
	"src/internal/models"
	"src/internal/posts"
	"src/internal/sessions"
	"src/internal/utils"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|

// CreateCommentHandler handles the creation of a new comment.
func CreateCommentHandler(repo *DBRepo, postsRepo *posts.DBRepo, authRepo *auth.DBRepo, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := utils.GetUserID(r.Context(), r, sm)
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		if err := r.ParseForm(); err != nil {
			http.Error(w, "Invalid form data", http.StatusBadRequest)
			return
		}

		postID, err := strconv.Atoi(r.FormValue("post_id"))
		if err != nil {
			http.Error(w, "Invalid post ID", http.StatusBadRequest)
			return
		}
		body := r.FormValue("body")

		renderForm := func(w http.ResponseWriter, errorMsg, body string, postID, userID int) {
			user, _ := authRepo.GetByID(r.Context(), userID)
			role := models.RoleUser
			if user != nil {
				role = user.Role
			}

			post, err := postsRepo.GetPost(r.Context(), postID, userID)
			if err != nil {
				web.InternalServerError(w, r, ts, err, userID, role)
				return
			}

			commentsList, err := postsRepo.GetPostComments(r.Context(), postID, userID)
			if err != nil {
				web.InternalServerError(w, r, ts, err, userID, role)
				return
			}

			organized := posts.OrganizeComments(commentsList, models.MaxCommentDepth)
			ts.RenderTemplate(w, "post.html", map[string]any{
				"Post":     post,
				"Comments": organized,
				"UserID":   userID,
				"UserRole": role,
				"Error":    errorMsg,
				"Body":     body,
			})
		}

		if err := errmsg.ValidateCommentBody(body); err != nil {
			renderForm(w, err.Error(), body, postID, userID)
			return
		}

		var parentID sql.NullInt64
		if parentIDStr := r.FormValue("parent_id"); parentIDStr != "" {
			p, err := strconv.Atoi(parentIDStr)
			if err == nil {
				parentID = sql.NullInt64{Int64: int64(p), Valid: true}
			}
		}

		if err := repo.CreateComment(r.Context(), userID, postID, body, parentID); err != nil {
			if errors.Is(err, errmsg.ErrCommentDepthExceeded) {
				http.Error(w, "Reply depth limit reached", http.StatusBadRequest)
				return
			}

			if errors.Is(err, errmsg.ErrParentCommentNotFound) {
				http.Error(w, "Parent comment not found", http.StatusBadRequest)
				return
			}

			if errors.Is(err, errmsg.ErrPostNotFound) {
				http.Error(w, "Post not found", http.StatusNotFound)
				return
			}
			user, _ := authRepo.GetByID(r.Context(), userID)
			role := models.RoleUser
			if user != nil {
				role = user.Role
			}
			web.InternalServerError(w, r, ts, err, userID, role)
			return
		}
		http.Redirect(w, r, fmt.Sprintf("/posts/%d", postID), http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

// DeleteCommentHandler handles the deletion of a comment.
func DeleteCommentHandler(repo *DBRepo, authRepo *auth.DBRepo, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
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
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Invalid form data", http.StatusBadRequest)
			return
		}

		commentID, err := strconv.Atoi(r.FormValue("comment_id"))
		if err != nil {
			http.Error(w, "Invalid comment ID", http.StatusBadRequest)
			return
		}

		comment, err := repo.GetComment(r.Context(), commentID)
		if err != nil {
			if errors.Is(err, errmsg.ErrCommentNotFound) {
				web.NotFound(w, r, ts, userID, role)
				return
			}
			web.InternalServerError(w, r, ts, err, userID, role)
			return
		}

		if !utils.CanManageContent(role, userID, comment.UserID) {
			log.Printf("[security] user %d (role %s) attempted to delete comment %d (author %d) without permission", userID, role, commentID, comment.UserID)
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}

		postID, err := repo.DeleteComment(r.Context(), commentID)
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID, role)
			return
		}

		http.Redirect(w, r, fmt.Sprintf("/posts/%d", postID), http.StatusSeeOther)
	}
}
