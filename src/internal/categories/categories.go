package categories

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"strings"

	"src/internal/errormsg"
	"src/internal/middleware"
	"src/internal/models"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|
// Repository
//--------------------------------------------------------------------------------------|

type Repository interface {
	GetCategories(ctx context.Context) ([]models.Category, error)
	GetPostsByCategory(
		ctx context.Context,
		categoryID, userID int,
		filter string,
		limit, offset int,
	) ([]models.Post, error)
	CreateCategory(
		ctx context.Context,
		name string,
	) (*models.Category, error)
}

type DBRepo struct {
	db *sql.DB
}

func NewDBRepo(db *sql.DB) *DBRepo {
	return &DBRepo{db: db}
}

//--------------------------------------------------------------------------------------|
// CreateCategoryHandler creates a new category and redirects to the categories page
//--------------------------------------------------------------------------------------|

func CreateCategoryHandler(db *sql.DB, ts *web.TemplateStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Printf("[handler] /categories/create handler triggered")

		// Check if the request method is POST
		if r.Method != http.MethodPost {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}
		}

		// Get the category name from the form
		name := ts.Sanitize(r.FormValue("name"))
		if name == "" || len([]rune(name)) > 50 {
			return "categories.html", map[string]any{
				"Error": "Category name required",
			}, nil
		}

		// Create the category in the database
		repo := NewDBRepo(db)
		_, err := repo.CreateCategory(r.Context(), name)
		if err != nil {
			log.Printf("Failed to create category: %v", err)
			return "categories.html", map[string]any{
				"Error": err.Error(),
			}, nil
		}

		// Redirect to the categories page
		http.Redirect(w, r, "/categories", http.StatusSeeOther)
		return "", nil, nil
	}
}

//--------------------------------------------------------------------------------------|
// GetCategoriesHandler returns a list of categories for the categories page
//--------------------------------------------------------------------------------------|

func GetCategoriesHandler(db *sql.DB, ts *web.TemplateStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Printf("[handler] /categories handler triggered")

		// Check if the request method is GET
		if r.Method != http.MethodGet {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}
		}

		// Query the database for all categories ordered by name
		rows, err := db.QueryContext(
			r.Context(),
			`SELECT id, name 
			FROM categories 
			ORDER BY name ASC`,
		)
		if err != nil {
			log.Printf("Failed to load categories: %v", err)
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusInternalServerError,
				Message: "Database query failed",
			}
		}
		defer rows.Close()

		// Iterate over the rows and append each category to the slice
		var categories []models.Category
		for rows.Next() {
			var c models.Category
			if err := rows.Scan(&c.ID, &c.Name); err != nil {
				log.Printf("Failed to scan category: %v", err)
				return "", nil, errormsg.HTTPError{
					Code:    http.StatusInternalServerError,
					Message: "Database scan failed",
				}
			}
			categories = append(categories, c)
		}

		// Check for any errors during iteration
		if err := rows.Err(); err != nil {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusInternalServerError,
				Message: "Database iteration failed",
			}
		}

		// Render the categories page with the list of categories and any errors
		return "categories.html", map[string]any{"Categories": categories}, nil
	}
}

//--------------------------------------------------------------------------------------|
// CreateCategory creates a new category in the database and returns the category
//--------------------------------------------------------------------------------------|

func (r *DBRepo) CreateCategory(
	ctx context.Context,
	name string,
) (*models.Category, error) {
	// Begin a transaction
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, errormsg.WrapError(err, http.StatusInternalServerError, "failed to begin transaction")
	}
	defer tx.Rollback()

	// Validate the category name
	if name == "" {
		tx.Rollback()
		return nil, errormsg.HTTPError{
			Code:    http.StatusBadRequest,
			Message: "Category name cannot be empty",
		}
	}

	// Insert the category into the database
	res, err := r.db.ExecContext(
		ctx,
		`INSERT INTO categories (name) 
		VALUES (?)`,
		name,
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			tx.Rollback()
			return nil, errormsg.HTTPError{
				Code:    http.StatusConflict,
				Message: "Category already exists",
			}
		}
		tx.Rollback()
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to insert category",
		)
	}

	// Retrieve the ID of the inserted row
	id, err := res.LastInsertId()
	if err != nil {
		tx.Rollback()
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to retrieve last insert ID",
		)
	}

	// Commit the transaction
	if err := tx.Commit(); err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to commit transaction",
		)
	}

	// Return the category with the ID and name
	return &models.Category{ID: int(id), Name: name}, nil
}

//--------------------------------------------------------------------------------------|
// GetCategories returns a list of categories from the database in alphabetical order
//--------------------------------------------------------------------------------------|

func (r *DBRepo) GetCategories(ctx context.Context) ([]models.Category, error) {

	// Query the database for all categories ordered by name
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT id, name 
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

	// Iterate over the rows and append each category to the slice
	var categories []models.Category
	for rows.Next() {
		var c models.Category
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"Failed to scan category row",
			)
		}
		categories = append(categories, c)
	}

	// Check for any errors during iteration
	if err := rows.Err(); err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Category iteration error",
		)
	}

	// Return the list of categories
	return categories, nil
}

//--------------------------------------------------------------------------------------|
// GetPostsByCategory returns a list of posts for a specific category from the database
//--------------------------------------------------------------------------------------|

func (r *DBRepo) GetPostsByCategory(
	ctx context.Context,
	categoryID, userID int,
	filter string,
	limit, offset int,
) ([]models.PostWithDetails, error) {

	// Query the database for posts in the specified category
	query := `
		SELECT 
			p.id,
			p.user_id,
			p.title,
			p.body,
			p.created_at,
			u.username,
			COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 ELSE 0 END), 0) AS likes,
			COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 ELSE 0 END), 0) AS dislikes
		FROM posts p
		JOIN users u ON u.id = p.user_id
		JOIN post_categories pc ON pc.post_id = p.id
		JOIN categories c ON c.id = pc.category_id
		LEFT JOIN likes l ON l.target_id = p.id AND l.target_type = 'post'
		WHERE c.id = ?`

	args := []any{categoryID}

	// Filter by user ID
	if userID > 0 {
		query += " AND p.user_id = ?"
		args = append(args, userID)
	}

	// Filter by title or body
	if filter != "" {
		filter = "%" + strings.ToLower(filter) + "%"
		query += " AND (LOWER(p.title) LIKE ? OR LOWER(p.body) LIKE ?)"
		args = append(args, "%"+strings.ToLower(filter)+"%", "%"+strings.ToLower(filter)+"%")
	}

	// Apply pagination
	query += `
		GROUP BY p.id, u.username
		ORDER BY p.created_at DESC
		LIMIT ? OFFSET ?`

	// Add pagination parameters
	args = append(args, limit, offset)

	// Execute the query
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to query posts by category",
		)
	}
	defer rows.Close()

	// Iterate over the rows
	var posts []models.PostWithDetails
	for rows.Next() {
		var post models.PostWithDetails
		if err := rows.Scan(
			&post.ID,
			&post.UserID,
			&post.Title,
			&post.Body,
			&post.CreatedAt,
			&post.Username,
			&post.Likes,
			&post.Dislikes,
		); err != nil {
			return nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"Failed to scan post row",
			)
		}

		// Query the database for categories associated with the post
		catRows, err := r.db.QueryContext(
			ctx,
			`SELECT c.id, c.name
			FROM categories c
			JOIN post_categories pc ON pc.category_id = c.id
			WHERE pc.post_id = ?`,
			post.ID,
		)
		if err != nil {
			return nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"Failed to query post categories",
			)
		}

		// Iterate over the rows and append each category to the slice
		for catRows.Next() {
			var cat models.Category
			if err := catRows.Scan(&cat.ID, &cat.Name); err != nil {
				catRows.Close()
				return nil, errormsg.WrapError(
					err,
					http.StatusInternalServerError,
					"Failed to scan post category row",
				)
			}
			post.Categories = append(post.Categories, cat)
		}
		catRows.Close()

		// Append the post to the slice
		posts = append(posts, post)
	}

	// Check for any errors during iteration
	if err := rows.Err(); err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Post iteration error",
		)
	}

	// Return the list of posts
	return posts, nil
}
