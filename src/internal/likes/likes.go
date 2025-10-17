package likes

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"strconv"

	"src/internal/errormsg"
	"src/internal/middleware"
	"src/internal/sessions"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|

type ctxKeyUserID struct{}

//--------------------------------------------------------------------------------------|

func ToggleLikeHandler(db *sql.DB, ts *web.TemplateStore, sessions sessions.SessionService) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		log.Println(">>> /likes handler triggered")

		if r.Method != http.MethodPost {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusMethodNotAllowed,
				Message: "Method not allowed",
			}
		}

		userID, ok := r.Context().Value(ctxKeyUserID{}).(int)
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return "", nil, nil
		}

		targetID := r.FormValue("target_id")
		targetType := r.FormValue("target_type")
		value := r.FormValue("value")

		if targetID == "" || targetType == "" || value == "" {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusBadRequest,
				Message: "target_id, target_type, and value are required",
			}
		}

		targetIDInt, err := strconv.Atoi(targetID)
		if err != nil {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusBadRequest,
				Message: "Invalid target_id: must be an integer",
			}
		}

		if targetType != "post" && targetType != "comment" {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusBadRequest,
				Message: "Invalid target_type: must be 'post' or 'comment'",
			}
		}

		valueInt, err := strconv.Atoi(value)
		if err != nil || (valueInt != 1 && valueInt != -1) {
			return "", nil, errormsg.HTTPError{
				Code:    http.StatusBadRequest,
				Message: "Invalid value: must be 1 or -1",
			}
		}

		_, err = db.ExecContext(r.Context(),
			`INSERT INTO likes (user_id, target_id, target_type, value)
			 VALUES (?, ?, ?, ?)
			 ON CONFLICT(user_id, target_id, target_type)
			 DO UPDATE SET value = excluded.value`,
			userID, targetIDInt, targetType, valueInt)
		if err != nil {
			return "", nil, errormsg.WrapError(
				err,
				http.StatusInternalServerError,
				"Failed to save like/dislike",
			)
		}

		var redirectURL string
		if targetType == "comment" {
			var postID int
			err = db.QueryRowContext(r.Context(),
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
