package users

import (
	"context"
	"database/sql"
	"log"
	"src/internal/errmsg"
	"src/internal/models"
	"time"

	"golang.org/x/crypto/bcrypt"
)

//--------------------------------------------------------------------------------------|

type UserRepository interface {
	Register(ctx context.Context, email, username, password string) (*models.User, error)
	Login(ctx context.Context, email, password string) (*models.User, error)
}

//--------------------------------------------------------------------------------------|

type DBRepo struct {
	db *sql.DB
}

func NewDBRepo(db *sql.DB, ctx context.Context) *DBRepo {
	return &DBRepo{db: db}
}

//--------------------------------------------------------------------------------------|

func (r *DBRepo) Register(ctx context.Context, email, username, password string) (*models.User, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	result, err := r.db.ExecContext(ctx,
		`INSERT INTO users (username, email, password_hash, created_at, role) 
		 VALUES (?, ?, ?, ?, 'user')`, username, email, hash, time.Now())
	if err != nil {
		log.Println(err)
		return nil, err
	}

	id, _ := result.LastInsertId()
	return &models.User{
		ID:           int(id),
		Username:     username,
		Email:        email,
		PasswordHash: string(hash),
		CreatedAt:    time.Now(),
		Role:         "user",
	}, nil
}

//--------------------------------------------------------------------------------------|

func (r *DBRepo) Login(ctx context.Context, email, password string) (*models.User, error) {
	var user models.User
	err := r.db.QueryRowContext(ctx,
		`SELECT id, username, email, password_hash, created_at, role 
		 FROM users WHERE email = ?`, email).Scan(
		&user.ID, &user.Username, &user.Email, &user.PasswordHash, &user.CreatedAt, &user.Role)
	if err != nil {
		return nil, err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, errmsg.ErrInvalidCredentials
	}

	return &user, nil
}
