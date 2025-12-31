package categories

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"forum/internal/models"
)

//--------------------------------------------------------------------------------------|

type Repository interface {
	GetCategories(ctx context.Context) ([]models.Category, error)
	CreateCategory(ctx context.Context, name string) (*models.Category, error)
}

type sqlRepository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) Repository {
	return &sqlRepository{db: db}
}

//--------------------------------------------------------------------------------------|

// GetCategories retrieves all categories from the database.
func (r *sqlRepository) GetCategories(ctx context.Context) ([]models.Category, error) {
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

//--------------------------------------------------------------------------------------|

// CreateCategory adds a new category to the database.
func (r *sqlRepository) CreateCategory(ctx context.Context, name string) (*models.Category, error) {
	result, err := r.db.ExecContext(ctx, `INSERT INTO categories (name) VALUES (?)`, name)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return nil, models.ErrUniqueConstraint
		}

		return nil, fmt.Errorf("create category failed: %w", err)
	}
	id, _ := result.LastInsertId()
	return &models.Category{ID: int(id), Name: name}, nil
}
