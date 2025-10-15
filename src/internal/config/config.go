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
	"src/internal/sessions"
	"src/internal/users"
	"src/internal/utils"
	"src/internal/web"

	_ "github.com/mattn/go-sqlite3"
)

const (
	defaultPort        = 8080
	defaultCacheIntrvl = time.Hour
	defaultSttcDir     = "internal/web/static"
	defaultDBPath      = "internal/db/src.db"
)

const (
	defaultRtLmtAttempts = 10
	defaultRtLmtWindow   = 15 * time.Minute
	defaultRtLmtIntrvl   = time.Hour
)

type Config struct {
	DB                 *sql.DB
	Tmpl               *web.TemplateStore
	Mux                *http.ServeMux
	Port               int
	CacheCleanupIntrvl time.Duration
	Ctx                context.Context
	Cancel             context.CancelFunc
}

type Dependencies struct {
	DB          *sql.DB
	Tmpl        *web.TemplateStore
	Sessions    *sessions.SessionMngr
	RateLimiter *security.RateLimiter
}

func Setup() (*Config, error) {
	dbPath := getenv("DB_PATH", defaultDBPath)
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
	cacheIntrvl := utils.GetDurationEnv("CACHE_CLEANUP_INTERVAL", defaultCacheIntrvl)

	ctx, cancel := context.WithCancel(context.Background())
	cfg := &Config{
		DB:                 database,
		Tmpl:               tmpl,
		Mux:                http.NewServeMux(),
		Port:               port,
		CacheCleanupIntrvl: cacheIntrvl,
		Ctx:                ctx,
		Cancel:             cancel,
	}

	d := Dependencies{
		DB:          database,
		Tmpl:        tmpl,
		Sessions:    sessions.NewSessionMngr(sessions.NewDBSessionStrg(database), defaultRtLmtIntrvl),
		RateLimiter: security.NewRateLimiter(defaultRtLmtAttempts, defaultRtLmtWindow),
	}

	registerRoutes(cfg.Mux, d)
	return cfg, nil
}

func registerRoutes(mux *http.ServeMux, d Dependencies) {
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
				{"/register", middleware.FormMiddleware(d.Tmpl, auth.RegisterHndlr(users.NewDBRepo(d.DB), d.Tmpl))},
				{"/login", middleware.FormMiddleware(d.Tmpl, auth.LoginHndlr(users.NewDBRepo(d.DB), d.Tmpl, d.Sessions))},
				{"/posts", posts.GetPostsHndlr(d.DB, d.Tmpl)},
				{"/posts/", posts.GetPostHndlr(d.DB, d.Tmpl)},
				{"/categories", categories.GetCategoriesHndlr(d.DB, d.Tmpl)},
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
				{"/posts/create", middleware.FormMiddleware(d.Tmpl, posts.CreatePostHndlr(d.DB, d.Tmpl))},
				{"/categories/create", middleware.FormMiddleware(d.Tmpl, categories.CreateCategoryHndlr(d.DB, d.Tmpl))},
				{"/comments/create", middleware.FormMiddleware(d.Tmpl, comments.CreateCommentHndlr(d.DB, d.Tmpl))},
				{"/likes", middleware.FormMiddleware(d.Tmpl, likes.ToggleLikeHndlr(d.DB, d.Tmpl, d.Sessions))},
				{"/logout", auth.LogoutHndlr(d.Sessions)},
			},
			middlewares: []func(middleware.PageHandler) middleware.PageHandler{
				auth.RqrAuthMddlwre(d.DB, d.Sessions),
				security.RateLimitMiddleware(d.RateLimiter),
			},
		},
		{
			routes: []struct {
				path    string
				handler middleware.PageHandler
			}{
				{"/posts/delete", middleware.FormMiddleware(d.Tmpl, posts.DeletePostHndlr(d.DB))},
				{"/comments/delete", middleware.FormMiddleware(d.Tmpl, comments.DeleteCommentHndlr(d.DB))},
				{"/users", users.GetUsersHndlr(d.DB, d.Tmpl)},
				{"/users/block", middleware.FormMiddleware(d.Tmpl, users.BlockUserHndlr(d.DB))},
			},
			middlewares: []func(middleware.PageHandler) middleware.PageHandler{
				auth.RqrAuthMddlwre(d.DB, d.Sessions),
				auth.AdminMiddleware(d.DB),
				security.RateLimitMiddleware(d.RateLimiter),
			},
		},
	}

	for _, group := range routeGroups {
		for _, route := range group.routes {
			mux.Handle(route.path, middleware.WithHTML(d.Tmpl, chainPageMiddleware(route.handler, group.middlewares...)))
		}
	}

	fileServer := http.FileServer(http.Dir(getenv("STATIC_DIR", defaultSttcDir)))
	mux.Handle("/static/", http.StripPrefix("/static/", fileServer))
}

func chainPageMiddleware(h middleware.PageHandler, middlewares ...func(middleware.PageHandler) middleware.PageHandler) middleware.PageHandler {
	for _, m := range middlewares {
		h = m(h)
	}
	return h
}

func getenv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

func getDurationEnv(key string, defaultVal time.Duration) time.Duration {
	if val := os.Getenv(key); val != "" {
		if d, err := time.ParseDuration(val); err == nil {
			return d
		}
	}
	return defaultVal
}

func getIntEnv(key string, defaultVal int) int {
	if val := os.Getenv(key); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			return i
		}
	}
	return defaultVal
}

func chainMiddleware(h http.Handler, middlewares ...func(http.Handler) http.Handler) http.Handler {
	for _, m := range middlewares {
		h = m(h)
	}
	return h
}

func (c *Config) Close() {
	c.Cancel()
	if err := c.DB.Close(); err != nil {
		log.Printf("[error] closing database: %v", err)
	}
}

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
