package likes

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"src/internal/auth"
	"src/internal/errormsg"
	"src/internal/middleware"
	"src/internal/sessions"
	"src/internal/utils"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|
// ToggleLikeHandler handles POST requests to /likes to add or remove a like.
//--------------------------------------------------------------------------------------|

func ToggleLikeHandler(
	db *sql.DB,
	ts *web.TemplateStore,
	sessions sessions.SessionService,
) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Printf("[handler] /likes handler triggered")

		// Only allow POST requests
		if r.Method != http.MethodPost {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}
		}

		// Get user ID from context
		userID, ok := r.Context().Value(utils.CtxKeyUserID{}).(int)
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return "", nil, nil
		}

		// Get session ID from cookie and validate it
		sessionID, err := r.Cookie("session_id")
		if err != nil || sessionID == nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return "", nil, nil
		}
		// Get session from database
		session, err := sessions.GetSession(r.Context(), sessionID.Value)
		if err != nil || session == nil || session.ExpiresAt.Before(time.Now()) {
			auth.ClearSessionCookie(w, r)
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return "", nil, nil
		}
		// Get user ID from session
		userID = session.UserID

		// Get target ID, target type, and value from form data and validate
		targetID := r.FormValue("target_id")
		targetType := r.FormValue("target_type")
		value := r.FormValue("value")

		if targetID == "" || targetType == "" || value == "" {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusBadRequest,
				Message: "target_id, target_type, and value are required",
			}
		}

		// Convert target ID and value to integers
		targetIDInt, err := strconv.Atoi(targetID)
		if err != nil {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusBadRequest,
				Message: "Invalid target_id: must be an integer",
			}
		}

		// Validate target ID based on target type and user ID
		if targetType == "post" {
			var postUserID int
			err = db.QueryRowContext(
				r.Context(),
				`SELECT user_id FROM posts WHERE id = ?`,
				targetIDInt,
			).Scan(&postUserID)
			if err != nil || postUserID == userID {
				return "", nil, errormsg.HTTPError{
					Code:    http.StatusBadRequest,
					Message: "Cannot like own post",
				}
			}
		} else {
			var commentUserID int
			err = db.QueryRowContext(
				r.Context(),
				`SELECT user_id FROM comments WHERE id = ?`,
				targetIDInt,
			).Scan(&commentUserID)
			if err != nil || commentUserID == userID {
				return "", nil, errormsg.HTTPError{
					Code:    http.StatusBadRequest,
					Message: "Cannot like own comment",
				}
			}
		}

		// Validate target type
		if targetType != "post" && targetType != "comment" {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusBadRequest,
				Message: "Invalid target_type: must be 'post' or 'comment'",
			}
		}

		// Validate value
		valueInt, err := strconv.Atoi(value)
		if err != nil || (valueInt != 1 && valueInt != -1) {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusBadRequest,
				Message: "Invalid value: must be 1 or -1",
			}
		}

		// Save like/dislike to database
		_, err = db.ExecContext(
			r.Context(),
			`INSERT INTO likes (user_id, target_id, target_type, value)
			 VALUES (?, ?, ?, ?)
			 ON CONFLICT(user_id, target_id, target_type)
			 DO UPDATE SET value = excluded.value`,
			userID,
			targetIDInt,
			targetType,
			valueInt,
		)
		if err != nil {
			return "", nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"Failed to save like/dislike",
			)
		}

		// Redirect to post or comment page depending on target type
		var redirectURL string
		if targetType == "comment" {
			var postID int
			err = db.QueryRowContext(
				r.Context(),
				`SELECT post_id FROM comments WHERE id = ?`,
				targetIDInt,
			).Scan(&postID)
			if err == nil {
				redirectURL = fmt.Sprintf("/posts/%d", postID)
			} else {
				redirectURL = "/posts"
			}
		} else {
			redirectURL = fmt.Sprintf("/posts/%d", targetIDInt)
		}
		http.Redirect(w, r, redirectURL, http.StatusSeeOther)
		return "", nil, nil
	}
}
