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

const (
	defaultPort              = 8080
	defaultCacheInterval     = time.Hour
	DefaultStaticDir         = "internal/web/static"
	defaultDBPath            = "internal/db/src.db"
	defaultRateLimitAttempts = 10
	defaultRateLimitWindow   = 15 * time.Minute
	defaultRateLimitInterval = time.Hour
)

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

	port := utils.GetIntEnv("PORT", defaultPort)
	cacheIntrvl := utils.GetDurationEnv("CACHE_CLEANUP_INTERVAL", defaultCacheInterval)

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

	d := Dependencies{
		DB:          database,
		Template:    tmpl,
		Sessions:    sessions.NewSessionManager(sessions.NewDBSessionStorage(database), defaultRateLimitInterval),
		RateLimiter: security.NewRateLimiter(defaultRateLimitAttempts, defaultRateLimitWindow),
	}

	registerRoutes(cfg.Mux, d)
	return cfg, nil
}

//--------------------------------------------------------------------------------------|

func registerRoutes(mux *http.ServeMux, d Dependencies) {
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/posts", http.StatusFound)
	})

	routeGroups := []struct {
		routes []struct {
			path    string
			handler middleware.PageHandler
		}
		middlewares []func(middleware.PageHandler) middleware.PageHandler
	}{
		{
			routes: []struct {
				path    string
				handler middleware.PageHandler
			}{
				{"/register", middleware.FormMiddleware(d.Template, auth.RegisterHndlr(users.NewDBRepo(d.DB), d.Template))},
				{"/login", middleware.FormMiddleware(d.Template, auth.LoginHandler(users.NewDBRepo(d.DB), d.Template, d.Sessions))},
				{"/posts", posts.GetPostsHandler(d.DB, d.Template)},
				{"/categories", categories.GetCategoriesHandler(d.DB, d.Template)},
			},
			middlewares: []func(middleware.PageHandler) middleware.PageHandler{
				security.RateLimitMiddleware(d.RateLimiter),
			},
		},
		{
			routes: []struct {
				path    string
				handler middleware.PageHandler
			}{
				{"/posts/create", middleware.FormMiddleware(d.Template, posts.CreatePostHandler(d.DB, d.Template))},
				{"/categories/create", middleware.FormMiddleware(d.Template, categories.CreateCategoryHandler(d.DB, d.Template))},
				{"/comments/create", middleware.FormMiddleware(d.Template, comments.CreateCommentHandler(d.DB, d.Template))},
				{"/likes", middleware.FormMiddleware(d.Template, likes.ToggleLikeHandler(d.DB, d.Template, d.Sessions))},
				{"/logout", auth.HTTPToPageHandler(auth.LogoutHandler(d.Sessions))},
			},
			middlewares: []func(middleware.PageHandler) middleware.PageHandler{
				auth.RequirAuthMiddleware(d.DB, d.Sessions),
				security.RateLimitMiddleware(d.RateLimiter),
			},
		},
		{
			routes: []struct {
				path    string
				handler middleware.PageHandler
			}{
				{"/posts/delete", middleware.FormMiddleware(d.Template, posts.DeletePostHandler(d.DB))},
				{"/comments/delete", middleware.FormMiddleware(d.Template, comments.DeleteCommentHandler(d.DB))},
				{"/users", users.GetUsersHandler(d.DB, d.Template)},
				{"/users/block", middleware.FormMiddleware(d.Template, users.BlockUserHandler(d.DB))},
			},
			middlewares: []func(middleware.PageHandler) middleware.PageHandler{
				auth.RequirAuthMiddleware(d.DB, d.Sessions),
				auth.AdminMiddleware(d.DB),
				security.RateLimitMiddleware(d.RateLimiter),
			},
		},
	}

	for _, group := range routeGroups {
		for _, route := range group.routes {
			mux.Handle(route.path, middleware.WithHTML(d.Template, chainPageMiddleware(route.handler, group.middlewares...)))
		}
	}

	fileServer := http.FileServer(http.Dir(utils.Getenv("STATIC_DIR", DefaultStaticDir)))
	mux.Handle("/static/", http.StripPrefix("/static/", fileServer))
}

//--------------------------------------------------------------------------------------|

func chainPageMiddleware(h middleware.PageHandler, middlewares ...func(middleware.PageHandler) middleware.PageHandler) middleware.PageHandler {
	for _, m := range middlewares {
		h = m(h)
	}
	return h
}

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

	srv := &http.Server{
		Addr: addr,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.URL.Path = utils.NormalizePath(r.URL.Path)
			cfg.Mux.ServeHTTP(w, r)
		}),
	}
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
