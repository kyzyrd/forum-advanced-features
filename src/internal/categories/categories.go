package categories

import (
	"database/sql"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	"src/internal/errormsg"
	"src/internal/middleware"
	"src/internal/models"
	"src/internal/security"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|
// CreateCategoryHndlr handles creating new categories.
//--------------------------------------------------------------------------------------|

func CreateCategoryHndlr(db *sql.DB, tmpl *template.Template, csrfStore *security.CSRFStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		// Handle GET request
		if r.Method == http.MethodGet {
			// Generate CSRF token for form
			token, err := csrfStore.GenerateCSRF()
			// Handle error
			if err != nil {
				log.Printf("Failed to generate CSRF token: %v", err)
				return "category_create.html", map[string]any{"Error": "Failed to generate CSRF token"}, nil
			}
			return "category_create.html", map[string]any{"CSRFToken": token}, nil
		}

		// Handle POST request
		if r.Method != http.MethodPost {
			return "", nil, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"}
		}

		// Parse form data
		if err := r.ParseForm(); err != nil {
			return "category_create.html", map[string]any{"Error": "Invalid form data"}, nil
		}

		// Validate CSRF token
		token := r.FormValue("csrf_token")
		if token == "" {
			return "category_create.html", map[string]any{"Error": "CSRF token missing"}, nil
		}
		if !csrfStore.ValidateCSRF(token) {
			return "category_create.html", map[string]any{"Error": "Invalid or expired CSRF token"}, nil
		}

		ts, err := web.NewTemplateStore(os.Getenv("TEMPLATE_DIR"))
		if err != nil {
			log.Fatalf("Failed to initialize TemplateStore: %v", err)
		}

		// Sanitize and validate category name
		name := ts.Sanitize(r.FormValue("name"))
		if name == "" {
			return "category_create.html", map[string]any{"Error": "Name required"}, nil
		}

		// Check for duplicate category name
		var exists bool
		err = db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM categories WHERE name = ?)`, name).Scan(&exists)
		if err != nil {
			log.Printf("Failed to check category %s existence: %v", name, err)
			return "", nil, fmt.Errorf("failed to check category: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database query failed"})
		}
		if exists {
			return "category_create.html", map[string]any{"Error": "Category name already exists"}, nil
		}

		// Insert new category
		_, err = db.ExecContext(r.Context(), `INSERT INTO categories (name) VALUES (?)`, name)
		if err != nil {
			log.Printf("Failed to create category %s: %v", name, err)
			return "", nil, fmt.Errorf("failed to create category: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database insertion failed"})
		}

		// Redirect to categories list
		http.Redirect(w, r, "/categories", http.StatusSeeOther)
		return "", nil, nil
	}
}

//--------------------------------------------------------------------------------------|
// GetCategoriesHndlr retrieves and displays all categories.
//--------------------------------------------------------------------------------------|

func GetCategoriesHndlr(db *sql.DB, tmpl *template.Template, csrfStore *security.CSRFStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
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
		token, err := csrfStore.GenerateCSRF()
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

func GetPostsByCategoryHndlr(db *sql.DB, tmpl *template.Template, csrfStore *security.CSRFStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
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
		rows, err := db.QueryContext(r.Context(), query, categoryID, limit, offset)
		if err != nil {
			log.Printf("Failed to load posts for category %s: %v", categoryID, err)
			return "", nil, fmt.Errorf("failed to load category posts: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database query failed"})
		}
		defer rows.Close()

		// Scan posts into slice
		var posts []models.PostWithDetails
		for rows.Next() {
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
		token, err := csrfStore.GenerateCSRF()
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
