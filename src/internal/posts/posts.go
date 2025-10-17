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
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|

type ctxKeyUserID struct{}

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

type DBRepo struct {
	db *sql.DB
}

func NewDBRepo(db *sql.DB) *DBRepo {
	return &DBRepo{db: db}
}

var _ Repository = (*DBRepo)(nil)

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
	GetPostByID(ctx context.Context, id int) (*models.Post, error)
	CreatePost(
		ctx context.Context,
		userID int,
		title,
		content string,
		categoryIDs []int,
	) (*models.Post, error)
	DeletePost(ctx context.Context, id int) error
	GetCategories(ctx context.Context) ([]models.Category, error)
}

//--------------------------------------------------------------------------------------|

func GetPostsHandler(db *sql.DB, ts *web.TemplateStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Println(">>> /posts handler triggered")

		userID, _ := r.Context().Value(ctxKeyUserID{}).(int)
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

func CreatePostHandler(db *sql.DB, ts *web.TemplateStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Println(">>> /posts/create handler triggered")

		userID, _ := r.Context().Value(ctxKeyUserID{}).(int)
		if userID == 0 {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusUnauthorized,
				Message: "Unauthorized",
			}
		}

		switch r.Method {
		case http.MethodGet:
			repo := NewDBRepo(db)
			cats, err := repo.GetCategories(r.Context())
			if err != nil {
				log.Printf("Failed to fetch categories: %v", err)
				return "", nil, errormsg.WrapError(
					err,
					http.StatusInternalServerError,
					"Failed to fetch categories",
				)
			}
			return "create_post.html", map[string]any{
				"UserID":     userID,
				"Categories": cats,
			}, nil

		case http.MethodPost:
			if err := r.ParseForm(); err != nil {
				return "", nil, errormsg.HTTPError{
					Code:    http.StatusBadRequest,
					Message: "Invalid form data",
				}
			}

			title := ts.Sanitize(r.FormValue("title"))
			body := ts.Sanitize(r.FormValue("body"))
			if title == "" || body == "" {
				return "create_post.html", map[string]any{"Error": "Title and body required"}, nil
			}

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

			var categoryIDs []int
			for _, idStr := range r.Form["category_ids"] {
				if id, err := strconv.Atoi(idStr); err == nil {
					categoryIDs = append(categoryIDs, id)
				}
			}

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

			http.Redirect(w, r, "/posts", http.StatusSeeOther)
			return "", nil, nil

		default:
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}
		}
	}
}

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

func GetPostByIDHandler(db *sql.DB, ts *web.TemplateStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		if r.Method != http.MethodGet {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}
		}

		idStr := strings.TrimPrefix(r.URL.Path, "/posts/")
		id, err := strconv.Atoi(idStr)
		if err != nil {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusBadRequest,
				Message: "Invalid post ID",
			}
		}

		var post models.PostWithDetails
		err = db.QueryRowContext(r.Context(),
			`SELECT p.id, p.user_id, p.title, p.body, p.created_at, u.username,
				COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 ELSE 0 END), 0) AS likes,
				COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 ELSE 0 END), 0) AS dislikes
			FROM posts p
			JOIN users u ON p.user_id = u.id
			LEFT JOIN likes l ON l.target_id = p.id AND l.target_type = 'post'
			WHERE p.id = ?
			GROUP BY p.id`, id).Scan(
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

		rows, err := db.QueryContext(r.Context(),
			`SELECT c.id, c.name
			FROM categories c
			JOIN post_categories pc ON c.id = pc.category_id
			WHERE pc.post_id = ?`, id)
		if err != nil {
			return "", nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"failed to fetch categories",
			)
		}
		defer rows.Close()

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

		rows, err = db.QueryContext(r.Context(),
			`SELECT c.id, c.post_id, c.user_id, c.parent_id, c.content, c.created_at, u.username,
				COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 ELSE 0 END), 0) AS likes,
				COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 ELSE 0 END), 0) AS dislikes
			FROM comments c
			JOIN users u ON c.user_id = u.id
			LEFT JOIN likes l ON l.target_id = c.id AND l.target_type = 'comment'
			WHERE c.post_id = ?
			GROUP BY c.id
			ORDER BY c.created_at`, id)
		if err != nil {
			return "", nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"failed to fetch comments",
			)
		}
		defer rows.Close()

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

		if err := rows.Err(); err != nil {
			return "", nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"error iterating comments",
			)
		}

		comments := buildCommentTree(flatComments)

		userID, _ := r.Context().Value(ctxKeyUserID{}).(int)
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

		return "post.html", map[string]any{
			"Post":     post,
			"Comments": comments,
			"UserID":   userID,
			"IsAdmin":  isAdmin,
		}, nil
	}
}

//--------------------------------------------------------------------------------------|

func buildCommentTree(flat []CommentView) []*CommentView {
	const maxDepth = 10
	byID := make(map[int]*CommentView)
	var roots []*CommentView

	for i := range flat {
		c := &flat[i]
		byID[c.ID] = c
	}

	for _, c := range byID {
		if c.ParentID != nil {
			if parent, ok := byID[*c.ParentID]; ok && parentDepth(parent) < maxDepth {
				parent.Children = append(parent.Children, c)
				continue
			}
		}
		roots = append(roots, c)
	}

	for _, c := range byID {
		sort.SliceStable(c.Children, func(i, j int) bool {
			return c.Children[i].CreatedAt.Before(c.Children[j].CreatedAt)
		})
	}

	return roots
}

func parentDepth(c *CommentView) int {
	depth := 0
	for c.ParentID != nil && depth < 100 {
		depth++
	}
	return depth
}

//--------------------------------------------------------------------------------------|

func (r *DBRepo) GetPosts(
	ctx context.Context,
	userID int,
	filter string,
	categoryID int,
	limit, offset int,
) ([]models.PostWithDetails, error) {

	var whereClauses []string
	var joins []string
	var args []interface{}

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

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to load posts",
		)
	}
	defer rows.Close()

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
	if err := rows.Err(); err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to iterate posts",
		)
	}
	return posts, nil
}

//--------------------------------------------------------------------------------------|

func (r *DBRepo) CreatePost(
	ctx context.Context,
	userID int,
	title, content string,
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

	createdAt := time.Now()
	res, err := tx.ExecContext(ctx,
		`INSERT INTO posts (user_id, title, body, created_at) VALUES (?, ?, ?, ?)`,
		userID, title, content, createdAt)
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
		validCats := map[int]struct{}{}
		rows, _ := r.db.QueryContext(ctx, "SELECT id FROM categories")
		defer rows.Close()
		for rows.Next() {
			var id int
			rows.Scan(&id)
			validCats[id] = struct{}{}
		}

		filtered := categoryIDs[:0]
		for _, id := range categoryIDs {
			if _, ok := validCats[id]; ok {
				filtered = append(filtered, id)
			}
		}
		categoryIDs = filtered
	}

	if len(categoryIDs) > 0 {
		stmt, err := tx.PrepareContext(ctx,
			`INSERT INTO post_categories (post_id, category_id) VALUES (?, ?)`,
		)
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
		Body:      content,
		CreatedAt: time.Now(),
	}, nil
}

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

func (r *DBRepo) DeletePost(ctx context.Context, id int) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM posts WHERE id = ?`, id)
	return err
}

//--------------------------------------------------------------------------------------|

func (r *DBRepo) GetCategories(ctx context.Context) ([]models.Category, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, name 
		FROM categories 
		ORDER BY name ASC`)
	if err != nil {
		return nil, errormsg.WrapError(err,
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
