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

type Repository interface {
	GetCategories(ctx context.Context) ([]models.Category, error)
	GetPostsByCategory(ctx context.Context, categoryID, userID int, filter string, limit, offset int) ([]models.Post, error)
	CreateCategory(ctx context.Context, name string) (*models.Category, error)
}

type DBRepo struct {
	db *sql.DB
}

func NewDBRepo(db *sql.DB) *DBRepo {
	return &DBRepo{db: db}
}

func CreateCategoryHndlr(db *sql.DB, ts *web.TemplateStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		if r.Method != http.MethodPost {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}
		}

		name := strings.TrimSpace(r.FormValue("name"))
		if name == "" {
			return "categories.html", map[string]any{
				"Error": "Category name required",
			}, nil
		}

		repo := NewDBRepo(db)
		_, err := repo.CreateCategory(r.Context(), name)
		if err != nil {
			log.Printf("Failed to create category: %v", err)
			return "categories.html", map[string]any{
				"Error": err.Error(),
			}, nil
		}

		http.Redirect(w, r, "/categories", http.StatusSeeOther)
		return "", nil, nil
	}
}

func GetCategoriesHndlr(db *sql.DB, ts *web.TemplateStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		if r.Method != http.MethodGet {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}
		}

		rows, err := db.QueryContext(r.Context(), `SELECT id, name FROM categories ORDER BY name ASC`)
		if err != nil {
			log.Printf("Failed to load categories: %v", err)
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusInternalServerError,
				Message: "Database query failed",
			}
		}
		defer rows.Close()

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

		if err := rows.Err(); err != nil {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusInternalServerError,
				Message: "Database iteration failed",
			}
		}

		return "categories.html", map[string]any{
			"Categories": categories,
		}, nil
	}
}

func (r *DBRepo) CreateCategory(ctx context.Context, name string) (*models.Category, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errormsg.HTTPError{
			Code:    http.StatusBadRequest,
			Message: "Category name cannot be empty",
		}
	}

	res, err := r.db.ExecContext(ctx, `INSERT INTO categories (name) VALUES (?)`, name)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, errormsg.HTTPError{
				Code:    http.StatusConflict,
				Message: "Category already exists",
			}
		}
		return nil, errormsg.WrapError(err, http.StatusInternalServerError, "Failed to insert category")
	}

	id, err := res.LastInsertId()
	if err != nil {
		return nil, errormsg.WrapError(err, http.StatusInternalServerError, "Failed to retrieve last insert ID")
	}

	return &models.Category{ID: int(id), Name: name}, nil
}
