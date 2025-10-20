package categories

import (
	"context"
	"database/sql"
	"net/http"
	"src/internal/errormsg"
	"src/internal/models"
	"src/internal/sessions"
	"src/internal/web"
)

type Repository interface {
	GetCategories(ctx context.Context) ([]models.Category, error)
	CreateCategory(ctx context.Context, name string) (*models.Category, error)
}

type DBRepo struct {
	db *sql.DB
}

func NewDBRepo(db *sql.DB) *DBRepo {
	return &DBRepo{db: db}
}

func GetCategoriesHandler(db *sql.DB, ts *web.TemplateStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		repo := NewDBRepo(db)
		categories, err := repo.GetCategories(r.Context())
		if err != nil {
			http.Error(w, "Failed to load categories", http.StatusInternalServerError)
			return
		}
		ts.RenderTemplate(w, "categories.html", map[string]any{
			"Categories": categories,
			"UserID":     getUserID(r),
		})
	}
}

func CreateCategoryHandler(db *sql.DB, ts *web.TemplateStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := getUserID(r)
		if userID == 0 {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		if r.Method == http.MethodGet {
			ts.RenderTemplate(w, "category_create.html", map[string]any{"UserID": userID})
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
		if err := errormsg.ValidateCategoryName(name); err != nil {
			ts.RenderTemplate(w, "category_create.html", map[string]any{
				"Error":  err.Error(),
				"UserID": userID,
			})
			return
		}

		repo := NewDBRepo(db)
		_, err := repo.CreateCategory(r.Context(), name)
		if err != nil {
			ts.RenderTemplate(w, "category_create.html", map[string]any{
				"Error":  "Failed to create category",
				"UserID": userID,
			})
			return
		}
		http.Redirect(w, r, "/categories", http.StatusSeeOther)
	}
}

func (r *DBRepo) GetCategories(ctx context.Context) ([]models.Category, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, name FROM categories ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var categories []models.Category
	for rows.Next() {
		var c models.Category
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		categories = append(categories, c)
	}
	return categories, nil
}

func (r *DBRepo) CreateCategory(ctx context.Context, name string) (*models.Category, error) {
	result, err := r.db.ExecContext(ctx, `INSERT INTO categories (name) VALUES (?)`, name)
	if err != nil {
		return nil, err
	}
	id, _ := result.LastInsertId()
	return &models.Category{ID: int(id), Name: name}, nil
}

func getUserID(r *http.Request) int {
	cookie, err := r.Cookie("session_id")
	if err != nil {
		return 0
	}
	session, err := sessions.NewSessionManager(nil, 0).GetSession(r.Context(), cookie.Value)
	if err != nil {
		return 0
	}
	return session.UserID
}
