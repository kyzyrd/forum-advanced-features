package categories

import (
	"database/sql"
	"net/http"
	"src/internal/errormsg"
	"src/internal/models"
	"src/internal/web"
)

// CreateCategoryHandler handles new category creation.
func CreateCategoryHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			web.RenderTemplate(w, "category_create.html", nil)
			return
		}
		if r.Method != http.MethodPost {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"})
			return
		}

		name := web.Sanitize(r.FormValue("name"))
		if name == "" {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Name required"})
			return
		}

		_, err := db.ExecContext(r.Context(), `INSERT INTO categories (name) VALUES (?)`, name)
		if err != nil {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Failed to create category"})
			return
		}

		http.Redirect(w, r, "/categories", http.StatusSeeOther)
	}
}

// GetCategoriesHandler retrieves all categories.
func GetCategoriesHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"})
			return
		}

		rows, err := db.QueryContext(r.Context(), `SELECT id, name FROM categories`)
		if err != nil {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Failed to load categories"})
			return
		}
		defer rows.Close()

		var categories []models.Category
		for rows.Next() {
			var c models.Category
			if err := rows.Scan(&c.ID, &c.Name); err != nil {
				errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Failed to read categories"})
				return
			}
			categories = append(categories, c)
		}

		if err := rows.Err(); err != nil {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Failed to load categories"})
			return
		}

		web.RenderTemplate(w, "categories.html", map[string]interface{}{
			"Categories": categories,
		})
	}
}

// GetPostsByCategoryHandler retrieves posts for a specific category.
func GetPostsByCategoryHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"})
			return
		}

		userID, ok := r.Context().Value("user_id").(int)
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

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
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Failed to load category posts"})
			return
		}
		defer rows.Close()

		var posts []models.PostWithDetails
		for rows.Next() {
			var p models.PostWithDetails
			if err := rows.Scan(&p.ID, &p.UserID, &p.Title, &p.Body, &p.CreatedAt,
				&p.Username, &p.Likes, &p.Dislikes); err != nil {
				errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Failed to read posts"})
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

			tagRows, err := db.QueryContext(r.Context(), `
				SELECT t.id, t.name
				FROM tags t
				JOIN post_tags pt ON pt.tag_id = t.id
				WHERE pt.post_id = ?`, p.ID)
			if err == nil {
				for tagRows.Next() {
					var t models.Tag
					if err := tagRows.Scan(&t.ID, &t.Name); err == nil {
						p.Tags = append(p.Tags, t)
					}
				}
				tagRows.Close()
			}

			posts = append(posts, p)
		}

		if err := rows.Err(); err != nil {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Failed to load category posts"})
			return
		}

		web.RenderTemplate(w, "posts.html", map[string]any{
			"Posts": posts,
		})
	}
}
