package users

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"strconv"
	"time"

	"src/internal/errormsg"
	"src/internal/middleware"
	"src/internal/models"
	"src/internal/utils"
	"src/internal/web"

	"golang.org/x/crypto/bcrypt"
)

//--------------------------------------------------------------------------------------|
// View models
//--------------------------------------------------------------------------------------|

type userView struct {
	ID       int
	Username string
	Email    string
	Blocked  bool
}

//--------------------------------------------------------------------------------------|
// Repository interface for users repository methods to be implemented by DBRepo
//--------------------------------------------------------------------------------------|

type Repository interface {
	Register(
		ctx context.Context,
		email, username, password string,
	) (*models.User, error)
	Login(
		ctx context.Context,
		email, password string,
	) (*models.User, error)
}

// --------------------------------------------------------------------------------------|
// DBRepo implements the Repository interface using a database connection to persist data
// --------------------------------------------------------------------------------------|
type DBRepo struct {
	db                *sql.DB
	registerStmt      *sql.Stmt
	loginStmt         *sql.Stmt
	checkEmailStmt    *sql.Stmt
	checkUsernameStmt *sql.Stmt
}

//--------------------------------------------------------------------------------------|
// NewDBRepo returns a new DBRepo instance with the provided database connection
//--------------------------------------------------------------------------------------|

func NewDBRepo(db *sql.DB) *DBRepo {
	registerStmt, err := db.PrepareContext(context.Background(),
		`INSERT INTO users (username, email, password_hash, created_at, role, blocked) VALUES (?, ?, ?, ?, ?, ?)`)
	if err != nil {
		log.Fatalf("Failed to prepare register statement: %v", err)
	}
	loginStmt, err := db.PrepareContext(context.Background(),
		`SELECT id, username, email, password_hash, created_at, role, blocked FROM users WHERE email = ?`)
	if err != nil {
		log.Fatalf("Failed to prepare login statement: %v", err)
	}
	checkEmailStmt, err := db.PrepareContext(context.Background(),
		`SELECT EXISTS(SELECT 1 FROM users WHERE email = ?)`)
	if err != nil {
		log.Fatalf("Failed to prepare checkEmail statement: %v", err)
	}
	checkUsernameStmt, err := db.PrepareContext(context.Background(),
		`SELECT EXISTS(SELECT 1 FROM users WHERE username = ?)`)
	if err != nil {
		log.Fatalf("Failed to prepare checkUsername statement: %v", err)
	}
	return &DBRepo{db, registerStmt, loginStmt, checkEmailStmt, checkUsernameStmt}
}

// --------------------------------------------------------------------------------------|
// Register a new user with the provided email, username, and password
// and returns the user if successful
// --------------------------------------------------------------------------------------|

func (r *DBRepo) Register(
	ctx context.Context,
	email, username, password string,
) (*models.User, error) {
	// Check if email already exists in the database or not
	var exists bool
	if err := r.checkEmailStmt.QueryRowContext(ctx, email).Scan(&exists); err != nil {
		return nil, errormsg.WrapError(err,
			http.StatusInternalServerError,
			"Failed to check email",
		)
	}
	if exists {
		return nil, errormsg.ErrDuplicateEmail
	}

	// Check if username already exists in the database or not
	if err := r.checkUsernameStmt.QueryRowContext(ctx, username).Scan(&exists); err != nil {
		return nil, errormsg.WrapError(err,
			http.StatusInternalServerError,
			"Failed to check username",
		)
	}
	if exists {
		return nil, errormsg.ErrDuplicateUsername
	}

	// Hash the password using bcrypt with a cost of 2
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost+2)
	if err != nil {
		return nil, errormsg.WrapError(err,
			http.StatusInternalServerError,
			"Failed to hash password",
		)
	}

	// Insert the user into the database with the provided parameters
	now := time.Now()
	res, err := r.registerStmt.ExecContext(
		ctx,
		username,
		email,
		hashedPassword,
		now,
		"user",
		false,
	)
	if err != nil {
		return nil, errormsg.WrapError(err,
			http.StatusInternalServerError,
			"Failed to create user",
		)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, errormsg.WrapError(err,
			http.StatusInternalServerError,
			"Failed to get user ID",
		)
	}

	// Return the user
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
// Login a user with the provided email and password and returns the user if successful
//--------------------------------------------------------------------------------------|

func (r *DBRepo) Login(
	ctx context.Context,
	email, password string,
) (*models.User, error) {
	// Validate the email
	if err := errormsg.ValidateEmail(email); err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusBadRequest,
			"Invalid email",
		)
	}

	// Validate the password
	if err := errormsg.ValidatePassword(password); err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusBadRequest,
			"Invalid password",
		)
	}

	// Fetch the user from the database with the provided email and password hash
	var user models.User
	err := r.loginStmt.QueryRowContext(ctx, email).Scan(
		&user.ID,
		&user.Username,
		&user.Email,
		&user.PasswordHash,
		&user.CreatedAt,
		&user.Role,
		&user.Blocked)
	if err == sql.ErrNoRows {
		return nil, errormsg.ErrInvalidLogin
	}
	if err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to fetch user",
		)
	}

	// Compare the provided password with the stored password hash
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, errormsg.ErrInvalidLogin
	}
	return &user, nil
}

//--------------------------------------------------------------------------------------|
// Block a user with the provided user ID and returns the user if successful
//--------------------------------------------------------------------------------------|

func BlockUserHandler(db *sql.DB) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		// Check if the request method is POST
		if r.Method != http.MethodPost {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}
		}

		// Get the user ID from the form
		userID, err := strconv.Atoi(r.FormValue("user_id"))
		if err != nil {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusBadRequest,
				Message: "Invalid user ID",
			}
		}

		// Update the user in the database to be blocked with the provided user ID
		if _, err := db.ExecContext(
			r.Context(),
			`UPDATE users SET blocked = true WHERE id = ?`,
			userID,
		); err != nil {
			return "", nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"Failed to block user",
			)
		}

		// Redirect the user to the users page
		http.Redirect(w, r, "/users", http.StatusSeeOther)
		return "", nil, errormsg.HTTPError{}
	}
}

//--------------------------------------------------------------------------------------|
// Get all users from the database and returns the users if successful
//--------------------------------------------------------------------------------------|

func GetUsersHandler(db *sql.DB, ts *web.TemplateStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		// Check if the request method is GET
		if r.Method != http.MethodGet {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}
		}

		// Query the database for all users
		limit, offset := web.GetLimitOffset(r)
		rows, err := db.QueryContext(r.Context(),
			`SELECT id, username, email, blocked FROM users ORDER BY id LIMIT ? OFFSET ?`,
			limit, offset)
		if err != nil {
			return "", nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"Failed to load users",
			)
		}
		defer rows.Close()

		// Iterate over the rows and append each user to the slice
		var users []userView
		for rows.Next() {
			var u userView
			if err := rows.Scan(&u.ID, &u.Username, &u.Email, &u.Blocked); err != nil {
				return "", nil, errormsg.WrapError(
					err,
					http.StatusInternalServerError,
					"Failed to scan user",
				)
			}
			users = append(users, u)
		}

		// Check for any errors during iteration
		if err := rows.Err(); err != nil {
			return "", nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"Error iterating users",
			)
		}

		// Get the user ID from the context
		userID, _ := r.Context().Value(utils.CtxKeyUserID{}).(int)

		// Check if the user is an admin
		var isAdmin bool
		if userID != 0 {
			if err := db.QueryRowContext(
				r.Context(),
				`SELECT role = 'admin' FROM users WHERE id = ?`,
				userID,
			).Scan(&isAdmin); err != nil {
				return "", nil, errormsg.WrapError(
					err,
					http.StatusInternalServerError,
					"Failed to check admin role",
				)
			}
		}

		// Render the users page with the users and user ID and admin status
		return "users.html", map[string]any{
			"Users":   users,
			"UserID":  userID,
			"IsAdmin": isAdmin,
		}, errormsg.HTTPError{}
	}
}
