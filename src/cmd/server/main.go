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
// toPageHandler converts an http.HandlerFunc to a middleware.PageHandler.
//--------------------------------------------------------------------------------------|

func toPageHndlr(h http.HandlerFunc) middleware.PageHandler {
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
		dbPath = dfltDBPath
	}

	// Open database (dtbs) connection
	dtbs, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		log.Fatalf("Failed to open database: %v", err)
	}
	defer dtbs.Close()

	// Verify database connection
	if err := dtbs.Ping(); err != nil {
		log.Fatalf("Failed to ping database: %v", err)
	}

	// Apply migrations
	if err := db.Migrate(dtbs); err != nil {
		log.Fatalf("Failed to apply migrations: %v", err)
	}

	// Template setup
	tmpltDir := os.Getenv("TEMPLATE_DIR")
	if tmpltDir == "" {
		tmpltDir = dfltTmpltDir
	}
	log.Printf("Loading templates from %s", tmpltDir)
	tmpl, err := template.ParseGlob(tmpltDir + "/*.html")
	if err != nil {
		log.Fatalf("Failed to parse templates from %s: %v", tmpltDir, err)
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

	// Start server
	startServer(mux, dfltPort)
}

//--------------------------------------------------------------------------------------|
// startServer starts the HTTP server on the specified port with the given handler.
//--------------------------------------------------------------------------------------|

func startServer(mux *http.ServeMux, port int) {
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
