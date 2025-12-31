package posts

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"forum/internal/auth"
	"forum/internal/categories"
	"forum/internal/middleware"
	"forum/internal/models"
	"forum/internal/notifications"
	"forum/internal/utils"
	"forum/internal/validator"
	"forum/internal/web"
)

//--------------------------------------------------------------------------------------|

const (
	MaxImageSize    = 20 << 20 // 20 MB
	UploadDir       = "./assets/static/uploads"
	UploadURLPrefix = "/static/uploads/"
)

//--------------------------------------------------------------------------------------|

type Handler struct {
	Repo              Repository
	CategoriesRepo    categories.Repository
	NotificationsRepo notifications.Repository
	Templates         *web.TemplateStore
}

//--------------------------------------------------------------------------------------|

// GetPosts renders the list of posts with filtering and pagination.
func (h *Handler) GetPosts(w http.ResponseWriter, r *http.Request) {
	identity := middleware.GetIdentity(r.Context())
	limit, offset := web.GetLimitOffset(r)
	categoryID := utils.ParseInt(r.URL.Query().Get("category"))
	filter := r.URL.Query().Get("filter")

	posts, err := h.Repo.GetPosts(r.Context(), identity.ID, identity.Role, categoryID, filter, limit, offset)
	if err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	categoriesList, err := h.CategoriesRepo.GetCategories(r.Context())
	if err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	h.Templates.RenderTemplate(w, "posts.html", web.LayoutData{
		UserID:   identity.ID,
		UserRole: identity.Role,
		Data: map[string]any{
			"Posts":          posts,
			"Categories":     categoriesList,
			"FilterCategory": categoryID,
			"FilterType":     filter,
			"UserID":         identity.ID,
		},
	})
}

//--------------------------------------------------------------------------------------|

// GetPost renders a single post and its comments.
func (h *Handler) GetPost(w http.ResponseWriter, r *http.Request) {
	postID, err := web.ExtractIDFromPath(r.URL.Path, 2)
	if err != nil {
		http.Error(w, "Invalid post ID", http.StatusBadRequest)
		return
	}

	identity := middleware.GetIdentity(r.Context())

	post, err := h.Repo.GetPost(r.Context(), postID, identity.ID)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			web.NotFound(w, r, h.Templates, identity)
			return
		}
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	commentsList, err := h.Repo.GetPostComments(r.Context(), postID, identity.ID, identity.Role)
	if err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	organizedComments := models.OrganizeComments(commentsList, models.MaxCommentDepth)
	h.Templates.RenderTemplate(w, "post.html", web.LayoutData{
		UserID:   identity.ID,
		UserRole: identity.Role,
		Data: map[string]any{
			"Post":     post,
			"Comments": organizedComments,
		},
	})
}

//--------------------------------------------------------------------------------------|

// CreatePost handles the creation of a new post.
func (h *Handler) CreatePost(w http.ResponseWriter, r *http.Request) {
	identity := middleware.GetIdentity(r.Context())

	categoriesList, err := h.CategoriesRepo.GetCategories(r.Context())
	if err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	renderForm := func(w http.ResponseWriter, errorMsg, title, body string, categoryIDs []int) {

		selectedCategories := make(map[int]bool)
		for _, id := range categoryIDs {
			selectedCategories[id] = true
		}

		h.Templates.RenderTemplate(w, "create_post.html", web.LayoutData{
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

	if r.Method == http.MethodGet {
		renderForm(w, "", "", "", nil)
		return
	}

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	title := r.FormValue("title")
	body := r.FormValue("body")
	categoryIDs := parseCategoryIDs(r.Form["category_ids"])

	if err := validator.ValidatePostTitle(title); err != nil {
		renderForm(w, err.Error(), title, body, categoryIDs)
		return
	}
	if err := validator.ValidatePostBody(body); err != nil {
		renderForm(w, err.Error(), title, body, categoryIDs)
		return
	}

	imageURL, err := handleImageUpload(r, identity.ID)
	if err != nil {
		if errors.Is(err, http.ErrMissingFile) {
			// No file uploaded, that's fine
		} else if errors.Is(err, validator.ErrImageTooBig) || errors.Is(err, validator.ErrInvalidImageFormat) {
			renderForm(w, err.Error(), title, body, categoryIDs)
			return
		} else {
			web.InternalServerError(w, r, h.Templates, err, identity)
			return
		}
	}

	isPrivileged := identity.Role == models.RoleModerator || identity.Role == models.RoleAdmin
	post, err := h.Repo.CreatePost(r.Context(), identity.ID, isPrivileged, title, body, categoryIDs, imageURL)
	if err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	http.Redirect(w, r, fmt.Sprintf("/posts/%d", post.ID), http.StatusSeeOther)
}

//--------------------------------------------------------------------------------------|

func handleImageUpload(r *http.Request, userID int) (string, error) {
	file, handler, err := r.FormFile("image")
	if err != nil {
		return "", err
	}
	defer file.Close()

	if handler.Size > MaxImageSize {
		return "", validator.ErrImageTooBig
	}

	buff := make([]byte, 512)
	if _, err := file.Read(buff); err != nil {
		return "", err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}

	mimeType := http.DetectContentType(buff)
	var ext string
	switch mimeType {
	case "image/jpeg":
		ext = ".jpg"
	case "image/png":
		ext = ".png"
	case "image/gif":
		ext = ".gif"
	default:
		return "", validator.ErrInvalidImageFormat
	}

	newFileName := fmt.Sprintf("%d-%d%s", userID, time.Now().UnixNano(), ext)
	if err := os.MkdirAll(UploadDir, 0755); err != nil {
		return "", err
	}

	filePath := filepath.Join(UploadDir, newFileName)
	dst, err := os.Create(filePath)
	if err != nil {
		return "", err
	}
	defer dst.Close()

	if _, err := io.Copy(dst, file); err != nil {
		return "", err
	}

	return UploadURLPrefix + newFileName, nil
}

//--------------------------------------------------------------------------------------|

// EditPost handles rendering the edit form and processing the update.
func (h *Handler) EditPost(w http.ResponseWriter, r *http.Request) {
	identity := middleware.GetIdentity(r.Context())

	postID, err := web.ExtractIDFromPath(r.URL.Path, 3)
	if err != nil {
		http.Error(w, "Invalid post ID", http.StatusBadRequest)
		return
	}

	post, err := h.Repo.GetPost(r.Context(), postID, identity.ID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			web.NotFound(w, r, h.Templates, identity)
			return
		}
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	if post.UserID != identity.ID {
		http.Error(w, "Forbidden: You do not own this post", http.StatusForbidden)
		return
	}

	if r.Method == http.MethodGet {
		h.handleEditPostGET(w, r, post, identity)
		return
	}

	h.handleEditPostPOST(w, r, post, identity)
}

//--------------------------------------------------------------------------------------|

func (h *Handler) handleEditPostGET(w http.ResponseWriter, r *http.Request, post *models.Post, identity *models.UserIdentity) {
	categoriesList, err := h.CategoriesRepo.GetCategories(r.Context())
	if err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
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
}

//--------------------------------------------------------------------------------------|

func (h *Handler) handleEditPostPOST(w http.ResponseWriter, r *http.Request, post *models.Post, identity *models.UserIdentity) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	title := r.FormValue("title")
	body := r.FormValue("body")
	categoryIDs := parseCategoryIDs(r.Form["category_ids"])

	renderForm := func(w http.ResponseWriter, errorMsg string) {
		categoriesList, err := h.CategoriesRepo.GetCategories(r.Context())
		if err != nil {
			web.InternalServerError(w, r, h.Templates, err, identity)
			return
		}

		selectedCategories := make(map[int]bool)
		for _, id := range categoryIDs {
			selectedCategories[id] = true
		}

		post.Title = title
		post.Body = body

		h.Templates.RenderTemplate(w, "edit_post.html", web.LayoutData{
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

	if err := validator.ValidatePostTitle(title); err != nil {
		renderForm(w, err.Error())
		return
	}
	if err := validator.ValidatePostBody(body); err != nil {
		renderForm(w, err.Error())
		return
	}

	if err := h.Repo.UpdatePost(r.Context(), post.ID, title, body, categoryIDs); err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	http.Redirect(w, r, fmt.Sprintf("/posts/%d", post.ID), http.StatusSeeOther)
}

//--------------------------------------------------------------------------------------|

// DeletePost handles the deletion of a post.
func (h *Handler) DeletePost(w http.ResponseWriter, r *http.Request) {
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

	post, err := h.Repo.GetPost(r.Context(), postID, 0)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			web.NotFound(w, r, h.Templates, identity)
			return
		}
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	if !auth.CanManageContent(identity, post.UserID) {
		log.Printf("[security] user %d (role %s) attempted to delete post %d (author %d) without permission", identity.ID, identity.Role, postID, post.UserID)
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	if err := h.Repo.DeletePost(r.Context(), postID); err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}
	http.Redirect(w, r, "/posts", http.StatusSeeOther)
}

//--------------------------------------------------------------------------------------|

// Like handles voting (like/dislike) on posts and comments.
func (h *Handler) Like(w http.ResponseWriter, r *http.Request) {
	identity := middleware.GetIdentity(r.Context())

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	targetID := utils.ParseInt(r.FormValue("target_id"))
	if targetID == 0 {
		http.Error(w, "Invalid target ID", http.StatusBadRequest)
		return
	}
	targetType := r.FormValue("target_type")
	value := utils.ParseInt(r.FormValue("value"))

	if value != 1 && value != -1 && value != 0 {
		http.Error(w, "Invalid value", http.StatusBadRequest)
		return
	}

	if targetType != "post" && targetType != "comment" {
		http.Error(w, "Invalid target type", http.StatusBadRequest)
		return
	}

	err := h.Repo.Vote(r.Context(), identity.ID, targetID, targetType, value)
	if err == sql.ErrNoRows {
		web.NotFound(w, r, h.Templates, identity)
		return
	}
	if err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	// Create notification for the content author (only for likes/dislikes, not removals)
	if value != 0 {
		var authorID int
		if targetType == "post" {
			post, err := h.Repo.GetPost(r.Context(), targetID, 0)
			if err == nil {
				authorID = post.UserID
			}
		} else if targetType == "comment" {
			// Get comment author from database
			err := h.Repo.(*sqlRepository).db.QueryRowContext(r.Context(),
				`SELECT user_id FROM comments WHERE id = ?`, targetID).Scan(&authorID)
			if err != nil {
				authorID = 0
			}
		}

		if authorID > 0 {
			notifType := models.NotificationTypeLike
			if value == -1 {
				notifType = models.NotificationTypeDislike
			}
			// Notification creation handles self-action check internally
			h.NotificationsRepo.CreateNotification(r.Context(), authorID, identity.ID, targetType, targetID, notifType)
		}
	}

	postID, err := h.Repo.GetParentPostID(r.Context(), targetID, targetType)
	redirectURL := "/posts"
	if err == nil {
		redirectURL = fmt.Sprintf("/posts/%d", postID)
	}

	http.Redirect(w, r, redirectURL, http.StatusSeeOther)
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
