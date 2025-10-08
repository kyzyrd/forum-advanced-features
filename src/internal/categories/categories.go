package categories

import (
	"database/sql"
	"html/template"
	"net/http"
	"src/internal/errors"
	"src/internal/models"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|

// Pre-parse templates to avoid parsing them on each request
var categoriesTmpl = template.Must(template.ParseFiles(
	"internal/web/templates/base.html",
))

//--------------------------------------------------------------------------------------|

// CreateCategoryHandler handles the creation of a new category.
func CreateCategoryHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Only allow GET and POST methods
		if r.Method == http.MethodGet {
			web.RenderTemplate(w, "category_create.html", nil)
			return
		}

		// Handle only POST method for category creation
		if r.Method != http.MethodPost {
			errors.HandleHTTPError(w, http.StatusMethodNotAllowed, "Метод не разрешён")
			return
		}

		// Parse form data
		name := web.Sanitize(r.FormValue("name"))
		if name == "" {
			errors.HandleHTTPError(w, http.StatusBadRequest, "Название обязательно")
			return
		}

		// Insert new category into the database
		_, err := db.ExecContext(r.Context(),
			`INSERT INTO categories (name) VALUES (?)`, name)
		// Handle potential database errors
		if err != nil {
			errors.HandleHTTPError(w, http.StatusInternalServerError, "Не удалось создать категорию")
			return
		}

		// Redirect to categories list after successful creation
		http.Redirect(w, r, "/categories", http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

// GetCategoriesHandler retrieves and displays all categories.
func GetCategoriesHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Only allow GET method
		if r.Method != http.MethodGet {
			errors.HandleHTTPError(w, http.StatusMethodNotAllowed, "Метод не разрешён")
			return
		}

		// Query all categories from the database
		rows, err := db.QueryContext(r.Context(), `SELECT id, name FROM categories`)
		if err != nil {
			errors.HandleHTTPError(w, http.StatusInternalServerError, "Не удалось загрузить категории")
			return
		}
		defer rows.Close()

		// Read categories into a slice
		var categories []models.Category
		for rows.Next() {
			// Scan category details
			var c models.Category
			if err := rows.Scan(&c.ID, &c.Name); err != nil {
				errors.HandleHTTPError(w, http.StatusInternalServerError, "Ошибка при чтении категорий")
				return
			}
			categories = append(categories, c)
		}

		// Render the categories template with the retrieved categories
		web.RenderTemplate(w, "categories.html", map[string]interface{}{
			"Categories": categories,
		})
	}
}

//--------------------------------------------------------------------------------------|

// GetPostsByCategoryHandler retrieves and displays posts for a specific category.
func GetPostsByCategoryHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Extract category ID from URL
		categoryID := r.URL.Path[len("/categories/"):]

		// Query posts belonging to the specified category
		rows, err := db.QueryContext(r.Context(), `
			SELECT p.id, p.user_id, p.title, p.body, p.created_at, u.username,
			       COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 END), 0) AS likes,
			       COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 END), 0) AS dislikes
			FROM posts p
			JOIN users u ON p.user_id = u.id
			JOIN post_categories pc ON p.id = pc.post_id
			LEFT JOIN likes l ON l.target_id = p.id AND l.target_type = 'post'
			WHERE pc.category_id = ?
			GROUP BY p.id
			ORDER BY p.created_at DESC
		`, categoryID)

		// Handle potential database errors
		if err != nil {
			errors.HandleHTTPError(w, http.StatusInternalServerError, "Не удалось загрузить посты категории")
			return
		}
		defer rows.Close()

		// Read posts into a slice
		var posts []models.PostWithDetails
		for rows.Next() {
			// Scan post details
			var p models.PostWithDetails
			if err := rows.Scan(&p.ID, &p.UserID, &p.Title, &p.Body, &p.CreatedAt,
				&p.Username, &p.Likes, &p.Dislikes); err != nil {
				errors.HandleHTTPError(w, http.StatusInternalServerError, "Ошибка при чтении постов")
				return
			}

			// Fetch categories for each post
			catRows, err := db.QueryContext(r.Context(), `
				SELECT c.id, c.name
				FROM categories c
				JOIN post_categories pc ON pc.category_id = c.id
				WHERE pc.post_id = ?`, p.ID)
			// Handle potential database errors
			if err == nil {
				for catRows.Next() {
					// Scan category details
					var c models.Category
					if err := catRows.Scan(&c.ID, &c.Name); err == nil {
						p.Categories = append(p.Categories, c)
					}
				}
				catRows.Close()
			}

			// Append post to the list
			posts = append(posts, p)
		}

		// Render the posts template with the retrieved posts
		web.RenderTemplate(w, "posts.html", map[string]any{
			"Posts": posts,
		})
	}
}
