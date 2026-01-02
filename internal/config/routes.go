package config

import (
	"forum/internal/admin"
	"forum/internal/auth"
	"forum/internal/categories"
	"forum/internal/comments"
	"forum/internal/middleware"
	"forum/internal/moderator"
	"forum/internal/notifications"
	"forum/internal/posts"
	"forum/internal/web"
	"net/http"
)

//--------------------------------------------------------------------------------------|

func RegisterRoutes(mux *http.ServeMux, c *Container) http.Handler {
	commonMiddleware := middleware.Chain(
		middleware.RecoverPanic(c.Templates),
		middleware.SecurityHeaders,
		middleware.NewRateLimiter(300).Limit,
		middleware.Identity(c.Sessions, c.AuthRepo),
	)
	handler := commonMiddleware(mux)

	mux.Handle("/static/", http.StripPrefix("/static/", web.FileServer(c.StaticDir)))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, web.RoutePosts, http.StatusSeeOther)
	})

	authH := &auth.Handler{
		Repo:       c.AuthRepo,
		Templates:  c.Templates,
		Sessions:   c.Sessions,
		ForceHTTPS: c.ForceHTTPS,
		OAuthCfg:   c.AuthCfg,
	}
	postH := &posts.Handler{
		Repo:              c.PostsRepo,
		CategoriesRepo:    c.CategoriesRepo,
		NotificationsRepo: c.NotificationsRepo,
		Templates:         c.Templates,
	}
	commentH := &comments.Handler{
		Repo:              c.CommentsRepo,
		PostsRepo:         c.PostsRepo,
		NotificationsRepo: c.NotificationsRepo,
		Templates:         c.Templates,
	}
	categoryH := &categories.Handler{
		Repo:      c.CategoriesRepo,
		Templates: c.Templates,
	}
	adminH := &admin.Handler{
		Repo:         c.AdminRepo,
		PostsRepo:    c.PostsRepo,
		CommentsRepo: c.CommentsRepo,
		Templates:    c.Templates,
	}
	moderatorH := &moderator.Handler{
		Repo:      c.ModeratorRepo,
		Templates: c.Templates,
	}
	notificationH := &notifications.Handler{
		Repo:      c.NotificationsRepo,
		Templates: c.Templates,
	}

	// Auth routes
	mux.HandleFunc(web.RouteRegister, web.NewAppHandler(c.Templates, web.RequireGuest(authH.Register)))
	mux.HandleFunc(web.RouteLogin, web.NewAppHandler(c.Templates, web.RequireGuest(authH.Login)))
	mux.HandleFunc("/logout", web.NewAppHandler(c.Templates, web.OnlyMethod(http.MethodPost, authH.Logout)))

	// OAuth routes
	mux.HandleFunc("/auth/google/login", web.NewAppHandler(c.Templates, authH.GoogleLogin))
	mux.HandleFunc("/auth/google/callback", web.NewAppHandler(c.Templates, authH.GoogleCallback))
	mux.HandleFunc("/auth/github/login", web.NewAppHandler(c.Templates, authH.GithubLogin))
	mux.HandleFunc("/auth/github/callback", web.NewAppHandler(c.Templates, authH.GithubCallback))

	// Notification routes
	mux.HandleFunc("/notifications", middleware.RequireLogin(web.NewAppHandler(c.Templates, notificationH.List)))
	mux.HandleFunc("/notifications/mark-read", middleware.RequireLogin(web.NewAppHandler(c.Templates, web.OnlyMethod(http.MethodPost, notificationH.MarkAsRead))))
	mux.HandleFunc("/notifications/mark-all-read", middleware.RequireLogin(web.NewAppHandler(c.Templates, web.OnlyMethod(http.MethodPost, notificationH.MarkAllAsRead))))

	// Post routes
	mux.HandleFunc(web.RoutePosts, web.NewAppHandler(c.Templates, postH.GetPosts))
	mux.HandleFunc("/posts/", web.NewAppHandler(c.Templates, postH.GetPost))
	mux.HandleFunc("/posts/create", middleware.RequireLogin(web.NewAppHandler(c.Templates, postH.CreatePost)))
	mux.HandleFunc("/posts/edit/", middleware.RequireLogin(web.NewAppHandler(c.Templates, postH.EditPost)))
	mux.HandleFunc("/posts/delete", middleware.RequireLogin(web.NewAppHandler(c.Templates, web.OnlyMethod(http.MethodPost, postH.DeletePost))))

	// Comment routes
	mux.HandleFunc("/comments/create", middleware.RequireLogin(web.NewAppHandler(c.Templates, web.OnlyMethod(http.MethodPost, commentH.Create))))
	mux.HandleFunc("/comments/delete", middleware.RequireLogin(web.NewAppHandler(c.Templates, web.OnlyMethod(http.MethodPost, commentH.Delete))))

	// Category routes
	mux.HandleFunc(web.RouteCategories, web.NewAppHandler(c.Templates, categoryH.List))
	mux.HandleFunc("/categories/create", middleware.RequireAdmin()(web.NewAppHandler(c.Templates, categoryH.Create)))

	// Like routes
	mux.HandleFunc("/likes", middleware.RequireLogin(web.NewAppHandler(c.Templates, web.OnlyMethod(http.MethodPost, postH.Like))))

	// Moderator routes
	mux.HandleFunc("/moderator/request", middleware.RequireLogin(web.NewAppHandler(c.Templates, moderatorH.RequestModerator)))
	mux.HandleFunc("/report", middleware.RequireLogin(web.NewAppHandler(c.Templates, web.OnlyMethod(http.MethodPost, moderatorH.ReportContent))))

	// Admin routes
	mux.HandleFunc("/admin", middleware.RequireModerator()(web.NewAppHandler(c.Templates, adminH.Dashboard)))
	mux.HandleFunc("/admin/users/promote", middleware.RequireAdmin()(web.NewAppHandler(c.Templates, web.OnlyMethod(http.MethodPost, adminH.PromoteUser))))

	mux.HandleFunc("/admin/posts/approve", middleware.RequireModerator()(web.NewAppHandler(c.Templates, web.OnlyMethod(http.MethodPost, adminH.ApprovePost))))
	mux.HandleFunc("/admin/posts/reject", middleware.RequireModerator()(web.NewAppHandler(c.Templates, web.OnlyMethod(http.MethodPost, adminH.RejectPost))))

	mux.HandleFunc("/admin/reports/resolve", middleware.RequireModerator()(web.NewAppHandler(c.Templates, web.OnlyMethod(http.MethodPost, adminH.ResolveReport))))
	mux.HandleFunc("/admin/comments/approve", middleware.RequireModerator()(web.NewAppHandler(c.Templates, web.OnlyMethod(http.MethodPost, adminH.ApproveComment))))
	mux.HandleFunc("/admin/comments/reject", middleware.RequireModerator()(web.NewAppHandler(c.Templates, web.OnlyMethod(http.MethodPost, adminH.RejectComment))))

	return handler
}
