// Package notifications provides user notification functionality
// for likes, dislikes, and comments on user content.
package notifications

import (
	"errors"
	"forum/internal/models"
	"forum/internal/utils"
	"forum/internal/web"
	"net/http"
)

//--------------------------------------------------------------------------------------|

type Handler struct {
	Repo      Repository
	Templates *web.TemplateStore
}

//--------------------------------------------------------------------------------------|

func (h *Handler) List(w http.ResponseWriter, r *http.Request) error {
	identity := models.GetIdentity(r.Context())

	limit, offset := web.GetLimitOffset(r)

	notifications, err := h.Repo.GetUserNotifications(r.Context(), identity.ID, limit, offset)
	if err != nil {
		return err
	}

	h.Templates.RenderTemplate(w, "notifications.html", web.LayoutData{
		UserID:   identity.ID,
		UserRole: identity.Role,
		Data: map[string]any{
			"Notifications": notifications,
		},
	})
	return nil
}

//--------------------------------------------------------------------------------------|

func (h *Handler) MarkAsRead(w http.ResponseWriter, r *http.Request) error {
	identity := models.GetIdentity(r.Context())

	if r.Method != http.MethodPost {
		return web.StatusError{Code: http.StatusMethodNotAllowed, Err: errors.New("Method not allowed")}
	}

	notificationID := utils.ParseInt(r.FormValue("notification_id"))
	if notificationID == 0 {
		return web.StatusError{Code: http.StatusBadRequest, Err: errors.New("Invalid notification ID")}
	}

	if err := h.Repo.MarkAsRead(r.Context(), notificationID, identity.ID); err != nil {
		return err
	}

	http.Redirect(w, r, "/notifications", http.StatusSeeOther)
	return nil
}

//--------------------------------------------------------------------------------------|

func (h *Handler) MarkAllAsRead(w http.ResponseWriter, r *http.Request) error {
	identity := models.GetIdentity(r.Context())

	if r.Method != http.MethodPost {
		return web.StatusError{Code: http.StatusMethodNotAllowed, Err: errors.New("Method not allowed")}
	}

	if err := h.Repo.MarkAllAsRead(r.Context(), identity.ID); err != nil {
		return err
	}

	http.Redirect(w, r, "/notifications", http.StatusSeeOther)
	return nil
}

//--------------------------------------------------------------------------------------|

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
