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
	"internal/ui/templates/html/categories.html",
))

//--------------------------------------------------------------------------------------|

func CreateCategoryHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			ui.RenderTemplate(w, "categories.html", nil)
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
