package auth

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"time"

	"src/internal/errormsg"
	"src/internal/models"

	"golang.org/x/crypto/bcrypt"
)

//--------------------------------------------------------------------------------------|
// Repository defines methods for user authentication and registration.
//--------------------------------------------------------------------------------------|

type Repository interface {
	Register(ctx context.Context, email, username, password string) (*models.User, error)
	Login(ctx context.Context, email, password string) (*models.User, error)
}

type DBRepo struct {
	db *sql.DB
}

//--------------------------------------------------------------------------------------|
// NewDBRepo creates a new DBRepo instance.
//--------------------------------------------------------------------------------------|

func NewDBRepo(db *sql.DB) *DBRepo {
	return &DBRepo{db: db}
}

//--------------------------------------------------------------------------------------|
// Register creates a new user in the database.
//--------------------------------------------------------------------------------------|

func (r *DBRepo) Register(ctx context.Context, email, username, password string) (*models.User, error) {
	if err := errormsg.ValidateEmail(email); err != nil {
		return nil, fmt.Errorf("invalid email: %w", err)
	}
	if err := errormsg.ValidateUsername(username); err != nil {
		return nil, fmt.Errorf("invalid username: %w", err)
	}
	if err := errormsg.ValidatePassword(password); err != nil {
		return nil, fmt.Errorf("invalid password: %w", err)
	}
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost+2)
	if err != nil {
		return nil, fmt.Errorf("failed to hash password: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Hashing error"})
	}
	now := time.Now()
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO users (username, email, password_hash, created_at, role, blocked) VALUES (?, ?, ?, ?, ?, ?)`,
		username, email, hashedPassword, now, "user", false)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed: users.email") {
			return nil, errormsg.ErrDuplicateEmail
		}
		if strings.Contains(err.Error(), "UNIQUE constraint failed: users.username") {
			return nil, errormsg.ErrDuplicateUsername
		}
		return nil, fmt.Errorf("failed to create user: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: err.Error()})
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("failed to get user ID: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database error"})
	}
	return &models.User{
		ID:           int(id),
		Username:     username,
		Email:        email,
		PasswordHash: string(hashedPassword),
		CreatedAt:    now,
		Role:         "user",
		Blocked:      false,
	}, nil
}

//--------------------------------------------------------------------------------------|
// Login authenticates a user.
//--------------------------------------------------------------------------------------|

func (r *DBRepo) Login(ctx context.Context, email, password string) (*models.User, error) {
	if err := errormsg.ValidateEmail(email); err != nil {
		return nil, fmt.Errorf("invalid email: %w", err)
	}
	if err := errormsg.ValidatePassword(password); err != nil {
		return nil, fmt.Errorf("invalid password: %w", err)
	}
	var user models.User
	err := r.db.QueryRowContext(ctx,
		`SELECT id, username, email, password_hash, created_at, role, blocked FROM users WHERE email = ?`,
		email).Scan(&user.ID, &user.Username, &user.Email, &user.PasswordHash, &user.CreatedAt, &user.Role, &user.Blocked)
	if err == sql.ErrNoRows {
		return nil, errormsg.ErrInvalidLogin
	}
	if err != nil {
		return nil, fmt.Errorf("failed to fetch user: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database query failed"})
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, errormsg.ErrInvalidLogin
	}
	return &user, nil
}
