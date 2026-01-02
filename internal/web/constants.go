package web

//--------------------------------------------------------------------------------------|
// Constants
//--------------------------------------------------------------------------------------|

const (
	CookieSessionID = "session_id"

	// Routes
	RoutePosts         = "/posts"
	RouteCategories    = "/categories"
	RouteNotifications = "/notifications"
	RouteAdmin         = "/admin"
	RouteLogin         = "/login"
	RouteRegister      = "/register"

	// Templates
	TemplateLogin            = "login.html"
	TemplateRegister         = "register.html"
	TemplatePost             = "post.html"
	TemplatePosts            = "posts.html"
	TemplateCategories       = "categories.html"
	TemplatePostCreate       = "create_post.html"
	TemplatePostEdit         = "edit_post.html"
	TemplateCategoryCreate   = "category_create.html"
	TemplateAdminDashboard   = "admin_dashboard.html"
	TemplateModeratorRequest = "moderator_request.html"
	TemplateNotifications    = "notifications.html"
	TemplateError            = "error.html"
)
