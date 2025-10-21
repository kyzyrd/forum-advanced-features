package config

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"src/internal/auth"
	"src/internal/categories"
	"src/internal/comments"
	"src/internal/database"
	"src/internal/posts"
	"src/internal/sessions"
	"src/internal/utils"
	"src/internal/web"

	_ "github.com/mattn/go-sqlite3"
)

//--------------------------------------------------------------------------------------|

const (
	defaultPort      = 8080
	defaultDBPath    = "internal/database/database.db"
	DefaultStaticDir = "assets/static/"
)

//--------------------------------------------------------------------------------------|

type Config struct {
	DB       *sql.DB
	Template *web.TemplateStore
	Mux      *http.ServeMux
	Port     int
}

//--------------------------------------------------------------------------------------|

func Setup() (*Config, error) {
	dbPath := utils.Getenv("DB_PATH", defaultDBPath)
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open db: %v", err)
	}

	if err := database.Migrate(db); err != nil {
		return nil, fmt.Errorf("migrate db: %v", err)
	}

	templateStore, err := web.NewTemplateStore()
	if err != nil {
		return nil, fmt.Errorf("template store: %v", err)
	}

	sessionManager := sessions.NewSessionManager(db, sessions.DefaultSessionTTL)

	mux := http.NewServeMux()
	mux.Handle("/static/", http.StripPrefix("/static/", web.FileServer()))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/register", http.StatusSeeOther)
	})
	mux.HandleFunc("/register", auth.RegisterHandler(db, templateStore, sessionManager))
	mux.HandleFunc("/login", auth.LoginHandler(db, templateStore, sessionManager))
	mux.HandleFunc("/logout", auth.LogoutHandler(db, sessionManager))
	mux.HandleFunc("/posts", posts.GetPostsHandler(db, templateStore))
	mux.HandleFunc("/posts/", posts.GetPostHandler(db, templateStore))
	mux.HandleFunc("/posts/create", posts.CreatePostHandler(db, templateStore))
	mux.HandleFunc("/posts/delete", posts.DeletePostHandler(db))
	mux.HandleFunc("/comments/create", comments.CreateCommentHandler(db, templateStore))
	mux.HandleFunc("/comments/delete", comments.DeleteCommentHandler(db))
	mux.HandleFunc("/categories", categories.GetCategoriesHandler(db, templateStore))
	mux.HandleFunc("/categories/create", categories.CreateCategoryHandler(db, templateStore))
	mux.HandleFunc("/likes", posts.LikeHandler(db))

	cfg := &Config{
		DB:       db,
		Template: templateStore,
		Mux:      mux,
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
