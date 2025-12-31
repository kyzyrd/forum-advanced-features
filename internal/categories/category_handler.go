package categories

import (
	"errors"
	"net/http"

	"forum/internal/middleware"
	"forum/internal/models"
	"forum/internal/validator"
	"forum/internal/web"
)

//--------------------------------------------------------------------------------------|

type Handler struct {
	Repo      Repository
	Templates *web.TemplateStore
}

//--------------------------------------------------------------------------------------|

// List renders the list of all categories.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	identity := middleware.GetIdentity(r.Context())

	categoriesList, err := h.Repo.GetCategories(r.Context())
	if err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}

	h.Templates.RenderTemplate(w, "categories.html", web.LayoutData{
		UserID:   identity.ID,
		UserRole: identity.Role,
		Data: map[string]any{
			"Categories": categoriesList,
		},
	})
}

//--------------------------------------------------------------------------------------|

// Create handles the creation of a new category.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	identity := middleware.GetIdentity(r.Context())

	if r.Method == http.MethodGet {
		h.Templates.RenderTemplate(w, "category_create.html", web.LayoutData{
			UserID:   identity.ID,
			UserRole: identity.Role,
			Data:     map[string]any{},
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
	if err := validator.ValidateCategoryName(name); err != nil {
		h.Templates.RenderTemplate(w, "category_create.html", web.LayoutData{
			UserID:   identity.ID,
			UserRole: identity.Role,
			Data: map[string]any{
				"Error": err.Error(),
			},
		})
		return
	}

	_, err := h.Repo.CreateCategory(r.Context(), name)
	if err != nil {
		if errors.Is(err, models.ErrUniqueConstraint) {
			h.Templates.RenderTemplate(w, "category_create.html", web.LayoutData{
				UserID:   identity.ID,
				UserRole: identity.Role,
				Data: map[string]any{
					"Error": "A category with this name already exists",
				},
			})
		} else {
			web.InternalServerError(w, r, h.Templates, err, identity)
		}
		return
	}

	http.Redirect(w, r, "/categories", http.StatusSeeOther)
}
