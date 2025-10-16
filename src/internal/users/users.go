package users

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"src/internal/errormsg"
	"src/internal/middleware"
	"src/internal/models"
	"src/internal/web"

	"golang.org/x/crypto/bcrypt"
)

//--------------------------------------------------------------------------------------|

type Repository interface {
	Register(ctx context.Context, email, username, password string) (*models.User, error)
	Login(ctx context.Context, email, password string) (*models.User, error)
}

//--------------------------------------------------------------------------------------|

type DBRepo struct {
	db                *sql.DB
	registerStmt      *sql.Stmt
	loginStmt         *sql.Stmt
	checkEmailStmt    *sql.Stmt
	checkUsernameStmt *sql.Stmt
}

//--------------------------------------------------------------------------------------|

func NewDBRepo(db *sql.DB) *DBRepo {
	registerStmt, _ := db.PrepareContext(context.Background(),
		`INSERT INTO users (username, email, password_hash, created_at, role, blocked) VALUES (?, ?, ?, ?, ?, ?)`)
	loginStmt, _ := db.PrepareContext(context.Background(),
		`SELECT id, username, email, password_hash, created_at, role, blocked FROM users WHERE email = ?`)
	checkEmailStmt, _ := db.PrepareContext(context.Background(),
		`SELECT EXISTS(SELECT 1 FROM users WHERE email = ?)`)
	checkUsernameStmt, _ := db.PrepareContext(context.Background(),
		`SELECT EXISTS(SELECT 1 FROM users WHERE username = ?)`)

	return &DBRepo{
		db:                db,
		registerStmt:      registerStmt,
		loginStmt:         loginStmt,
		checkEmailStmt:    checkEmailStmt,
		checkUsernameStmt: checkUsernameStmt,
	}
}

//--------------------------------------------------------------------------------------|

func (r *DBRepo) Register(ctx context.Context, email, username, password string) (*models.User, error) {
	var exists bool
	if err := r.checkEmailStmt.QueryRowContext(ctx, email).Scan(&exists); err != nil {
		return nil, errormsg.WrapError(err, http.StatusInternalServerError, "Failed to check email")
	}
	if exists {
		return nil, errormsg.ErrDuplicateEmail
	}

	if err := r.checkUsernameStmt.QueryRowContext(ctx, username).Scan(&exists); err != nil {
		return nil, errormsg.WrapError(err, http.StatusInternalServerError, "Failed to check username")
	}
	if exists {
		return nil, errormsg.ErrDuplicateUsername
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost+2)
	if err != nil {
		return nil, errormsg.WrapError(err, http.StatusInternalServerError, "Failed to hash password")
	}

	now := time.Now()
	res, err := r.registerStmt.ExecContext(ctx, username, email, hashedPassword, now, "user", false)
	if err != nil {
		return nil, errormsg.WrapError(err, http.StatusInternalServerError, "Failed to create user")
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, errormsg.WrapError(err, http.StatusInternalServerError, "Failed to get user ID")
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

func (r *DBRepo) Login(ctx context.Context, email, password string) (*models.User, error) {
	if err := errormsg.ValidateEmail(email); err != nil {
		return nil, errormsg.WrapError(err, http.StatusBadRequest, "Invalid email")
	}

	if err := errormsg.ValidatePassword(password); err != nil {
		return nil, errormsg.WrapError(err, http.StatusBadRequest, "Invalid password")
	}

	var user models.User
	err := r.loginStmt.QueryRowContext(ctx, email).Scan(&user.ID, &user.Username, &user.Email, &user.PasswordHash, &user.CreatedAt, &user.Role, &user.Blocked)
	if err == sql.ErrNoRows {
		return nil, errormsg.ErrInvalidLogin
	}
	if err != nil {
		return nil, errormsg.WrapError(err, http.StatusInternalServerError, "Failed to fetch user")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, errormsg.ErrInvalidLogin
	}
	return &user, nil
}

//--------------------------------------------------------------------------------------|

func BlockUserHandler(db *sql.DB) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Println(">>> /user/block handler triggered")

		if r.Method != http.MethodPost {
			return "", nil, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"}
		}

		userIDStr := r.FormValue("user_id")
		userID, err := strconv.Atoi(userIDStr)
		if err != nil {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid user ID"}
		}
		_, err = db.ExecContext(r.Context(), `UPDATE users SET blocked = true WHERE id = ?`, userID)
		if err != nil {
			return "", nil, fmt.Errorf("failed to block user: %w", err)
		}

		http.Redirect(w, r, "/users", http.StatusSeeOther)
		return "", nil, nil
	}
}

//--------------------------------------------------------------------------------------|

func GetUsersHandler(db *sql.DB, ts *web.TemplateStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Println(">>> /users handler triggered")

		if r.Method != http.MethodGet {
			return "", nil, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"}
		}

		rows, err := db.QueryContext(r.Context(), `SELECT id, username, email, blocked FROM users`)
		if err != nil {
			return "", nil, fmt.Errorf("failed to load users: %w", err)
		}
		defer rows.Close()

		var users []struct {
			ID       int
			Username string
			Email    string
			Blocked  bool
		}
		for rows.Next() {
			var u struct {
				ID       int
				Username string
				Email    string
				Blocked  bool
			}
			if err := rows.Scan(&u.ID, &u.Username, &u.Email, &u.Blocked); err != nil {
				return "", nil, fmt.Errorf("failed to scan user: %w", err)
			}
			users = append(users, u)
		}
		if err := rows.Err(); err != nil {
			return "", nil, fmt.Errorf("error iterating users: %w", err)
		}

		userID, _ := r.Context().Value("user_id").(int)
		var isAdmin bool
		if userID != 0 {
			db.QueryRowContext(r.Context(), `SELECT role = 'admin' FROM users WHERE id = ?`, userID).Scan(&isAdmin)
		}

		return "users.html", map[string]any{
			"Users":   users,
			"UserID":  userID,
			"IsAdmin": isAdmin,
		}, nil
	}
}
