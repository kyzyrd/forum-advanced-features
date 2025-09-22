package forum

import (
	"database/sql"
	"html/template"
	"net/http"
	"src/internal/errors"
	"src/internal/ui"
	"src/pkg/models"
)

//--------------------------------------------------------------------------------------|

var categoriesTmpl = template.Must(template.ParseFiles(
	"internal/ui/templates/html/base.html",
))

//--------------------------------------------------------------------------------------|

func CreateCategoryHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			ui.RenderTemplate(w, "category_create.html", nil)
			return
		}

		if r.Method != http.MethodPost {
			errors.HandleHTTPError(w, http.StatusMethodNotAllowed, "Метод не разрешён")
			return
		}

		name := ui.Sanitize(r.FormValue("name"))
		if name == "" {
			errors.HandleHTTPError(w, http.StatusBadRequest, "Название обязательно")
			return
		}

		_, err := db.ExecContext(r.Context(),
			`INSERT INTO categories (name) VALUES (?)`, name)
		if err != nil {
			errors.HandleHTTPError(w, http.StatusInternalServerError, "Не удалось создать категорию")
			return
		}

		http.Redirect(w, r, "/categories", http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

func GetCategoriesHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			errors.HandleHTTPError(w, http.StatusMethodNotAllowed, "Метод не разрешён")
			return
		}

		rows, err := db.QueryContext(r.Context(), `SELECT id, name FROM categories`)
		if err != nil {
			errors.HandleHTTPError(w, http.StatusInternalServerError, "Не удалось загрузить категории")
			return
		}
		defer rows.Close()

		var categories []models.Category
		for rows.Next() {
			var c models.Category
			if err := rows.Scan(&c.ID, &c.Name); err != nil {
				errors.HandleHTTPError(w, http.StatusInternalServerError, "Ошибка при чтении категорий")
				return
			}
			categories = append(categories, c)
		}

		ui.RenderTemplate(w, "categories.html", map[string]interface{}{
			"Categories": categories,
		})
	}
}

//--------------------------------------------------------------------------------------|

func GetPostsByCategoryHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		categoryID := r.URL.Path[len("/categories/"):]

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
		if err != nil {
			errors.HandleHTTPError(w, http.StatusInternalServerError, "Не удалось загрузить посты категории")
			return
		}
		defer rows.Close()

		var posts []models.PostWithDetails
		for rows.Next() {
			var p models.PostWithDetails
			if err := rows.Scan(&p.ID, &p.UserID, &p.Title, &p.Body, &p.CreatedAt,
				&p.Username, &p.Likes, &p.Dislikes); err != nil {
				errors.HandleHTTPError(w, http.StatusInternalServerError, "Ошибка при чтении постов")
				return
			}

			catRows, err := db.QueryContext(r.Context(), `
				SELECT c.id, c.name
				FROM categories c
				JOIN post_categories pc ON pc.category_id = c.id
				WHERE pc.post_id = ?`, p.ID)
			if err == nil {
				for catRows.Next() {
					var c models.Category
					if err := catRows.Scan(&c.ID, &c.Name); err == nil {
						p.Categories = append(p.Categories, c)
					}
				}
				catRows.Close()
			}

			posts = append(posts, p)
		}

		ui.RenderTemplate(w, "posts.html", map[string]any{
			"Posts": posts,
		})
	}
}
