package config

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"forum/internal/admin"
	"forum/internal/auth"
	"forum/internal/categories"
	"forum/internal/comments"
	"forum/internal/moderator"
	"forum/internal/notifications"
	"forum/internal/posts"
	"forum/internal/sessions"
	"forum/internal/utils"
	"forum/internal/web"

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
	Port     int
	CertFile string
	KeyFile  string
}

//--------------------------------------------------------------------------------------|

// Container holds all application dependencies.
type Container struct {
	Templates         *web.TemplateStore
	Sessions          *sessions.SessionManager
	AuthRepo          auth.Repository
	PostsRepo         posts.Repository
	CategoriesRepo    categories.Repository
	CommentsRepo      comments.Repository
	AdminRepo         admin.Repository
	ModeratorRepo     moderator.Repository
	NotificationsRepo notifications.Repository
	StaticDir         string
	ForceHTTPS        bool
	AuthCfg           auth.OAuthConfig
}

//--------------------------------------------------------------------------------------|

func Setup() (*Config, http.Handler, error) {
	_ = utils.LoadEnv(".env")

	port := utils.GetIntEnv("PORT", defaultPort)
	dbPath := utils.Getenv("DB_PATH", defaultDBPath)
	schemaPath := utils.Getenv("SCHEMA_PATH", defaultSchemaPath)
	templateDir := utils.Getenv("TEMPLATE_DIR", "")
	staticDir := utils.Getenv("STATIC_DIR", DefaultStaticDir)
	forceHTTPS := utils.Getenv("FORCE_HTTPS", "false") == "true"

	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, nil, fmt.Errorf("open db: %v", err)
	}

	if err := Migrate(db, schemaPath); err != nil {
		db.Close()
		return nil, nil, fmt.Errorf("migrate db: %v", err)
	}

	templateStore, err := web.NewTemplateStore(templateDir)
	if err != nil {
		db.Close()
		return nil, nil, fmt.Errorf("template store: %v", err)
	}

	sessionManager := sessions.NewSessionManager(db, sessions.DefaultSessionTTL)
	authRepo := auth.NewRepository(db)
	postsRepo := posts.NewRepository(db)
	categoriesRepo := categories.NewRepository(db)
	commentsRepo := comments.NewRepository(db)
	adminRepo := admin.NewRepository(db)
	moderatorRepo := moderator.NewRepository(db)
	notificationsRepo := notifications.NewRepository(db)

	authCfg := auth.OAuthConfig{
		GoogleClientID:     utils.Getenv("GOOGLE_CLIENT_ID", ""),
		GoogleClientSecret: utils.Getenv("GOOGLE_CLIENT_SECRET", ""),
		GoogleRedirectURI:  utils.Getenv("GOOGLE_REDIRECT_URI", "https://localhost:8443/auth/google/callback"),
		GithubClientID:     utils.Getenv("GITHUB_CLIENT_ID", ""),
		GithubClientSecret: utils.Getenv("GITHUB_CLIENT_SECRET", ""),
		ForceHTTPS:         forceHTTPS,
	}

	container := &Container{
		Templates:         templateStore,
		Sessions:          sessionManager,
		AuthRepo:          authRepo,
		PostsRepo:         postsRepo,
		CategoriesRepo:    categoriesRepo,
		CommentsRepo:      commentsRepo,
		AdminRepo:         adminRepo,
		ModeratorRepo:     moderatorRepo,
		NotificationsRepo: notificationsRepo,
		StaticDir:         staticDir,
		ForceHTTPS:        forceHTTPS,
		AuthCfg:           authCfg,
	}

	mux := http.NewServeMux()
	handler := RegisterRoutes(mux, container)

	certFile := utils.Getenv("CERT_FILE", "./certs/cert.pem")
	keyFile := utils.Getenv("KEY_FILE", "./certs/key.pem")

	cfg := &Config{
		DB:       db,
		Port:     port,
		CertFile: certFile,
		KeyFile:  keyFile,
	}

	return cfg, handler, nil
}

//--------------------------------------------------------------------------------------|

func (c *Config) Close() {
	if err := c.DB.Close(); err != nil {
		log.Printf("Error closing database: %v", err)
	}
}
