package config

import (
	"database/sql"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"src/internal/auth"
	"src/internal/categories"
	"src/internal/comments"
	"src/internal/db"
	"src/internal/likes"
	"src/internal/middleware"
	"src/internal/posts"
	"src/internal/security"
	"src/internal/users"
	"src/internal/web"
	"strconv"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

//--------------------------------------------------------------------------------------|
// Constants and Types
//--------------------------------------------------------------------------------------|

// Config holds the configuration for the application
type Config struct {
	DB                 *sql.DB            // database
	Tmpl               *web.TemplateStore // template store
	Mux                *http.ServeMux     // ServeMux
	Port               int                // port
	Stop               chan struct{}      // stop channel
	SessionTTL         time.Duration      // session TTL
	CacheCleanupIntrvl time.Duration      // cache cleanup interval
	CSRFTokenTTL       time.Duration      // CSRF token TTL
	RtLmtAttempts      int                // rate limit attempts
	RtLmtWindow        time.Duration      // rate limit window
	RtLmtCleanupIntrvl time.Duration      // rate limit cleanup interval
}

//--------------------------------------------------------------------------------------|
// Functions
//--------------------------------------------------------------------------------------|

//--------------------------------------------------------------------------------------|
// Setup sets up the configuration for the application by initializing the
// TemplateStore, database connection, ServeMux, and various middlewares.
// It returns a pointer to the Config struct which contains the initialized
// values, and an error if any of the initialization steps fail.
// The function also starts goroutines for cleaning up expired sessions, CSRF
// tokens, and rate limiting attempts.
//--------------------------------------------------------------------------------------|

func Setup() (*Config, error) {
	// Initialize TemplateStore
	ts, err := web.NewTemplateStore(os.Getenv("TEMPLATE_DIR"))
	if err != nil {
		return nil, fmt.Errorf("failed to initialize TemplateStore: %v", err)
	}

	// Initialize database
	dtbs, err := sql.Open("sqlite3", os.Getenv("DB_PATH"))
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %v", err)
	}

	// Ping database
	if err := dtbs.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %v", err)
	}

	// Migrate database
	if err := db.Migrate(dtbs); err != nil {
		return nil, fmt.Errorf("failed to migrate database: %v", err)
	}

	// Initialize authentication middleware wrapper
	am := middleware.NewAuthMiddleware()

	// Initialize middlewares
	stop := make(chan struct{})
	sessionTTL := getDurationEnv("SESSION_TTL", 24*time.Hour)
	cacheCleanupIntrvl := getDurationEnv("CACHE_CLEANUP_INTERVAL", time.Hour)
	csrfTokenTTL := getDurationEnv("CSRF_TOKEN_TTL", time.Hour)
	rtLmtAttempts := getIntEnv("RATE_LIMIT_ATTEMPTS", 10)
	rtLmtWindow := getDurationEnv("RATE_LIMIT_WINDOW", 15*time.Minute)
	rtLmtCleanupIntrvl := getDurationEnv("RATE_LIMIT_CLEANUP_INTERVAL", time.Hour)

	// Initialize SessionMngr
	sessionMngr := auth.NewSessionMngr(auth.NewDBSessionStrg(dtbs), sessionTTL)
	go sessionMngr.Cleanup(cacheCleanupIntrvl, stop)
	csrfStr := security.NewCSRFStore()
	go csrfStr.Cleanup(csrfTokenTTL, stop)
	rateLimiter := security.NewRateLimiter(rtLmtAttempts, rtLmtWindow)
	go rateLimiter.Cleanup(rtLmtCleanupIntrvl, stop)

	mux := http.NewServeMux()
	// --- Public routes ---
	mux.Handle("/register",
		security.CSRFMddlwr(
			auth.RegisterHndlr(auth.NewDBRepo(dtbs), csrfStr),
			csrfStr,
		),
	)
	mux.Handle("/login",
		security.CSRFMddlwr(
			auth.LoginHndlr(auth.NewDBRepo(dtbs), sessionMngr, csrfStr),
			csrfStr,
		),
	)
	mux.Handle("/logout", auth.LogoutHndlr(sessionMngr))
	mux.Handle("/posts",
		middleware.WithHTML(ts,
			posts.GetPostsHndlr(dtbs, ts, csrfStr),
		),
	)
	mux.Handle("/posts/",
		security.RtLmtMddlwr(
			middleware.WithHTML(ts, posts.GetPostByIDHndlr(dtbs, ts, csrfStr)),
			rateLimiter,
		),
	)
	mux.Handle("/categories",
		security.RtLmtMddlwr(
			middleware.WithHTML(ts, categories.GetCategoriesHndlr(dtbs, ts, csrfStr)),
			rateLimiter,
		),
	)
	// --- Auth-only routes ---
	mux.Handle("/posts/create",
		auth.RqrAuthMddlwre(dtbs,
			middleware.WithHTML(ts, posts.CreatePostHndlr(dtbs, ts, csrfStr)),
			sessionMngr,
		),
	)
	mux.Handle("/categories/create",
		auth.RqrAuthMddlwre(dtbs,
			middleware.WithHTML(ts, categories.CreateCategoryHndlr(dtbs, ts, csrfStr)),
			sessionMngr,
		),
	)
	mux.Handle("/categories/",
		auth.RqrAuthMddlwre(dtbs,
			middleware.WithHTML(ts, categories.GetPostsByCategoryHndlr(dtbs, ts, csrfStr)),
			sessionMngr,
		),
	)
	mux.Handle("/comments/create",
		auth.RqrAuthMddlwre(dtbs,
			middleware.WithHTML(ts, comments.CreateCommentHndlr(dtbs, ts, csrfStr)),
			sessionMngr,
		),
	)
	mux.Handle("/likes",
		auth.RqrAuthMddlwre(dtbs,
			likes.ToggleLikeHndlr(dtbs, sessionMngr, csrfStr),
			sessionMngr,
		),
	)
	mux.Handle("/users",
		auth.RqrAuthMddlwre(dtbs,
			middleware.WithHTML(ts, users.ListUsersHndlr(dtbs, ts)),
			sessionMngr,
		),
	)
	// --- Admin routes ---
	mux.Handle("/posts/delete",
		auth.RqrAuthMddlwre(dtbs,
			middleware.AdminMiddleware(dtbs,
				middleware.WithHTML(ts, posts.DeletePostHndlr(dtbs)),
			),
			sessionMngr,
		),
	)
	mux.Handle("/comments/delete",
		auth.RqrAuthMddlwre(dtbs,
			middleware.AdminMiddleware(dtbs,
				middleware.WithHTML(ts, comments.DeleteCommentHndlr(dtbs)),
			),
			sessionMngr,
		),
	)
	mux.Handle("/users/block",
		auth.RqrAuthMddlwre(dtbs,
			middleware.AdminMiddleware(dtbs,
				middleware.WithHTML(ts, users.BlockUserHndlr(dtbs)),
			),
			sessionMngr,
		),
	)

	// serve static files
	sttcDir := os.Getenv("STATIC_DIR")
	if sttcDir == "" {
		sttcDir = "internal/web/static"
	}
	// check if static directory exists
	if _, err := os.Stat(sttcDir); os.IsNotExist(err) {
		return nil, fmt.Errorf("static directory %s does not exist", sttcDir)
	}

	log.Printf("Serving static files from %s", sttcDir)
	fs := http.FileServer(http.Dir(sttcDir))
	mux.Handle("/static/", http.StripPrefix("/static/", fs))

	// start server
	portStr := os.Getenv("PORT")
	port := 8080
	if portStr != "" {
		p, err := strconv.Atoi(portStr)
		if err == nil && p > 0 {
			port = p
		} else {
			log.Printf("Invalid PORT env var %s, using default %d", portStr, port)
		}
	}

	return &Config{
		DB:                 dtbs,
		Tmpl:               ts,
		Mux:                mux,
		Port:               port,
		Stop:               stop,
		SessionTTL:         sessionTTL,
		CacheCleanupIntrvl: cacheCleanupIntrvl,
		CSRFTokenTTL:       csrfTokenTTL,
		RtLmtAttempts:      rtLmtAttempts,
		RtLmtWindow:        rtLmtWindow,
		RtLmtCleanupIntrvl: rtLmtCleanupIntrvl,
	}, nil
}

//--------------------------------------------------------------------------------------|
// getDurationEnv returns a time.Duration from an environment variable.
//--------------------------------------------------------------------------------------|

func getDurationEnv(key string, defaultVal time.Duration) time.Duration {
	if val := os.Getenv(key); val != "" {
		if d, err := time.ParseDuration(val); err == nil {
			return d
		}
	}
	return defaultVal
}

//--------------------------------------------------------------------------------------|
// getIntEnv returns an int from an environment variable.
//--------------------------------------------------------------------------------------|

func getIntEnv(key string, defaultVal int) int {
	if val := os.Getenv(key); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			return i
		}
	}
	return defaultVal
}

//--------------------------------------------------------------------------------------|
// Close closes the database connection and the stop channel.
//--------------------------------------------------------------------------------------|

func (c *Config) Close() {
	if c.DB != nil {
		if err := c.DB.Close(); err != nil {
			log.Printf("Failed to close database: %v", err)
		}
	}
	if c.Stop != nil {
		close(c.Stop)
	}
}

//--------------------------------------------------------------------------------------|
// StartServer starts the server on the specified port.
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
