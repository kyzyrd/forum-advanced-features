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
// Repository defines methods for user authentication and registration.
//--------------------------------------------------------------------------------------|

type Repository interface {
	Register(ctx context.Context, email, username, password string) (*models.User, error) // Registers a new user
	Login(ctx context.Context, email, password string) (*models.User, error)              // Logs in a user
}

type DBRepo struct {
	db                *sql.DB   // Database
	registerStmt      *sql.Stmt // Register statement
	loginStmt         *sql.Stmt // Login statement
	checkEmailStmt    *sql.Stmt // Check email statement
	checkUsernameStmt *sql.Stmt // Check username statement
}

func (r *DBRepo) CreateCategory(context context.Context, name string) (any, any) {
	panic("unimplemented")
}

//--------------------------------------------------------------------------------------|
// NewDBRepo creates a new DBRepo instance.
//--------------------------------------------------------------------------------------|

func NewDBRepo(db *sql.DB) *DBRepo {
	// Prepare statements
	registerStmt, _ := db.PrepareContext(context.Background(),
		`INSERT INTO users (username, email, password_hash, created_at, role, blocked) VALUES (?, ?, ?, ?, ?, ?)`)
	loginStmt, _ := db.PrepareContext(context.Background(),
		`SELECT id, username, email, password_hash, created_at, role, blocked FROM users WHERE email = ?`)
	checkEmailStmt, _ := db.PrepareContext(context.Background(),
		`SELECT EXISTS(SELECT 1 FROM users WHERE email = ?)`)
	checkUsernameStmt, _ := db.PrepareContext(context.Background(),
		`SELECT EXISTS(SELECT 1 FROM users WHERE username = ?)`)

	// Return DBRepo
	return &DBRepo{
		db:                db,                // Database
		registerStmt:      registerStmt,      // Register statement
		loginStmt:         loginStmt,         // Login statement
		checkEmailStmt:    checkEmailStmt,    // Check email statement
		checkUsernameStmt: checkUsernameStmt, // Check username statement
	}
}

//--------------------------------------------------------------------------------------|
// Register creates a new user in the database.
//--------------------------------------------------------------------------------------|

func (r *DBRepo) Register(ctx context.Context, email, username, password string) (*models.User, error) {

	// Validate email, username, and password
	if err := errormsg.ValidateEmail(email); err != nil {
		return nil, fmt.Errorf("invalid email: %w", err)
	}

	// Validate username and password
	if err := errormsg.ValidateUsername(username); err != nil {
		return nil, fmt.Errorf("invalid username: %w", err)
	}

	// Validate password
	if err := errormsg.ValidatePassword(password); err != nil {
		return nil, fmt.Errorf("invalid password: %w", err)
	}

	// Check if email or username already exists
	var exists bool

	// Check if email already exists
	if err := r.checkEmailStmt.QueryRowContext(ctx, email).Scan(&exists); err != nil {
		return nil, fmt.Errorf("failed to check email: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database query failed"})
	}
	if exists {
		return nil, errormsg.ErrDuplicateEmail
	}

	// Check if username already exists
	if err := r.checkUsernameStmt.QueryRowContext(ctx, username).Scan(&exists); err != nil {
		return nil, fmt.Errorf("failed to check username: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database query failed"})
	}
	if exists {
		return nil, errormsg.ErrDuplicateUsername
	}

	// Hash password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost+2)
	if err != nil {
		return nil, fmt.Errorf("failed to hash password: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Hashing error"})
	}

	// Create user
	now := time.Now()
	res, err := r.registerStmt.ExecContext(ctx, username, email, hashedPassword, now, "user", false)
	if err != nil {
		return nil, fmt.Errorf("failed to create user: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: err.Error()})
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("failed to get user ID: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database error"})
	}

	// Return user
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

	// Validate email and password
	if err := errormsg.ValidateEmail(email); err != nil {
		return nil, fmt.Errorf("invalid email: %w", err)
	}

	// Validate password
	if err := errormsg.ValidatePassword(password); err != nil {
		return nil, fmt.Errorf("invalid password: %w", err)
	}

	// Fetch user
	var user models.User
	err := r.loginStmt.QueryRowContext(ctx, email).Scan(&user.ID, &user.Username, &user.Email, &user.PasswordHash, &user.CreatedAt, &user.Role, &user.Blocked)
	if err == sql.ErrNoRows {
		return nil, errormsg.ErrInvalidLogin
	}
	if err != nil {
		return nil, fmt.Errorf("failed to fetch user: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database query failed"})
	}

	// Check password
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, errormsg.ErrInvalidLogin
	}
	return &user, nil
}
