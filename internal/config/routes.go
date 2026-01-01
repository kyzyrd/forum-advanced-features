package config

import (
	"net/http"
	"forum/internal/admin"
	"forum/internal/auth"
	"forum/internal/categories"
	"forum/internal/comments"
	"forum/internal/middleware"
	"forum/internal/moderator"
	"forum/internal/notifications"
	"forum/internal/posts"
	"forum/internal/web"
)

//--------------------------------------------------------------------------------------|

func RegisterRoutes(mux *http.ServeMux, c *Container) http.Handler {
	// Apply middleware in order: Recovery -> Security Headers -> Rate Limiting -> Identity
	handler := middleware.RecoverPanic(c.Templates,
		middleware.SecurityHeaders(
			middleware.NewRateLimiter(300).Limit( // 300 requests per minute
				middleware.Identity(c.Sessions, c.AuthRepo)(mux),
			),
		),
	)

	mux.Handle("/static/", http.StripPrefix("/static/", web.FileServer(c.StaticDir)))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/posts", http.StatusSeeOther)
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
	mux.HandleFunc("/register", authH.Register)
	mux.HandleFunc("/login", authH.Login)
	mux.HandleFunc("/logout", authH.Logout)

	// OAuth routes
	mux.HandleFunc("/auth/google/login", authH.GoogleLogin)
	mux.HandleFunc("/auth/google/callback", authH.GoogleCallback)
	mux.HandleFunc("/auth/github/login", authH.GithubLogin)
	mux.HandleFunc("/auth/github/callback", authH.GithubCallback)

	// Notification routes
	mux.HandleFunc("/notifications", middleware.RequireLogin(notificationH.List))
	mux.HandleFunc("/notifications/mark-read", middleware.RequireLogin(notificationH.MarkAsRead))
	mux.HandleFunc("/notifications/mark-all-read", middleware.RequireLogin(notificationH.MarkAllAsRead))


	// Post routes
	mux.HandleFunc("/posts", postH.GetPosts)
	mux.HandleFunc("/posts/", postH.GetPost)
	mux.HandleFunc("/posts/create", middleware.RequireLogin(postH.CreatePost))
	mux.HandleFunc("/posts/edit/", middleware.RequireLogin(postH.EditPost))
	mux.HandleFunc("/posts/delete", middleware.RequireLogin(postH.DeletePost))

	// Comment routes
	mux.HandleFunc("/comments/create", middleware.RequireLogin(commentH.Create))
	mux.HandleFunc("/comments/delete", middleware.RequireLogin(commentH.Delete))

	// Category routes
	mux.HandleFunc("/categories", categoryH.List)
	mux.HandleFunc("/categories/create", middleware.RequireAdmin()(categoryH.Create))

	// Like routes
	mux.HandleFunc("/likes", middleware.RequireLogin(postH.Like))

	// Moderator routes
	mux.HandleFunc("/moderator/request", middleware.RequireLogin(moderatorH.RequestModerator))
	mux.HandleFunc("/report", middleware.RequireLogin(moderatorH.ReportContent))

	// Admin routes
	mux.HandleFunc("/admin", middleware.RequireModerator()(adminH.Dashboard))
	mux.HandleFunc("/admin/users/promote", middleware.RequireAdmin()(adminH.PromoteUser))

	mux.HandleFunc("/admin/posts/approve", middleware.RequireModerator()(adminH.ApprovePost))
	mux.HandleFunc("/admin/posts/reject", middleware.RequireModerator()(adminH.RejectPost))

	mux.HandleFunc("/admin/reports/resolve", middleware.RequireModerator()(adminH.ResolveReport))
	mux.HandleFunc("/admin/comments/approve", middleware.RequireModerator()(adminH.ApproveComment))
	mux.HandleFunc("/admin/comments/reject", middleware.RequireModerator()(adminH.RejectComment))

	return handler
}
