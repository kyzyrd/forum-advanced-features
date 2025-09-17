package main

import (
	"context"
	"database/sql"
	"html/template"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "modernc.org/sqlite"

	"src/internal/auth"
	"src/internal/db"
	"src/internal/filter"
	"src/internal/forum"
	"src/internal/ui"
	"src/pkg/models"
)

// TemplateData holds data for rendering templates.
type TemplateData struct {
	Session    *auth.Session
	CSRFToken  string
	Posts      []forum.PostWithUser
	Categories []models.Category
	Post       *forum.PostWithUser
	Comments   []forum.CommentWithUser
}

func main() {
	// Load environment variables
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "./src.db"
	}

	// Initialize database
	database, err := sql.Open("sqlite", dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer database.Close()

	database.SetMaxOpenConns(25)
	database.SetMaxIdleConns(25)
	database.SetConnMaxLifetime(5 * time.Minute)

	if err := database.Ping(); err != nil {
		log.Fatal(err)
	}

	if err := db.Migrate(database); err != nil {
		log.Fatal(err)
	}

	// Initialize CSRF store and rate limiter
	csrfStore := ui.NewCSRFStore()
	rateLimiter := auth.NewRateLimiter(5, 15*time.Minute)

	// Load templates
	tmpl, err := template.ParseGlob("internal/ui/templates/*.html")
	if err != nil {
		log.Fatal(err)
	}

	// Middleware for CSRF and rate limiting
	mux := http.NewServeMux()
	mux.HandleFunc("/register", auth.CSRFMiddleware(auth.RateLimitMiddleware(auth.RegisterHandler(database), rateLimiter), csrfStore))
	mux.HandleFunc("/login", auth.CSRFMiddleware(auth.RateLimitMiddleware(auth.LoginHandler(database), rateLimiter), csrfStore))
	mux.HandleFunc("/posts", filter.GetPostsHandler(database))
	mux.HandleFunc("/posts/create", auth.CSRFMiddleware(forum.CreatePostHandler(database), csrfStore))
	mux.HandleFunc("/comments/create", auth.CSRFMiddleware(forum.CreateCommentHandler(database), csrfStore))
	mux.HandleFunc("/categories", forum.GetCategoriesHandler(database))
	mux.HandleFunc("/categories/create", auth.CSRFMiddleware(forum.CreateCategoryHandler(database), csrfStore))
	mux.HandleFunc("/likes", auth.CSRFMiddleware(forum.ToggleLikeHandler(database), csrfStore))

	// Serve templates
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		data := TemplateData{}
		if cookie, err := r.Cookie("session_id"); err == nil {
			sessionRepo := auth.NewSessionRepo(database)
			session, err := sessionRepo.GetSession(r.Context(), cookie.Value)
			if err == nil {
				data.Session = session
			}
		}
		data.CSRFToken, _ = csrfStore.GenerateCSRF()
		if r.URL.Path == "/login" {
			tmpl.ExecuteTemplate(w, "login.html", data)
		} else if r.URL.Path == "/register" {
			tmpl.ExecuteTemplate(w, "register.html", data)
		} else if r.URL.Path == "/posts/create" {
			rows, _ := database.QueryContext(r.Context(), `SELECT id, name FROM categories`)
			var categories []models.Category
			for rows.Next() {
				var c models.Category
				rows.Scan(&c.ID, &c.Name)
				categories = append(categories, c)
			}
			data.Categories = categories
			tmpl.ExecuteTemplate(w, "create_post.html", data)
		} else {
			rows, _ := database.QueryContext(r.Context(), `SELECT p.id, p.user_id, p.title, p.body, p.created_at, u.username
				FROM posts p JOIN users u ON p.user_id = u.id`)
			var posts []forum.PostWithUser
			for rows.Next() {
				var p forum.PostWithUser
				rows.Scan(&p.ID, &p.UserID, &p.Title, &p.Body, &p.CreatedAt, &p.Username)
				posts = append(posts, p)
			}
			data.Posts = posts
			rows, _ = database.QueryContext(r.Context(), `SELECT id, name FROM categories`)
			var categories []models.Category
			for rows.Next() {
				var c models.Category
				rows.Scan(&c.ID, &c.Name)
				categories = append(categories, c)
			}
			data.Categories = categories
			tmpl.ExecuteTemplate(w, "post.html", data)
		}
	})

	// Serve static files
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("internal/ui/static"))))

	// Start server with graceful shutdown
	server := &http.Server{
		Addr:    ":" + port,
		Handler: mux,
	}

	go func() {
		listener, err := net.Listen("tcp", ":"+port)
		if err != nil {
			log.Fatalf("Failed to listen on port %s: %v", port, err)
		}
		log.Printf("Server running at http://localhost:%s", port)
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server failed: %v", err)
		}
	}()

	// Handle graceful shutdown
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	log.Println("Shutting down server...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Fatalf("Server shutdown failed: %v", err)
	}
	log.Println("Server stopped")
}
