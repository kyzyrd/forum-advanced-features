package likes

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	"src/internal/auth"
	"src/internal/errormsg"
	"src/internal/security"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|
// ToggleLikeHndlr handles toggling likes and dislikes for posts and comments.
//--------------------------------------------------------------------------------------|

func ToggleLikeHndlr(db *sql.DB, sessions auth.SessionService, csrfStore *security.CSRFStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Initialize TemplateStore
		ts, err := web.NewTemplateStore(os.Getenv("TEMPLATE_DIR"))
		if err != nil {
			log.Fatalf("Failed to initialize TemplateStore: %v", err)
		}

		// Only allow POST requests
		if r.Method != http.MethodPost {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"})
			return
		}

		// Ensure user is authenticated
		userID, ok := r.Context().Value("user_id").(int)
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		// Parse and validate form data
		if err := r.ParseForm(); err != nil {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid form data"})
			return
		}

		// Validate CSRF token
		token := r.FormValue("csrf_token")
		if token == "" {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusForbidden, Message: "CSRF token missing"})
			return
		}
		if !csrfStore.ValidateCSRF(r, token) {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusForbidden, Message: "Invalid or expired CSRF token"})
			return
		}

		// Sanitize and validate inputs
		targetID := ts.Sanitize(r.FormValue("target_id"))
		targetType := ts.Sanitize(r.FormValue("target_type"))
		value := ts.Sanitize(r.FormValue("value"))

		// Remove leading and trailing spaces
		targetID = strings.TrimSpace(targetID)
		targetType = strings.TrimSpace(targetType)
		value = strings.TrimSpace(value)

		if targetID == "" || targetType == "" || value == "" {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "target_id, target_type, and value are required"})
			return
		}

		// Convert targetID and value to integers
		targetIDInt, err := strconv.Atoi(targetID)
		if err != nil {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid target_id: must be an integer"})
			return
		}

		// Validate targetType and value
		if targetType != "post" && targetType != "comment" {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid target_type: must be 'post' or 'comment'"})
			return
		}

		// value must be either 1 (like) or -1 (dislike)
		valueInt, err := strconv.Atoi(value)
		if err != nil || (valueInt != 1 && valueInt != -1) {
			errormsg.RespondError(w, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid value: must be 1 or -1"})
			return
		}

		// Insert or update the like/dislike in the database
		_, err = db.ExecContext(r.Context(),
			`INSERT INTO likes (user_id, target_id, target_type, value)
			 VALUES (?, ?, ?, ?)
			 ON CONFLICT(user_id, target_id, target_type)
			 DO UPDATE SET value = excluded.value`,
			userID, targetIDInt, targetType, valueInt)
		if err != nil {
			log.Printf("Failed to save like/dislike for user %d, target %s (%s): %v", userID, targetID, targetType, err)
			errormsg.RespondError(w, fmt.Errorf("failed to save like/dislike: %w", errormsg.HTTPError{Code: http.StatusInternalServerError, Message: "Database operation failed"}))
			return
		}

		// Redirect back to the post or comment page
		redirectURL := "/posts/" + targetID
		if targetType == "comment" {
			var postID int
			err = db.QueryRowContext(r.Context(), `SELECT post_id FROM comments WHERE id = ?`, targetIDInt).Scan(&postID)
			if err != nil {
				log.Printf("Failed to fetch post_id for comment %d: %v", targetIDInt, err)
				redirectURL = "/posts"
			} else {
				redirectURL = fmt.Sprintf("/posts/%d", postID)
			}
		}

		// Redirect back to the post or comment page
		http.Redirect(w, r, redirectURL, http.StatusSeeOther)
	}
}
