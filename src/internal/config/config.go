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
	defaultPort       = 8080
	defaultDBPath     = "./assets/database/forum.db"
	defaultSchemaPath = "./assets/database/schema.sql"
	DefaultStaticDir  = "./assets/static/"
)

//--------------------------------------------------------------------------------------|

type Config struct {
	DB       *sql.DB
	Template *web.TemplateStore
	Port     int
}

type OAuthConfig struct {
	GoogleClientID     string
	GoogleClientSecret string
	GoogleRedirectURI  string
	GithubClientID     string
	GithubClientSecret string
}

type SecurityConfig struct {
	ForceHTTPS bool
}

//--------------------------------------------------------------------------------------|

func Setup() (*Config, error) {
	_ = utils.LoadEnv(".env")

	port := utils.GetIntEnv("PORT", defaultPort)
	dbPath := utils.Getenv("DB_PATH", defaultDBPath)
	schemaPath := utils.Getenv("SCHEMA_PATH", defaultSchemaPath)
	templateDir := utils.Getenv("TEMPLATE_DIR", "")
	staticDir := utils.Getenv("STATIC_DIR", DefaultStaticDir)

	oauthCfg := OAuthConfig{
		GoogleClientID:     utils.Getenv("GOOGLE_CLIENT_ID", ""),
		GoogleClientSecret: utils.Getenv("GOOGLE_CLIENT_SECRET", ""),
		GoogleRedirectURI:  utils.Getenv("GOOGLE_REDIRECT_URI", "http://localhost:8080/auth/google/callback"),
		GithubClientID:     utils.Getenv("GITHUB_CLIENT_ID", ""),
		GithubClientSecret: utils.Getenv("GITHUB_CLIENT_SECRET", ""),
	}

	securityCfg := SecurityConfig{
		ForceHTTPS: utils.Getenv("FORCE_HTTPS", "false") == "true",
	}

	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open db: %v", err)
	}

	if err := migrate(db, schemaPath); err != nil {
		return nil, fmt.Errorf("migrate db: %v", err)
	}

	templateStore, err := web.NewTemplateStore(templateDir)
	if err != nil {
		return nil, fmt.Errorf("template store: %v", err)
	}

	sessionManager := sessions.NewSessionManager(db, sessions.DefaultSessionTTL)
	authRepo := auth.NewDBRepo(db)
	postsRepo := posts.NewDBRepo(db)
	categoriesRepo := categories.NewDBRepo(db)
	commentsRepo := comments.NewDBRepo(db)
	adminRepo := admin.NewDBRepo(db)
	moderatorRepo := moderator.NewDBRepo(db)

	authCfg := auth.OAuthConfig{
		GoogleClientID:     oauthCfg.GoogleClientID,
		GoogleClientSecret: oauthCfg.GoogleClientSecret,
		GoogleRedirectURI:  oauthCfg.GoogleRedirectURI,
		GithubClientID:     oauthCfg.GithubClientID,
		GithubClientSecret: oauthCfg.GithubClientSecret,
		ForceHTTPS:         securityCfg.ForceHTTPS,
	}

	// Route Registration
	http.Handle("/static/", http.StripPrefix("/static/", web.FileServer(staticDir)))

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/posts", http.StatusSeeOther)
	})

	http.HandleFunc("/register", auth.RegisterHandler(authRepo, templateStore, sessionManager, securityCfg.ForceHTTPS))
	http.HandleFunc("/login", auth.LoginHandler(authRepo, templateStore, sessionManager, securityCfg.ForceHTTPS))
	http.HandleFunc("/logout", auth.LogoutHandler(sessionManager))

	http.HandleFunc("/auth/google/login", auth.GoogleLoginHandler(authCfg))
	http.HandleFunc("/auth/google/callback", auth.GoogleCallbackHandler(authRepo, authCfg, templateStore, sessionManager))
	http.HandleFunc("/auth/github/login", auth.GithubLoginHandler(authCfg))
	http.HandleFunc("/auth/github/callback", auth.GithubCallbackHandler(authRepo, authCfg, templateStore, sessionManager))

	http.HandleFunc("/posts", posts.GetPostsHandler(postsRepo, categoriesRepo, authRepo, templateStore, sessionManager))
	http.HandleFunc("/posts/", posts.GetPostHandler(postsRepo, authRepo, templateStore, sessionManager))
	http.HandleFunc("/posts/create", auth.RequireAuth(sessionManager, posts.CreatePostHandler(postsRepo, categoriesRepo, authRepo, templateStore, sessionManager)))
	http.HandleFunc("/posts/delete", auth.RequireAuth(sessionManager, posts.DeletePostHandler(postsRepo, authRepo, templateStore, sessionManager)))

	http.HandleFunc("/comments/create", auth.RequireAuth(sessionManager, comments.CreateCommentHandler(commentsRepo, postsRepo, authRepo, templateStore, sessionManager)))
	http.HandleFunc("/comments/delete", auth.RequireAuth(sessionManager, comments.DeleteCommentHandler(commentsRepo, authRepo, templateStore, sessionManager)))

	http.HandleFunc("/categories", categories.GetCategoriesHandler(categoriesRepo, authRepo, templateStore, sessionManager))
	http.HandleFunc("/categories/create", middleware.RequireAdmin(authRepo, sessionManager, templateStore)(categories.CreateCategoryHandler(categoriesRepo, authRepo, templateStore, sessionManager)))

	http.HandleFunc("/likes", auth.RequireAuth(sessionManager, posts.LikeHandler(postsRepo, authRepo, templateStore, sessionManager)))

	http.HandleFunc("/moderator/request", auth.RequireAuth(sessionManager, moderator.RequestModeratorHandler(moderatorRepo, authRepo, templateStore, sessionManager)))
	http.HandleFunc("/moderator/report", middleware.RequireModerator(authRepo, sessionManager, templateStore)(moderator.ReportContentHandler(moderatorRepo, authRepo, templateStore, sessionManager)))

	http.HandleFunc("/admin", middleware.RequireModerator(authRepo, sessionManager, templateStore)(admin.AdminDashboardHandler(adminRepo, postsRepo, commentsRepo, templateStore, sessionManager)))
	http.HandleFunc("/admin/users/promote", middleware.RequireAdmin(authRepo, sessionManager, templateStore)(admin.PromoteUserHandler(adminRepo, authRepo, templateStore, sessionManager)))

	http.HandleFunc("/admin/posts/approve", middleware.RequireModerator(authRepo, sessionManager, templateStore)(admin.ApprovePostHandler(postsRepo, authRepo, templateStore, sessionManager)))
	http.HandleFunc("/admin/posts/reject", middleware.RequireModerator(authRepo, sessionManager, templateStore)(admin.RejectPostHandler(postsRepo, authRepo, templateStore, sessionManager)))

	http.HandleFunc("/admin/comments/approve", middleware.RequireModerator(authRepo, sessionManager, templateStore)(admin.ApproveCommentHandler(commentsRepo, authRepo, templateStore, sessionManager)))
	http.HandleFunc("/admin/comments/reject", middleware.RequireModerator(authRepo, sessionManager, templateStore)(admin.RejectCommentHandler(commentsRepo, authRepo, templateStore, sessionManager)))

	cfg := &Config{
		DB:       db,
		Template: templateStore,
		Port:     port,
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

func migrate(db *sql.DB, schemaPath string) error {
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
