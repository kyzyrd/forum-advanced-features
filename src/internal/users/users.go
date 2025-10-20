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
	"src/web"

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

type UserRepository interface {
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

func NewDBRepo(db *sql.DB, ctx context.Context) *DBRepo {
	registerStmt, err := db.PrepareContext(ctx,
		`INSERT INTO users (username, email, password_hash, created_at, role, blocked) VALUES (?, ?, ?, ?, ?, ?)`)
	if err != nil {
		log.Fatalf("Failed to prepare register statement: %v", err)
	}
	loginStmt, err := db.PrepareContext(ctx,
		`SELECT id, username, email, password_hash, created_at, role, blocked FROM users WHERE email = ?`)
	if err != nil {
		log.Fatalf("Failed to prepare login statement: %v", err)
	}
	checkEmailStmt, err := db.PrepareContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM users WHERE email = ?)`)
	if err != nil {
		log.Fatalf("Failed to prepare checkEmail statement: %v", err)
	}
	checkUsernameStmt, err := db.PrepareContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM users WHERE username = ?)`)
	if err != nil {
		log.Fatalf("Failed to prepare checkUsername statement: %v", err)
	}
	return &DBRepo{db, registerStmt, loginStmt, checkEmailStmt, checkUsernameStmt}
}

// --------------------------------------------------------------------------------------|
// Register a new user with the provided email, username, and password
// --------------------------------------------------------------------------------------|

func (r *DBRepo) Register(
	ctx context.Context,
	email, username, password string,
) (*models.User, error) {
	var exists bool
	if err := r.checkEmailStmt.QueryRowContext(ctx, email).Scan(&exists); err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to check email",
		)
	}
	if exists {
		return nil, errormsg.ErrDuplicateEmail
	}

	if err := r.checkUsernameStmt.QueryRowContext(ctx, username).Scan(&exists); err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to check username",
		)
	}
	if exists {
		return nil, errormsg.ErrDuplicateUsername
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost+2)
	if err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to hash password",
		)
	}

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
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to create user",
		)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to get user ID",
		)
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
// Login a user with the provided email and password and returns the user if successful
//--------------------------------------------------------------------------------------|

func (r *DBRepo) Login(
	ctx context.Context,
	email, password string,
) (*models.User, error) {
	if err := errormsg.ValidateEmail(email); err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusBadRequest,
			"Invalid email",
		)
	}

	if err := errormsg.ValidatePassword(password); err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusBadRequest,
			"Invalid password",
		)
	}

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
		return nil, errormsg.ErrUnauthorized
	}
	if err != nil {
		return nil, errormsg.WrapError(
			err,
			http.StatusInternalServerError,
			"Failed to fetch user",
		)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, errormsg.ErrUnauthorized
	}
	return &user, nil
}

//--------------------------------------------------------------------------------------|
// Block a user with the provided user ID and returns the user if successful
//--------------------------------------------------------------------------------------|

func BlockUserHandler(db *sql.DB) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		if r.Method != http.MethodPost {
			return "", nil, errormsg.ErrMethodNotAllowed
		}

		userID, err := strconv.Atoi(r.FormValue("user_id"))
		if err != nil {
			return "", nil, errormsg.ErrInvalidTargetType
		}

		if _, err := db.ExecContext(
			r.Context(),
			`UPDATE users 
			SET blocked = true 
			WHERE id = ?`,
			userID,
		); err != nil {
			return "", nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"Failed to block user",
			)
		}

		http.Redirect(w, r, "/users", http.StatusSeeOther)
		return "", nil, errormsg.HTTPError{}
	}
}

//--------------------------------------------------------------------------------------|
// Get all users from the database and returns the users if successful
//--------------------------------------------------------------------------------------|

func GetUsersHandler(db *sql.DB, ts *web.TemplateStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		if r.Method != http.MethodGet {
			return "", nil, errormsg.ErrMethodNotAllowed
		}

		limit, offset := web.GetLimitOffset(r)
		rows, err := db.QueryContext(
			r.Context(),
			`SELECT id, username, email, blocked 
			FROM users ORDER BY id LIMIT ? OFFSET ?`,
			limit, offset,
		)
		if err != nil {
			return "", nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"Failed to load users",
			)
		}
		defer rows.Close()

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

		if err := rows.Err(); err != nil {
			return "", nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"Error iterating users",
			)
		}

		userID, _ := r.Context().Value(utils.CtxKeyUserID{}).(int)

		var isAdmin bool
		if userID != 0 {
			if err := db.QueryRowContext(
				r.Context(),
				`SELECT role = 'admin' 
				FROM users 
				WHERE id = ?`,
				userID,
			).Scan(&isAdmin); err != nil {
				return "", nil, errormsg.WrapError(
					err,
					http.StatusInternalServerError,
					"Failed to check admin role",
				)
			}
		}

		return "users.html", map[string]any{
			"Users":   users,
			"UserID":  userID,
			"IsAdmin": isAdmin,
		}, errormsg.HTTPError{}
	}
}
