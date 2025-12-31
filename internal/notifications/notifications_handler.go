package notifications

import (
	"net/http"
	"forum/internal/middleware"
	"forum/internal/utils"
	"forum/internal/web"
)

//--------------------------------------------------------------------------------------|

type Handler struct {
	Repo      Repository
	Templates *web.TemplateStore
}

//--------------------------------------------------------------------------------------|

// List displays all notifications for the logged-in user
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	identity := middleware.GetIdentity(r.Context())
	
	limit, offset := web.GetLimitOffset(r)
	
	notifications, err := h.Repo.GetUserNotifications(r.Context(), identity.ID, limit, offset)
	if err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}
	
	h.Templates.RenderTemplate(w, "notifications.html", web.LayoutData{
		UserID:   identity.ID,
		UserRole: identity.Role,
		Data: map[string]any{
			"Notifications": notifications,
		},
	})
}

//--------------------------------------------------------------------------------------|

// MarkAsRead marks a single notification as read
func (h *Handler) MarkAsRead(w http.ResponseWriter, r *http.Request) {
	identity := middleware.GetIdentity(r.Context())
	
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	
	notificationID := utils.ParseInt(r.FormValue("notification_id"))
	if notificationID == 0 {
		http.Error(w, "Invalid notification ID", http.StatusBadRequest)
		return
	}
	
	if err := h.Repo.MarkAsRead(r.Context(), notificationID, identity.ID); err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}
	
	http.Redirect(w, r, "/notifications", http.StatusSeeOther)
}

//--------------------------------------------------------------------------------------|

// MarkAllAsRead marks all notifications as read for the logged-in user
func (h *Handler) MarkAllAsRead(w http.ResponseWriter, r *http.Request) {
	identity := middleware.GetIdentity(r.Context())
	
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	
	if err := h.Repo.MarkAllAsRead(r.Context(), identity.ID); err != nil {
		web.InternalServerError(w, r, h.Templates, err, identity)
		return
	}
	
	http.Redirect(w, r, "/notifications", http.StatusSeeOther)
}

//--------------------------------------------------------------------------------------|

// GetUnreadCount returns the unread notification count for a user (helper for layout)
func (h *Handler) GetUnreadCount(r *http.Request, userID int) int {
	if userID == 0 {
		return 0
	}
	
	count, err := h.Repo.GetUnreadCount(r.Context(), userID)
	if err != nil {
		return 0
	}
	return count
}
