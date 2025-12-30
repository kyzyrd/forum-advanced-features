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

	"src/internal/auth"
	"src/internal/categories"
	"src/internal/errmsg"
	"src/internal/models"
	"src/internal/sessions"
	"src/internal/utils"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|

const (
	MaxImageSize    = 20 << 20 // 20 MB
	UploadDir       = "./assets/static/uploads"
	UploadURLPrefix = "/static/uploads/"
)

//--------------------------------------------------------------------------------------|

// GetPostsHandler handles retrieving a list of posts with filtering and pagination.
func GetPostsHandler(repo *DBRepo, categoriesRepo *categories.DBRepo, authRepo *auth.DBRepo, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, role := utils.GetUserIDAndRole(r.Context(), r, sm, authRepo)
		limit, offset := web.GetLimitOffset(r)
		categoryID := utils.ParseInt(r.URL.Query().Get("category"))
		filter := r.URL.Query().Get("filter")

		posts, err := repo.GetPosts(r.Context(), userID, categoryID, filter, limit, offset)
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID, role)
			return
		}

		categoriesList, err := categoriesRepo.GetCategories(r.Context())
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID, role)
			return
		}

		ts.RenderTemplate(w, "posts.html", web.LayoutData{
			UserID:   userID,
			UserRole: role,
			Data: map[string]any{
				"Posts":          posts,
				"Categories":     categoriesList,
				"FilterCategory": categoryID,
				"FilterType":     filter,
				"UserID":         userID,
			},
		})
	}
}

//--------------------------------------------------------------------------------------|

// GetPostHandler handles retrieving a single post and its comments.
func GetPostHandler(repo *DBRepo, authRepo *auth.DBRepo, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		postID, err := utils.ExtractIDFromPath(r.URL.Path, 2)
		if err != nil {
			http.Error(w, "Invalid post ID", http.StatusBadRequest)
			return
		}

		userID, role := utils.GetUserIDAndRole(r.Context(), r, sm, authRepo)

		post, err := repo.GetPost(r.Context(), postID, userID)

		if errors.Is(err, sql.ErrNoRows) {
			web.NotFound(w, r, ts, userID, role)
			return
		}
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID, role)
			return
		}

		commentsList, err := repo.GetPostComments(r.Context(), postID, userID)
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID, role)
			return
		}

		organizedComments := OrganizeComments(commentsList, models.MaxCommentDepth)
		ts.RenderTemplate(w, "post.html", map[string]any{
			"Post":     post,
			"Comments": organizedComments,
			"UserID":   userID,
			"UserRole": role,
		})
	}
}

//--------------------------------------------------------------------------------------|

// CreatePostHandler handles the creation of a new post.
func CreatePostHandler(repo *DBRepo, categoriesRepo *categories.DBRepo, authRepo *auth.DBRepo, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, role := utils.GetUserIDAndRole(r.Context(), r, sm, authRepo)

		categoriesList, err := categoriesRepo.GetCategories(r.Context())
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID, role)
			return
		}

		renderForm := func(w http.ResponseWriter, errorMsg, title, body string, categoryIDs []int) {

			selectedCategories := make(map[int]bool)
			for _, id := range categoryIDs {
				selectedCategories[id] = true
			}

			ts.RenderTemplate(w, "create_post.html", map[string]any{
				"Error":              errorMsg,
				"Categories":         categoriesList,
				"UserID":             userID,
				"UserRole":           role,
				"Title":              title,
				"Body":               body,
				"SelectedCategories": selectedCategories,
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

		r.Body = http.MaxBytesReader(w, r.Body, MaxImageSize)
		if err := r.ParseMultipartForm(MaxImageSize); err != nil {
			renderForm(w, "image is too big", "", "", nil)
			return
		}

		title := r.FormValue("title")
		body := r.FormValue("body")
		categoryIDs := parseCategoryIDs(r.Form["category_ids"])

		if err := errmsg.ValidatePostTitle(title); err != nil {
			renderForm(w, err.Error(), title, body, categoryIDs)
			return
		}
		if err := errmsg.ValidatePostBody(body); err != nil {
			renderForm(w, err.Error(), title, body, categoryIDs)
			return
		}

		imageURL, err := handleImageUpload(r, userID)
		if err != nil {
			if errors.Is(err, http.ErrMissingFile) {
				// No file uploaded, that's fine
			} else if errors.Is(err, errmsg.ErrImageTooBig) || errors.Is(err, errmsg.ErrInvalidImageFormat) {
				renderForm(w, err.Error(), title, body, categoryIDs)
				return
			} else {
				web.InternalServerError(w, r, ts, err, userID, role)
				return
			}
		}

		post, err := repo.CreatePost(r.Context(), userID, title, body, categoryIDs, imageURL)
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID, role)
			return
		}

		http.Redirect(w, r, fmt.Sprintf("/posts/%d", post.ID), http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

func handleImageUpload(r *http.Request, userID int) (string, error) {
	file, handler, err := r.FormFile("image")
	if err != nil {
		return "", err
	}
	defer file.Close()

	if handler.Size > MaxImageSize {
		return "", errmsg.ErrImageTooBig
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
		return "", errmsg.ErrInvalidImageFormat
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

// EditPostHandler handles rendering the edit form and processing the update.
func EditPostHandler(repo *DBRepo, categoriesRepo *categories.DBRepo, authRepo *auth.DBRepo, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, role := utils.GetUserIDAndRole(r.Context(), r, sm, authRepo)

		postID, err := utils.ExtractIDFromPath(r.URL.Path, 3)
		if err != nil {
			http.Error(w, "Invalid post ID", http.StatusBadRequest)
			return
		}

		post, err := repo.GetPost(r.Context(), postID, userID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				web.NotFound(w, r, ts, userID, role)
				return
			}
			web.InternalServerError(w, r, ts, err, userID, role)
			return
		}

		if post.UserID != userID {
			http.Error(w, "Forbidden: You do not own this post", http.StatusForbidden)
			return
		}

		if r.Method == http.MethodGet {
			handleEditPostGET(w, r, post, categoriesRepo, authRepo, ts, sm)
			return
		}

		handleEditPostPOST(w, r, post, repo, categoriesRepo, authRepo, ts, sm)
	}
}

//--------------------------------------------------------------------------------------|

func handleEditPostGET(w http.ResponseWriter, r *http.Request, post *models.Post, categoriesRepo *categories.DBRepo, authRepo *auth.DBRepo, ts *web.TemplateStore, sm *sessions.SessionManager) {
	userID, role := utils.GetUserIDAndRole(r.Context(), r, sm, authRepo)

	categoriesList, err := categoriesRepo.GetCategories(r.Context())
	if err != nil {
		web.InternalServerError(w, r, ts, err, userID, role)
		return
	}

	selectedCategories := make(map[int]bool)
	for _, c := range post.Categories {
		selectedCategories[c.ID] = true
	}

	ts.RenderTemplate(w, "edit_post.html", map[string]any{
		"Post":               post,
		"Categories":         categoriesList,
		"SelectedCategories": selectedCategories,
		"UserID":             userID,
		"UserRole":           role,
	})
}

//--------------------------------------------------------------------------------------|

func handleEditPostPOST(w http.ResponseWriter, r *http.Request, post *models.Post, repo *DBRepo, categoriesRepo *categories.DBRepo, authRepo *auth.DBRepo, ts *web.TemplateStore, sm *sessions.SessionManager) {
	userID, role := utils.GetUserIDAndRole(r.Context(), r, sm, authRepo)

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	title := r.FormValue("title")
	body := r.FormValue("body")
	categoryIDs := parseCategoryIDs(r.Form["category_ids"])

	renderForm := func(w http.ResponseWriter, errorMsg string) {
		categoriesList, err := categoriesRepo.GetCategories(r.Context())
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID, role)
			return
		}

		selectedCategories := make(map[int]bool)
		for _, id := range categoryIDs {
			selectedCategories[id] = true
		}

		post.Title = title
		post.Body = body

		ts.RenderTemplate(w, "edit_post.html", map[string]any{
			"Post":               post,
			"Categories":         categoriesList,
			"SelectedCategories": selectedCategories,
			"UserID":             userID,
			"UserRole":           role,
			"Error":              errorMsg,
		})
	}

	if err := errmsg.ValidatePostTitle(title); err != nil {
		renderForm(w, err.Error())
		return
	}
	if err := errmsg.ValidatePostBody(body); err != nil {
		renderForm(w, err.Error())
		return
	}

	if err := repo.UpdatePost(r.Context(), post.ID, title, body, categoryIDs); err != nil {
		web.InternalServerError(w, r, ts, err, userID, role)
		return
	}

	http.Redirect(w, r, fmt.Sprintf("/posts/%d", post.ID), http.StatusSeeOther)
}

//--------------------------------------------------------------------------------------|

// DeletePostHandler handles the deletion of a post.
func DeletePostHandler(repo *DBRepo, authRepo *auth.DBRepo, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, role := utils.GetUserIDAndRole(r.Context(), r, sm, authRepo)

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

		post, err := repo.GetPost(r.Context(), postID, 0)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				web.NotFound(w, r, ts, userID, role)
				return
			}
			web.InternalServerError(w, r, ts, err, userID, role)
			return
		}

		if !utils.CanManageContent(role, userID, post.UserID) {
			log.Printf("[security] user %d (role %s) attempted to delete post %d (author %d) without permission", userID, role, postID, post.UserID)
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}

		if err := repo.DeletePost(r.Context(), postID); err != nil {
			web.InternalServerError(w, r, ts, err, userID, role)
			return
		}
		http.Redirect(w, r, "/posts", http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

// LikeHandler handles voting (like/dislike) on posts and comments.
func LikeHandler(repo *DBRepo, authRepo *auth.DBRepo, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, role := utils.GetUserIDAndRole(r.Context(), r, sm, authRepo)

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

		err := repo.Vote(r.Context(), userID, targetID, targetType, value)
		if err == sql.ErrNoRows {
			web.NotFound(w, r, ts, userID, role)
			return
		}
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID, role)
			return
		}

		postID, err := repo.GetParentPostID(r.Context(), targetID, targetType)
		redirectURL := "/posts"
		if err == nil {
			redirectURL = fmt.Sprintf("/posts/%d", postID)
		}

		http.Redirect(w, r, redirectURL, http.StatusSeeOther)
	}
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

//--------------------------------------------------------------------------------------|

// OrganizeComments transforms a flat slice of comments into a nested hierarchy.
func OrganizeComments(comments []models.Comment, maxDepth int) []models.Comment {
	commentMap := make(map[int]*models.Comment)
	for i := range comments {
		commentMap[comments[i].ID] = &comments[i]
		comments[i].MaxDepth = maxDepth
	}

	var rootComments []*models.Comment
	for i := range comments {
		c := &comments[i]
		if !c.ParentID.Valid {
			rootComments = append(rootComments, c)
			continue
		}

		parentID := int(c.ParentID.Int64)
		parent, exists := commentMap[parentID]
		if !exists {
			rootComments = append(rootComments, c)
			continue
		}

		parent.Children = append(parent.Children, c)
	}

	out := make([]models.Comment, len(rootComments))
	for i, c := range rootComments {
		out[i] = *c
	}
	return out
}
