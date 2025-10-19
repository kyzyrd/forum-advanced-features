package config

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"src/internal/auth"
	"src/internal/categories"
	"src/internal/comments"
	"src/internal/db"
	"src/internal/errormsg"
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
	Ctx         context.Context
	DB          *sql.DB
	Template    *web.TemplateStore
	Sessions    *sessions.SessionManager
	RateLimiter *security.RateLimiter
}

//--------------------------------------------------------------------------------------|
// Setup config for the server and dependencies for the server routes and middleware
//--------------------------------------------------------------------------------------|

func Setup() (*Config, error) {
	dbPath := utils.Getenv("DB_PATH", defaultDBPath)
	database, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open db %s: %v", dbPath, err)
	}

	if err := db.Migrate(database); err != nil {
		return nil, fmt.Errorf("migrate db: %v", err)
	}

	tmpl, err := web.NewTemplateStore()
	if err != nil {
		return nil, fmt.Errorf("init template store: %v", err)
	}

	staticDir := utils.Getenv("STATIC_DIR", defaultStaticDir)
	if _, err := os.Stat(staticDir); os.IsNotExist(err) {
		return nil, fmt.Errorf("static directory %s does not exist: %v", staticDir, err)
	}

	port := utils.GetIntEnv("PORT", defaultPort)
	cacheInterval := utils.GetDurationEnv("CACHE_CLEANUP_INTERVAL", defaultCacheInterval)
	sessionCleanupInterval := utils.GetDurationEnv("SESSION_CLEANUP_INTERVAL", defaultSessionCleanupInterval)

	ctx, cancel := context.WithCancel(context.Background())
	cfg := &Config{
		DB:                   database,
		Template:             tmpl,
		Mux:                  http.NewServeMux(),
		Port:                 port,
		CacheCleanupInterval: cacheInterval,
		Ctx:                  ctx,
		Cancel:               cancel,
	}

	rateLimiter := security.NewRateLimiter(defaultRateLimitAttempts, defaultRateLimitWindow)
	storage := sessions.NewDBSessionStorage(database, ctx)
	sessionMgr := sessions.NewSessionManager(storage, defaultSessionTTL)

	go sessionMgr.Cleanup(sessionCleanupInterval, ctx.Done())
	go rateLimiter.Cleanup(defaultRateLimitWindow, ctx.Done())

	d := Dependencies{
		Ctx:         cfg.Ctx,
		DB:          database,
		Template:    tmpl,
		Sessions:    sessionMgr,
		RateLimiter: rateLimiter,
	}

	registerRoutes(cfg.Mux, d)
	return cfg, nil
}

//--------------------------------------------------------------------------------------|
// Register routes and middleware for the server
//--------------------------------------------------------------------------------------|

func registerRoutes(mux *http.ServeMux, d Dependencies) {
	fileServer := http.FileServer(http.Dir(utils.Getenv("STATIC_DIR", defaultStaticDir)))
	mux.Handle("/static/", http.StripPrefix("/static/", fileServer))
	mux.Handle("/favicon.ico", http.StripPrefix("/", fileServer))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			errormsg.RespondError(w, errormsg.HTTPError{
				Code:    http.StatusNotFound,
				Message: "Page not found",
			}, r)
			return
		}
		http.Redirect(w, r, "/posts", http.StatusFound)
	})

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
				{"/register", middleware.FormMiddleware(auth.RegisterHandler(users.NewDBRepo(d.DB, d.Ctx), d.Template))},
				{"/login", middleware.FormMiddleware(auth.LoginHandler(users.NewDBRepo(d.DB, d.Ctx), d.Template, d.RateLimiter))},
				{"/posts", middleware.FormMiddleware(posts.GetPostsHandler(d.DB, d.Template))},
				{"/posts/", middleware.FormMiddleware(posts.GetPostHandler(d.DB, d.Template))},
				{"/categories", middleware.FormMiddleware(categories.GetCategoriesHandler(d.DB, d.Template))},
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
				{"/posts/create", middleware.FormMiddleware(posts.CreatePostHandler(d.DB, d.Template, d.RateLimiter))},
				{"/categories/create", middleware.FormMiddleware(categories.CreateCategoryHandler(d.DB, d.Template, d.RateLimiter))},
				{"/comments/create", middleware.FormMiddleware(comments.CreateCommentHandler(d.DB, d.Template))},
				{"/likes", middleware.FormMiddleware(likes.ToggleLikeHandler(d.DB, d.Template, d.Sessions))},
				{"/logout", auth.HTTPToPageHandler(auth.LogoutHandler(d.Sessions))},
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
				{"/posts/delete", middleware.FormMiddleware(posts.DeletePostHandler(d.DB))},
				{"/comments/delete", middleware.FormMiddleware(comments.DeleteCommentHandler(d.DB))},
				{"/users", middleware.FormMiddleware(users.GetUsersHandler(d.DB, d.Template))},
				{"/users/block", middleware.FormMiddleware(users.BlockUserHandler(d.DB))},
			},
			middlewares: []func(middleware.PageHandler) middleware.PageHandler{
				auth.RequireAuthMiddleware(d.DB, d.Sessions),
				auth.AdminMiddleware(d.DB),
				security.RateLimitMiddleware(d.RateLimiter),
			},
		},
	}

	for _, group := range routeGroups {
		for _, route := range group.routes {
			mux.Handle(
				route.path,
				middleware.WithHTML(d.Template, chainPageMiddleware(route.handler, group.middlewares...)),
			)
		}
	}
}

//--------------------------------------------------------------------------------------|
// chainPageMiddleware chains middleware together and returns a middleware.PageHandler
//--------------------------------------------------------------------------------------|

func chainPageMiddleware(
	h middleware.PageHandler,
	middlewares ...func(middleware.PageHandler) middleware.PageHandler,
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
	time.Sleep(2 * time.Second)
	if err := c.DB.Close(); err != nil {
		log.Printf("[error] closing database: %v", err)
	}
}

//--------------------------------------------------------------------------------------|
// StartServer starts the server on the configured port
//--------------------------------------------------------------------------------------|

func StartServer(cfg *Config) {
	addr := fmt.Sprintf(":%d", cfg.Port)
	log.Printf("[debug] attempting to start listener on %s", addr)

	// Attempt to bind port with retry
	var listener net.Listener
	var err error
	for retries := 3; retries > 0; retries-- {
		listener, err = net.Listen("tcp", addr)
		if err == nil {
			break
		}
		log.Printf("[warn] failed to listen on port %d: %v, retrying in 1s", cfg.Port, err)
		time.Sleep(1 * time.Second)
	}
	if err != nil {
		log.Fatalf("[fatal] listen on port %d: %v", cfg.Port, err)
	}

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

	log.Printf("[server] running at http://localhost:%d", cfg.Port)
	if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
		log.Fatalf("[fatal] server failed: %v", err)
	}
}
