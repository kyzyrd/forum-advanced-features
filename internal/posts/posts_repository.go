package posts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"forum/internal/models"
	"strconv"
	"strings"
	"time"
)

//--------------------------------------------------------------------------------------|

type Repository interface {
	GetPosts(ctx context.Context, userID int, role string, categoryIDs []int, filter string, limit, offset int) ([]models.Post, error)
	GetPost(ctx context.Context, postID, userID int) (*models.Post, error)
	GetPostComments(ctx context.Context, postID, userID int, role string) ([]models.Comment, error)
	CreatePost(ctx context.Context, userID int, isPrivileged bool, title, body string, categoryIDs []int, imageURL string) (*models.Post, error)
	UpdatePost(ctx context.Context, postID int, title, body string, categoryIDs []int) error
	DeletePost(ctx context.Context, id int) error
	Vote(ctx context.Context, userID, targetID int, targetType string, value int) error
	GetParentPostID(ctx context.Context, targetID int, targetType string) (int, error)
	GetTargetAuthor(ctx context.Context, targetID int, targetType string) (int, error)
	GetPendingPosts(ctx context.Context) ([]models.Post, error)
	ApprovePost(ctx context.Context, postID int) error
	RejectPost(ctx context.Context, postID int) error
}

//--------------------------------------------------------------------------------------|

type sqlRepository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) Repository {
	return &sqlRepository{db: db}
}

//--------------------------------------------------------------------------------------|

const postSelectFields = `p.id, p.user_id, u.username, p.title, p.body, p.image_url, p.created_at,
		COALESCE(SUM(CASE WHEN l.target_id = p.id AND l.target_type = 'post' AND l.value = 1 THEN 1 ELSE 0 END), 0) AS likes,
		COALESCE(SUM(CASE WHEN l.target_id = p.id AND l.target_type = 'post' AND l.value = -1 THEN 1 ELSE 0 END), 0) AS dislikes,
		COALESCE(SUM(CASE WHEN l.target_id = p.id AND l.target_type = 'post' AND l.user_id = ? THEN l.value ELSE 0 END), 0) AS user_like,
		p.approval_status, p.approved`

//--------------------------------------------------------------------------------------|
// GetPosts retrieves a slice of posts based on the provided filters.
//--------------------------------------------------------------------------------------|

func (r *sqlRepository) GetPosts(ctx context.Context, userID int, role string, categoryIDs []int, filter string, limit, offset int) ([]models.Post, error) {
	var whereClause string
	var whereArgs []any

	if len(categoryIDs) > 0 {
		placeholders := make([]string, len(categoryIDs))
		for i, id := range categoryIDs {
			placeholders[i] = "?"
			whereArgs = append(whereArgs, id)
		}
		whereClause += fmt.Sprintf(` JOIN post_categories pc ON pc.post_id = p.id AND pc.category_id IN (%s)`, strings.Join(placeholders, ","))
	}

	if filter == "created" && userID > 0 {
		whereClause += ` WHERE p.user_id = ?`
		whereArgs = append(whereArgs, userID)
	} else if filter == "liked" && userID > 0 {
		whereClause += fmt.Sprintf(` JOIN likes l2 ON l2.target_id = p.id AND l2.target_type = '%s' AND l2.user_id = ? AND l2.value = 1`, models.TargetPost)
		whereArgs = append(whereArgs, userID)
	}

	query := r.buildPostsQuery(userID, whereClause, role)

	args := []any{userID}
	args = append(args, whereArgs...)
	if role == models.RoleUser || userID == 0 {
		args = append(args, userID)
	}

	query += r.getPostsOrderAndLimit(role, userID)
	args = append(args, limit, offset)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var posts []models.Post
	for rows.Next() {
		var p models.Post
		if err := rows.Scan(&p.ID, &p.UserID, &p.Username, &p.Title, &p.Body, &p.ImageURL, &p.CreatedAt, &p.Likes, &p.Dislikes, &p.UserLike, &p.ApprovalStatus, &p.Approved); err != nil {
			return nil, err
		}
		posts = append(posts, p)
	}

	if err := r.fetchCategoriesForPosts(ctx, posts); err != nil {
		return nil, err
	}

	return posts, nil
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) GetPost(ctx context.Context, postID, userID int) (*models.Post, error) {
	var p models.Post
	query := fmt.Sprintf(`
		SELECT %s
		FROM posts p
		JOIN users u ON p.user_id = u.id
		LEFT JOIN likes l ON l.target_id = p.id AND l.target_type = '%s'
		WHERE p.id = ?
		GROUP BY p.id`, postSelectFields, models.TargetPost)

	err := r.db.QueryRowContext(ctx, query, userID, postID).Scan(
		&p.ID, &p.UserID, &p.Username, &p.Title, &p.Body, &p.ImageURL, &p.CreatedAt, &p.Likes, &p.Dislikes, &p.UserLike, &p.ApprovalStatus, &p.Approved)
	if err != nil {
		return nil, err
	}
	p.Categories, _ = r.getPostCategories(ctx, postID)
	return &p, nil
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) GetPostComments(ctx context.Context, postID, userID int, role string) ([]models.Comment, error) {
	query := fmt.Sprintf(`SELECT c.id, c.user_id, c.post_id, u.username, c.body, c.created_at, c.parent_id, c.depth,
					COALESCE(SUM(CASE WHEN l.value = 1 THEN 1 ELSE 0 END), 0) AS likes,
					COALESCE(SUM(CASE WHEN l.value = -1 THEN 1 ELSE 0 END), 0) AS dislikes,
					COALESCE(SUM(CASE WHEN l.user_id = ? THEN l.value ELSE 0 END), 0) AS user_like,
					c.approval_status, c.approved
			 FROM comments c
			 JOIN users u ON c.user_id = u.id
			 LEFT JOIN likes l ON l.target_id = c.id AND l.target_type = '%s'
			 WHERE c.post_id = ?
			 GROUP BY c.id`, models.TargetComment)

	if role == models.RoleUser || userID == 0 {
		query = fmt.Sprintf("SELECT * FROM (%s) WHERE approved = 1 OR user_id = ? ORDER BY created_at ASC", query)
		rows, err := r.db.QueryContext(ctx, query, userID, postID, userID)
		if err != nil {
			return nil, fmt.Errorf("query posts comments failed: %w", err)
		}
		defer rows.Close()
		return r.scanComments(rows, userID)
	}

	query += ` ORDER BY c.created_at ASC`
	rows, err := r.db.QueryContext(ctx, query, userID, postID)
	if err != nil {
		return nil, fmt.Errorf("query posts comments failed: %w", err)
	}
	defer rows.Close()
	return r.scanComments(rows, userID)
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) scanComments(rows *sql.Rows, userID int) ([]models.Comment, error) {
	var comments []models.Comment
	for rows.Next() {
		var c models.Comment
		var parentID sql.NullInt64
		if err := rows.Scan(&c.ID, &c.UserID, &c.PostID, &c.Username, &c.Body, &c.CreatedAt, &parentID, &c.Depth, &c.Likes, &c.Dislikes, &c.UserLike, &c.ApprovalStatus, &c.Approved); err != nil {
			return nil, err
		}

		c.ViewerID = userID
		c.ParentID = parentID
		comments = append(comments, c)
	}
	return comments, nil
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) CreatePost(ctx context.Context, userID int, isPrivileged bool, title, body string, categoryIDs []int, imageURL string) (*models.Post, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("could not begin transaction: %w", err)
	}

	defer func() {
		if err != nil {
			tx.Rollback()
		}
	}()

	approvalStatus := models.StatusPending
	approved := 0
	if isPrivileged {
		approvalStatus = models.StatusApproved
		approved = 1
	}

	sqlImageURL := sql.NullString{String: imageURL, Valid: imageURL != ""}
	result, err := tx.ExecContext(ctx, `INSERT INTO posts (user_id, title, body, image_url, created_at, approval_status, approved) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		userID, title, body, sqlImageURL, time.Now(), approvalStatus, approved)
	if err != nil {
		return nil, fmt.Errorf("failed to insert post: %w", err)
	}
	id, _ := result.LastInsertId()
	postID := int(id)

	for _, catID := range categoryIDs {
		_, err = tx.ExecContext(ctx, `INSERT INTO post_categories (post_id, category_id) VALUES (?, ?)`, postID, catID)
		if err != nil {
			return nil, fmt.Errorf("failed to link category %d: %w", catID, err)
		}
	}

	err = tx.Commit()
	if err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return &models.Post{
		ID:             postID,
		UserID:         userID,
		Title:          title,
		Body:           body,
		ImageURL:       sqlImageURL,
		ApprovalStatus: approvalStatus,
		Approved:       approved == 1,
	}, nil
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) UpdatePost(ctx context.Context, postID int, title, body string, categoryIDs []int) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("could not begin transaction: %w", err)
	}

	defer func() {
		if err != nil {
			tx.Rollback()
		}
	}()

	_, err = tx.ExecContext(ctx, `UPDATE posts SET title = ?, body = ?, approval_status = ?, approved = 0 WHERE id = ?`,
		title, body, models.StatusPending, postID)
	if err != nil {
		return fmt.Errorf("failed to update post: %w", err)
	}

	_, err = tx.ExecContext(ctx, `DELETE FROM post_categories WHERE post_id = ?`, postID)
	if err != nil {
		return fmt.Errorf("failed to clear old categories: %w", err)
	}

	for _, catID := range categoryIDs {
		_, err = tx.ExecContext(ctx, `INSERT INTO post_categories (post_id, category_id) VALUES (?, ?)`, postID, catID)
		if err != nil {
			return fmt.Errorf("failed to link category %d: %w", catID, err)
		}
	}

	return tx.Commit()
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) DeletePost(ctx context.Context, id int) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM posts WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete post failed: %w", err)
	}
	return nil
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) Vote(ctx context.Context, userID, targetID int, targetType string, value int) error {
	var authorID int
	var query string
	switch targetType {
	case models.TargetPost:
		query = `SELECT user_id FROM posts WHERE id = ?`
	case models.TargetComment:
		query = `SELECT user_id FROM comments WHERE id = ?`
	default:
		return errors.New("invalid target type")
	}

	err := r.db.QueryRowContext(ctx, query, targetID).Scan(&authorID)
	if err != nil {
		return err
	}

	if value == 0 {
		_, err = r.db.ExecContext(ctx,
			`DELETE FROM likes 
             WHERE user_id = ? AND target_id = ? AND target_type = ?`,
			userID, targetID, targetType)
	} else {
		_, err = r.db.ExecContext(ctx,
			`INSERT INTO likes (user_id, target_id, target_type, value)
             VALUES (?, ?, ?, ?)
             ON CONFLICT(user_id, target_id, target_type)
             DO UPDATE SET value = ?`,
			userID, targetID, targetType, value, value)
	}
	return err
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) GetParentPostID(ctx context.Context, targetID int, targetType string) (int, error) {
	if targetType == models.TargetPost {
		return targetID, nil
	}
	var postID int
	err := r.db.QueryRowContext(ctx, `SELECT post_id FROM comments WHERE id = ?`, targetID).Scan(&postID)
	return postID, err
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) GetTargetAuthor(ctx context.Context, targetID int, targetType string) (int, error) {
	var authorID int
	var query string
	switch targetType {
	case models.TargetPost:
		query = `SELECT user_id FROM posts WHERE id = ?`
	case models.TargetComment:
		query = `SELECT user_id FROM comments WHERE id = ?`
	default:
		return 0, errors.New("invalid target type")
	}

	err := r.db.QueryRowContext(ctx, query, targetID).Scan(&authorID)
	return authorID, err
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) GetPendingPosts(ctx context.Context) ([]models.Post, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT p.id, p.user_id, u.username, p.title, p.body, p.image_url, p.created_at, p.approval_status, p.approved
		FROM posts p
		JOIN users u ON p.user_id = u.id
		WHERE p.approval_status = ?
		ORDER BY p.created_at ASC`, models.StatusPending)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var posts []models.Post
	for rows.Next() {
		var p models.Post
		if err := rows.Scan(&p.ID, &p.UserID, &p.Username, &p.Title, &p.Body, &p.ImageURL, &p.CreatedAt, &p.ApprovalStatus, &p.Approved); err != nil {
			return nil, err
		}
		posts = append(posts, p)
	}
	return posts, nil
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) ApprovePost(ctx context.Context, postID int) error {
	_, err := r.db.ExecContext(ctx, `UPDATE posts SET approval_status = ?, approved = 1 WHERE id = ?`, models.StatusApproved, postID)
	return err
}

func (r *sqlRepository) RejectPost(ctx context.Context, postID int) error {
	_, err := r.db.ExecContext(ctx, `UPDATE posts SET approval_status = ?, approved = 0 WHERE id = ?`, models.StatusRejected, postID)
	return err
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) getPostCategories(ctx context.Context, postID int) ([]models.Category, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT c.id, c.name FROM categories c JOIN post_categories pc ON pc.category_id = c.id WHERE pc.post_id = ?`, postID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var categories []models.Category
	for rows.Next() {
		var c models.Category
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		categories = append(categories, c)
	}
	return categories, nil
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) fetchCategoriesForPosts(ctx context.Context, posts []models.Post) error {
	if len(posts) == 0 {
		return nil
	}

	ids := make([]string, len(posts))
	postMap := make(map[int]*models.Post, len(posts))
	for i := range posts {
		ids[i] = strconv.Itoa(posts[i].ID)
		postMap[posts[i].ID] = &posts[i]
	}

	query := fmt.Sprintf(`
        SELECT pc.post_id, c.id, c.name
        FROM post_categories pc
        JOIN categories c ON pc.category_id = c.id
        WHERE pc.post_id IN (%s)
        ORDER BY pc.post_id, c.name ASC
    `, strings.Join(ids, ","))

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var postID int
		var category models.Category
		if err := rows.Scan(&postID, &category.ID, &category.Name); err != nil {
			return err
		}

		if post, ok := postMap[postID]; ok {
			post.Categories = append(post.Categories, category)
		}
	}
	return nil
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) buildPostsQuery(userID int, whereClause, role string) string {
	baseSelect := fmt.Sprintf(`
		SELECT %s
		FROM posts p
		JOIN users u ON p.user_id = u.id
		LEFT JOIN likes l ON l.target_id = p.id AND l.target_type = '%s'
	`, postSelectFields, models.TargetPost)

	if role == models.RoleUser || userID == 0 {
		return fmt.Sprintf(`
			SELECT * FROM (
				%s
				%s
				GROUP BY p.id
			) WHERE approved = 1 OR user_id = ?`, baseSelect, whereClause)
	}

	return baseSelect + whereClause + ` GROUP BY p.id`
}

//--------------------------------------------------------------------------------------|

func (r *sqlRepository) getPostsOrderAndLimit(role string, userID int) string {
	if role == models.RoleUser || userID == 0 {
		return ` ORDER BY created_at DESC LIMIT ? OFFSET ?`
	}
	return ` ORDER BY p.created_at DESC LIMIT ? OFFSET ?`
}
