// Package posts provides functionality for creating, editing, deleting,
// and managing forum posts with support for categories, likes/dislikes,
// and content moderation.
package posts

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"

	"forum/internal/auth"
	"forum/internal/categories"
	"forum/internal/models"
	"forum/internal/notifications"
	"forum/internal/utils"
	"forum/internal/validator"
	"forum/internal/web"
)

//--------------------------------------------------------------------------------------|

type Handler struct {
	Repo              Repository
	CategoriesRepo    categories.Repository
	NotificationsRepo notifications.Repository
	Templates         *web.TemplateStore
}

//--------------------------------------------------------------------------------------|
// GetPosts retrieves a paginated list of posts with optional filtering by category and status.
// Supports filtering by 'liked', 'created', or 'all' posts for the current user.
// Returns posts with associated categories and like/dislike counts.
//--------------------------------------------------------------------------------------|

func (h *Handler) GetPosts(w http.ResponseWriter, r *http.Request) error {
	identity := models.GetIdentity(r.Context())
	limit, offset := web.GetLimitOffset(r)
	categoryIDs := parseCategoryIDs(r.URL.Query()["categories"])
	if singleID := utils.ParseInt(r.URL.Query().Get("category")); singleID != 0 {
		found := false
		for _, id := range categoryIDs {
			if id == singleID {
				found = true
				break
			}
		}
		if !found {
			categoryIDs = append(categoryIDs, singleID)
		}
	}
	filter := r.URL.Query().Get("filter")

	posts, err := h.Repo.GetPosts(r.Context(), identity.ID, identity.Role, categoryIDs, filter, limit, offset)
	if err != nil {
		return err
	}

	categoriesList, err := h.CategoriesRepo.GetCategories(r.Context())
	if err != nil {
		return err
	}

	selectedCatsMap := make(map[int]bool)
	for _, id := range categoryIDs {
		selectedCatsMap[id] = true
	}

	h.Templates.RenderTemplate(w, "posts.html", web.LayoutData{
		UserID:   identity.ID,
		UserRole: identity.Role,
		Data: map[string]any{
			"Posts":            posts,
			"Categories":       categoriesList,
			"FilterCategories": selectedCatsMap,
			"FilterType":       filter,
			"UserID":           identity.ID,
		},
	})
	return nil
}

//--------------------------------------------------------------------------------------|
// GetPost retrieves a single post by ID along with its comments.
// Comments are organized hierarchically with depth limitations.
// Returns 404 if the post is not found.
//--------------------------------------------------------------------------------------|

func (h *Handler) GetPost(w http.ResponseWriter, r *http.Request) error {
	postID, err := web.ExtractIDFromPath(r.URL.Path, web.SegmentPost)
	if err != nil {
		return web.StatusError{Code: http.StatusBadRequest, Err: errors.New("Invalid post ID")}
	}

	identity := models.GetIdentity(r.Context())

	post, err := h.Repo.GetPost(r.Context(), postID, identity.ID)

	if err != nil {
		return err
	}

	commentsList, err := h.Repo.GetPostComments(r.Context(), postID, identity.ID, identity.Role)
	if err != nil {
		return err
	}

	organizedComments := models.OrganizeComments(commentsList, models.MaxCommentDepth)
	_ = h.Templates.RenderTemplate(w, web.TemplatePost, web.LayoutData{
		UserID:   identity.ID,
		UserRole: identity.Role,
		Data: map[string]any{
			"Post":     post,
			"Comments": organizedComments,
		},
	})
	return nil
}

//--------------------------------------------------------------------------------------|

func (h *Handler) CreatePost(w http.ResponseWriter, r *http.Request) error {
	identity := models.GetIdentity(r.Context())

	if r.Method == http.MethodGet {
		h.renderPostForm(w, identity, "", "", "", nil)
		return nil
	}

	err := r.ParseMultipartForm(32 << 20)
	if err != nil && !errors.Is(err, http.ErrNotMultipart) {
		return web.StatusError{Code: http.StatusBadRequest, Err: errors.New("Invalid form data")}
	}

	title := r.FormValue("title")
	body := r.FormValue("body")
	categoryIDs := parseCategoryIDs(r.Form["category_ids"])

	if err := validator.ValidatePostTitle(title); err != nil {
		h.renderPostForm(w, identity, err.Error(), title, body, categoryIDs)
		return nil
	}
	if err := validator.ValidatePostBody(body); err != nil {
		h.renderPostForm(w, identity, err.Error(), title, body, categoryIDs)
		return nil
	}

	imageURL, err := web.HandleImageUpload(r, identity.ID)
	if err != nil {
		if errors.Is(err, http.ErrMissingFile) {
			// No file uploaded, that's fine
		} else if errors.Is(err, validator.ErrImageTooBig) || errors.Is(err, validator.ErrInvalidImageFormat) {
			h.renderPostForm(w, identity, err.Error(), title, body, categoryIDs)
			return nil
		} else {
			return err
		}
	}

	isPrivileged := identity.Role == models.RoleModerator || identity.Role == models.RoleAdmin
	post, err := h.Repo.CreatePost(r.Context(), identity.ID, isPrivileged, title, body, categoryIDs, imageURL)
	if err != nil {
		return err
	}

	http.Redirect(w, r, fmt.Sprintf("%s/%d", web.RoutePosts, post.ID), http.StatusSeeOther)
	return nil
}

//--------------------------------------------------------------------------------------|

func (h *Handler) EditPost(w http.ResponseWriter, r *http.Request) error {
	identity := models.GetIdentity(r.Context())

	postID, err := web.ExtractIDFromPath(r.URL.Path, web.SegmentPostEdit)
	if err != nil {
		return web.StatusError{Code: http.StatusBadRequest, Err: errors.New("Invalid post ID")}
	}

	post, err := h.Repo.GetPost(r.Context(), postID, identity.ID)
	if err != nil {
		return err
	}

	if post.UserID != identity.ID {
		return web.StatusError{Code: http.StatusForbidden, Err: errors.New("Forbidden: You do not own this post")}
	}

	if r.Method == http.MethodGet {
		return h.handleEditPostGET(w, r, post, identity)
	}

	return h.handleEditPostPOST(w, r, post, identity)
}

//--------------------------------------------------------------------------------------|

func (h *Handler) handleEditPostGET(w http.ResponseWriter, r *http.Request, post *models.Post, identity *models.UserIdentity) error {
	categoriesList, err := h.CategoriesRepo.GetCategories(r.Context())
	if err != nil {
		return err
	}

	selectedCategories := make(map[int]bool)
	for _, c := range post.Categories {
		selectedCategories[c.ID] = true
	}

	h.Templates.RenderTemplate(w, "edit_post.html", web.LayoutData{
		UserID:   identity.ID,
		UserRole: identity.Role,
		Data: map[string]any{
			"Post":               post,
			"Categories":         categoriesList,
			"SelectedCategories": selectedCategories,
		},
	})
	return nil
}

//--------------------------------------------------------------------------------------|

func (h *Handler) handleEditPostPOST(w http.ResponseWriter, r *http.Request, post *models.Post, identity *models.UserIdentity) error {
	if err := r.ParseForm(); err != nil {
		return web.StatusError{Code: http.StatusBadRequest, Err: errors.New("Invalid form data")}
	}

	title := r.FormValue("title")
	body := r.FormValue("body")
	categoryIDs := parseCategoryIDs(r.Form["category_ids"])

	if err := validator.ValidatePostTitle(title); err != nil {
		h.renderEditForm(w, identity, post, err.Error(), title, body, categoryIDs)
		return nil
	}
	if err := validator.ValidatePostBody(body); err != nil {
		h.renderEditForm(w, identity, post, err.Error(), title, body, categoryIDs)
		return nil
	}

	if err := h.Repo.UpdatePost(r.Context(), post.ID, title, body, categoryIDs); err != nil {
		return err
	}

	http.Redirect(w, r, fmt.Sprintf("%s/%d", web.RoutePosts, post.ID), http.StatusSeeOther)
	return nil
}

//--------------------------------------------------------------------------------------|
// DeletePost handles the deletion of a post.
//--------------------------------------------------------------------------------------|

func (h *Handler) DeletePost(w http.ResponseWriter, r *http.Request) error {
	identity := models.GetIdentity(r.Context())

	if err := r.ParseForm(); err != nil {
		return web.StatusError{Code: http.StatusBadRequest, Err: errors.New("Invalid form data")}
	}

	postID := utils.ParseInt(r.FormValue("post_id"))
	if postID == 0 {
		return web.StatusError{Code: http.StatusBadRequest, Err: errors.New("Invalid post ID")}
	}

	post, err := h.Repo.GetPost(r.Context(), postID, 0)
	if err != nil {
		return err
	}

	if !auth.CanManageContent(identity, post.UserID) {
		log.Printf("[security] user %d (role %s) attempted to delete post %d (author %d) without permission", identity.ID, identity.Role, postID, post.UserID)
		return web.StatusError{Code: http.StatusForbidden, Err: errors.New("Forbidden")}
	}

	if err := h.Repo.DeletePost(r.Context(), postID); err != nil {
		return err
	}
	http.Redirect(w, r, web.RoutePosts, http.StatusSeeOther)
	return nil
}

//--------------------------------------------------------------------------------------|
// Like handles voting (like/dislike) on posts and comments.
//--------------------------------------------------------------------------------------|

func (h *Handler) Like(w http.ResponseWriter, r *http.Request) error {
	identity := models.GetIdentity(r.Context())

	if err := r.ParseForm(); err != nil {
		return web.StatusError{Code: http.StatusBadRequest, Err: errors.New("Invalid form data")}
	}

	targetID := utils.ParseInt(r.FormValue("target_id"))
	if targetID == 0 {
		return web.StatusError{Code: http.StatusBadRequest, Err: errors.New("Invalid target ID")}
	}
	targetType := r.FormValue("target_type")
	value := utils.ParseInt(r.FormValue("value"))

	if value != 1 && value != -1 && value != 0 {
		return web.StatusError{Code: http.StatusBadRequest, Err: errors.New("Invalid vote value")}
	}

	if targetType != "post" && targetType != "comment" {
		return web.StatusError{Code: http.StatusBadRequest, Err: errors.New("Invalid target type")}
	}

	if err := h.Repo.Vote(r.Context(), identity.ID, targetID, targetType, value); err != nil {
		return err
	}

	if value != 0 {
		authorID, err := h.Repo.GetTargetAuthor(r.Context(), targetID, targetType)
		if err == nil && authorID > 0 {
			notifType := models.NotificationTypeLike
			if value == -1 {
				notifType = models.NotificationTypeDislike
			}
			h.NotificationsRepo.CreateNotification(r.Context(), authorID, identity.ID, targetType, targetID, notifType)
		}
	}

	postID, err := h.Repo.GetParentPostID(r.Context(), targetID, targetType)
	redirectURL := web.RoutePosts
	if err == nil {
		redirectURL = fmt.Sprintf("%s/%d", web.RoutePosts, postID)
	}

	http.Redirect(w, r, redirectURL, http.StatusSeeOther)
	return nil
}

//--------------------------------------------------------------------------------------|

func (h *Handler) renderPostForm(w http.ResponseWriter, identity *models.UserIdentity, errorMsg, title, body string, categoryIDs []int) {
	categoriesList, err := h.CategoriesRepo.GetCategories(context.Background())
	if err != nil {
		log.Printf("Template error: failed to get categories: %v", err)
	}

	selectedCategories := make(map[int]bool)
	for _, id := range categoryIDs {
		selectedCategories[id] = true
	}

	_ = h.Templates.RenderTemplate(w, web.TemplatePostCreate, web.LayoutData{
		UserID:   identity.ID,
		UserRole: identity.Role,
		Data: map[string]any{
			"Error":              errorMsg,
			"Categories":         categoriesList,
			"Title":              title,
			"Body":               body,
			"SelectedCategories": selectedCategories,
		},
	})
}

//--------------------------------------------------------------------------------------|

func (h *Handler) renderEditForm(w http.ResponseWriter, identity *models.UserIdentity, post *models.Post, errorMsg, title, body string, categoryIDs []int) {
	categoriesList, err := h.CategoriesRepo.GetCategories(context.Background())
	if err != nil {
		log.Printf("Template error: failed to get categories: %v", err)
	}

	selectedCategories := make(map[int]bool)
	for _, id := range categoryIDs {
		selectedCategories[id] = true
	}

	post.Title = title
	post.Body = body

	_ = h.Templates.RenderTemplate(w, web.TemplatePostEdit, web.LayoutData{
		UserID:   identity.ID,
		UserRole: identity.Role,
		Data: map[string]any{
			"Post":               post,
			"Categories":         categoriesList,
			"SelectedCategories": selectedCategories,
			"Error":              errorMsg,
		},
	})
}

//--------------------------------------------------------------------------------------|

func parseCategoryIDs(ids []string) []int {
	result := make([]int, 0, len(ids))
	for _, idStr := range ids {
		if id := utils.ParseInt(idStr); id != 0 {
			result = append(result, id)
		}
	}
	return result
}
