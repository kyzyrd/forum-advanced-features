package config

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net"
	"net/http"
	"time"

	"src/internal/auth"
	"src/internal/categories"
	"src/internal/comments"
	"src/internal/db"
	"src/internal/likes"
	"src/internal/middleware"
	"src/internal/posts"
	"src/internal/security"
	"src/internal/sessions"
	"src/internal/users"
	"src/internal/utils"
	"src/internal/web"

	_ "github.com/mattn/go-sqlite3"
)

//--------------------------------------------------------------------------------------|
// Default config
//--------------------------------------------------------------------------------------|

const (
	defaultPort                   = 8080
	defaultCacheInterval          = time.Hour
	defaultStaticDir              = "internal/web/static"
	defaultDBPath                 = "internal/db/src.db"
	defaultRateLimitAttempts      = 10
	defaultRateLimitWindow        = 15 * time.Minute
	defaultSessionCleanupInterval = 15 * time.Minute
	defaultSessionTTL             = 24 * time.Hour
)

//--------------------------------------------------------------------------------------|
// Config struct and dependencies struct for the server
//--------------------------------------------------------------------------------------|

type Config struct {
	DB                   *sql.DB
	Template             *web.TemplateStore
	Mux                  *http.ServeMux
	Port                 int
	CacheCleanupInterval time.Duration
	Ctx                  context.Context
	Cancel               context.CancelFunc
}

type Dependencies struct {
	DB          *sql.DB
	Template    *web.TemplateStore
	Sessions    *sessions.SessionManager
	RateLimiter *security.RateLimiter
}

//--------------------------------------------------------------------------------------|
// Setup config for the server and dependencies for the server routes and middleware
//--------------------------------------------------------------------------------------|

func Setup() (*Config, error) {
	// init db connection
	dbPath := utils.Getenv("DB_PATH", defaultDBPath)
	database, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open db %s: %v", dbPath, err)
	}

	// migrate db schema
	if err := db.Migrate(database); err != nil {
		return nil, fmt.Errorf("migrate db: %v", err)
	}

	// init template store for the server routes
	tmpl, err := web.NewTemplateStore()
	if err != nil {
		return nil, fmt.Errorf("init template store: %v", err)
	}

	// init config for the server routes
	port := utils.GetIntEnv("PORT", defaultPort)
	cacheIntrvl := utils.GetDurationEnv("CACHE_CLEANUP_INTERVAL", defaultCacheInterval)

	// init server config and dependencies
	ctx, cancel := context.WithCancel(context.Background())
	cfg := &Config{
		DB:                   database,
		Template:             tmpl,
		Mux:                  http.NewServeMux(),
		Port:                 port,
		CacheCleanupInterval: cacheIntrvl,
		Ctx:                  ctx,
		Cancel:               cancel,
	}

	// init sessions manager
	storage := sessions.NewDBSessionStorage(database)
	sessionMgr := sessions.NewSessionManager(storage, defaultSessionTTL)
	rateLimiter := security.NewRateLimiter(defaultRateLimitAttempts, defaultRateLimitWindow)
	go sessionMgr.Cleanup(defaultSessionCleanupInterval, ctx.Done())
	go rateLimiter.Cleanup(defaultRateLimitWindow, ctx.Done())

	// init dependencies
	d := Dependencies{
		DB:          database,
		Template:    tmpl,
		Sessions:    sessionMgr,
		RateLimiter: security.NewRateLimiter(defaultRateLimitAttempts, defaultRateLimitWindow),
	}

	// register routes
	registerRoutes(cfg.Mux, d)
	return cfg, nil
}

//--------------------------------------------------------------------------------------|

func registerRoutes(mux *http.ServeMux, d Dependencies) {
	// serve static files
	fileServer := http.FileServer(http.Dir(utils.Getenv("STATIC_DIR", defaultStaticDir)))
	mux.Handle("/static/", http.StripPrefix("/static/", fileServer))

	// serve index page
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/posts", http.StatusFound)
	})

	// register routes
	routeGroups := []struct {
		routes []struct {
			path    string
			handler middleware.PageHandler
		}
		middlewares []func(middleware.PageHandler) middleware.PageHandler
	}{
		// Public routes (anonymous)
		{
			routes: []struct {
				path    string
				handler middleware.PageHandler
			}{
				{"/register", middleware.FormMiddleware(
					auth.RegisterHandler(
						users.NewDBRepo(d.DB),
						d.Template,
					),
				)},
				{"/login", middleware.FormMiddleware(
					auth.LoginHandler(
						users.NewDBRepo(d.DB),
						d.Template,
						d.RateLimiter,
					),
				),
				},
				{"/posts", posts.GetPostsHandler(d.DB, d.Template)},
				{"/categories", categories.GetCategoriesHandler(d.DB, d.Template)},
			},
			middlewares: []func(middleware.PageHandler) middleware.PageHandler{
				security.RateLimitMiddleware(d.RateLimiter),
			},
		},

		// Authenticated routes (user)
		{
			routes: []struct {
				path    string
				handler middleware.PageHandler
			}{
				{"/posts/create", middleware.FormMiddleware(
					posts.CreatePostHandler(
						d.DB,
						d.Template,
					),
				),
				},
				{"/categories/create", middleware.FormMiddleware(
					categories.CreateCategoryHandler(
						d.DB,
						d.Template,
					),
				),
				},
				{"/comments/create", middleware.FormMiddleware(
					comments.CreateCommentHandler(
						d.DB,
						d.Template,
					),
				),
				},
				{"/likes", middleware.FormMiddleware(
					likes.ToggleLikeHandler(
						d.DB,
						d.Template,
						d.Sessions,
					),
				),
				},
				{"/logout", auth.HTTPToPageHandler(
					auth.LogoutHandler(d.Sessions),
				),
				},
			},
			middlewares: []func(middleware.PageHandler) middleware.PageHandler{
				auth.RequireAuthMiddleware(d.DB, d.Sessions),
				security.RateLimitMiddleware(d.RateLimiter),
			},
		},

		// Admin routes (user with admin role)
		{
			routes: []struct {
				path    string
				handler middleware.PageHandler
			}{
				{"/posts/delete", middleware.FormMiddleware(
					posts.DeletePostHandler(d.DB),
				),
				},
				{"/comments/delete", middleware.FormMiddleware(
					comments.DeleteCommentHandler(d.DB),
				),
				},
				{"/users", users.GetUsersHandler(d.DB, d.Template)},
				{"/users/block", middleware.FormMiddleware(
					users.BlockUserHandler(d.DB),
				),
				},
			},
			middlewares: []func(middleware.PageHandler) middleware.PageHandler{
				auth.RequireAuthMiddleware(d.DB, d.Sessions),
				auth.AdminMiddleware(d.DB),
				security.RateLimitMiddleware(d.RateLimiter),
			},
		},
	}

	// register routes
	for _, group := range routeGroups {
		for _, route := range group.routes {
			mux.Handle(
				route.path,
				middleware.WithHTML(
					d.Template,
					chainPageMiddleware(route.handler, group.middlewares...),
				),
			)
		}
	}
}

//--------------------------------------------------------------------------------------|
// chainPageMiddleware chains middleware together and returns a middleware.PageHandler
//--------------------------------------------------------------------------------------|

func chainPageMiddleware(
	h middleware.PageHandler,
	middlewares ...func(middleware.PageHandler,
	) middleware.PageHandler,
) middleware.PageHandler {
	for _, m := range middlewares {
		h = m(h)
	}
	return h
}

//--------------------------------------------------------------------------------------|
// Close closes the config
//--------------------------------------------------------------------------------------|

func (c *Config) Close() {
	c.Cancel()
	if err := c.DB.Close(); err != nil {
		log.Printf("[error] closing database: %v", err)
	}
}

//--------------------------------------------------------------------------------------|
// StartServer starts the server on the configured port
//--------------------------------------------------------------------------------------|

func StartServer(cfg *Config) {
	// start listener on configured port
	addr := fmt.Sprintf(":%d", cfg.Port)
	log.Printf("[debug] starting listener on %s", addr)
	lstnr, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("[fatal] listen on port %d: %v", cfg.Port, err)
	}

	// start server with mux handler and middleware chain to handle requests and shutdown
	srv := &http.Server{
		Addr: addr,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.URL.Path = utils.NormalizePath(r.URL.Path)
			cfg.Mux.ServeHTTP(w, r)
		}),
	}
	go func() {
		<-cfg.Ctx.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			log.Printf("[error] server shutdown: %v", err)
		}
	}()

	// start server
	log.Printf("[server] running at http://localhost:%d", cfg.Port)
	if err := srv.Serve(lstnr); err != nil && err != http.ErrServerClosed {
		log.Fatalf("[fatal] server failed: %v", err)
	}
}
