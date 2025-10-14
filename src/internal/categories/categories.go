package categories

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"context"

	"src/internal/errormsg"
	"src/internal/middleware"
	"src/internal/models"
	"src/internal/security"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|
// Constants and Types
//--------------------------------------------------------------------------------------|

// Repository interface
type Repository interface {
	GetCategories(ctx context.Context) ([]models.Category, error)                                                            // Fetches categories
	GetPostsByCategory(ctx context.Context, categoryID, userID int, filter string, limit, offset int) ([]models.Post, error) // Fetches posts
	CreateCategory(ctx context.Context, name string) (*models.Category, error)                                               // Creates a new category
}

// DBRepo struct
type DBRepo struct {
	db *sql.DB
}

// NewDBRepo function for creating a new DBRepo
func NewDBRepo(db *sql.DB) *DBRepo {
	return &DBRepo{db: db}
}

//--------------------------------------------------------------------------------------|
// CreateCategoryHndlr function for creating a new category handler function
//--------------------------------------------------------------------------------------|

func CreateCategoryHndlr(db *sql.DB, ts *web.TemplateStore, csrfStore *security.CSRFStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		// Check if the request method is POST
		if r.Method != http.MethodPost {
			return "", nil, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"}
		}

		// Parse the form
		if err := r.ParseForm(); err != nil {
			log.Printf("Failed to parse form: %v", err)
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid form data"}
		}

		// Validate the CSRF token
		token := r.FormValue("csrf_token")
		if token == "" || !csrfStore.ValidateCSRF(r,token) {
			return "", nil, errormsg.HTTPError{Code: http.StatusForbidden, Message: "Invalid or missing CSRF token"}
		}

		// Get the category name
		name := ts.Sanitize(r.FormValue("name"))
		name = strings.TrimSpace(name)
		if name == "" {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Category name required"}
		}

		// Create the category
		repo := NewDBRepo(db)
		_, err := repo.CreateCategory(r.Context(), name)
		if err != nil {
			log.Printf("Failed to create category: %v", err)
			return "", nil, errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Failed to create category"}
		}
		return "", nil, nil
	}
}

//--------------------------------------------------------------------------------------|
// GetCategoriesHndlr - Get all categories and display them on the categories page
//--------------------------------------------------------------------------------------|

func GetCategoriesHndlr(db *sql.DB, ts *web.TemplateStore, csrfStore *security.CSRFStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		// Check if the request method is GET
		if r.Method != http.MethodGet {
			return "", nil, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"}
		}

		// Load categories from database
		rows, err := db.QueryContext(r.Context(), `SELECT id, name FROM categories ORDER BY name ASC`)
		if err != nil {
			log.Printf("Failed to load categories: %v", err)
			return "", nil, fmt.Errorf("failed to load categories: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database query failed"})
		}
		defer rows.Close()

		// Scan categories into slice
		var categories []models.Category
		for rows.Next() {
			var c models.Category
			if err := rows.Scan(&c.ID, &c.Name); err != nil {
				log.Printf("Failed to scan category: %v", err)
				return "", nil, fmt.Errorf("failed to read categories: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database scan failed"})
			}
			categories = append(categories, c)
		}

		// Check for errors from iterating over rows.
		if err := rows.Err(); err != nil {
			log.Printf("Failed to load categories: %v", err)
			return "", nil, fmt.Errorf("failed to load categories: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database iteration failed"})
		}

		// Generate CSRF token for forms
		token, err := csrfStore.GenerateCSRF(w,r)
		if err != nil {
			log.Printf("Failed to generate CSRF token: %v", err)
			return "", nil, fmt.Errorf("failed to generate CSRF token: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "CSRF generation failed"})
		}

		// Render categories page
		return "categories.html", map[string]any{
			"Categories": categories,
			"CSRFToken":  token,
		}, nil
	}
}

//--------------------------------------------------------------------------------------|
// GetPostsByCategoryHndlr retrieves posts for a specific category.
//--------------------------------------------------------------------------------------|

func GetPostsByCategoryHndlr(db *sql.DB, ts *web.TemplateStore, csrfStore *security.CSRFStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		// Check if the request method is GET
		if r.Method != http.MethodGet {
			return "", nil, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"}
		}

		// Extract category ID from URL
		categoryID := r.URL.Path[len("/categories/"):]
		if _, err := strconv.Atoi(categoryID); err != nil {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid category_id: must be an integer"}
		}

		// Verify category exists
		var exists bool
		err := db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM categories WHERE id = ?)`, categoryID).Scan(&exists)
		if err != nil {
			log.Printf("Failed to verify category %s existence: %v", categoryID, err)
			return "", nil, fmt.Errorf("failed to verify category: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database query failed"})
		}
		if !exists {
			return "", nil, errormsg.HTTPError{Code: http.StatusNotFound, Message: "Category not found"}
		}

		// Pagination parameters
		limit := 20
		if l := r.URL.Query().Get("limit"); l != "" {
			if n, err := strconv.Atoi(l); err == nil && n > 0 {
				limit = n
			}
		}
		offset := 0
		if o := r.URL.Query().Get("offset"); o != "" {
			if n, err := strconv.Atoi(o); err == nil && n >= 0 {
				offset = n
			}
		}

		// Load posts for the category
		query := `
			SELECT p.id, p.user_id, p.title, p.body, p.created_at, u.username,
			       COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 END), 0) AS likes,
			       COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 END), 0) AS dislikes,
			       GROUP_CONCAT(c.id) AS category_ids,
			       GROUP_CONCAT(c.name) AS category_names
			FROM posts p
			JOIN users u ON p.user_id = u.id
			JOIN post_categories pc ON p.id = pc.post_id
			LEFT JOIN likes l ON l.target_id = p.id AND l.target_type = 'post'
			LEFT JOIN categories c ON pc.category_id = c.id
			WHERE pc.category_id = ?
			GROUP BY p.id
			ORDER BY p.created_at DESC
			LIMIT ? OFFSET ?
		`

		// Execute query
		rows, err := db.QueryContext(r.Context(), query, categoryID, limit, offset)
		if err != nil {
			log.Printf("Failed to load posts for category %s: %v", categoryID, err)
			return "", nil, fmt.Errorf("failed to load category posts: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database query failed"})
		}
		defer rows.Close()

		// Scan posts into slice
		var posts []models.PostWithDetails
		for rows.Next() {
			// Scan post
			var p models.PostWithDetails
			var catIDs, catNames sql.NullString
			if err := rows.Scan(&p.ID, &p.UserID, &p.Title, &p.Body, &p.CreatedAt,
				&p.Username, &p.Likes, &p.Dislikes, &catIDs, &catNames); err != nil {
				log.Printf("Failed to scan post for category %s: %v", categoryID, err)
				return "", nil, fmt.Errorf("failed to read posts: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database scan failed"})
			}

			// Parse categories
			if catIDs.Valid && catNames.Valid {
				ids := strings.Split(catIDs.String, ",")
				names := strings.Split(catNames.String, ",")
				for i, id := range ids {
					if id != "" {
						catID, _ := strconv.Atoi(id)
						p.Categories = append(p.Categories, models.Category{ID: catID, Name: names[i]})
					}
				}
			}

			posts = append(posts, p)
		}

		// Check for errors from iterating over rows.
		if err := rows.Err(); err != nil {
			log.Printf("Failed to load posts for category %s: %v", categoryID, err)
			return "", nil, fmt.Errorf("failed to load category posts: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database iteration failed"})
		}

		// Generate CSRF token for forms
		token, err := csrfStore.GenerateCSRF(w,r)
		if err != nil {
			log.Printf("Failed to generate CSRF token for category %s: %v", categoryID, err)
			return "", nil, fmt.Errorf("failed to generate CSRF token: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "CSRF generation failed"})
		}

		// Render posts page
		return "posts.html", map[string]any{
			"Posts":     posts,
			"CSRFToken": token,
		}, nil
	}
}

//--------------------------------------------------------------------------------------|

func (r *DBRepo) CreateCategory(ctx context.Context, name string) (*models.Category, error) {
	// Trim and validate
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("category name cannot be empty: %w",
			errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Category name cannot be empty"})
	}

	// Execute insert
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO categories (name) VALUES (?)`, name)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, fmt.Errorf("category already exists: %w",
				errormsg.HTTPError{Code: http.StatusConflict, Message: "Category already exists"})
		}
		return nil, fmt.Errorf("failed to insert category: %w",
			errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database insert failed"})
	}

	// Get last inserted ID
	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve last insert ID: %w",
			errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database error"})
	}

	// Return created category
	return &models.Category{
		ID:   int(id),
		Name: name,
	}, nil
}
