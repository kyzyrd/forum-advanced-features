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
		log.Printf("[handler] %s %s triggered", r.Method, r.URL.Path)

		if r.Method != http.MethodPost {
			return "posts.html", map[string]any{"Error": errormsg.ErrMethodNotAllowed.Message}, nil
		}

		userID, ok := r.Context().Value(utils.CtxKeyUserID{}).(int)
		if !ok {
			return "posts.html", map[string]any{"Error": "Please log in to like content"}, nil
		}

		targetID := r.FormValue("target_id")
		targetType := r.FormValue("target_type")
		value := r.FormValue("value")

		if targetID == "" || targetType == "" || value == "" {
			return "posts.html", map[string]any{"Error": errormsg.ErrInvalidTargetType.Message}, nil
		}

		targetIDInt, err := strconv.Atoi(targetID)
		if err != nil {
			return "posts.html", map[string]any{"Error": errormsg.ErrInvalidTargetType.Message}, nil
		}

		if targetType == "post" {
			var postUserID int
			err = db.QueryRowContext(
				r.Context(),
				`SELECT user_id FROM posts WHERE id = ?`,
				targetIDInt,
			).Scan(&postUserID)
			if err != nil || postUserID == userID {
				return "posts.html", map[string]any{"Error": errormsg.ErrCannotLikeOwnPostOrComment.Message}, nil
			}
		} else {
			var commentUserID int
			err = db.QueryRowContext(
				r.Context(),
				`SELECT user_id FROM comments WHERE id = ?`,
				targetIDInt,
			).Scan(&commentUserID)
			if err != nil || commentUserID == userID {
				return "posts.html", map[string]any{"Error": errormsg.ErrCannotLikeOwnPostOrComment.Message}, nil
			}
		}

		if targetType != "post" && targetType != "comment" {
			return "posts.html", map[string]any{"Error": errormsg.ErrInvalidTargetType.Message}, nil
		}

		valueInt, err := strconv.Atoi(value)
		if err != nil || (valueInt != 1 && valueInt != -1) {
			return "posts.html", map[string]any{"Error": errormsg.ErrInvalidTargetType.Message}, nil
		}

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
			return "posts.html", map[string]any{"Error": "Failed to save like/dislike"}, nil
		}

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
