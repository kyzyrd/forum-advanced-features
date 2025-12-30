package config

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"
	"src/internal/admin"
	"src/internal/auth"
	"src/internal/categories"
	"src/internal/comments"
	"src/internal/middleware"
	"src/internal/moderator"
	"src/internal/posts"
	"src/internal/sessions"
	"src/internal/utils"
	"src/internal/web"
	"strings"

	_ "github.com/mattn/go-sqlite3"
)

//--------------------------------------------------------------------------------------|

const (
	defaultPort      = 8080
	defaultDBPath    = "./assets/database/forum.db"
	DefaultStaticDir = "./assets/static/"
)

//--------------------------------------------------------------------------------------|

type Config struct {
	DB       *sql.DB
	Template *web.TemplateStore
	Port     int
}

//--------------------------------------------------------------------------------------|

func Setup() (*Config, error) {
	_ = utils.LoadEnv(".env")
	dbPath := utils.Getenv("DB_PATH", defaultDBPath)
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open db: %v", err)
	}

	if err := migrate(db); err != nil {
		return nil, fmt.Errorf("migrate db: %v", err)
	}

	templateStore, err := web.NewTemplateStore()
	if err != nil {
		return nil, fmt.Errorf("template store: %v", err)
	}

	sessionManager := sessions.NewSessionManager(db, sessions.DefaultSessionTTL)

	http.Handle("/static/", http.StripPrefix("/static/", web.FileServer()))
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/posts", http.StatusSeeOther)
	})
	http.HandleFunc("/register", auth.RegisterHandler(db, templateStore, sessionManager))
	http.HandleFunc("/login", auth.LoginHandler(db, templateStore, sessionManager))
	http.HandleFunc("/logout", auth.LogoutHandler(db, sessionManager))
	http.HandleFunc("/auth/google/login", auth.GoogleLoginHandler())
	http.HandleFunc("/auth/google/callback", auth.GoogleCallbackHandler(db, templateStore, sessionManager))
	http.HandleFunc("/auth/github/login", auth.GithubLoginHandler())
	http.HandleFunc("/auth/github/callback", auth.GithubCallbackHandler(db, templateStore, sessionManager))
	http.HandleFunc("/posts", posts.GetPostsHandler(db, templateStore, sessionManager))
	http.HandleFunc("/posts/", posts.GetPostHandler(db, templateStore, sessionManager))
	http.HandleFunc("/posts/create", auth.RequireAuth(sessionManager, posts.CreatePostHandler(db, templateStore, sessionManager)))
	http.HandleFunc("/posts/delete", auth.RequireAuth(sessionManager, posts.DeletePostHandler(db, templateStore, sessionManager)))
	http.HandleFunc("/comments/create", auth.RequireAuth(sessionManager, comments.CreateCommentHandler(db, templateStore, sessionManager)))
	http.HandleFunc("/comments/delete", auth.RequireAuth(sessionManager, comments.DeleteCommentHandler(db, templateStore, sessionManager)))
	http.HandleFunc("/categories", categories.GetCategoriesHandler(db, templateStore, sessionManager))
	http.HandleFunc("/categories/create", middleware.RequireAdmin(db, sessionManager, templateStore)(categories.CreateCategoryHandler(db, templateStore, sessionManager)))
	http.HandleFunc("/likes", auth.RequireAuth(sessionManager, posts.LikeHandler(db, templateStore, sessionManager)))

	http.HandleFunc("/moderator/request", auth.RequireAuth(sessionManager, moderator.RequestModeratorHandler(db, templateStore, sessionManager)))
	http.HandleFunc("/moderator/report", middleware.RequireModerator(db, sessionManager, templateStore)(moderator.ReportContentHandler(db, templateStore, sessionManager)))

	http.HandleFunc("/admin", middleware.RequireAdmin(db, sessionManager, templateStore)(admin.AdminDashboardHandler(db, templateStore, sessionManager)))
	http.HandleFunc("/admin/users/promote", middleware.RequireAdmin(db, sessionManager, templateStore)(admin.PromoteUserHandler(db, templateStore, sessionManager)))

	cfg := &Config{
		DB:       db,
		Template: templateStore,
		Port:     utils.GetIntEnv("PORT", defaultPort),
	}
	return cfg, nil
}

//--------------------------------------------------------------------------------------|

func (c *Config) Close() {
	if err := c.DB.Close(); err != nil {
		log.Printf("Error closing database: %v", err)
	}
}

//--------------------------------------------------------------------------------------|

func migrate(db *sql.DB) error {
	schemaPath := utils.Getenv("SCHEMA_PATH", "./assets/database/schema.sql")
	schema, err := os.ReadFile(schemaPath)
	if err != nil {
		return err
	}

	if _, err = db.Exec(string(schema)); err != nil {
		return err
	}

	log.Println("[database] running migrations...")

	if err := addColumn(db, "users", "google_id"); err != nil {
		return err
	}
	if err := addColumn(db, "users", "github_id"); err != nil {
		return err
	}
	if err := addColumn(db, "posts", "image_url"); err != nil {
		return err
	}
	if err := addColumn(db, "posts", "approval_status", "pending"); err != nil {
		return err
	}
	if err := addColumn(db, "posts", "approved", "0"); err != nil {
		return err
	}
	if err := addColumn(db, "comments", "approval_status", "pending"); err != nil {
		return err
	}
	if err := addColumn(db, "comments", "approved", "0"); err != nil {
		return err
	}

	_, err = db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_moderator_requests_user_id ON moderator_requests(user_id)")
	if err != nil {
		return fmt.Errorf("creating unique index: %v", err)
	}

	return nil
}

//--------------------------------------------------------------------------------------|

func addColumn(db *sql.DB, table, column string, defaultValue ...string) error {
	query := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s TEXT", table, column)
	if len(defaultValue) > 0 {
		query = fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s TEXT NOT NULL DEFAULT '%s'", table, column, defaultValue[0])
	}
	_, err := db.Exec(query)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate column name") {
			return nil
		}
		return fmt.Errorf("adding %s to %s: %v", column, table, err)
	}

	if table == "users" {
		_, _ = db.Exec(fmt.Sprintf("CREATE UNIQUE INDEX IF NOT EXISTS idx_users_%s ON users(%s)", column, column))
	}
	return nil
}
