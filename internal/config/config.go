// Package config provides application configuration management,
// dependency injection, database initialization, and route setup.
package config

import (
	"database/sql"
	"fmt"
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
	"log"
	"net/http"

	_ "github.com/mattn/go-sqlite3"
)

//--------------------------------------------------------------------------------------|

const (
	defaultPort       = 8443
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

type appConfig struct {
	Port        int
	DBPath      string
	SchemaPath  string
	TemplateDir string
	StaticDir   string
	ForceHTTPS  bool
	CertFile    string
	KeyFile     string
}

//--------------------------------------------------------------------------------------|

func Setup() (*Config, http.Handler, error) {
	appCfg := loadAppConfig()

	db, err := initDB(appCfg.DBPath, appCfg.SchemaPath)
	if err != nil {
		return nil, nil, err
	}

	container, err := NewContainer(db, appCfg)
	if err != nil {
		db.Close()
		return nil, nil, err
	}

	mux := http.NewServeMux()
	handler := RegisterRoutes(mux, container)

	cfg := &Config{
		DB:       db,
		Port:     appCfg.Port,
		CertFile: appCfg.CertFile,
		KeyFile:  appCfg.KeyFile,
	}

	return cfg, handler, nil
}

//--------------------------------------------------------------------------------------|

func loadAppConfig() appConfig {
	_ = utils.LoadEnv(".env")
	// if cwd, err := os.Getwd(); err == nil {
	// 	log.Printf("[server] working directory: %s", cwd)
	// }

	return appConfig{
		Port:        utils.GetIntEnv("PORT", defaultPort),
		DBPath:      utils.Getenv("DB_PATH", defaultDBPath),
		SchemaPath:  utils.Getenv("SCHEMA_PATH", defaultSchemaPath),
		TemplateDir: utils.Getenv("TEMPLATE_DIR", ""),
		StaticDir:   utils.Getenv("STATIC_DIR", DefaultStaticDir),
		ForceHTTPS:  utils.Getenv("FORCE_HTTPS", "false") == "true",
		CertFile:    utils.Getenv("CERT_FILE", "./certs/cert.pem"),
		KeyFile:     utils.Getenv("KEY_FILE", "./certs/key.pem"),
	}
}

//--------------------------------------------------------------------------------------|

func initDB(dbPath, schemaPath string) (*sql.DB, error) {
	// log.Printf("[database] opening connection to: %s", dbPath)
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open db: %v", err)
	}

	if err := Migrate(db, schemaPath); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate db: %v", err)
	}
	return db, nil
}

//--------------------------------------------------------------------------------------|

func NewContainer(db *sql.DB, appCfg appConfig) (*Container, error) {
	templateStore, err := web.NewTemplateStore(appCfg.TemplateDir)
	if err != nil {
		return nil, fmt.Errorf("template store: %v", err)
	}

	authCfg := auth.OAuthConfig{
		GoogleClientID:     utils.Getenv("GOOGLE_CLIENT_ID", ""),
		GoogleClientSecret: utils.Getenv("GOOGLE_CLIENT_SECRET", ""),
		GoogleRedirectURI:  utils.Getenv("GOOGLE_REDIRECT_URI", "https://localhost:8443/auth/google/callback"),
		GithubClientID:     utils.Getenv("GITHUB_CLIENT_ID", ""),
		GithubClientSecret: utils.Getenv("GITHUB_CLIENT_SECRET", ""),
		ForceHTTPS:         appCfg.ForceHTTPS,
	}

	return &Container{
		Templates:         templateStore,
		Sessions:          sessions.NewSessionManager(db, sessions.DefaultSessionTTL),
		AuthRepo:          auth.NewRepository(db),
		PostsRepo:         posts.NewRepository(db),
		CategoriesRepo:    categories.NewRepository(db),
		CommentsRepo:      comments.NewRepository(db),
		AdminRepo:         admin.NewRepository(db),
		ModeratorRepo:     moderator.NewRepository(db),
		NotificationsRepo: notifications.NewRepository(db),
		StaticDir:         appCfg.StaticDir,
		ForceHTTPS:        appCfg.ForceHTTPS,
		AuthCfg:           authCfg,
	}, nil
}

//--------------------------------------------------------------------------------------|

func (c *Config) Close() {
	if err := c.DB.Close(); err != nil {
		log.Printf("Error closing database: %v", err)
	}
}
