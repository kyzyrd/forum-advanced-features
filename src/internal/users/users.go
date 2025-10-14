package users

import (
	"database/sql"
	"fmt"
	"net/http"
	"strconv"

	"src/internal/errormsg"
	"src/internal/middleware"
	"src/internal/web"
)

//--------------------------------------------------------------------------------------|
// BlockUserHndlr handles blocking a user via POST "user_id" and updates the database.
// On success, redirects to "/users".
//--------------------------------------------------------------------------------------|

func BlockUserHndlr(db *sql.DB) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		// Check if the request method is POST
		if r.Method != http.MethodPost {
			return "", nil, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"}
		}

		// Parse the form
		userIDStr := r.FormValue("user_id")
		userID, err := strconv.Atoi(userIDStr)
		if err != nil {
			return "", nil, errormsg.HTTPError{Code: http.StatusBadRequest, Message: "Invalid user ID"}
		}
		_, err = db.ExecContext(r.Context(), `UPDATE users SET blocked = true WHERE id = ?`, userID)
		if err != nil {
			return "", nil, fmt.Errorf("failed to block user: %w", err)
		}

		// Redirect to the users page
		http.Redirect(w, r, "/users", http.StatusSeeOther)
		return "", nil, nil
	}
}

//--------------------------------------------------------------------------------------|
// ListUsersHndlr returns a PageHandler that renders a user list for admins via GET.
//--------------------------------------------------------------------------------------|

func ListUsersHndlr(db *sql.DB, ts *web.TemplateStore) middleware.PageHandler {
	return func(w http.ResponseWriter, r *http.Request) (string, any, error) {
		// Check if the request method is GET
		if r.Method != http.MethodGet {
			return "", nil, errormsg.HTTPError{Code: http.StatusMethodNotAllowed, Message: "Method not allowed"}
		}

		// Get the list of users
		rows, err := db.QueryContext(r.Context(), `SELECT id, username, email, blocked FROM users`)
		if err != nil {
			return "", nil, fmt.Errorf("failed to load users: %w", err)
		}
		defer rows.Close()

		// Scan users into slice
		var users []struct {
			ID       int
			Username string
			Email    string
			Blocked  bool
		}
		for rows.Next() {
			var u struct {
				ID       int
				Username string
				Email    string
				Blocked  bool
			}
			if err := rows.Scan(&u.ID, &u.Username, &u.Email, &u.Blocked); err != nil {
				return "", nil, fmt.Errorf("failed to scan user: %w", err)
			}
			users = append(users, u)
		}
		if err := rows.Err(); err != nil {
			return "", nil, fmt.Errorf("error iterating users: %w", err)
		}

		// Get the current user ID
		userID, _ := r.Context().Value("user_id").(int)
		var isAdmin bool
		if userID != 0 {
			db.QueryRowContext(r.Context(), `SELECT role = 'admin' FROM users WHERE id = ?`, userID).Scan(&isAdmin)
		}

		// Render the template
		return "users.html", map[string]any{
			"Users":   users,
			"UserID":  userID,
			"IsAdmin": isAdmin,
		}, nil
	}
}
