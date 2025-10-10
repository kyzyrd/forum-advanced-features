package config

import (
	"database/sql"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"src/internal/auth"
	"src/internal/categories"
	"src/internal/comments"
	"src/internal/db"
	"src/internal/likes"
	"src/internal/middleware"
	"src/internal/posts"
	"src/internal/security"
)

//--------------------------------------------------------------------------------------|
// Config holds application configuration and resources.
//--------------------------------------------------------------------------------------|

type Config struct {
	DB   *sql.DB
	Tmpl *template.Template
	Mux  *http.ServeMux
	Port int
	Stop chan struct{}
}

//--------------------------------------------------------------------------------------|
// Constants for default configuration values.
//--------------------------------------------------------------------------------------|

const (
	dfltDBPath         = "internal/db/src.db"
	dfltPort           = 8080
	dfltTmpltDir       = "internal/web/templates"
	dfltSttcDir        = "internal/web/static"
	sessionTTL         = 24 * time.Hour
	cacheCleanupIntrvl = time.Hour
	rtLmtAttempts      = 10
	rtLmtWindow        = 15 * time.Minute
	rtLmtCleanupIntrvl = time.Hour
)

//--------------------------------------------------------------------------------------|
// toPageHndlr converts an http.HandlerFunc to a middleware.PageHandler.
//--------------------------------------------------------------------------------------|

func toPageHndlr(h http.HandlerFunc) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		h(w, r)
		return "", nil, nil
	}
}

//--------------------------------------------------------------------------------------|
// Setup initializes the application configuration, database, templates, and services.
//--------------------------------------------------------------------------------------|

func Setup() (*Config, error) {
	// Database setup
	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = dfltDBPath
	}

	// Open database connection
	dtbs, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %v", err)
	}

	// Verify database connection
	if err := dtbs.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %v", err)
	}

	// Apply migrations
	if err := db.Migrate(dtbs); err != nil {
		return nil, fmt.Errorf("failed to apply migrations: %v", err)
	}

	// Template setup
	tmpltDir := os.Getenv("TEMPLATE_DIR")
	if tmpltDir == "" {
		tmpltDir = dfltTmpltDir
	}
	log.Printf("Loading templates from %s", tmpltDir)
	tmpl, err := template.ParseGlob(tmpltDir + "/*.html")
	if err != nil {
		return nil, fmt.Errorf("failed to parse templates from %s: %v", tmpltDir, err)
	}

	// Initialize repositories and services
	repo := auth.NewDBRepo(dtbs)
	sessionRepo := auth.NewDBSessionStrg(dtbs)
	sessionMngr := auth.NewSessionMngr(sessionRepo, sessionTTL)
	csrfStr := security.NewCSRFStore()
	rl := security.NewRateLimiter(rtLmtAttempts, rtLmtWindow)

	// Start cleanup goroutines
	stop := make(chan struct{})
	go sessionMngr.Cleanup(cacheCleanupIntrvl, stop)
	go csrfStr.Cleanup(security.CSRFCleanupInterval, stop)
	go rl.Cleanup(rtLmtCleanupIntrvl, stop)

	// Route setup
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/posts", http.StatusSeeOther)
	})
	mux.HandleFunc("/register", security.RtLmtMddlwr(middleware.WithHTML(tmpl, toPageHndlr(auth.RegisterHndlr(repo, csrfStr))), rl))
	mux.HandleFunc("/login", security.RtLmtMddlwr(middleware.WithHTML(tmpl, toPageHndlr(auth.LoginHndlr(repo, sessionMngr, csrfStr))), rl))
	mux.HandleFunc("/logout", auth.LogoutHndlr(sessionMngr))
	mux.Handle("/posts", auth.RqrAuthMddlwre(middleware.WithHTML(tmpl, posts.GetPostsHndlr(dtbs, tmpl, csrfStr)), sessionMngr))
	mux.Handle("/posts/", auth.RqrAuthMddlwre(middleware.WithHTML(tmpl, posts.GetPostByIDHndlr(dtbs, tmpl, csrfStr)), sessionMngr))
	mux.Handle("/posts/create", auth.RqrAuthMddlwre(middleware.WithHTML(tmpl, posts.CreatePostHndlr(dtbs, tmpl, csrfStr)), sessionMngr))
	mux.Handle("/categories", auth.RqrAuthMddlwre(middleware.WithHTML(tmpl, categories.GetCategoriesHndlr(dtbs, tmpl, csrfStr)), sessionMngr))
	mux.Handle("/categories/create", auth.RqrAuthMddlwre(middleware.WithHTML(tmpl, categories.CreateCategoryHndlr(dtbs, tmpl, csrfStr)), sessionMngr))
	mux.Handle("/categories/", auth.RqrAuthMddlwre(middleware.WithHTML(tmpl, categories.GetPostsByCategoryHndlr(dtbs, tmpl, csrfStr)), sessionMngr))
	mux.Handle("/comments/create", auth.RqrAuthMddlwre(middleware.WithHTML(tmpl, comments.CreateCommentHndlr(dtbs, tmpl, csrfStr)), sessionMngr))
	mux.Handle("/likes", auth.RqrAuthMddlwre(likes.ToggleLikeHndlr(dtbs, sessionMngr, csrfStr), sessionMngr))

	// Static file server
	sttcDir := os.Getenv("STATIC_DIR")
	if sttcDir == "" {
		sttcDir = dfltSttcDir
	}
	log.Printf("Serving static files from %s", sttcDir)
	fs := http.FileServer(http.Dir(sttcDir))
	mux.Handle("/static/", http.StripPrefix("/static/", fs))

	return &Config{
		DB:   dtbs,
		Tmpl: tmpl,
		Mux:  mux,
		Port: dfltPort,
		Stop: stop,
	}, nil
}

//--------------------------------------------------------------------------------------|
// Close cleans up resources.
//--------------------------------------------------------------------------------------|

func (c *Config) Close() {
	if c.DB != nil {
		c.DB.Close()
	}
	if c.Stop != nil {
		close(c.Stop)
	}
}

//--------------------------------------------------------------------------------------|
// StartServer starts the HTTP server on the specified port with the given handler.
//--------------------------------------------------------------------------------------|

func StartServer(mux *http.ServeMux, port int) {
	addr := fmt.Sprintf(":%d", port)
	lstnr, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("Failed to listen on port %d: %v", port, err)
	}

	log.Printf("Server running at http://localhost:%d", port)
	if err := http.Serve(lstnr, mux); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
