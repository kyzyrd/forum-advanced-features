package config

import (
	"database/sql"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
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
	"src/internal/users"
)

//--------------------------------------------------------------------------------------|
// Config holds application configuration and resources.
//--------------------------------------------------------------------------------------|

type Config struct {
	DB   *sql.DB            // Database connection
	Tmpl *template.Template // Parsed HTML templates
	Mux  *http.ServeMux     // HTTP request multiplexer
	Port int                // Server port
	Stop chan struct{}      // Channel to signal shutdown
}

//--------------------------------------------------------------------------------------|
// Constants for default configuration values.
//--------------------------------------------------------------------------------------|

const (
	dfltDBPath         = "internal/db/src.db"     // Default path to SQLite database
	dfltPort           = 8080                     // Default server port
	dfltTmpltDir       = "internal/web/templates" // Default path to HTML templates
	dfltSttcDir        = "internal/web/static"    // Default path to static files
	sessionTTL         = 24 * time.Hour           // Session time-to-live duration
	cacheCleanupIntrvl = time.Hour                // Interval for cleaning up expired sessions
	rtLmtAttempts      = 10                       // Max requests allowed in rate limit window
	rtLmtWindow        = 15 * time.Minute         // Rate limit time window
	rtLmtCleanupIntrvl = time.Hour                // Interval for cleaning up old rate limit entries
)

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
	tmpl, err := template.ParseGlob(filepath.Join(tmpltDir, "*.html"))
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
	mux.HandleFunc("/register", security.RtLmtMddlwr(auth.RegisterHndlr(repo, csrfStr), rl))
	mux.HandleFunc("/login", security.RtLmtMddlwr(auth.LoginHndlr(repo, sessionMngr, csrfStr), rl))
	mux.HandleFunc("/logout", auth.LogoutHndlr(sessionMngr))
	mux.Handle("/posts", security.RtLmtMddlwr(middleware.WithHTML(tmpl, posts.GetPostsHndlr(dtbs, tmpl, csrfStr)), rl))
	mux.Handle("/posts/", security.RtLmtMddlwr(middleware.WithHTML(tmpl, posts.GetPostByIDHndlr(dtbs, tmpl, csrfStr)), rl))
	mux.Handle("/categories", security.RtLmtMddlwr(middleware.WithHTML(tmpl, categories.GetCategoriesHndlr(dtbs, tmpl, csrfStr)), rl))
	mux.Handle("/posts/create", auth.RqrAuthMddlwre(dtbs, middleware.WithHTML(tmpl, posts.CreatePostHndlr(dtbs, tmpl, csrfStr)), sessionMngr))
	mux.Handle("/categories/create", auth.RqrAuthMddlwre(dtbs, middleware.WithHTML(tmpl, categories.CreateCategoryHndlr(dtbs, tmpl, csrfStr)), sessionMngr))
	mux.Handle("/categories/", auth.RqrAuthMddlwre(dtbs, middleware.WithHTML(tmpl, categories.GetPostsByCategoryHndlr(dtbs, tmpl, csrfStr)), sessionMngr))
	mux.Handle("/comments/create", auth.RqrAuthMddlwre(dtbs, middleware.WithHTML(tmpl, comments.CreateCommentHndlr(dtbs, tmpl, csrfStr)), sessionMngr))
	mux.Handle("/likes", auth.RqrAuthMddlwre(dtbs, likes.ToggleLikeHndlr(dtbs, sessionMngr, csrfStr), sessionMngr))
	mux.Handle("/posts/delete", auth.RqrAuthMddlwre(dtbs, middleware.WithHTML(tmpl, middleware.AdminMiddleware(dtbs, posts.DeletePostHndlr(dtbs))), sessionMngr))
	mux.Handle("/comments/delete", auth.RqrAuthMddlwre(dtbs, middleware.WithHTML(tmpl, middleware.AdminMiddleware(dtbs, comments.DeleteCommentHndlr(dtbs))), sessionMngr))
	mux.Handle("/users", auth.RqrAuthMddlwre(dtbs, middleware.WithHTML(tmpl, users.ListUsersHndlr(dtbs, tmpl)), sessionMngr))
	mux.Handle("/users/block", auth.RqrAuthMddlwre(dtbs, middleware.WithHTML(tmpl, middleware.AdminMiddleware(dtbs, users.BlockUserHndlr(dtbs))), sessionMngr))

	// Static file server
	sttcDir := os.Getenv("STATIC_DIR")
	if sttcDir == "" {
		sttcDir = dfltSttcDir
	}
	if _, err := os.Stat(sttcDir); os.IsNotExist(err) {
		return nil, fmt.Errorf("static directory %s does not exist", sttcDir)
	}
	log.Printf("Serving static files from %s", sttcDir)
	fs := http.FileServer(http.Dir(sttcDir))
	mux.Handle("/static/", http.StripPrefix("/static/", fs))

	// Port setup
	portStr := os.Getenv("PORT")
	port := dfltPort
	if portStr != "" {
		p, err := strconv.Atoi(portStr)
		if err == nil && p > 0 {
			port = p
		} else {
			log.Printf("Invalid PORT env var %s, using default %d", portStr, dfltPort)
		}
	}

	return &Config{
		DB:   dtbs,
		Tmpl: tmpl,
		Mux:  mux,
		Port: port,
		Stop: stop,
	}, nil
}

//--------------------------------------------------------------------------------------|
// // Close cleans up resources.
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
