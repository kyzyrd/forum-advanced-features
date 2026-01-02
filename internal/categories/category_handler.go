// Package categories provides functionality for managing post categories
// including creation, listing, and assignment to posts.
package categories

import (
	"errors"
	"net/http"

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

func (h *Handler) List(w http.ResponseWriter, r *http.Request) error {
	identity := models.GetIdentity(r.Context())

	categoriesList, err := h.Repo.GetCategories(r.Context())
	if err != nil {
		return err
	}

	_ = h.Templates.RenderTemplate(w, web.TemplateCategories, web.LayoutData{
		UserID:   identity.ID,
		UserRole: identity.Role,
		Data: map[string]any{
			"Categories": categoriesList,
		},
	})
	return nil
}

//--------------------------------------------------------------------------------------|

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) error {
	identity := models.GetIdentity(r.Context())

	if r.Method == http.MethodGet {
		_ = h.Templates.RenderTemplate(w, web.TemplateCategoryCreate, web.LayoutData{
			UserID:   identity.ID,
			UserRole: identity.Role,
			Data:     map[string]any{},
		})
		return nil
	}

	if err := r.ParseForm(); err != nil {
		return web.StatusError{Code: http.StatusBadRequest, Err: errors.New("Invalid form data")}
	}

	name := r.FormValue("name")
	if err := validator.ValidateCategoryName(name); err != nil {
		_ = h.Templates.RenderTemplate(w, web.TemplateCategoryCreate, web.LayoutData{
			UserID:   identity.ID,
			UserRole: identity.Role,
			Data: map[string]any{
				"Error": err.Error(),
			},
		})
		return nil
	}

	_, err := h.Repo.CreateCategory(r.Context(), name)
	if err != nil {
		if errors.Is(err, models.ErrUniqueConstraint) {
			_ = h.Templates.RenderTemplate(w, web.TemplateCategoryCreate, web.LayoutData{
				UserID:   identity.ID,
				UserRole: identity.Role,
				Data: map[string]any{
					"Error": "A category with this name already exists",
				},
			})
			return nil
		}
		return err
	}

	http.Redirect(w, r, web.RouteCategories, http.StatusSeeOther)
	return nil
}
