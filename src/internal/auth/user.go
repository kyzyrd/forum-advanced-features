package auth

import (
	"context"
	"database/sql"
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

func NewDBRepo(db *sql.DB) *DBRepo {
	return &DBRepo{db: db}
}

//--------------------------------------------------------------------------------------|
// Register — registers a new user.
//--------------------------------------------------------------------------------------|

func (r *DBRepo) Register(ctx context.Context, email, username, password string) (*models.User, error) {
	// Validate inputs
	if err := errormsg.ValidateEmail(email); err != nil {
		return nil, err
	}
	if err := errormsg.ValidateUsername(username); err != nil {
		return nil, err
	}
	if err := errormsg.ValidatePassword(password); err != nil {
		return nil, err
	}

	// Check for duplicates
	var count int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE username = ? OR email = ?`, username, email).Scan(&count)
	if err != nil {
		return nil, errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Failed to check user existence"}
	}
	if count > 0 {
		if r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE username = ?`, username).Scan(&count); count > 0 {
			return nil, errormsg.ErrDuplicateUsername
		}
		return nil, errormsg.ErrDuplicateEmail
	}

	// Hash password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Failed to hash password"}
	}

	// Insert user
	now := time.Now()
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO users (username, email, password_hash, created_at) VALUES (?, ?, ?, ?)`,
		username, email, hashedPassword, now)
	if err != nil {
		return nil, errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Failed to create user"}
	}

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
// Login — authenticates a user.
//--------------------------------------------------------------------------------------|

func (r *DBRepo) Login(ctx context.Context, email, password string) (*models.User, error) {
	// Validate inputs
	if err := errormsg.ValidateEmail(email); err != nil {
		return nil, err
	}
	if err := errormsg.ValidatePassword(password); err != nil {
		return nil, err
	}

	// Fetch user
	var user models.User
	err := r.db.QueryRowContext(ctx,
		`SELECT id, username, email, password_hash, created_at FROM users WHERE email = ?`,
		email).Scan(&user.ID, &user.Username, &user.Email, &user.PasswordHash, &user.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, errormsg.ErrInvalidLogin
	}
	if err != nil {
		return nil, errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Failed to fetch user"}
	}

	// Verify password
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, errormsg.ErrInvalidLogin
	}

	return &user, nil
}
