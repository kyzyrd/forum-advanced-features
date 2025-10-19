package posts

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"src/internal/errormsg"
	"src/internal/middleware"
	"src/internal/models"
	"src/internal/security"
	"src/internal/utils"
	"src/internal/web"
)

// --------------------------------------------------------------------------------------|
// Repository interface for posts repository methods to be implemented by DBRepo
// --------------------------------------------------------------------------------------|

type Repository interface {
	GetPosts(
		ctx context.Context,
		userID int,
		filter string,
		categoryID int,
		limit,
		offset int,
	) ([]models.Post, error)
	GetPost(
		ctx context.Context,
		postID int,
		userID int,
	) (*models.Post, error)
	CreatePost(
		ctx context.Context,
		userID int,
		title,
		content string,
		categoryIDs []int,
	) (*models.Post, error)
	DeletePost(
		ctx context.Context,
		id int,
		userID int,
		isAdmin bool,
	) error
	GetCategories(ctx context.Context) ([]models.Category, error)
}

type DBRepo struct {
	db *sql.DB
}

func NewDBRepo(db *sql.DB) *DBRepo {
	return &DBRepo{db: db}
}

var _ Repository = (*DBRepo)(nil)

//--------------------------------------------------------------------------------------|
// GetPostsHandler returns the list of posts for the posts page
//--------------------------------------------------------------------------------------|

func GetPostsHandler(db *sql.DB, ts *web.TemplateStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Printf("[handler] %s %s triggered", r.Method, r.URL.Path)

		// Check if the user is logged in
		userID, _ := r.Context().Value(utils.CtxKeyUserID{}).(int)
		isAdmin, _ := r.Context().Value(utils.CtxKeyIsAdmin{}).(bool)

		// Get the query parameters
		filter := r.URL.Query().Get("filter")
		categoryIDStr := r.URL.Query().Get("category")
		limit, offset := web.GetLimitOffset(r)

		// Parse the category ID
		var categoryID int
		if categoryIDStr != "" {
			var err error
			categoryID, err = strconv.Atoi(categoryIDStr)
			if err != nil {
				log.Printf("Invalid category ID: %v", err)
				return "posts.html", map[string]any{
					"Error": "Invalid category ID",
				}, nil
			}
		}

		// Get the posts from the database based on the provided filters
		repo := NewDBRepo(db)
		posts, err := repo.GetPosts(r.Context(), userID, filter, categoryID, limit, offset)
		if err != nil {
			log.Printf("Failed to get posts: %v", err)
			return "posts.html", map[string]any{
				"Error": "Failed to load posts",
			}, nil
		}

		// Get the categories from the database to be used in the template
		categories, err := repo.GetCategories(r.Context())
		if err != nil {
			log.Printf("Failed to get categories: %v", err)
			return "posts.html", map[string]any{
				"Error": "Failed to load categories",
			}, nil
		}

		// Render the posts page with the retrieved data
		return "posts.html", map[string]any{
			"Posts":          posts,
			"FilterType":     filter,
			"FilterCategory": categoryID,
			"Categories":     categories,
			"UserID":         userID,
			"IsAdmin":        isAdmin,
		}, nil
	}
}

//--------------------------------------------------------------------------------------|
// GetPostHandler returns the details of a specific post for the post page
//--------------------------------------------------------------------------------------|

func GetPostHandler(db *sql.DB, ts *web.TemplateStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Printf("[handler] %s %s triggered", r.Method, r.URL.Path)

		// Check if the user is logged in
		userID, _ := r.Context().Value(utils.CtxKeyUserID{}).(int)
		isAdmin, _ := r.Context().Value(utils.CtxKeyIsAdmin{}).(bool)

		// Get the post ID from the URL
		postIDStr := strings.TrimPrefix(r.URL.Path, "/posts/")
		postID, err := strconv.Atoi(postIDStr)
		if err != nil {
			return "post.html", map[string]any{
				"Error": "Invalid post ID",
			}, nil
		}

		// Get the post from the database
		repo := NewDBRepo(db)
		post, err := repo.GetPost(r.Context(), postID, userID)
		if err != nil {
			log.Printf("Failed to get post: %v", err)
			return "post.html", map[string]any{
				"Error": "Failed to load post",
			}, nil
		}

		// Get the comments from the database
		comments, err := repo.GetComments(r.Context(), postID, userID)
		if err != nil {
			log.Printf("Failed to get comments: %v", err)
			return "post.html", map[string]any{
				"Error": "Failed to load comments",
			}, nil
		}

		// Render the post page with the retrieved data
		return "post.html", map[string]any{
			"Post":     post,
			"Comments": comments,
			"UserID":   userID,
			"IsAdmin":  isAdmin,
		}, nil
	}
}

//--------------------------------------------------------------------------------------|
// CreatePostHandler creates a new post and redirects to the post page
//--------------------------------------------------------------------------------------|

func CreatePostHandler(db *sql.DB, ts *web.TemplateStore, limiter *security.RateLimiter) middleware.PageHandler {
	return security.RateLimitMiddleware(limiter)(func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Printf("[handler] %s %s triggered", r.Method, r.URL.Path)

		// Check if the user is logged in and has the required permissions
		userID, _ := r.Context().Value(utils.CtxKeyUserID{}).(int)
		if userID == 0 {
			return "", nil, errormsg.ErrUnauthorized
		}

		switch r.Method {
		case http.MethodGet:
			repo := NewDBRepo(db)
			cats, err := repo.GetCategories(r.Context())
			if err != nil {
				log.Printf("Failed to fetch categories: %v", err)
				return "create_post.html", map[string]any{
					"Error":      "Failed to load categories",
					"UserID":     userID,
					"Categories": []models.Category{},
				}, nil
			}
			return "create_post.html", map[string]any{
				"UserID":     userID,
				"Categories": cats,
			}, nil

		case http.MethodPost:
			if err := r.ParseForm(); err != nil {
				return "create_post.html", map[string]any{"Error": errormsg.ErrInvalidFormData.Message}, nil
			}

			title := ts.Sanitize(r.FormValue("title"))
			body := ts.Sanitize(r.FormValue("body"))

			if err := errormsg.ValidatePostTitle(title); err != nil {
				return "create_post.html", map[string]any{"Error": err.Error()}, nil
			}
			if err := errormsg.ValidatePostBody(body); err != nil {
				return "create_post.html", map[string]any{"Error": err.Error()}, nil
			}

			var categoryIDs []int
			seen := make(map[int]struct{})
			for _, idStr := range r.Form["category_ids"] {
				if id, err := strconv.Atoi(idStr); err == nil && id > 0 {
					if _, exists := seen[id]; !exists {
						seen[id] = struct{}{}
						categoryIDs = append(categoryIDs, id)
					}
				}
			}

			repo := NewDBRepo(db)
			post, err := repo.CreatePost(r.Context(), userID, title, body, categoryIDs)
			if err != nil {
				return "create_post.html", map[string]any{"Error": err.Error()}, nil
			}

			http.Redirect(w, r, fmt.Sprintf("/posts/%d", post.ID), http.StatusSeeOther)
			return "", nil, nil

		default:
			return "create_post.html", map[string]any{"Error": errormsg.ErrMethodNotAllowed.Message}, nil
		}
	})
}

//--------------------------------------------------------------------------------------|
// DeletePostHandler deletes a post and redirects to the posts page
//--------------------------------------------------------------------------------------|

func DeletePostHandler(db *sql.DB) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Printf("[handler] %s %s triggered", r.Method, r.URL.Path)

		if r.Method != http.MethodPost {
			return "", nil, errormsg.ErrMethodNotAllowed
		}

		userID, ok := r.Context().Value(utils.CtxKeyUserID{}).(int)
		if !ok || userID == 0 {
			return "", nil, errormsg.ErrUnauthorized
		}

		isAdmin, _ := r.Context().Value(utils.CtxKeyIsAdmin{}).(bool)

		postIDStr := r.FormValue("post_id")
		postID, err := strconv.Atoi(postIDStr)
		if err != nil {
			return "", nil, errormsg.ErrInvalidPostID
		}

		repo := NewDBRepo(db)
		if err := repo.DeletePost(r.Context(), postID, userID, isAdmin); err != nil {
			return "posts.html", map[string]any{"Error": err.Error()}, nil
		}

		http.Redirect(w, r, "/posts", http.StatusSeeOther)
		return "", nil, nil
	}
}

//--------------------------------------------------------------------------------------|
// Get posts from the database based on the provided filters
//--------------------------------------------------------------------------------------|

func (r *DBRepo) GetPosts(ctx context.Context, userID int, filter string, categoryID, limit, offset int) ([]models.Post, error) {
	query := `
		SELECT p.id, p.user_id, u.username, p.title, p.body, p.created_at,
			COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 ELSE 0 END), 0) as likes,
			COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 ELSE 0 END), 0) as dislikes,
			COALESCE((SELECT value FROM likes WHERE target_id = p.id AND target_type = 'post' AND user_id = ?), 0) as user_like
		FROM posts p
		JOIN users u ON p.user_id = u.id
		LEFT JOIN likes l ON p.id = l.target_id AND l.target_type = 'post'
	`
	args := []interface{}{userID}

	if categoryID != 0 {
		query += ` JOIN post_categories pc ON p.id = pc.post_id WHERE pc.category_id = ?`
		args = append(args, categoryID)
	} else {
		query += ` WHERE 1=1`
	}

	if filter == "created" && userID != 0 {
		query += ` AND p.user_id = ?`
		args = append(args, userID)
	} else if filter == "liked" && userID != 0 {
		query += ` AND EXISTS (SELECT 1 FROM likes l2 WHERE l2.target_id = p.id AND l2.target_type = 'post' AND l2.user_id = ? AND l2.value = 1)`
		args = append(args, userID)
	}

	query += ` GROUP BY p.id ORDER BY p.created_at DESC LIMIT ? OFFSET ?`
	args = append(args, limit, offset)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, errormsg.WrapError(err, http.StatusInternalServerError, "Failed to fetch posts")
	}
	defer rows.Close()

	var posts []models.Post
	for rows.Next() {
		var p models.Post
		if err := rows.Scan(
			&p.ID,
			&p.UserID,
			&p.Username,
			&p.Title,
			&p.Body,
			&p.CreatedAt,
			&p.Likes,
			&p.Dislikes,
			&p.UserLike,
		); err != nil {
			return nil, errormsg.WrapError(err, http.StatusInternalServerError, "Failed to scan post")
		}

		rows2, err := r.db.QueryContext(ctx,
			`SELECT c.id, c.name
			FROM categories c
			JOIN post_categories pc ON c.id = pc.category_id
			WHERE pc.post_id = ?`,
			p.ID,
		)
		if err != nil {
			return nil, errormsg.WrapError(err, http.StatusInternalServerError, "Failed to fetch categories for post")
		}
		defer rows2.Close()

		p.Categories = []models.Category{}
		for rows2.Next() {
			var cat models.Category
			if err := rows2.Scan(&cat.ID, &cat.Name); err != nil {
				return nil, errormsg.WrapError(err, http.StatusInternalServerError, "Failed to scan category")
			}
			p.Categories = append(p.Categories, cat)
		}

		posts = append(posts, p)
	}

	return posts, nil
}

func (r *DBRepo) GetPost(ctx context.Context, postID, userID int) (*models.Post, error) {
	var post models.Post
	err := r.db.QueryRowContext(ctx,
		`SELECT p.id, p.user_id, u.username, p.title, p.body, p.created_at,
				COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 ELSE 0 END), 0) as likes,
				COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 ELSE 0 END), 0) as dislikes,
				COALESCE((SELECT value FROM likes WHERE target_id = p.id AND target_type = 'post' AND user_id = ?), 0) as user_like
		FROM posts p
		JOIN users u ON p.user_id = u.id
		LEFT JOIN likes l ON p.id = l.target_id AND l.target_type = 'post'
		WHERE p.id = ?
		GROUP BY p.id`,
		userID, postID,
	).Scan(
		&post.ID,
		&post.UserID,
		&post.Username,
		&post.Title,
		&post.Body,
		&post.CreatedAt,
		&post.Likes,
		&post.Dislikes,
		&post.UserLike,
	)
	if err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusNotFound,
			"Post not found",
		)
	}

	rows, err := r.db.QueryContext(ctx,
		`SELECT c.id, c.name
		FROM categories c
		JOIN post_categories pc ON c.id = pc.category_id
		WHERE pc.post_id = ?`,
		postID,
	)
	if err != nil {
		return nil, errormsg.WrapError(err,
			http.StatusInternalServerError,
			"Failed to fetch categories",
		)
	}
	defer rows.Close()

	post.Categories = []models.Category{}
	for rows.Next() {
		var cat models.Category
		if err := rows.Scan(&cat.ID, &cat.Name); err != nil {
			return nil, errormsg.WrapError(err,
				http.StatusInternalServerError,
				"Failed to scan category",
			)
		}
		post.Categories = append(post.Categories, cat)
	}

	return &post, nil
}
func (r *DBRepo) GetComments(ctx context.Context, postID, userID int) ([]models.Comment, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT c.id, c.user_id, u.username, c.content, c.created_at, c.parent_id,
				COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 ELSE 0 END), 0) as likes,
				COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 ELSE 0 END), 0) as dislikes,
				COALESCE((SELECT value FROM likes WHERE target_id = c.id AND target_type = 'comment' AND user_id = ?), 0) as user_like
		FROM comments c
		JOIN users u ON c.user_id = u.id
		LEFT JOIN likes l ON c.id = l.target_id AND l.target_type = 'comment'
		WHERE c.post_id = ?
		GROUP BY c.id
		ORDER BY c.created_at`,
		userID, postID,
	)
	if err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to fetch comments",
		)
	}
	defer rows.Close()

	var comments []models.Comment
	commentMap := make(map[int]*models.Comment)
	const maxDepth = 5
	for rows.Next() {
		var c models.Comment
		if err := rows.Scan(
			&c.ID,
			&c.UserID,
			&c.Username,
			&c.Content,
			&c.CreatedAt,
			&c.ParentID,
			&c.Likes,
			&c.Dislikes,
			&c.UserLike,
		); err != nil {
			return nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"Failed to scan comment",
			)
		}
		c.Children = []models.Comment{}
		commentMap[c.ID] = &c
		comments = append(comments, c)
	}

	if err := rows.Err(); err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Comments iteration error",
		)
	}

	// Build comment hierarchy with depth limit
	for i, c := range comments {
		if c.ParentID.Valid {
			if parent, ok := commentMap[int(c.ParentID.Int64)]; ok && comments[i].Depth < maxDepth {
				comments[i].Depth = parent.Depth + 1
				parent.Children = append(parent.Children, c)
			}
		}
	}

	// Filter top-level comments
	var topLevel []models.Comment
	for _, c := range comments {
		if !c.ParentID.Valid {
			c.MaxDepth = maxDepth
			topLevel = append(topLevel, c)
		}
	}

	return topLevel, nil
}

//--------------------------------------------------------------------------------------|
// Create a new post in the database and return the created post
//--------------------------------------------------------------------------------------|

func (r *DBRepo) CreatePost(
	ctx context.Context,
	userID int,
	title, body string,
	categoryIDs []int,
) (*models.Post, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to begin transaction",
		)
	}
	defer tx.Rollback()

	var blocked bool
	err = tx.QueryRowContext(ctx, `SELECT blocked FROM users WHERE id = ?`, userID).Scan(&blocked)
	if err != nil {
		tx.Rollback()
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to check user status",
		)
	}
	if blocked {
		tx.Rollback()
		return nil, errormsg.ErrForbidden
	}

	createdAt := time.Now()
	res, err := tx.ExecContext(ctx,
		`INSERT INTO posts (user_id, title, body, created_at) VALUES (?, ?, ?, ?)`,
		userID, title, body, createdAt,
	)
	if err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to insert post",
		)
	}

	postID, err := res.LastInsertId()
	if err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to retrieve last insert ID",
		)
	}

	if len(categoryIDs) > 0 {
		for _, id := range categoryIDs {
			if id <= 0 {
				tx.Rollback()
				return nil, errormsg.ErrInvalidCategoryIDs
			}
		}
		placeholders := strings.Repeat("?,", len(categoryIDs)-1) + "?"
		query := `SELECT COUNT(*) FROM categories WHERE id IN (` + placeholders + `)`
		var count int
		err := tx.QueryRowContext(ctx, query, toInterfaceSlice(categoryIDs)...).Scan(&count)
		if err != nil {
			tx.Rollback()
			return nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"Failed to validate categories",
			)
		}
		if count != len(categoryIDs) {
			tx.Rollback()
			return nil, errormsg.ErrInvalidCategoryIDs
		}

		stmt, err := tx.PrepareContext(ctx, `INSERT INTO post_categories (post_id, category_id) VALUES (?, ?)`)
		if err != nil {
			return nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"Failed to prepare post_categories statement",
			)
		}
		defer stmt.Close()

		for _, catID := range categoryIDs {
			if _, err := stmt.ExecContext(ctx, postID, catID); err != nil {
				return nil, errormsg.WrapError(
					err,
					http.StatusInternalServerError,
					"Failed to insert post_category",
				)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to commit transaction",
		)
	}

	return &models.Post{
		ID:        int(postID),
		UserID:    userID,
		Title:     title,
		Body:      body,
		CreatedAt: createdAt,
	}, nil
}

//--------------------------------------------------------------------------------------|
// Convert a slice of integers to a slice of interface{}
//--------------------------------------------------------------------------------------|

func toInterfaceSlice(ids []int) []interface{} {
	result := make([]interface{}, len(ids))
	for i, id := range ids {
		result[i] = id
	}
	return result
}

//--------------------------------------------------------------------------------------|
// Delete a post from the database by ID and return an error if it fails
//--------------------------------------------------------------------------------------|

func (r *DBRepo) DeletePost(ctx context.Context, id, userID int, isAdmin bool) error {
	if !isAdmin {
		var postUserID int
		err := r.db.QueryRowContext(ctx, `SELECT user_id FROM posts WHERE id = ?`, id).Scan(&postUserID)
		if err != nil || postUserID != userID {
			return errormsg.ErrPostNotFound
		}
	}

	_, err := r.db.ExecContext(ctx, `DELETE FROM posts WHERE id = ?`, id)
	return err
}

//--------------------------------------------------------------------------------------|
// Get all categories from the database and return them as a slice of Category structs
//--------------------------------------------------------------------------------------|

func (r *DBRepo) GetCategories(ctx context.Context) ([]models.Category, error) {
	rows, err := r.db.QueryContext(
		ctx, `
		SELECT id, name 
		FROM categories 
		ORDER BY name ASC`,
	)
	if err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to query categories",
		)
	}
	defer rows.Close()

	var categories []models.Category
	for rows.Next() {
		var c models.Category
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, errormsg.WrapError(err,
				http.StatusInternalServerError,
				"Failed to scan category row",
			)
		}
		categories = append(categories, c)
	}

	if err := rows.Err(); err != nil {
		return nil, errormsg.WrapError(err,
			http.StatusInternalServerError,
			"Category iteration error",
		)
	}

	return categories, nil
}
