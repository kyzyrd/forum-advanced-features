package forum

import (
	"database/sql"
	"fmt"
	"net/http"
	"time"

	"src/internal/auth"
	"src/internal/errors"
	"src/internal/ui"
	"src/pkg/models"
)

//--------------------------------------------------------------------------------------|

func CreatePostHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			errors.HandleHTTPError(w, http.StatusMethodNotAllowed, "Метод не разрешён")
			return
		}

		cookie, err := r.Cookie("session_id")
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		sessionRepo := auth.NewSessionRepo(db)
		session, err := sessionRepo.GetSession(r.Context(), cookie.Value)
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		if err := r.ParseForm(); err != nil {
			errors.HandleHTTPError(w, http.StatusBadRequest, "Некорректные данные формы")
			return
		}

		title := ui.Sanitize(r.FormValue("title"))
		body := ui.Sanitize(r.FormValue("body"))

		if title == "" || body == "" {
			errors.HandleHTTPError(w, http.StatusBadRequest, "Заголовок и текст обязательны")
			return
		}

		now := time.Now()
		res, err := db.ExecContext(r.Context(),
			`INSERT INTO posts (user_id, title, body, created_at) VALUES (?, ?, ?, ?)`,
			session.UserID, title, body, now,
		)
		if err != nil {
			errors.HandleHTTPError(w, http.StatusInternalServerError, "Не удалось создать пост")
			return
		}

		id, _ := res.LastInsertId()
		http.Redirect(w, r, fmt.Sprintf("/posts/%d", id), http.StatusSeeOther)
	}
}

//--------------------------------------------------------------------------------------|

func GetPostsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := db.QueryContext(r.Context(), `
			SELECT p.id, p.user_id, p.title, p.body, p.created_at, u.username,
			       COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 END), 0) AS likes,
			       COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 END), 0) AS dislikes
			FROM posts p
			JOIN users u ON p.user_id = u.id
			LEFT JOIN likes l ON l.target_id = p.id AND l.target_type = 'post'
			GROUP BY p.id
			ORDER BY p.created_at DESC
		`)
		if err != nil {
			errors.HandleHTTPError(w, http.StatusInternalServerError, "Не удалось загрузить посты")
			return
		}
		defer rows.Close()

		var posts []models.PostWithDetails
		for rows.Next() {
			var p models.PostWithDetails
			if err := rows.Scan(&p.ID, &p.UserID, &p.Title, &p.Body, &p.CreatedAt, &p.Username, &p.Likes, &p.Dislikes); err != nil {
				errors.HandleHTTPError(w, http.StatusInternalServerError, "Ошибка при чтении постов")
				return
			}

			catRows, err := db.QueryContext(r.Context(), `
				SELECT c.id, c.name
				FROM categories c
				JOIN post_categories pc ON pc.category_id = c.id
				WHERE pc.post_id = ?`, p.ID)
			if err == nil {
				for catRows.Next() {
					var c models.Category
					if err := catRows.Scan(&c.ID, &c.Name); err == nil {
						p.Categories = append(p.Categories, c)
					}
				}
				catRows.Close()
			}

			posts = append(posts, p)
		}

		ui.RenderTemplate(w, "posts.html", map[string]any{
			"Posts": posts,
		})
	}
}

//--------------------------------------------------------------------------------------|

func GetPostByIDHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		postID := r.URL.Path[len("/posts/"):]

		var post models.PostWithDetails
		err := db.QueryRowContext(r.Context(), `
			SELECT p.id, p.user_id, p.title, p.body, p.created_at, u.username,
			       COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 END), 0) AS likes,
			       COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 END), 0) AS dislikes
			FROM posts p
			JOIN users u ON p.user_id = u.id
			LEFT JOIN likes l ON l.target_id = p.id AND l.target_type = 'post'
			WHERE p.id = ?
			GROUP BY p.id
		`, postID).Scan(&post.ID, &post.UserID, &post.Title, &post.Body,
			&post.CreatedAt, &post.Username, &post.Likes, &post.Dislikes)

		if err == sql.ErrNoRows {
			errors.HandleHTTPError(w, http.StatusNotFound, "Пост не найден")
			return
		}
		if err != nil {
			errors.HandleHTTPError(w, http.StatusInternalServerError, "Не удалось загрузить пост")
			return
		}

		catRows, err := db.QueryContext(r.Context(), `
			SELECT c.id, c.name
			FROM categories c
			JOIN post_categories pc ON pc.category_id = c.id
			WHERE pc.post_id = ?`, post.ID)
		if err == nil {
			for catRows.Next() {
				var c models.Category
				if err := catRows.Scan(&c.ID, &c.Name); err == nil {
					post.Categories = append(post.Categories, c)
				}
			}
			catRows.Close()
		}

		var comments []models.CommentWithDetails
		commentRows, err := db.QueryContext(r.Context(), `
			SELECT c.id, c.user_id, c.post_id, c.content, c.created_at, u.username,
			       COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 END), 0) AS likes,
			       COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 END), 0) AS dislikes
			FROM comments c
			JOIN users u ON c.user_id = u.id
			LEFT JOIN likes l ON l.target_id = c.id AND l.target_type = 'comment'
			WHERE c.post_id = ?
			GROUP BY c.id
			ORDER BY c.created_at ASC
		`, post.ID)
		if err == nil {
			for commentRows.Next() {
				var c models.CommentWithDetails
				if err := commentRows.Scan(&c.ID, &c.UserID, &c.PostID, &c.Content,
					&c.CreatedAt, &c.Username, &c.Likes, &c.Dislikes); err == nil {
					comments = append(comments, c)
				}
			}
			commentRows.Close()
		}

		ui.RenderTemplate(w, "post.html", map[string]any{
			"Post":     post,
			"Comments": comments,
			"Session":  r.Context().Value("session"),
		})
	}
}
