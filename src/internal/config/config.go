package config

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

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

	_ "github.com/mattn/go-sqlite3"
)

//--------------------------------------------------------------------------------------|
// Constants and Types
//--------------------------------------------------------------------------------------|

const (
	dfltDBPath        = "internal/db/src.db"     // Default SQLite database path
	dfltPort          = 8080                     // Default server port
	DfltTmpltDir      = "internal/web/templates" // Default template directory
	dfltSttcDir       = "internal/web/static"    // Default static directory
	dfltSessionTTL    = 24 * time.Hour           // Default session TTL
	dfltCacheIntrvl   = time.Hour                // Default cache cleanup interval
	dfltCSRFTokenTTL  = time.Hour                // Default CSRF token TTL
	dfltRtLmtAttempts = 10                       // Rate limit attempts
	dfltRtLmtWindow   = 15 * time.Minute         // Rate limit window
	dfltRtLmtIntrvl   = time.Hour                // Rate limit cleanup interval
)

// Config holds the configuration for the application.
type Config struct {
	DB                 *sql.DB            // Database
	Tmpl               *web.TemplateStore // Template store
	Mux                *http.ServeMux     // HTTP multiplexer
	Port               int                // Server port
	SessionTTL         time.Duration      // Session TTL
	CacheCleanupIntrvl time.Duration      // Cache cleanup interval
	CSRFTokenTTL       time.Duration      // CSRF token TTL
	RtLmtAttempts      int                // Rate limit attempts
	RtLmtWindow        time.Duration      // Rate limit window
	RtLmtCleanupIntrvl time.Duration      // Rate limit cleanup interval
	Ctx                context.Context    // Context
	Cancel             context.CancelFunc // Context cancel function
}

// Dependencies holds shared components for handlers.
type Dependencies struct {
	DB          *sql.DB               // Database
	Tmpl        *web.TemplateStore    // Template store
	Sessions    *auth.SessionMngr     // Session manager
	CSRF        *security.CSRFStore   // CSRF store
	RateLimiter *security.RateLimiter // Rate limiter
}

//--------------------------------------------------------------------------------------|
// Setup initializes and wires all application components.
//--------------------------------------------------------------------------------------|

func Setup() (*Config, error) {
	ctx, cancel := context.WithCancel(context.Background())

	tmplDir := getenv("TEMPLATE_DIR", DfltTmpltDir)
	ts, err := web.NewTemplateStore(tmplDir)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("init template store: %w", err)
	}

	dbPath := getenv("DB_PATH", dfltDBPath)
	dtbs, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := dtbs.Ping(); err != nil {
		cancel()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	if err := db.Migrate(dtbs); err != nil {
		cancel()
		return nil, fmt.Errorf("migrate database: %w", err)
	}

	sessionTTL := getDurationEnv("SESSION_TTL", dfltSessionTTL)
	cacheCleanupIntrvl := getDurationEnv("CACHE_CLEANUP_INTERVAL", dfltCacheIntrvl)
	csrfTokenTTL := getDurationEnv("CSRF_TOKEN_TTL", dfltCSRFTokenTTL)
	rtLmtAttempts := getIntEnv("RATE_LIMIT_ATTEMPTS", dfltRtLmtAttempts)
	rtLmtWindow := getDurationEnv("RATE_LIMIT_WINDOW", dfltRtLmtWindow)
	rtLmtCleanupIntrvl := getDurationEnv("RATE_LIMIT_CLEANUP_INTERVAL", dfltRtLmtIntrvl)

	sessionMngr := auth.NewSessionMngr(auth.NewDBSessionStrg(dtbs), sessionTTL)
	go sessionMngr.Cleanup(cacheCleanupIntrvl, ctx.Done())

	csrfStr := security.NewCSRFStore()
	go csrfStr.Cleanup(csrfTokenTTL, ctx.Done())

	rateLimiter := security.NewRateLimiter(rtLmtAttempts, rtLmtWindow)
	go rateLimiter.Cleanup(rtLmtCleanupIntrvl, ctx.Done())

	deps := Dependencies{
		DB:          dtbs,
		Tmpl:        ts,
		Sessions:    sessionMngr,
		CSRF:        csrfStr,
		RateLimiter: rateLimiter,
	}

	mux := http.NewServeMux()
	registerPublicRoutes(mux, deps)
	registerAuthRoutes(mux, deps)
	registerAdminRoutes(mux, deps)

	sttcDir := getenv("STATIC_DIR", dfltSttcDir)
	if _, err := os.Stat(sttcDir); os.IsNotExist(err) {
		cancel()
		return nil, fmt.Errorf("static directory %s not found: %w", sttcDir, err)
	}

	log.Printf("[server] Serving static files from %s", sttcDir)
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir(sttcDir))))

	port := getIntEnv("PORT", dfltPort)

	return &Config{
		DB:                 dtbs,
		Tmpl:               ts,
		Mux:                mux,
		Port:               port,
		SessionTTL:         sessionTTL,
		CacheCleanupIntrvl: cacheCleanupIntrvl,
		CSRFTokenTTL:       csrfTokenTTL,
		RtLmtAttempts:      rtLmtAttempts,
		RtLmtWindow:        rtLmtWindow,
		RtLmtCleanupIntrvl: rtLmtCleanupIntrvl,
		Ctx:                ctx,
		Cancel:             cancel,
	}, nil
}

//--------------------------------------------------------------------------------------|
// Route Registration
//--------------------------------------------------------------------------------------|

// registerPublicRoutes registers the public routes.
func registerPublicRoutes(mux *http.ServeMux, d Dependencies) {
	mux.Handle("/register",
		security.CSRFMddlwr(
			auth.RegisterHndlr(auth.NewDBRepo(d.DB), d.CSRF),
			d.CSRF,
		),
	)
	mux.Handle("/login",
		security.CSRFMddlwr(
			auth.LoginHndlr(auth.NewDBRepo(d.DB), d.Sessions, d.CSRF),
			d.CSRF,
		),
	)
	mux.Handle("/logout", auth.LogoutHndlr(d.Sessions))
	mux.Handle("/posts", middleware.WithHTML(d.Tmpl, posts.GetPostsHndlr(d.DB, d.Tmpl, d.CSRF)))
	mux.Handle("/posts/",
		security.RtLmtMddlwr(
			middleware.WithHTML(d.Tmpl, posts.GetPostByIDHndlr(d.DB, d.Tmpl, d.CSRF)),
			d.RateLimiter,
		),
	)
	mux.Handle("/categories",
		security.RtLmtMddlwr(
			middleware.WithHTML(d.Tmpl, categories.GetCategoriesHndlr(d.DB, d.Tmpl, d.CSRF)),
			d.RateLimiter,
		),
	)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/posts", http.StatusSeeOther)
	})
}

//--------------------------------------------------------------------------------------|

// Route Registration
func registerAuthRoutes(mux *http.ServeMux, d Dependencies) {
	mux.Handle("/posts/create",
		auth.RqrAuthMddlwre(d.DB,
			middleware.WithHTML(d.Tmpl, posts.CreatePostHndlr(d.DB, d.Tmpl, d.CSRF)),
			d.Sessions,
		),
	)
	mux.Handle("/categories/create",
		auth.RqrAuthMddlwre(d.DB,
			middleware.WithHTML(d.Tmpl, categories.CreateCategoryHndlr(d.DB, d.Tmpl, d.CSRF)),
			d.Sessions,
		),
	)
	mux.Handle("/categories/",
		auth.RqrAuthMddlwre(d.DB,
			middleware.WithHTML(d.Tmpl, categories.GetPostsByCategoryHndlr(d.DB, d.Tmpl, d.CSRF)),
			d.Sessions,
		),
	)
	mux.Handle("/comments/create",
		auth.RqrAuthMddlwre(d.DB,
			middleware.WithHTML(d.Tmpl, comments.CreateCommentHndlr(d.DB, d.Tmpl, d.CSRF)),
			d.Sessions,
		),
	)
	mux.Handle("/likes",
		auth.RqrAuthMddlwre(d.DB,
			likes.ToggleLikeHndlr(d.DB, d.Sessions, d.CSRF),
			d.Sessions,
		),
	)
}

//--------------------------------------------------------------------------------------|

// Admin routes
func registerAdminRoutes(mux *http.ServeMux, d Dependencies) {
	mux.Handle("/posts/delete",
		auth.RqrAuthMddlwre(d.DB,
			auth.AdminMiddleware(d.DB,
				middleware.WithHTML(d.Tmpl, posts.DeletePostHndlr(d.DB))),
			d.Sessions,
		),
	)
	mux.Handle("/comments/delete",
		auth.RqrAuthMddlwre(d.DB,
			auth.AdminMiddleware(d.DB,
				middleware.WithHTML(d.Tmpl, comments.DeleteCommentHndlr(d.DB))),
			d.Sessions,
		),
	)
	mux.Handle("/users",
		auth.RqrAuthMddlwre(d.DB,
			auth.AdminMiddleware(d.DB,
				middleware.WithHTML(d.Tmpl, users.ListUsersHndlr(d.DB, d.Tmpl))),
			d.Sessions,
		),
	)
	mux.Handle("/users/block",
		auth.RqrAuthMddlwre(d.DB,
			auth.AdminMiddleware(d.DB,
				middleware.WithHTML(d.Tmpl, users.BlockUserHndlr(d.DB))),
			d.Sessions,
		),
	)
}

//--------------------------------------------------------------------------------------|
// Utility functions
//--------------------------------------------------------------------------------------|

func getenv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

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

func getIntEnv(key string, defaultVal int) int {
	if val := os.Getenv(key); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			return i
		}
	}
	return defaultVal
}

//--------------------------------------------------------------------------------------|
// Cleanup and Server Startup
//--------------------------------------------------------------------------------------|

func (c *Config) Close() {
	c.Cancel()
	if err := c.DB.Close(); err != nil {
		log.Printf("[error] closing database: %v", err)
	}
}

//--------------------------------------------------------------------------------------|

func StartServer(cfg *Config) {
	addr := fmt.Sprintf(":%d", cfg.Port)
	lstnr, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("[fatal] listen on port %d: %v", cfg.Port, err)
	}

	srv := &http.Server{Addr: addr, Handler: cfg.Mux}

	go func() {
		<-cfg.Ctx.Done()
		log.Println("[server] shutting down gracefully...")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			log.Printf("[error] server shutdown: %v", err)
		}
	}()

	log.Printf("[server] running at http://localhost:%d", cfg.Port)
	if err := srv.Serve(lstnr); err != nil && err != http.ErrServerClosed {
		log.Fatalf("[fatal] server failed: %v", err)
	}
}
