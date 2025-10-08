package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"src/internal/models"

	"golang.org/x/crypto/bcrypt"
)

//--------------------------------------------------------------------------------------|

// Predefined errors for common authentication issues.
var (
	ErrDuplicateEmail    = errors.New("email already exists")
	ErrDuplicateUsername = errors.New("username already exists")
	ErrInvalidLogin      = errors.New("invalid email or password")
)

//--------------------------------------------------------------------------------------|
// Models
//--------------------------------------------------------------------------------------|

type User struct {
	ID       int64
	Email    string
	Username string
	Password string
}

type Session struct {
	ID        string
	UserID    int64
	ExpiresAt time.Time
}

//--------------------------------------------------------------------------------------|

func NewSessionID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

//--------------------------------------------------------------------------------------|

// Repository defines the interface for user authentication operations.
type Repository interface {
	Register(ctx context.Context, email, username, password string) (*models.User, error)
	Login(ctx context.Context, email, password string) (*models.User, error)
}

type DBRepo struct {
	db *sql.DB
}

//--------------------------------------------------------------------------------------|

// NewDBRepo creates a new DBRepo with the given database connection.
func NewDBRepo(db *sql.DB) *DBRepo {
	return &DBRepo{db: db}
}

//--------------------------------------------------------------------------------------|

// Register registers a new user with the provided email, username, and password.
func (r *DBRepo) Register(ctx context.Context, email, username, password string) (*models.User, error) {
	// Hash the password using bcrypt
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	// Insert the new user into the database
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO users (email, username, password_hash) VALUES (?, ?, ?)`,
		email, username, string(hash))

	// Handle potential duplicate email or username errors
	if err != nil {
		msg := strings.ToLower(err.Error())
		switch {
		case strings.Contains(msg, "email"):
			return nil, ErrDuplicateEmail
		case strings.Contains(msg, "username"):
			return nil, ErrDuplicateUsername
		default:
			return nil, err
		}
	}

	// Retrieve the ID of the newly inserted user
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}

	// Return the created user
	return &models.User{
		ID:           int(id),
		Email:        email,
		Username:     username,
		PasswordHash: string(hash),
	}, nil
}

//--------------------------------------------------------------------------------------|

// Login authenticates a user with the provided email and password.
func (r *DBRepo) Login(ctx context.Context, email, password string) (*models.User, error) {
	// Query the user by email
	row := r.db.QueryRowContext(ctx,
		`SELECT id, email, username, password_hash FROM users WHERE email = ?`, email)

	// Scan the result into a User struct
	var u models.User
	if err := row.Scan(&u.ID, &u.Email, &u.Username, &u.PasswordHash); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrInvalidLogin
		}
		return nil, err
	}

	// Compare the provided password with the stored hash
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)); err != nil {
		return nil, ErrInvalidLogin
	}

	// Return the authenticated user
	return &u, nil
}
