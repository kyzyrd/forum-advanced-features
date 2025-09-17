package auth

import (
	"database/sql"
	"encoding/json"
	"net/http"
)

func RegisterHandler(db *sql.DB) http.HandlerFunc {
	repo := NewDBRepo(db)

	return WithJSON(func(w http.ResponseWriter, r *http.Request) error {
		if r.Method != http.MethodPost {
			return HTTPError{Code: http.StatusMethodNotAllowed, Message: "method not allowed"}
		}

		var input struct {
			Email    string `json:"email"`
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			return HTTPError{Code: http.StatusBadRequest, Message: "bad request"}
		}

		if _, err := repo.Register(r.Context(), input.Email, input.Username, input.Password); err != nil {
			return HTTPError{Code: http.StatusBadRequest, Message: err.Error()}
		}

		w.WriteHeader(http.StatusCreated)
		return nil
	})
}

func LoginHandler(db *sql.DB) http.HandlerFunc {
	repo := NewDBRepo(db)
	sessions := NewSessionRepo(db)

	return WithJSON(func(w http.ResponseWriter, r *http.Request) error {
		if r.Method != http.MethodPost {
			return HTTPError{Code: http.StatusMethodNotAllowed, Message: "method not allowed"}
		}

		var input struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			return HTTPError{Code: http.StatusBadRequest, Message: "invalid input"}
		}

		user, err := repo.Login(r.Context(), input.Email, input.Password)
		if err != nil {
			return HTTPError{Code: http.StatusUnauthorized, Message: "invalid credentials"}
		}

		session, err := sessions.CreateSession(r.Context(), user.ID, ClientIP(r), r.UserAgent())
		if err != nil {
			return HTTPError{Code: http.StatusInternalServerError, Message: "failed to create session"}
		}

		http.SetCookie(w, &http.Cookie{
			Name:     "session_id",
			Value:    session.ID,
			Path:     "/",
			HttpOnly: true,
			Secure:   false, // true в проде с https
			SameSite: http.SameSiteLaxMode,
		})

		WriteJSON(w, http.StatusOK, map[string]any{
			"message": "login successful",
			"user": map[string]any{
				"id":       user.ID,
				"email":    user.Email,
				"username": user.Username,
			},
		})
		return nil
	})
}
