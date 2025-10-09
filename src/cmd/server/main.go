package main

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
// Configuration constants
//--------------------------------------------------------------------------------------|

const (
	defaultDBPath            = "./src.db"
	defaultPort              = 8080
	defaultTemplateDir       = "internal/web/templates"
	defaultStaticDir         = "internal/web/static"
	sessionTTL               = 24 * time.Hour
	cacheCleanupInterval     = time.Hour
	rateLimitAttempts        = 10
	rateLimitWindow          = 15 * time.Minute
	rateLimitCleanupInterval = time.Hour
)

//--------------------------------------------------------------------------------------|
// toPageHandler converts an http.HandlerFunc to a middleware.PageHandler.
//--------------------------------------------------------------------------------------|

func toPageHandler(h http.HandlerFunc) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		h(w, r)
		return "", nil, nil
	}
}

//--------------------------------------------------------------------------------------|
// main function initializes the server and its components.
//--------------------------------------------------------------------------------------|

func main() {
	// Database setup
	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = defaultDBPath
	}

	// Open database connection
	database, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		log.Fatalf("Failed to open database: %v", err)
	}
	defer database.Close()

	// Verify database connection
	if err := database.Ping(); err != nil {
		log.Fatalf("Failed to ping database: %v", err)
	}

	// Apply migrations
	if err := db.Migrate(database); err != nil {
		log.Fatalf("Failed to apply migrations: %v", err)
	}

	// Template setup
	templateDir := os.Getenv("TEMPLATE_DIR")
	if templateDir == "" {
		templateDir = defaultTemplateDir
	}
	log.Printf("Loading templates from %s", templateDir)
	tmpl, err := template.ParseGlob(templateDir + "/*.html")
	if err != nil {
		log.Fatalf("Failed to parse templates from %s: %v", templateDir, err)
	}

	// Initialize repositories and services
	repo := auth.NewDBRepo(database)
	sessionRepo := auth.NewDBSessionStorage(database)
	sessionManager := auth.NewSessionManager(sessionRepo, sessionTTL)
	csrfStore := security.NewCSRFStore()
	rl := security.NewRateLimiter(rateLimitAttempts, rateLimitWindow)

	// Start cleanup goroutines
	stop := make(chan struct{})
	go sessionManager.Cleanup(cacheCleanupInterval, stop)
	go csrfStore.Cleanup(security.CSRFCleanupInterval, stop)
	go rl.Cleanup(rateLimitCleanupInterval, stop)
	defer close(stop)

	// Route setup
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/posts", http.StatusSeeOther)
	})
	mux.HandleFunc("/register", security.RateLimitMiddleware(middleware.WithHTML(tmpl, toPageHandler(auth.RegisterHandler(repo, csrfStore))), rl))
	mux.HandleFunc("/login", security.RateLimitMiddleware(middleware.WithHTML(tmpl, toPageHandler(auth.LoginHandler(repo, sessionManager, csrfStore))), rl))
	mux.HandleFunc("/logout", auth.LogoutHandler(sessionManager))
	mux.Handle("/posts", auth.RequireAuthMiddleware(middleware.WithHTML(tmpl, posts.GetPostsHandler(database, tmpl, csrfStore)), sessionManager))
	mux.Handle("/posts/", auth.RequireAuthMiddleware(middleware.WithHTML(tmpl, posts.GetPostByIDHandler(database, tmpl, csrfStore)), sessionManager))
	mux.Handle("/posts/create", auth.RequireAuthMiddleware(middleware.WithHTML(tmpl, posts.CreatePostHandler(database, tmpl, csrfStore)), sessionManager))
	mux.Handle("/categories", auth.RequireAuthMiddleware(middleware.WithHTML(tmpl, categories.GetCategoriesHandler(database, tmpl, csrfStore)), sessionManager))
	mux.Handle("/categories/create", auth.RequireAuthMiddleware(middleware.WithHTML(tmpl, categories.CreateCategoryHandler(database, tmpl, csrfStore)), sessionManager))
	mux.Handle("/categories/", auth.RequireAuthMiddleware(middleware.WithHTML(tmpl, categories.GetPostsByCategoryHandler(database, tmpl, csrfStore)), sessionManager))
	mux.Handle("/comments/create", auth.RequireAuthMiddleware(middleware.WithHTML(tmpl, comments.CreateCommentHandler(database, tmpl, csrfStore)), sessionManager))
	mux.Handle("/likes", auth.RequireAuthMiddleware(likes.ToggleLikeHandler(database, sessionManager, csrfStore), sessionManager))

	// Static file server
	staticDir := os.Getenv("STATIC_DIR")
	if staticDir == "" {
		staticDir = defaultStaticDir
	}
	log.Printf("Serving static files from %s", staticDir)
	fs := http.FileServer(http.Dir(staticDir))
	mux.Handle("/static/", http.StripPrefix("/static/", fs))

	// Start server
	startServer(mux, defaultPort)
}

//--------------------------------------------------------------------------------------|
// startServer starts the HTTP server on the specified port with the given handler.
//--------------------------------------------------------------------------------------|

func startServer(mux *http.ServeMux, port int) {
	addr := fmt.Sprintf(":%d", port)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("Failed to listen on port %d: %v", port, err)
	}

	log.Printf("Server running at http://localhost:%d", port)
	if err := http.Serve(listener, mux); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
