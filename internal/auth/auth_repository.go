package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"forum/internal/models"
	"forum/internal/validator"
)

//--------------------------------------------------------------------------------------|

const (
	userFields = "id, username, email, password_hash, google_id, github_id, created_at, role"
)

//--------------------------------------------------------------------------------------|

type Repository interface {
	Register(ctx context.Context, email, username, password string) (*models.User, error)
	Login(ctx context.Context, email, password string) (*models.User, error)
	GetByOAuthID(ctx context.Context, provider, oauthID string) (*models.User, error)
	GetByEmail(ctx context.Context, email string) (*models.User, error)
	GetByID(ctx context.Context, id int) (*models.User, error)
	LinkOAuth(ctx context.Context, userID int, provider, oauthID string) error
	CreateOAuthUser(ctx context.Context, username, email, provider, oauthID string) (*models.User, error)
}

//--------------------------------------------------------------------------------------|

type sqlRepository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) Repository {
	return &sqlRepository{db: db}
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) Register(ctx context.Context, email, username, password string) (*models.User, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("failed to hash password: %w", err)
	}

	now := time.Now().UTC().Truncate(time.Second)

	result, err := r.db.ExecContext(ctx,
		fmt.Sprintf(`INSERT INTO users (username, email, password_hash, created_at, role) 
         VALUES (LOWER(?), LOWER(?), ?, ?, '%s')`, models.RoleUser), username, email, hash, now)

	if err != nil {
		log.Printf("User registration error for email %s: %v", email, err)

		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return nil, validator.ErrUserAlreadyExists
		}
		return nil, fmt.Errorf("database insert error: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve last insert ID: %w", err)
	}

	return &models.User{
		ID:           int(id),
		Username:     username,
		Email:        email,
		PasswordHash: sql.NullString{String: string(hash), Valid: true},
		CreatedAt:    now,
		Role:         models.RoleUser,
	}, nil
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) Login(ctx context.Context, email, password string) (*models.User, error) {
	var user models.User

	err := r.db.QueryRowContext(ctx,
		fmt.Sprintf(`SELECT %s FROM users WHERE email = LOWER(?)`, userFields), email).Scan(
		&user.ID, &user.Username, &user.Email, &user.PasswordHash, &user.GoogleID, &user.GithubID, &user.CreatedAt, &user.Role)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, validator.ErrInvalidCredentials
	}
	if err != nil {
		return nil, fmt.Errorf("database query error: %w", err)
	}

	if !user.PasswordHash.Valid {
		return nil, validator.ErrInvalidCredentials
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash.String), []byte(password)); err != nil {
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return nil, validator.ErrInvalidCredentials
		}
		return nil, fmt.Errorf("password comparison failed: %w", err)
	}

	return &user, nil
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) GetByOAuthID(ctx context.Context, provider, oauthID string) (*models.User, error) {
	if !isValidProvider(provider) {
		return nil, fmt.Errorf("invalid oauth provider: %s", provider)
	}
	var user models.User
	query := fmt.Sprintf("SELECT %s FROM users WHERE %s_id = ?", userFields, provider)

	err := r.db.QueryRowContext(ctx, query, oauthID).Scan(
		&user.ID, &user.Username, &user.Email, &user.PasswordHash, &user.GoogleID, &user.GithubID, &user.CreatedAt, &user.Role)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get user by oauth id failed: %w", err)
	}
	return &user, nil
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) GetByEmail(ctx context.Context, email string) (*models.User, error) {
	var user models.User
	query := fmt.Sprintf("SELECT %s FROM users WHERE email = LOWER(?)", userFields)

	err := r.db.QueryRowContext(ctx, query, email).Scan(
		&user.ID, &user.Username, &user.Email, &user.PasswordHash, &user.GoogleID, &user.GithubID, &user.CreatedAt, &user.Role)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get user by email failed: %w", err)
	}
	return &user, nil
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) GetByID(ctx context.Context, id int) (*models.User, error) {
	var user models.User
	query := fmt.Sprintf("SELECT %s FROM users WHERE id = ?", userFields)

	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&user.ID, &user.Username, &user.Email, &user.PasswordHash, &user.GoogleID, &user.GithubID, &user.CreatedAt, &user.Role)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get user by id failed: %w", err)
	}
	return &user, nil
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) LinkOAuth(ctx context.Context, userID int, provider, oauthID string) error {
	if !isValidProvider(provider) {
		return fmt.Errorf("invalid oauth provider: %s", provider)
	}
	query := fmt.Sprintf("UPDATE users SET %s_id = ? WHERE id = ?", provider)
	_, err := r.db.ExecContext(ctx, query, oauthID, userID)
	if err != nil {
		return fmt.Errorf("link oauth failed: %w", err)
	}
	return nil
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) CreateOAuthUser(ctx context.Context, username, email, provider, oauthID string) (*models.User, error) {
	if !isValidProvider(provider) {
		return nil, fmt.Errorf("invalid oauth provider: %s", provider)
	}
	uniqueUsername := r.ensureUniqueUsername(ctx, username)

	now := time.Now().UTC().Truncate(time.Second)
	query := fmt.Sprintf("INSERT INTO users (username, email, %s_id, created_at, role) VALUES (LOWER(?), LOWER(?), ?, ?, '%s')", provider, models.RoleUser)

	result, err := r.db.ExecContext(ctx, query, uniqueUsername, email, oauthID, now)
	if err != nil {
		return nil, fmt.Errorf("create oauth user failed: %w", err)
	}

	id, _ := result.LastInsertId()
	return &models.User{
		ID:        int(id),
		Username:  uniqueUsername,
		Email:     email,
		CreatedAt: now,
		Role:      models.RoleUser,
	}, nil
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) ensureUniqueUsername(ctx context.Context, username string) string {
	var count int
	baseUsername := username
	i := 1
	for {
		err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM users WHERE username = LOWER(?)", username).Scan(&count)
		if err != nil || count == 0 {
			break
		}
		username = fmt.Sprintf("%s%d", baseUsername, i)
		i++
	}
	return username
}

//--------------------------------------------------------------------------------------|

func isValidProvider(provider string) bool {
	return provider == "google" || provider == "github"
}

//--------------------------------------------------------------------------------------|
