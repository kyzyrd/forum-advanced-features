package categories

import (
	"errors"
	"net/http"

	"src/internal/auth"
	"src/internal/errmsg"
	"src/internal/models"
	"src/internal/sessions"
	"src/internal/utils"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|

// GetCategoriesHandler handles retrieving the list of all categories.
func GetCategoriesHandler(repo *DBRepo, authRepo *auth.DBRepo, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := utils.GetUserID(r.Context(), r, sm)

		user, _ := authRepo.GetByID(r.Context(), userID)
		role := models.RoleUser
		if user != nil {
			role = user.Role
		}

		categoriesList, err := repo.GetCategories(r.Context())
		if err != nil {
			web.InternalServerError(w, r, ts, err, userID, role)
			return
		}

		ts.RenderTemplate(w, "categories.html", map[string]any{
			"Categories": categoriesList,
			"UserID":     userID,
			"UserRole":   role,
		})
	}
}

//--------------------------------------------------------------------------------------|

// CreateCategoryHandler handles the creation of a new category.
func CreateCategoryHandler(repo *DBRepo, authRepo *auth.DBRepo, ts *web.TemplateStore, sm *sessions.SessionManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := utils.GetUserID(r.Context(), r, sm)

		user, _ := authRepo.GetByID(r.Context(), userID)
		role := models.RoleUser
		if user != nil {
			role = user.Role
		}

		if r.Method == http.MethodGet {
			ts.RenderTemplate(w, "category_create.html", map[string]any{
				"UserID":   userID,
				"UserRole": role,
			})
			return
		}

		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		if err := r.ParseForm(); err != nil {
			http.Error(w, "Invalid form data", http.StatusBadRequest)
			return
		}

		name := r.FormValue("name")
		if err := errmsg.ValidateCategoryName(name); err != nil {
			ts.RenderTemplate(w, "category_create.html", map[string]any{
				"Error":    err.Error(),
				"UserID":   userID,
				"UserRole": role,
			})
			return
		}

		_, err := repo.CreateCategory(r.Context(), name)
		if err != nil {
			if errors.Is(err, errmsg.ErrUniqueConstraint) {
				ts.RenderTemplate(w, "category_create.html", map[string]any{
					"Error":    "A category with this name already exists",
					"UserID":   userID,
					"UserRole": role,
				})
			} else {
				web.InternalServerError(w, r, ts, err, userID, role)
			}
			return
		}

		http.Redirect(w, r, "/categories", http.StatusSeeOther)
	}
}
