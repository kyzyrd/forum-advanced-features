package main

import (
	"database/sql"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"

	_ "github.com/mattn/go-sqlite3"

	"src/internal/auth"
	"src/internal/categories"
	"src/internal/comments"
	"src/internal/db"
	"src/internal/likes"
	"src/internal/posts"
)

//--------------------------------------------------------------------------------------|

// Initialize the database connection and start the HTTP server
func main() {
	// Connect to SQLite database
	database, err := sql.Open("sqlite3", "./src.db")
	if err != nil {
		log.Fatal(err)
	}
	defer database.Close()

	// Verify the database connection
	if err := database.Ping(); err != nil {
		log.Fatal(err)
	}

	// Run database migrations
	if err := db.Migrate(database); err != nil {
		log.Fatal(err)
	}

	// Initialize repositories
	repo := auth.NewDBRepo(database)
	sessionRepo := auth.NewDBSessionStorage(database)

	// Set up HTTP routes and handlers
	mux := http.NewServeMux()

	// Authentication routes
	mux.HandleFunc("/register", auth.RegisterHandler(repo))
	mux.HandleFunc("/login", auth.LoginHandler(repo, sessionRepo))
	mux.HandleFunc("/logout", auth.LogoutHandler(sessionRepo))

	// Protected routes
	mux.Handle("/posts", auth.RequireAuthMiddleware(http.HandlerFunc(posts.GetPostsHandler(database)), sessionRepo))
	mux.Handle("/posts/", auth.RequireAuthMiddleware(http.HandlerFunc(posts.GetPostByIDHandler(database)), sessionRepo))
	mux.Handle("/posts/create", auth.RequireAuthMiddleware(http.HandlerFunc(posts.CreatePostHandler(database)), sessionRepo))
	mux.Handle("/comments/create", auth.RequireAuthMiddleware(http.HandlerFunc(comments.CreateCommentHandler(database)), sessionRepo))
	mux.Handle("/categories", auth.RequireAuthMiddleware(http.HandlerFunc(categories.GetCategoriesHandler(database)), sessionRepo))
	mux.Handle("/categories/create", auth.RequireAuthMiddleware(http.HandlerFunc(categories.CreateCategoryHandler(database)), sessionRepo))
	mux.Handle("/likes", auth.RequireAuthMiddleware(http.HandlerFunc(likes.ToggleLikeHandler(database)), sessionRepo))

	// Serve static files
	fs := http.FileServer(http.Dir("./static"))
	mux.Handle("/static/", http.StripPrefix("/static/", fs))

	// Start the HTTP server
	startServer(mux)
}

//--------------------------------------------------------------------------------------|

func startServer(mux *http.ServeMux) {
	ip := ""
	startPort := 8080
	var listener net.Listener
	var err error

	for port := startPort; port < 0xFFFF; port++ {
		addr := fmt.Sprintf("%s:%d", ip, port)
		listener, err = net.Listen("tcp", addr)
		if err == nil {
			fmt.Printf("Server running at http://localhost:%d\n", port)
			break
		}
		fmt.Fprintf(os.Stderr, "Port %d unavailable: %v\n", port, err)
	}

	if listener == nil {
		fmt.Println("No available port found")
		os.Exit(1)
	}

	log.Fatal(http.Serve(listener, mux))
}
