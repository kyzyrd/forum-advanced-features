package auth

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"time"

	"src/internal/errormsg"
	"src/internal/models"

	"golang.org/x/crypto/bcrypt"
)

//--------------------------------------------------------------------------------------|
// Repository defines user-related operations.
//--------------------------------------------------------------------------------------|

type Repository interface {
	Register(ctx context.Context, email, username, password string) (*models.User, error)
	Login(ctx context.Context, email, password string) (*models.User, error)
}

type DBRepo struct {
	db *sql.DB
}

// NewDBRepo creates a new DBRepo instance.
func NewDBRepo(db *sql.DB) *DBRepo {
	return &DBRepo{db: db}
}

//--------------------------------------------------------------------------------------|
// Register registers a new user.
//--------------------------------------------------------------------------------------|

func (r *DBRepo) Register(ctx context.Context, email, username, password string) (*models.User, error) {
	// Validate inputs
	if err := errormsg.ValidateEmail(email); err != nil {
		return nil, fmt.Errorf("invalid email: %w", err)
	}
	if err := errormsg.ValidateUsername(username); err != nil {
		return nil, fmt.Errorf("invalid username: %w", err)
	}
	if err := errormsg.ValidatePassword(password); err != nil {
		return nil, fmt.Errorf("invalid password: %w", err)
	}

	// Check for existing user
	var count int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE username = ? OR email = ?`, username, email).Scan(&count)
	if err != nil {
		return nil, fmt.Errorf("failed to check user existence: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database query failed"})
	}
	if count > 0 {
		if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE username = ?`, username).Scan(&count); err == nil && count > 0 {
			return nil, errormsg.ErrDuplicateUsername
		}
		return nil, errormsg.ErrDuplicateEmail
	}

	// Hash password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost+2)
	if err != nil {
		return nil, fmt.Errorf("failed to hash password: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Hashing error"})
	}

	// Insert new user
	now := time.Now()
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO users (username, email, password_hash, created_at) VALUES (?, ?, ?, ?)`,
		username, email, hashedPassword, now)
	if err != nil {
		return nil, fmt.Errorf("failed to create user: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database insertion failed"})
	}

	// Get inserted user ID
	id, _ := res.LastInsertId()
	return &models.User{
		ID:           int(id),
		Username:     username,
		Email:        email,
		PasswordHash: string(hashedPassword),
		CreatedAt:    now,
	}, nil
}

//--------------------------------------------------------------------------------------|
// Login authenticates a user.
//--------------------------------------------------------------------------------------|

func (r *DBRepo) Login(ctx context.Context, email, password string) (*models.User, error) {
	// Validate inputs
	if err := errormsg.ValidateEmail(email); err != nil {
		return nil, fmt.Errorf("invalid email: %w", err)
	}
	if err := errormsg.ValidatePassword(password); err != nil {
		return nil, fmt.Errorf("invalid password: %w", err)
	}

	// Fetch user by email
	var user models.User
	err := r.db.QueryRowContext(ctx,
		`SELECT id, username, email, password_hash, created_at FROM users WHERE email = ?`,
		email).Scan(&user.ID, &user.Username, &user.Email, &user.PasswordHash, &user.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, errormsg.ErrInvalidLogin
	}
	if err != nil {
		return nil, fmt.Errorf("failed to fetch user: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database query failed"})
	}

	// Compare password
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, errormsg.ErrInvalidLogin
	}

	// Successful login
	return &user, nil
}
