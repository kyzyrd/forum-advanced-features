package posts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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

type DBRepo struct {
	db *sql.DB
}

func NewDBRepo(db *sql.DB) *DBRepo {
	return &DBRepo{db: db}
}

//--------------------------------------------------------------------------------------|

// GetPostsHandler handles retrieving a list of posts with filtering and pagination.
func GetPostsHandler(db *sql.DB, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {

		userID := utils.GetUserID(r.Context(), r, sm)
		limit, offset := web.GetLimitOffset(r)
		categoryID, _ := strconv.Atoi(r.URL.Query().Get("category"))
		filter := r.URL.Query().Get("filter")

		repo := NewDBRepo(db)
		posts, err := repo.GetPosts(r.Context(), userID, categoryID, filter, limit, offset)
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID)
			return
		}

		categoriesRepo := categories.NewDBRepo(db)
		categories, err := categoriesRepo.GetCategories(r.Context())
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID)
			return
		}

		authRepo := auth.NewDBRepo(db)
		user, _ := authRepo.GetByID(r.Context(), userID)
		role := models.RoleUser
		if user != nil {
			role = user.Role
		}

		ts.RenderTemplate(w, "posts.html", map[string]any{
			"Posts":          posts,
			"Categories":     categories,
			"UserID":         userID,
			"UserRole":       role,
			"FilterCategory": categoryID,
			"FilterType":     filter,
		})
	}
}

//--------------------------------------------------------------------------------------|

// GetPostHandler handles retrieving a single post and its comments.
func GetPostHandler(db *sql.DB, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {

		parts := strings.Split(r.URL.Path, "/")
		if len(parts) < 3 {
			http.Error(w, "Invalid post ID", http.StatusBadRequest)
			return
		}

		postID, err := strconv.Atoi(parts[2])
		if err != nil {
			http.Error(w, "Invalid post ID", http.StatusBadRequest)
			return
		}

		userID := utils.GetUserID(r.Context(), r, sm)
		repo := NewDBRepo(db)
		post, err := repo.GetPost(r.Context(), postID, userID)

		if errors.Is(err, sql.ErrNoRows) {
			web.NotFound(w, r, ts, userID)
			return
		}
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID)
			return
		}

		comments, err := repo.GetPostComments(r.Context(), postID, userID)
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID)
			return
		}

		authRepo := auth.NewDBRepo(db)
		user, _ := authRepo.GetByID(r.Context(), userID)
		role := models.RoleUser
		if user != nil {
			role = user.Role
		}

		organizedComments := OrganizeComments(comments, models.MaxCommentDepth)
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
func CreatePostHandler(db *sql.DB, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := utils.GetUserID(r.Context(), r, sm)
		repo := NewDBRepo(db)

		categoriesRepo := categories.NewDBRepo(db)
		categories, err := categoriesRepo.GetCategories(r.Context())
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID)
			return
		}

		renderForm := func(w http.ResponseWriter, errorMsg, title, body string, categoryIDs []int) {
			selectedCategories := make(map[int]bool)
			for _, id := range categoryIDs {
				selectedCategories[id] = true
			}

			ts.RenderTemplate(w, "create_post.html", map[string]any{
				"Error":              errorMsg,
				"Categories":         categories,
				"UserID":             userID,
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
				web.InternalServerError(w, r, ts, err, userID)
				return
			}
		}

		post, err := repo.CreatePost(r.Context(), userID, title, body, categoryIDs, imageURL)
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID)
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

// DeletePostHandler handles the deletion of a post.
func DeletePostHandler(db *sql.DB, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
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

		repo := NewDBRepo(db)
		if err := repo.DeletePost(r.Context(), postID, userID); err != nil {
			if errors.Is(err, errmsg.ErrPostNotFound) {
				web.NotFound(w, r, ts, userID)
				return
			}
			web.InternalServerError(w, r, ts, err, userID)
			return
		}
		http.Redirect(w, r, "/posts", http.StatusSeeOther)
	}
}

// --------------------------------------------------------------------------------------|

// LikeHandler handles voting (like/dislike) on posts and comments.
func LikeHandler(db *sql.DB, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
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

		targetID, err := strconv.Atoi(r.FormValue("target_id"))
		if err != nil {
			http.Error(w, "Invalid target ID", http.StatusBadRequest)
			return
		}
		targetType := r.FormValue("target_type")
		value, err := strconv.Atoi(r.FormValue("value"))

		if err != nil || (value != 1 && value != -1 && value != 0) {
			http.Error(w, "Invalid value", http.StatusBadRequest)
			return
		}

		if targetType != "post" && targetType != "comment" {
			http.Error(w, "Invalid target type", http.StatusBadRequest)
			return
		}

		var authorID int
		var query string
		switch targetType {
		case "post":
			query = `SELECT user_id FROM posts WHERE id = ?`
		case "comment":
			query = `SELECT user_id FROM comments WHERE id = ?`
		}
		err = db.QueryRowContext(r.Context(), query, targetID).Scan(&authorID)
		if err == sql.ErrNoRows {
			web.NotFound(w, r, ts, userID)
			return
		}
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID)
			return
		}

		var execErr error
		if value == 0 {
			_, execErr = db.ExecContext(r.Context(),
				`DELETE FROM likes 
                 WHERE user_id = ? AND target_id = ? AND target_type = ?`,
				userID, targetID, targetType)
		} else {
			_, execErr = db.ExecContext(r.Context(),
				`INSERT INTO likes (user_id, target_id, target_type, value)
                 VALUES (?, ?, ?, ?)
                 ON CONFLICT(user_id, target_id, target_type)
                 DO UPDATE SET value = ?`,
				userID, targetID, targetType, value, value)
		}

		if execErr != nil {
			web.InternalServerError(w, r, ts, execErr, userID)
			return
		}

		var redirectURL string
		if targetType == "post" {
			redirectURL = fmt.Sprintf("/posts/%d", targetID)
		} else {
			var postID int
			err := db.QueryRowContext(r.Context(), `SELECT post_id FROM comments WHERE id = ?`, targetID).Scan(&postID)
			if err != nil {
				redirectURL = "/posts"
			} else {
				redirectURL = fmt.Sprintf("/posts/%d", postID)
			}
		}

		http.Redirect(w, r, redirectURL, http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

// GetPosts retrieves a slice of posts based on the provided filters.
func (r *DBRepo) GetPosts(ctx context.Context, userID, categoryID int, filter string, limit, offset int) ([]models.Post, error) {
	var whereClause string
	var whereArgs []any

	if categoryID > 0 {
		whereClause += ` JOIN post_categories pc ON pc.post_id = p.id AND pc.category_id = ?`
		whereArgs = append(whereArgs, categoryID)
	}

	if filter == "created" && userID > 0 {
		whereClause += ` WHERE p.user_id = ?`
		whereArgs = append(whereArgs, userID)
	} else if filter == "liked" && userID > 0 {
		whereClause += ` JOIN likes l2 ON l2.target_id = p.id AND l2.target_type = 'post' AND l2.user_id = ? AND l2.value = 1`
		whereArgs = append(whereArgs, userID)
	}

	query := `
        SELECT p.id, p.user_id, u.username, p.title, p.body, p.image_url, p.created_at,
               COALESCE(SUM(CASE WHEN l.target_id = p.id AND l.target_type = 'post' AND l.value = 1 THEN 1 ELSE 0 END), 0) AS likes,
               COALESCE(SUM(CASE WHEN l.target_id = p.id AND l.target_type = 'post' AND l.value = -1 THEN 1 ELSE 0 END), 0) AS dislikes,
               COALESCE(SUM(CASE WHEN l.target_id = p.id AND l.target_type = 'post' AND l.user_id = ? THEN l.value ELSE 0 END), 0) AS user_like,
               p.approval_status, p.approved
        FROM posts p
        JOIN users u ON p.user_id = u.id
        LEFT JOIN likes l ON l.target_id = p.id AND l.target_type = 'post'`

	args := []any{userID}

	repo := auth.NewDBRepo(r.db)
	user, _ := repo.GetByID(ctx, userID)

	role := models.RoleUser
	if user != nil {
		role = user.Role
	}

	// Guest and regular users can only see approved posts OR their own pending/rejected posts.
	if role == models.RoleUser || userID == 0 {
		query = fmt.Sprintf(`
            SELECT * FROM (
                SELECT p.id, p.user_id, u.username, p.title, p.body, p.image_url, p.created_at,
                       COALESCE(SUM(CASE WHEN l.target_id = p.id AND l.target_type = 'post' AND l.value = 1 THEN 1 ELSE 0 END), 0) AS likes,
                       COALESCE(SUM(CASE WHEN l.target_id = p.id AND l.target_type = 'post' AND l.value = -1 THEN 1 ELSE 0 END), 0) AS dislikes,
                       COALESCE(SUM(CASE WHEN l.target_id = p.id AND l.target_type = 'post' AND l.user_id = ? THEN l.value ELSE 0 END), 0) AS user_like,
                       p.approval_status, p.approved
                FROM posts p
                JOIN users u ON p.user_id = u.id
                LEFT JOIN likes l ON l.target_id = p.id AND l.target_type = 'post'
                %s
                GROUP BY p.id
            ) WHERE approved = 1 OR user_id = ?`, whereClause)

		args = []any{userID} // for user_like in subquery
		args = append(args, whereArgs...)
		args = append(args, userID) // for outer WHERE user_id = ?
	} else {
		query += whereClause + ` GROUP BY p.id`
		args = append(args, whereArgs...)
	}

	query += ` ORDER BY created_at DESC LIMIT ? OFFSET ?`
	args = append(args, limit, offset)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var posts []models.Post
	for rows.Next() {
		var p models.Post
		if err := rows.Scan(&p.ID, &p.UserID, &p.Username, &p.Title, &p.Body, &p.ImageURL, &p.CreatedAt, &p.Likes, &p.Dislikes, &p.UserLike, &p.ApprovalStatus, &p.Approved); err != nil {
			return nil, err
		}
		posts = append(posts, p)
	}

	if err := r.fetchCategoriesForPosts(ctx, posts); err != nil {
		return nil, err
	}

	return posts, nil
}

//--------------------------------------------------------------------------------------|

// GetPost retrieves a single post by its ID.
func (r *DBRepo) GetPost(ctx context.Context, postID, userID int) (*models.Post, error) {
	var p models.Post
	err := r.db.QueryRowContext(ctx,
		`SELECT p.id, p.user_id, u.username, p.title, p.body, p.image_url, p.created_at,
                COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 ELSE 0 END), 0) AS likes,
                COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 ELSE 0 END), 0) AS dislikes,
                COALESCE(SUM(CASE WHEN l.user_id = ? THEN l.value ELSE 0 END), 0) AS user_like,
                p.approval_status, p.approved
         FROM posts p
         JOIN users u ON p.user_id = u.id
         LEFT JOIN likes l ON l.target_id = p.id AND l.target_type = 'post'
         WHERE p.id = ?
         GROUP BY p.id`, userID, postID).Scan(
		&p.ID, &p.UserID, &p.Username, &p.Title, &p.Body, &p.ImageURL, &p.CreatedAt, &p.Likes, &p.Dislikes, &p.UserLike, &p.ApprovalStatus, &p.Approved)
	if err != nil {
		return nil, err
	}
	p.Categories, _ = r.getPostCategories(ctx, postID)
	return &p, nil
}

//--------------------------------------------------------------------------------------|

// GetPostComments retrieves all comments for a specific post, filtered by user visibility.
func (r *DBRepo) GetPostComments(ctx context.Context, postID, userID int) ([]models.Comment, error) {
	query := `SELECT c.id, c.user_id, c.post_id, u.username, c.body, c.created_at, c.parent_id, c.depth,
					COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 ELSE 0 END), 0) AS likes,
					COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 ELSE 0 END), 0) AS dislikes,
					COALESCE(SUM(CASE WHEN l.user_id = ? THEN l.value ELSE 0 END), 0) AS user_like,
					c.approval_status, c.approved
			 FROM comments c
			 JOIN users u ON c.user_id = u.id
			 LEFT JOIN likes l ON l.target_id = c.id AND l.target_type = 'comment'
			 WHERE c.post_id = ?
			 GROUP BY c.id`

	repo := auth.NewDBRepo(r.db)
	user, _ := repo.GetByID(ctx, userID)
	role := models.RoleUser
	if user != nil {
		role = user.Role
	}

	if role == models.RoleUser || userID == 0 {
		query = fmt.Sprintf("SELECT * FROM (%s) WHERE approved = 1 OR user_id = ?", query)
		args := []any{userID, postID, userID}
		rows, err := r.db.QueryContext(ctx, query, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		return r.scanComments(rows, userID)
	}

	query += ` ORDER BY c.created_at ASC`
	rows, err := r.db.QueryContext(ctx, query, userID, postID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return r.scanComments(rows, userID)
}

func (r *DBRepo) scanComments(rows *sql.Rows, userID int) ([]models.Comment, error) {
	var comments []models.Comment
	for rows.Next() {
		var c models.Comment
		var parentID sql.NullInt64
		if err := rows.Scan(&c.ID, &c.UserID, &c.PostID, &c.Username, &c.Body, &c.CreatedAt, &parentID, &c.Depth, &c.Likes, &c.Dislikes, &c.UserLike, &c.ApprovalStatus, &c.Approved); err != nil {
			return nil, err
		}

		c.ViewerID = userID
		c.ParentID = parentID
		comments = append(comments, c)
	}
	return comments, nil
}

//--------------------------------------------------------------------------------------|

// CreatePost creates a new post in the database.
func (r *DBRepo) CreatePost(ctx context.Context, userID int, title, body string, categoryIDs []int, imageURL string) (*models.Post, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("could not begin transaction: %w", err)
	}

	defer func() {
		if err != nil {
			tx.Rollback()
		}
	}()

	// Check user role for auto-approval
	authRepo := auth.NewDBRepo(r.db)
	user, _ := authRepo.GetByID(ctx, userID)

	approvalStatus := models.StatusPending
	approved := 0
	if user != nil && (user.Role == models.RoleModerator || user.Role == models.RoleAdmin) {
		approvalStatus = models.StatusApproved
		approved = 1
	}

	sqlImageURL := sql.NullString{String: imageURL, Valid: imageURL != ""}
	result, err := tx.ExecContext(ctx, `INSERT INTO posts (user_id, title, body, image_url, created_at, approval_status, approved) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		userID, title, body, sqlImageURL, time.Now(), approvalStatus, approved)
	if err != nil {
		return nil, fmt.Errorf("failed to insert post: %w", err)
	}
	id, _ := result.LastInsertId()
	postID := int(id)

	for _, catID := range categoryIDs {
		_, err = tx.ExecContext(ctx, `INSERT INTO post_categories (post_id, category_id) VALUES (?, ?)`, postID, catID)
		if err != nil {
			return nil, fmt.Errorf("failed to link category %d: %w", catID, err)
		}
	}

	err = tx.Commit()
	if err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return &models.Post{
		ID:             postID,
		UserID:         userID,
		Title:          title,
		Body:           body,
		ImageURL:       sqlImageURL,
		ApprovalStatus: approvalStatus,
		Approved:       approved == 1,
	}, nil
}

//--------------------------------------------------------------------------------------|

// DeletePost removes a post and its associated data from the database.
func (r *DBRepo) DeletePost(ctx context.Context, id, userID int) error {
	var postUserID int
	err := r.db.QueryRowContext(ctx, `SELECT user_id FROM posts WHERE id = ?`, id).Scan(&postUserID)
	if errors.Is(err, sql.ErrNoRows) {
		return errmsg.ErrPostNotFound
	}
	if err != nil {
		return fmt.Errorf("database query error: %w", err)
	}

	if postUserID != userID {
		return errmsg.ErrPostNotFound
	}

	_, err = r.db.ExecContext(ctx, `DELETE FROM posts WHERE id = ?`, id)
	return err
}

//--------------------------------------------------------------------------------------|

func (r *DBRepo) getPostCategories(ctx context.Context, postID int) ([]models.Category, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT c.id, c.name FROM categories c JOIN post_categories pc ON pc.category_id = c.id WHERE pc.post_id = ?`, postID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var categories []models.Category
	for rows.Next() {
		var c models.Category
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		categories = append(categories, c)
	}
	return categories, nil
}

//--------------------------------------------------------------------------------------|

func (r *DBRepo) fetchCategoriesForPosts(ctx context.Context, posts []models.Post) error {
	if len(posts) == 0 {
		return nil
	}

	ids := make([]string, len(posts))
	postMap := make(map[int]*models.Post, len(posts))
	for i := range posts {
		ids[i] = strconv.Itoa(posts[i].ID)
		postMap[posts[i].ID] = &posts[i]
	}

	query := fmt.Sprintf(`
        SELECT pc.post_id, c.id, c.name
        FROM post_categories pc
        JOIN categories c ON pc.category_id = c.id
        WHERE pc.post_id IN (%s)
        ORDER BY pc.post_id, c.name ASC
    `, strings.Join(ids, ","))

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var postID int
		var category models.Category
		if err := rows.Scan(&postID, &category.ID, &category.Name); err != nil {
			return err
		}

		if post, ok := postMap[postID]; ok {
			post.Categories = append(post.Categories, category)
		}
	}
	return nil
}

//--------------------------------------------------------------------------------------|

func parseCategoryIDs(ids []string) []int {
	result := make([]int, 0, len(ids))
	for _, idStr := range ids {
		if id, err := strconv.Atoi(idStr); err == nil {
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
