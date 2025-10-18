package posts

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"src/internal/errormsg"
	"src/internal/middleware"
	"src/internal/models"
	"src/internal/utils"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|
// View models
//--------------------------------------------------------------------------------------|

type PostView struct {
	models.Post
	Username   string
	Likes      int
	Dislikes   int
	Categories []models.Category
}

type CommentView struct {
	models.Comment
	Username string
	Likes    int
	Dislikes int
	Children []*CommentView
}

type CommentWithDetails struct {
	models.CommentWithDetails
	Username string `json:"username"`
	Likes    int    `json:"likes"`
	Dislikes int    `json:"dislikes"`
}

//--------------------------------------------------------------------------------------|
// Repository
//--------------------------------------------------------------------------------------|

type DBRepo struct {
	db *sql.DB
}

func NewDBRepo(db *sql.DB) *DBRepo {
	return &DBRepo{db: db}
}

var _ Repository = (*DBRepo)(nil)

//--------------------------------------------------------------------------------------|
// Repository interface
//--------------------------------------------------------------------------------------|

type Repository interface {
	GetPosts(
		ctx context.Context,
		userID int,
		filter string,
		categoryID int,
		limit,
		offset int,
	) ([]models.PostWithDetails, error)
	GetPostByID(
		ctx context.Context,
		id int,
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
	) error
	GetCategories(ctx context.Context) ([]models.Category, error)
}

//--------------------------------------------------------------------------------------|
// Handlers
//--------------------------------------------------------------------------------------|

//--------------------------------------------------------------------------------------|
// GetPostsHandler returns the list of posts for the posts page
//--------------------------------------------------------------------------------------|

func GetPostsHandler(db *sql.DB, ts *web.TemplateStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Println(">>> /posts handler triggered")

		userID, _ := r.Context().Value(utils.CtxKeyUserID{}).(int)
		filter := r.URL.Query().Get("filter")
		categoryIDStr := r.URL.Query().Get("category")
		limit, offset := web.GetLimitOffset(r)

		categoryID, _ := strconv.Atoi(categoryIDStr)
		repo := NewDBRepo(db)
		posts, err := repo.GetPosts(
			r.Context(),
			userID,
			filter,
			categoryID,
			limit,
			offset,
		)
		if err != nil {
			log.Printf("Failed to get posts: %v", err)
			return "", nil, err
		}

		return "posts.html", map[string]any{
			"Posts":  posts,
			"Filter": filter,
		}, nil
	}
}

//--------------------------------------------------------------------------------------|
// CreatePostHandler creates a new post and redirects to the post page
//--------------------------------------------------------------------------------------|

func CreatePostHandler(db *sql.DB, ts *web.TemplateStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Println(">>> /posts/create handler triggered")

		// Check if the user is logged in
		userID, _ := r.Context().Value(utils.CtxKeyUserID{}).(int)
		if userID == 0 {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusUnauthorized,
				Message: "Unauthorized",
			}
		}

		// Check if the request method is POST
		switch r.Method {
		// If the request method is GET, render the create post page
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

		// If the request method is POST, create a new post
		case http.MethodPost:
			if err := r.ParseForm(); err != nil {
				return "", nil, errormsg.HTTPError{
					Code:    http.StatusBadRequest,
					Message: "Invalid form data",
				}
			}

			// Sanitize the title and body fields to prevent SQL injection attacks
			title := ts.Sanitize(r.FormValue("title"))
			body := ts.Sanitize(r.FormValue("body"))
			if title == "" || body == "" {
				return "create_post.html", map[string]any{"Error": "Title and body required"}, nil
			}

			// Check if the title or body is too long
			if len([]rune(title)) > 200 {
				return "", nil, errormsg.HTTPError{
					Code:    http.StatusBadRequest,
					Message: "Title too long (max 200 chars)",
				}
			}
			if len([]rune(body)) > 3000 {
				return "", nil, errormsg.HTTPError{
					Code:    http.StatusBadRequest,
					Message: "Body too long (max 3000 chars)",
				}
			}

			// Parse the category IDs from the form data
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

			// Create the post in the database using the repository interface
			repo := NewDBRepo(db)
			if _, err := repo.CreatePost(
				r.Context(),
				userID,
				title,
				body,
				categoryIDs,
			); err != nil {
				log.Printf("Failed to create post: %v", err)
				return "create_post.html", map[string]any{"Error": "Failed to create post"}, nil
			}
			return "", map[string]string{"Redirect": "/posts"}, nil

		// If the request method is not GET or POST, return an error
		default:
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}
		}
	}
}

//--------------------------------------------------------------------------------------|
// DeletePostHandler deletes a post and redirects to the posts page
//--------------------------------------------------------------------------------------|

func DeletePostHandler(db *sql.DB) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Println(">>> /posts/delete handler triggered")

		if r.Method != http.MethodPost {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}
		}

		postIDStr := r.FormValue("post_id")
		postID, err := strconv.Atoi(postIDStr)
		if err != nil {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusBadRequest,
				Message: "Invalid post ID",
			}
		}

		_, err = db.ExecContext(r.Context(),
			`DELETE FROM posts WHERE id = ?`,
			postID,
		)
		if err != nil {
			return "", nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"failed to delete post",
			)
		}

		http.Redirect(w, r, "/posts", http.StatusSeeOther)
		return "", nil, nil
	}
}

//--------------------------------------------------------------------------------------|
// GetPostByIDHandler returns the details of a specific post from the database and
// renders the post.html template with the post details.
//--------------------------------------------------------------------------------------|

func GetPostByIDHandler(db *sql.DB, ts *web.TemplateStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		// Check if the request method is GET
		if r.Method != http.MethodGet {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}
		}

		// Extract the post ID from the URL path
		idStr := strings.TrimPrefix(r.URL.Path, "/posts/")
		id, err := strconv.Atoi(idStr)
		if err != nil {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusBadRequest,
				Message: "Invalid post ID",
			}
		}

		// Retrieve the post details from the database and render the post.html template
		var post models.PostWithDetails
		err = db.QueryRowContext(r.Context(),
			`SELECT p.id, p.user_id, p.title, p.body, p.created_at, u.username,
				COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 ELSE 0 END), 0) AS likes,
				COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 ELSE 0 END), 0) AS dislikes
			FROM posts p
			JOIN users u ON p.user_id = u.id
			LEFT JOIN likes l ON l.target_id = p.id AND l.target_type = 'post'
			WHERE p.id = ?
			GROUP BY p.id`,
			id,
		).Scan(
			&post.ID, &post.UserID, &post.Title, &post.Body, &post.CreatedAt,
			&post.Username, &post.Likes, &post.Dislikes)
		if err == sql.ErrNoRows {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusNotFound,
				Message: "Post not found",
			}
		}
		if err != nil {
			return "", nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"failed to fetch post",
			)
		}

		// Retrieve the categories associated with the post
		rows, err := db.QueryContext(r.Context(),
			`SELECT c.id, c.name
			FROM categories c
			JOIN post_categories pc ON c.id = pc.category_id
			WHERE pc.post_id = ?`,
			id,
		)
		if err != nil {
			return "", nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"failed to fetch categories",
			)
		}
		defer rows.Close()

		// Loop through the rows and add the categories to the post
		for rows.Next() {
			var cat models.Category
			if err := rows.Scan(&cat.ID, &cat.Name); err != nil {
				return "", nil, errormsg.WrapError(
					err,
					http.StatusInternalServerError,
					"failed to scan category",
				)
			}
			post.Categories = append(post.Categories, cat)
		}

		// Retrieve the comments associated with the post
		rows, err = db.QueryContext(r.Context(),
			`SELECT c.id, c.post_id, c.user_id, c.parent_id, c.content, c.created_at, u.username,
				COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 ELSE 0 END), 0) AS likes,
				COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 ELSE 0 END), 0) AS dislikes
			FROM comments c
			JOIN users u ON c.user_id = u.id
			LEFT JOIN likes l ON l.target_id = c.id AND l.target_type = 'comment'
			WHERE c.post_id = ?
			GROUP BY c.id
			ORDER BY c.created_at`,
			id,
		)
		if err != nil {
			return "", nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"failed to fetch comments",
			)
		}
		defer rows.Close()

		// Loop through the rows and add the comments to the post
		var flatComments []CommentView
		for rows.Next() {
			var c CommentView
			var parentID sql.NullInt64
			if err := rows.Scan(&c.ID, &c.PostID, &c.UserID, &parentID, &c.Content,
				&c.CreatedAt, &c.Username, &c.Likes, &c.Dislikes); err != nil {
				return "", nil, errormsg.WrapError(
					err,
					http.StatusInternalServerError,
					"failed to scan comment",
				)
			}
			if parentID.Valid {
				pid := int(parentID.Int64)
				c.ParentID = &pid
			} else {
				c.ParentID = nil
			}
			flatComments = append(flatComments, c)
		}

		// Check for errors
		if err := rows.Err(); err != nil {
			return "", nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"error iterating comments",
			)
		}

		// Build the comment tree and pass it to the template
		comments := buildCommentTree(flatComments)

		// Determine if the user is an admin and pass it to the template
		userID, _ := r.Context().Value(utils.CtxKeyUserID{}).(int)
		var isAdmin bool
		if userID != 0 {
			err := db.QueryRowContext(r.Context(),
				`SELECT role = 'admin' FROM users WHERE id = ?`,
				userID,
			).Scan(&isAdmin)
			if err != nil {
				log.Printf("failed to determine admin: %v", err)
				isAdmin = false
			}
		}

		// In posts.go PostHandler
		var userLike int
		if userID > 0 {
			db.QueryRowContext(r.Context(),
				`SELECT value FROM likes WHERE user_id = ? AND target_id = ? AND target_type = 'post'`,
				userID).Scan(&userLike)
		}

		return "post.html", map[string]any{
			"Post":     post,
			"Comments": comments,
			"UserID":   userID,
			"IsAdmin":  isAdmin,
			"UserLike": userLike,
			"maxDepth": 3,
		}, nil
	}
}

//--------------------------------------------------------------------------------------|
// Build the comment tree from the flat list of comments
//--------------------------------------------------------------------------------------|

func buildCommentTree(flat []CommentView) []*CommentView {
	// Set a maximum depth for the comment tree
	const maxDepth = 10
	byID := make(map[int]*CommentView)
	var roots []*CommentView

	// Build a map of comments by ID for quick lookup
	for i := range flat {
		c := &flat[i]
		byID[c.ID] = c
	}

	// Build the comment tree by adding comments to their parents
	for _, c := range byID {
		if c.ParentID != nil {
			if parent, ok := byID[*c.ParentID]; ok && parentDepth(parent) < maxDepth {
				parent.Children = append(parent.Children, c)
				continue
			}
		}
		roots = append(roots, c)
	}

	// Sort the comments by creation date for each level of the tree
	for _, c := range byID {
		sort.SliceStable(c.Children, func(i, j int) bool {
			return c.Children[i].CreatedAt.Before(c.Children[j].CreatedAt)
		})
	}

	return roots
}

//--------------------------------------------------------------------------------------|
// Determine the depth of a comment in the comment tree (0 = root)
//--------------------------------------------------------------------------------------|

func parentDepth(c *CommentView) int {
	depth := 0
	for c.ParentID != nil && depth < 100 {
		depth++
	}
	return depth
}

//--------------------------------------------------------------------------------------|
// Get posts from the database based on the provided filters
//--------------------------------------------------------------------------------------|

func (r *DBRepo) GetPosts(
	ctx context.Context,
	userID int,
	filter string,
	categoryID int,
	limit, offset int,
) ([]models.PostWithDetails, error) {

	// Build the SQL query based on the provided filters
	var whereClauses []string
	var joins []string
	var args []interface{}

	// Base query for all posts
	baseQuery := `
		SELECT p.id, p.user_id, p.title, p.body, p.created_at, u.username,
			   COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 END), 0) AS likes,
			   COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 END), 0) AS dislikes,
			   GROUP_CONCAT(c.id) AS category_ids,
			   GROUP_CONCAT(c.name) AS category_names
		FROM posts p
		JOIN users u ON p.user_id = u.id
		LEFT JOIN post_categories pc ON p.id = pc.post_id
		LEFT JOIN categories c ON pc.category_id = c.id
		LEFT JOIN likes l ON l.target_id = p.id AND l.target_type = 'post'
	`

	// Build the WHERE clause based on the provided filters and arguments
	switch {
	case categoryID != 0:
		whereClauses = append(whereClauses, "pc.category_id = ?")
		args = append(args, categoryID)

	case filter == "created" && userID != 0:
		whereClauses = append(whereClauses, "p.user_id = ?")
		args = append(args, userID)

	case filter == "liked" && userID != 0:
		joins = append(joins,
			`JOIN likes lu ON lu.target_id = p.id AND lu.target_type = 'post' AND lu.user_id = ? AND lu.value = 1`)
		args = append(args, userID)
	}

	// Build the final query with the WHERE clause and arguments
	query := baseQuery + strings.Join(joins, " ") +
		func() string {
			if len(whereClauses) > 0 {
				return " WHERE " + strings.Join(whereClauses, " AND ")
			}
			return ""
		}() + `
		GROUP BY p.id
		ORDER BY p.created_at DESC
		LIMIT ? OFFSET ?
	`
	args = append(args, limit, offset)

	// Execute the query and return the results
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to load posts",
		)
	}
	defer rows.Close()

	// Scan the rows into the PostWithDetails struct and append to the posts slice
	var posts []models.PostWithDetails
	for rows.Next() {
		var p models.PostWithDetails
		var catIDs, catNames sql.NullString
		if err := rows.Scan(&p.ID, &p.UserID, &p.Title, &p.Body, &p.CreatedAt,
			&p.Username, &p.Likes, &p.Dislikes, &catIDs, &catNames); err != nil {
			return nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"Failed to scan post",
			)
		}
		if catIDs.Valid && catNames.Valid {
			ids := strings.Split(catIDs.String, ",")
			names := strings.Split(catNames.String, ",")
			for i := range ids {
				if ids[i] == "" || i >= len(names) {
					continue
				}
				if id, err := strconv.Atoi(ids[i]); err == nil {
					p.Categories = append(p.Categories, models.Category{ID: id, Name: names[i]})
				}
			}
		}
		posts = append(posts, p)
	}

	// Check for any errors during iteration
	if err := rows.Err(); err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to iterate posts",
		)
	}

	// Return the loaded posts
	return posts, nil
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
	// Begin a transaction
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to begin transaction",
		)
	}
	defer tx.Rollback()

	// Check if the user is blocked
	var blocked bool
	err = tx.QueryRowContext(ctx,
		`SELECT blocked FROM users WHERE id = ?`,
		userID,
	).Scan(&blocked)
	if err != nil || blocked {
		tx.Rollback()
		return nil, errormsg.HTTPError{
			Code:    http.StatusForbidden,
			Message: "User is blocked or not found",
		}
	}

	// Validate title and body
	if len([]rune(title)) == 0 || len([]rune(title)) > 200 {
		tx.Rollback()
		return nil, errormsg.HTTPError{
			Code:    http.StatusBadRequest,
			Message: "Title must be 1-200 characters",
		}
	}
	if len([]rune(body)) == 0 || len([]rune(body)) > 3000 {
		tx.Rollback()
		return nil, errormsg.HTTPError{
			Code:    http.StatusBadRequest,
			Message: "body must be 1-3000 characters",
		}
	}

	// Insert the post into the database
	createdAt := time.Now()
	res, err := tx.ExecContext(ctx,
		`INSERT INTO posts (user_id, title, body, created_at) VALUES (?, ?, ?, ?)`,
		userID, title, body, createdAt)
	if err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to insert post",
		)
	}

	// Retrieve the last insert ID
	postID, err := res.LastInsertId()
	if err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to retrieve last insert ID",
		)
	}

	// Insert the post_categories into the database
	if len(categoryIDs) > 0 {
		placeholders := strings.Repeat("?,", len(categoryIDs)-1) + "?"
		query := `SELECT COUNT(*) FROM categories WHERE id IN (` + placeholders + `)`
		var count int
		err := tx.QueryRowContext(ctx, query, toInterfaceSlice(categoryIDs)...).Scan(&count)
		if err != nil || count != len(categoryIDs) {
			tx.Rollback()
			return nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid category IDs"}
		}

		stmt, err := tx.PrepareContext(ctx, `INSERT INTO post_categories (post_id, category_id) VALUES (?, ?)`)
		if err != nil {
			return nil, errormsg.WrapError(err, http.StatusInternalServerError, "Failed to prepare post_categories statement")
		}
		defer stmt.Close()

		for _, catID := range categoryIDs {
			if _, err := stmt.ExecContext(ctx, postID, catID); err != nil {
				return nil, errormsg.WrapError(err, http.StatusInternalServerError, "Failed to insert post_category")
			}
		}
	}

	// Commit the transaction
	if err := tx.Commit(); err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to commit transaction",
		)
	}

	// Return the created post
	return &models.Post{
		ID:        int(postID),
		UserID:    userID,
		Title:     title,
		Body:      body,
		CreatedAt: createdAt,
	}, nil
}

func toInterfaceSlice(ids []int) []interface{} {
	result := make([]interface{}, len(ids))
	for i, id := range ids {
		result[i] = id
	}
	return result
}

//--------------------------------------------------------------------------------------|
// Get a single post from the database by ID and return it as a PostWithDetails struct
//--------------------------------------------------------------------------------------|

func (r *DBRepo) GetPostByID(ctx context.Context, id int) (*models.Post, error) {
	var p models.Post
	err := r.db.QueryRowContext(ctx,
		`SELECT id, user_id, title, body, created_at FROM posts WHERE id = ?`,
		id).Scan(
		&p.ID,
		&p.UserID,
		&p.Title,
		&p.Body,
		&p.CreatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

//--------------------------------------------------------------------------------------|
// Delete a post from the database by ID and return an error if it fails
//--------------------------------------------------------------------------------------|

func (r *DBRepo) DeletePost(ctx context.Context, id int) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM posts WHERE id = ?`, id)
	return err
}

//--------------------------------------------------------------------------------------|
// Get all categories from the database and return them as a slice of Category structs
//--------------------------------------------------------------------------------------|

func (r *DBRepo) GetCategories(ctx context.Context) ([]models.Category, error) {
	// Query the database for all categories ordered by name
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, name 
		FROM categories 
		ORDER BY name ASC`,
	)
	if err != nil {
		return nil, errormsg.WrapError(err,
			http.StatusInternalServerError,
			"Failed to query categories",
		)
	}
	defer rows.Close()

	// Iterate over the rows and append each category to the slice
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

	// Check for any errors during iteration
	if err := rows.Err(); err != nil {
		return nil, errormsg.WrapError(err,
			http.StatusInternalServerError,
			"Category iteration error",
		)
	}

	// Return the slice of categories
	return categories, nil
}
